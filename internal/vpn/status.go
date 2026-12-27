package vpn

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/user"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"transmission_web_ui/internal/geoip"
)

const (
	VerdictSafe     = "SAFE"
	VerdictWarning  = "WARNING"
	VerdictLeakRisk = "LEAK_RISK"
)

// ProbeResult represents the full Transmission-specific VPN and routing status.
type ProbeResult struct {
	Verdict            string        `json:"verdict"`
	Reasons            []string      `json:"reasons"`
	UID                uint32        `json:"uid"`
	GID                uint32        `json:"gid"`
	RoutingTable       string        `json:"routingTable"`
	Interface          string        `json:"interface"`
	TunnelIP           string        `json:"tunnelIp"`
	KillswitchActive   bool          `json:"killswitchActive"`
	KillswitchReadable bool          `json:"killswitchReadable"`
	KillswitchIfaces   []string      `json:"killswitchIfaces"`
	DaemonGid          uint32        `json:"daemonGid"`
	ExpectedGid        uint32        `json:"expectedGid"`
	DaemonGidChecked   bool          `json:"daemonGidChecked"`
	BindAddressIPv4    string        `json:"bindAddressIpv4"`
	BindMatchesTun     bool          `json:"bindMatchesTunnel"`
	WGEndpoint         string        `json:"wgEndpoint"`
	WGEndpointCountry  geoip.Country `json:"wgEndpointCountry"`
	HandshakeAgeSec    int64         `json:"handshakeAgeSec"`
	WGRxBytes          uint64        `json:"wgRxBytes"`
	WGTxBytes          uint64        `json:"wgTxBytes"`
	ExposedIP          string        `json:"exposedIp"`
	ExposedCountry     geoip.Country `json:"exposedCountry"`
	WanIP              string        `json:"wanIp"`
	WanCountry         geoip.Country `json:"wanCountry"`
	IPMatchesWan       bool          `json:"ipMatchesWan"`
	ProbeError         string        `json:"probeError,omitempty"`
	CheckedAt          time.Time     `json:"checkedAt"`
}

// Service inspects router VPN policy routing and caches probes for 30s.
type Service struct {
	geo          *geoip.Lookup
	settingsPath string
	cacheTTL     time.Duration

	mu        sync.Mutex
	cached    *ProbeResult
	expiresAt time.Time
}

// NewService creates a VPN status service.
func NewService(geo *geoip.Lookup, settingsPath string) *Service {
	return &Service{
		geo:          geo,
		settingsPath: settingsPath,
		cacheTTL:     30 * time.Second,
	}
}

// Handler serves GET /api/vpn-status (use ?refresh=1 to bypass cache).
func (s *Service) Handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		refresh := r.URL.Query().Get("refresh") == "1"
		res := s.GetStatus(r.Context(), refresh)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(res)
	}
}

// GetStatus returns cached or freshly probed VPN status.
func (s *Service) GetStatus(ctx context.Context, refresh bool) ProbeResult {
	s.mu.Lock()
	if !refresh && s.cached != nil && time.Now().Before(s.expiresAt) {
		out := *s.cached
		s.mu.Unlock()
		return out
	}
	s.mu.Unlock()

	res := s.probe(ctx)

	s.mu.Lock()
	s.cached = &res
	s.expiresAt = time.Now().Add(s.cacheTTL)
	s.mu.Unlock()

	return res
}

