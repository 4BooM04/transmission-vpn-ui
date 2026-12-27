package tunnel

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestValidIface(t *testing.T) {
	for _, ok := range []string{"wgclient1", "wgclient2", "wgclient5", "wgclient10"} {
		if !ValidIface(ok) {
			t.Fatalf("%s should be valid", ok)
		}
	}
	for _, bad := range []string{"", "wgclient0", "wgclient01", "wgclient2; reboot", "eth1", "../wgclient1", "wgclient"} {
		if ValidIface(bad) {
			t.Fatalf("%q should be invalid", bad)
		}
	}
}

func TestParseUCIWGClients(t *testing.T) {
	sample := `network.loopback=interface
network.lan.proto='static'
network.wgclient10=interface
network.wgclient10.proto='wgclient'
network.wgclient2.proto=wgclient
network.wgclient1.proto='wgclient'
network.wgclient1.proto='wgclient'
network.wgclient0.proto='wgclient'
network.wgclient01.proto='wgclient'
network.ovpnclient1.proto='ovpnclient'`
	got := ParseUCIWGClients(sample)
	want := []string{"wgclient1", "wgclient2", "wgclient10"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

func TestParseKV(t *testing.T) {
	m := ParseKV("A_IF=wgclient2\nA_GID=2200\n\nbad line\nA_DNS=2253\n")
	if m["A_IF"] != "wgclient2" || m["A_GID"] != "2200" || m["A_DNS"] != "2253" {
		t.Fatalf("unexpected: %v", m)
	}
}

func TestParseIPv4(t *testing.T) {
	out := "41: wgclient2    inet 10.14.0.2/16 brd 10.14.255.255 scope global wgclient2\\       valid_lft forever"
	if got := ParseIPv4(out); got != "10.14.0.2" {
		t.Fatalf("got %q", got)
	}
	if got := ParseIPv4(""); got != "" {
		t.Fatalf("got %q", got)
	}
}

func TestSwitchRunsOnceAndReportsStatus(t *testing.T) {
	m := New(nil, "/nonexistent", t.TempDir())
	release := make(chan struct{})
	m.run = func(ctx context.Context, iface string, emit func(string)) error {
		emit("switching to " + iface)
		<-release
		return nil
	}
	if err := m.Switch("wgclient1"); err != nil {
		t.Fatal(err)
	}
	if err := m.Switch("wgclient3"); !errors.Is(err, ErrBusy) {
		t.Fatalf("expected ErrBusy, got %v", err)
	}
	if err := m.Switch("evil"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("expected ErrInvalid, got %v", err)
	}
	close(release)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && m.Status().State == "running" {
		time.Sleep(10 * time.Millisecond)
	}
	s := m.Status()
	if s.State != "done" || s.Target != "wgclient1" || len(s.Lines) != 1 {
		t.Fatalf("unexpected status: %+v", s)
	}
}

func TestSwitchFailure(t *testing.T) {
	m := New(nil, "/nonexistent", t.TempDir())
	m.run = func(ctx context.Context, iface string, emit func(string)) error { return errors.New("boom") }
	if err := m.Switch("wgclient2"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && m.Status().State == "running" {
		time.Sleep(10 * time.Millisecond)
	}
	if s := m.Status(); s.State != "failed" || s.Error != "boom" {
		t.Fatalf("unexpected status: %+v", s)
	}
}

func TestSwitchHandlerRejectsBadInput(t *testing.T) {
	m := New(nil, "/nonexistent", t.TempDir())
	h := m.SwitchHandler()
	for _, body := range []string{`{"iface":"wgclient0"}`, `{"iface":"wgclient1; id"}`, `not json`, `{}`} {
		req := httptest.NewRequest(http.MethodPost, "/api/tunnels/switch", strings.NewReader(body))
		rec := httptest.NewRecorder()
		h(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("body %q: expected 400, got %d", body, rec.Code)
		}
	}
	req := httptest.NewRequest(http.MethodDelete, "/api/tunnels/switch", nil)
	rec := httptest.NewRecorder()
	h(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405, got %d", rec.Code)
	}
}
