// Package tunnel lists the router's WireGuard client tunnels and switches the one
// Transmission is locked to. The privileged work (stop daemon, rewrite killswitch,
// restart with the new group, verify, rollback) is done by restore.sh --set-tunnel.
package tunnel

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"transmission_web_ui/internal/geoip"
	"transmission_web_ui/internal/vpn"
)

var ifaceRe = regexp.MustCompile(`^wgclient[1-9][0-9]*$`)

var (
	ErrInvalid = errors.New("invalid tunnel name")
	ErrBusy    = errors.New("a tunnel switch is already running")
)

// Tunnel is one WireGuard client tunnel of the router.
type Tunnel struct {
	Iface           string        `json:"iface"`
	Label           string        `json:"label"`
	Enabled         bool          `json:"enabled"`
	Up              bool          `json:"up"`
	Active          bool          `json:"active"`
	IP              string        `json:"ip"`
	Endpoint        string        `json:"endpoint"`
	EndpointCountry geoip.Country `json:"endpointCountry"`
	HandshakeAgeSec int64         `json:"handshakeAgeSec"`
}

// SwitchStatus describes the (last) switch operation.
type SwitchStatus struct {
	State      string    `json:"state"` // idle | running | done | failed
	Target     string    `json:"target"`
	Lines      []string  `json:"lines"`
	Error      string    `json:"error,omitempty"`
	StartedAt  time.Time `json:"startedAt"`
	FinishedAt time.Time `json:"finishedAt"`
}

type listResponse struct {
	Tunnels []Tunnel     `json:"tunnels"`
	Active  string       `json:"active"`
	Switch  SwitchStatus `json:"switch"`
}

// Manager lists tunnels and runs switches (one at a time).
type Manager struct {
	geo      *geoip.Lookup
	script   string
	stateDir string

	mu     sync.Mutex
	status SwitchStatus

	// run executes the switch; replaceable in tests.
	run func(ctx context.Context, iface string, emit func(string)) error
}

// New creates a Manager. script is the path of restore.sh, stateDir holds tunnel.applied.
func New(geo *geoip.Lookup, script, stateDir string) *Manager {
	m := &Manager{geo: geo, script: script, stateDir: stateDir, status: SwitchStatus{State: "idle", Lines: []string{}}}
	m.run = m.runScript
	return m
}

// ValidIface reports whether name is wgclient<N> (positive integer without leading zeros).
func ValidIface(name string) bool { return ifaceRe.MatchString(name) }

// ParseUCIWGClients parses `uci show network` output and returns unique, numerically
// sorted wgclient<N> interface names whose proto is wgclient.
func ParseUCIWGClients(out string) []string {
	seen := map[string]struct{}{}
	var list []string
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "network.") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		v = strings.Trim(v, "'\"")
		if v != "wgclient" {
			continue
		}
		rest := strings.TrimPrefix(k, "network.")
		iface, found := strings.CutSuffix(rest, ".proto")
		if !found || !ValidIface(iface) {
			continue
		}
		if _, dup := seen[iface]; dup {
			continue
		}
		seen[iface] = struct{}{}
		list = append(list, iface)
	}
	sort.Slice(list, func(i, j int) bool {
		ni, _ := strconv.Atoi(strings.TrimPrefix(list[i], "wgclient"))
		nj, _ := strconv.Atoi(strings.TrimPrefix(list[j], "wgclient"))
		return ni < nj
	})
	return list
}

// ParseKV parses "KEY=value" lines.
func ParseKV(data string) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(data, "\n") {
		line = strings.TrimSpace(line)
		if k, v, ok := strings.Cut(line, "="); ok && k != "" {
			out[k] = v
		}
	}
	return out
}

// ParseIPv4 extracts the first IPv4 address from `ip -4 -o addr show dev X`.
func ParseIPv4(out string) string {
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		for i := 0; i+1 < len(f); i++ {
			if f[i] == "inet" {
				ip, _, _ := strings.Cut(f[i+1], "/")
				return ip
			}
		}
	}
	return ""
}

func cmdOut(ctx context.Context, name string, args ...string) (string, error) {
	cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(cctx, name, args...).Output()
	return strings.TrimSpace(string(out)), err
}

func uciGet(ctx context.Context, key string) (string, bool) {
	out, err := cmdOut(ctx, "uci", "-q", "get", key)
	return out, err == nil
}

// ActiveIface returns the tunnel whose rules are currently installed.
func (m *Manager) ActiveIface() string {
	data, err := os.ReadFile(filepath.Join(m.stateDir, "tunnel.applied"))
	if err != nil {
		return ""
	}
	return ParseKV(string(data))["A_IF"]
}