func (s *Service) probe(ctx context.Context) ProbeResult {
	uid, gid := resolveTransmissionIDs()
	res := ProbeResult{
		UID:             uid,
		GID:             gid,
		HandshakeAgeSec: -1,
		CheckedAt:       time.Now().UTC(),
	}

	// 1. Check ip rule for uidrange <uid>-<uid>
	if out, err := runCmd(ctx, "ip", "rule", "show"); err == nil {
		res.RoutingTable = ParseUIDRule(out, uid)
	}

	// 2. Check routing table for wg* default + blackhole fallback
	if res.RoutingTable != "" {
		if out, err := runCmd(ctx, "ip", "route", "show", "table", res.RoutingTable); err == nil {
			res.Interface, res.TunnelIP, res.KillswitchActive = ParseRoutingTable(out)
		}
	}

	// 2b. killswitch chain must allow exactly the tunnel Transmission is routed through
	if out, err := runCmd(ctx, "iptables", "-S", "transmission_killswitch"); err == nil {
		res.KillswitchReadable = true
		res.KillswitchIfaces = ParseKillswitchIfaces(out)
	}

	// 2c. daemon group must match the tunnel's group (GL.iNet mark rule and killswitch are gid based)
	if gid, ok := readDaemonGid(ctx); ok {
		res.DaemonGidChecked = true
		res.DaemonGid = gid
	}
	if res.Interface != "" {
		if g, err := user.LookupGroup(res.Interface); err == nil {
			if n, err := strconv.ParseUint(g.Gid, 10, 32); err == nil {
				res.ExpectedGid = uint32(n)
			}
		}
	}

	// 3. Check WireGuard handshake and stats
	if res.Interface != "" {
		if out, err := runCmd(ctx, "wg", "show", res.Interface, "dump"); err == nil {
			ep, hsEpoch, rx, tx := ParseWGDump(out)
			res.WGEndpoint = ep
			if ep != "" && s.geo != nil {
				host := ep
				if h, _, err := net.SplitHostPort(ep); err == nil {
					host = h
				}
				res.WGEndpointCountry = s.geo.CountryOf(host)
			}
			res.WGRxBytes = rx
			res.WGTxBytes = tx
			if hsEpoch > 0 {
				res.HandshakeAgeSec = time.Now().Unix() - hsEpoch
			}
		}
	}

	// 4. Check transmission-daemon bind-address-ipv4
	res.BindAddressIPv4 = readBindAddress(s.settingsPath)
	if res.BindAddressIPv4 != "" && res.BindAddressIPv4 != "0.0.0.0" {
		if res.TunnelIP == "" || res.BindAddressIPv4 == res.TunnelIP {
			res.BindMatchesTun = true
		}
	}

	// 5. Probe exposed IP as UID 224 and WAN IP in parallel
	var wg sync.WaitGroup
	var exposedErr string
	wg.Add(2)
	go func() {
		defer wg.Done()
		// run the probe with the active tunnel's group: DNS redirect, mark rules and killswitch are gid based
		probeGid := gid
		if res.ExpectedGid != 0 {
			probeGid = res.ExpectedGid
		}
		ip, err := probePublicIPAsUID(ctx, uid, probeGid)
		if err != nil {
			exposedErr = err.Error()
			return
		}
		res.ExposedIP = ip
		if s.geo != nil {
			res.ExposedCountry = s.geo.CountryOf(ip)
		}
	}()
	go func() {
		defer wg.Done()
		ip, err := probeWanIP(ctx)
		if err == nil {
			res.WanIP = ip
			if s.geo != nil {
				res.WanCountry = s.geo.CountryOf(ip)
			}
		}
	}()
	wg.Wait()
	res.ProbeError = exposedErr

	if res.ExposedIP != "" && res.WanIP != "" && res.ExposedIP == res.WanIP {
		res.IPMatchesWan = true
	}

	res.Verdict, res.Reasons = EvaluateVerdict(res)
	return res
}

// EvaluateVerdict computes SAFE / WARNING / LEAK_RISK and human-readable reasons.
func EvaluateVerdict(r ProbeResult) (string, []string) {
	var reasons []string
	leak := false
	warn := false

	if r.RoutingTable == "" {
		leak = true
		reasons = append(reasons, fmt.Sprintf("No ip rule found for UID %d", r.UID))
	}
	if !strings.HasPrefix(r.Interface, "wg") {
		leak = true
		reasons = append(reasons, fmt.Sprintf("UID %d route does not target a WireGuard interface (%q)", r.UID, r.Interface))
	}
	if !r.KillswitchActive {
		leak = true
		reasons = append(reasons, "No blackhole killswitch route in Transmission routing table")
	}
	if !r.BindMatchesTun {
		leak = true
		reasons = append(reasons, fmt.Sprintf("Transmission bind-address-ipv4 (%q) does not match tunnel IP (%q)", r.BindAddressIPv4, r.TunnelIP))
	}
	if r.KillswitchReadable {
		if len(r.KillswitchIfaces) != 1 || r.KillswitchIfaces[0] != r.Interface {
			leak = true
			reasons = append(reasons, fmt.Sprintf("Killswitch allows %v but Transmission is routed via %q", r.KillswitchIfaces, r.Interface))
		}
	} else {
		warn = true
		reasons = append(reasons, "Cannot read the transmission_killswitch chain")
	}
	if r.DaemonGidChecked && r.ExpectedGid != 0 && r.DaemonGid != r.ExpectedGid {
		leak = true
		reasons = append(reasons, fmt.Sprintf("Daemon runs with gid %d but tunnel %s uses gid %d", r.DaemonGid, r.Interface, r.ExpectedGid))
	}
	if r.IPMatchesWan {
		leak = true
		reasons = append(reasons, "Exposed Transmission IP matches router WAN IP")
	}

	if r.HandshakeAgeSec < 0 || r.HandshakeAgeSec > 180 {
		warn = true
		if r.HandshakeAgeSec < 0 {
			reasons = append(reasons, "No WireGuard handshake recorded")
		} else {
			reasons = append(reasons, fmt.Sprintf("WireGuard handshake is stale (%ds ago)", r.HandshakeAgeSec))
		}
	}
	if r.ExposedIP == "" {
		warn = true
		if r.ProbeError != "" {
			reasons = append(reasons, "Egress IP probe failed: "+r.ProbeError)
		} else {
			reasons = append(reasons, "Egress IP probe returned empty")
		}
	}

	if leak {
		return VerdictLeakRisk, reasons
	}
	if warn {
		return VerdictWarning, reasons
	}
	return VerdictSafe, []string{fmt.Sprintf("Transmission (UID %d) routed via %s with blackhole killswitch", r.UID, r.Interface)}
}

// ParseUIDRule extracts the routing table ID for `uidrange <uid>-<uid>`.
func ParseUIDRule(output string, uid uint32) string {
	target := fmt.Sprintf("uidrange %d-%d", uid, uid)
	for _, line := range strings.Split(output, "\n") {
		if strings.Contains(line, target) {
			fields := strings.Fields(line)
			for i := 0; i < len(fields)-1; i++ {
				if fields[i] == "lookup" {
					return fields[i+1]
				}
			}
		}
	}
	return ""
}

// ParseRoutingTable extracts the default WireGuard interface, src IP, and blackhole presence.
func ParseRoutingTable(output string) (iface string, srcIP string, hasBlackhole bool) {
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if fields[0] == "blackhole" && len(fields) > 1 && fields[1] == "default" {
			hasBlackhole = true
			continue
		}
		if fields[0] == "default" {
			for i := 0; i < len(fields)-1; i++ {
				switch fields[i] {
				case "dev":
					iface = fields[i+1]
				case "src":
					srcIP = fields[i+1]
				}
			}
		}
	}
	return iface, srcIP, hasBlackhole
}

// ParseWGDump parses `wg show <iface> dump` output for the first peer.
func ParseWGDump(output string) (endpoint string, handshakeEpoch int64, rxBytes, txBytes uint64) {
	lines := strings.Split(strings.TrimSpace(output), "\n")
	if len(lines) < 2 {
		return "", 0, 0, 0
	}
	// Peer lines have 8 tab-separated fields:
	// pubkey, psk, endpoint, allowed-ips, latest-handshake, rx, tx, keepalive
	fields := strings.Split(lines[1], "\t")
	if len(fields) < 7 {
		return "", 0, 0, 0
	}
	endpoint = fields[2]
	handshakeEpoch, _ = strconv.ParseInt(fields[4], 10, 64)
	rxBytes, _ = strconv.ParseUint(fields[5], 10, 64)
	txBytes, _ = strconv.ParseUint(fields[6], 10, 64)
	return endpoint, handshakeEpoch, rxBytes, txBytes
}