// List returns all configured wgclient tunnels.
func (m *Manager) List(ctx context.Context) []Tunnel {
	active := m.ActiveIface()
	var res []Tunnel
	netOut, err := cmdOut(ctx, "uci", "show", "network")
	if err != nil {
		return res
	}
	for _, iface := range ParseUCIWGClients(netOut) {
		t := Tunnel{Iface: iface, Label: iface, Active: iface == active}
		disabled, _ := uciGet(ctx, "network."+iface+".disabled")
		t.Enabled = disabled != "1"
		if peer, ok := uciGet(ctx, "network."+iface+".config"); ok && peer != "" {
			if loc, ok := uciGet(ctx, "wireguard."+peer+".location"); ok && loc != "" {
				t.Label = loc
			} else if name, ok := uciGet(ctx, "wireguard."+peer+".name"); ok && name != "" {
				t.Label = name
			}
		}
		if out, err := cmdOut(ctx, "ip", "-4", "-o", "addr", "show", "dev", iface); err == nil {
			t.IP = ParseIPv4(out)
			t.Up = t.IP != ""
		}
		t.HandshakeAgeSec = -1
		if t.Up {
			if out, err := cmdOut(ctx, "wg", "show", iface, "dump"); err == nil {
				ep, hs, _, _ := vpn.ParseWGDump(out)
				t.Endpoint = ep
				if hs > 0 {
					t.HandshakeAgeSec = time.Now().Unix() - hs
				}
				if ep != "" && m.geo != nil {
					host := ep
					if i := strings.LastIndex(ep, ":"); i > 0 {
						host = strings.Trim(ep[:i], "[]")
					}
					t.EndpointCountry = m.geo.CountryOf(host)
				}
			}
		}
		res = append(res, t)
	}
	return res
}

// Status returns a copy of the current switch status.
func (m *Manager) Status() SwitchStatus {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.status
	s.Lines = append([]string{}, m.status.Lines...)
	return s
}

// Switch starts switching Transmission to iface in the background.
func (m *Manager) Switch(iface string) error {
	if !ValidIface(iface) {
		return ErrInvalid
	}
	m.mu.Lock()
	if m.status.State == "running" {
		m.mu.Unlock()
		return ErrBusy
	}
	m.status = SwitchStatus{State: "running", Target: iface, Lines: []string{}, StartedAt: time.Now()}
	m.mu.Unlock()
	go m.execute(iface)
	return nil
}

func (m *Manager) emit(line string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.status.Lines) < 300 {
		m.status.Lines = append(m.status.Lines, line)
	}
}

func (m *Manager) execute(iface string) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	err := m.run(ctx, iface, m.emit)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.status.FinishedAt = time.Now()
	if err != nil {
		m.status.State = "failed"
		m.status.Error = err.Error()
		return
	}
	m.status.State = "done"
}

func (m *Manager) runScript(ctx context.Context, iface string, emit func(string)) error {
	cmd := exec.CommandContext(ctx, "sh", m.script, "--set-tunnel", iface)
	pr, pw := io.Pipe()
	cmd.Stdout = pw
	cmd.Stderr = pw
	if err := cmd.Start(); err != nil {
		return err
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		sc := bufio.NewScanner(pr)
		for sc.Scan() {
			emit(sc.Text())
		}
	}()
	err := cmd.Wait()
	_ = pw.Close()
	<-done
	if err != nil {
		return fmt.Errorf("switch failed (previous tunnel restored if possible): %w", err)
	}
	if active := m.ActiveIface(); active != iface {
		return fmt.Errorf("switch to %s failed and was rolled back; Transmission is still locked to %s", iface, active)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// ListHandler serves GET /api/tunnels.
func (m *Manager) ListHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		writeJSON(w, http.StatusOK, listResponse{Tunnels: m.List(r.Context()), Active: m.ActiveIface(), Switch: m.Status()})
	}
}

// SwitchHandler serves GET (status) and POST {"iface":"wgclientN"} (start) on /api/tunnels/switch.
func (m *Manager) SwitchHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			writeJSON(w, http.StatusOK, m.Status())
		case http.MethodPost:
			var req struct {
				Iface string `json:"iface"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil || !ValidIface(req.Iface) {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "iface must be wgclient<N>"})
				return
			}
			var target *Tunnel
			for _, t := range m.List(r.Context()) {
				if t.Iface == req.Iface {
					tt := t
					target = &tt
				}
			}
			switch {
			case target == nil:
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "tunnel is not configured on this router"})
				return
			case !target.Enabled:
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "tunnel is disabled in the GL.iNet UI"})
				return
			case !target.Up:
				writeJSON(w, http.StatusConflict, map[string]string{"error": "tunnel is down (no IPv4 address)"})
				return
			case target.Active:
				writeJSON(w, http.StatusConflict, map[string]string{"error": "tunnel is already active"})
				return
			}
			if err := m.Switch(req.Iface); err != nil {
				code := http.StatusBadRequest
				if errors.Is(err, ErrBusy) {
					code = http.StatusConflict
				}
				writeJSON(w, code, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, http.StatusAccepted, m.Status())
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}
}