// ParseKillswitchIfaces returns the output interfaces (besides lo/br-lan) the killswitch chain ACCEPTs.
func ParseKillswitchIfaces(out string) []string {
	var ifaces []string
	for _, line := range strings.Split(out, "\n") {
		if !strings.Contains(line, "-A transmission_killswitch") || !strings.Contains(line, "-j ACCEPT") {
			continue
		}
		f := strings.Fields(line)
		for i := 0; i+1 < len(f); i++ {
			if f[i] == "-o" && f[i+1] != "lo" && f[i+1] != "br-lan" {
				ifaces = append(ifaces, f[i+1])
			}
		}
	}
	return ifaces
}

func readDaemonGid(ctx context.Context) (uint32, bool) {
	out, err := runCmd(ctx, "pidof", "transmission-daemon")
	if err != nil {
		return 0, false
	}
	pids := strings.Fields(out)
	if len(pids) == 0 {
		return 0, false
	}
	data, err := os.ReadFile("/proc/" + pids[0] + "/status")
	if err != nil {
		return 0, false
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "Gid:") {
			f := strings.Fields(line)
			if len(f) > 1 {
				if n, err := strconv.ParseUint(f[1], 10, 32); err == nil {
					return uint32(n), true
				}
			}
		}
	}
	return 0, false
}

func resolveTransmissionIDs() (uint32, uint32) {
	u, err := user.Lookup("transmission")
	if err != nil {
		return 224, 2200
	}
	uid, err1 := strconv.ParseUint(u.Uid, 10, 32)
	gid, err2 := strconv.ParseUint(u.Gid, 10, 32)
	if err1 != nil || err2 != nil {
		return 224, 2200
	}
	return uint32(uid), uint32(gid)
}

func readBindAddress(settingsPath string) string {
	data, err := os.ReadFile(settingsPath)
	if err != nil {
		return ""
	}
	var s struct {
		BindAddressIPv4 string `json:"bind-address-ipv4"`
	}
	if json.Unmarshal(data, &s) != nil {
		return ""
	}
	return s.BindAddressIPv4
}

func runCmd(ctx context.Context, name string, args ...string) (string, error) {
	cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(cctx, name, args...).Output()
	return string(out), err
}

var ipProbeURLs = []string{
	"https://api.ipify.org",
	"https://checkip.amazonaws.com",
}

func probePublicIPAsUID(ctx context.Context, uid, gid uint32) (string, error) {
	var lastErr error
	for _, u := range ipProbeURLs {
		cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		cmd := exec.CommandContext(cctx, "curl", "-4", "-s", "--max-time", "4", u)
		cmd.SysProcAttr = &syscall.SysProcAttr{
			Credential: &syscall.Credential{
				Uid: uid,
				Gid: gid,
			},
		}
		out, err := cmd.Output()
		cancel()
		if err == nil {
			ip := strings.TrimSpace(string(out))
			if parsed := net.ParseIP(ip); parsed != nil {
				return parsed.String(), nil
			}
		} else {
			lastErr = err
		}
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("invalid IP response")
	}
	return "", lastErr
}

func probeWanIP(ctx context.Context) (string, error) {
	cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(cctx, "curl", "-4", "-s", "--max-time", "4", "--interface", "eth1", "https://api.ipify.org").Output()
	if err != nil {
		return "", err
	}
	ip := strings.TrimSpace(string(out))
	if parsed := net.ParseIP(ip); parsed != nil {
		return parsed.String(), nil
	}
	return "", fmt.Errorf("invalid wan ip")
}
