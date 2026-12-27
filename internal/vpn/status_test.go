package vpn

import (
	"testing"
	"time"
)

func TestParseUIDRule(t *testing.T) {
	sample := `0:	from all lookup local
1:	from all iif lo lookup 16800
5000:	from all uidrange 224-224 lookup 1002
6000:	from all fwmark 0x1000/0xf000 lookup 1001`

	if got := ParseUIDRule(sample, 224); got != "1002" {
		t.Fatalf("expected table 1002, got %q", got)
	}
	if got := ParseUIDRule(sample, 999); got != "" {
		t.Fatalf("expected empty table, got %q", got)
	}
}

func TestParseRoutingTable(t *testing.T) {
	sample := `default dev wgclient2 proto static src 10.14.0.2 
blackhole default proto static metric 254 
10.14.0.0/16 dev wgclient2 proto static scope link `

	iface, src, bh := ParseRoutingTable(sample)
	if iface != "wgclient2" || src != "10.14.0.2" || !bh {
		t.Fatalf("unexpected parse result: iface=%q src=%q bh=%v", iface, src, bh)
	}
}

func TestParseWGDump(t *testing.T) {
	sample := "priv\tpub\t49399\t0x8000\npeerpub\t(none)\t45.136.155.193:51820\t0.0.0.0/0,::/0\t1700000000\t12345\t67890\t25\n"
	ep, hs, rx, tx := ParseWGDump(sample)
	if ep != "45.136.155.193:51820" || hs != 1700000000 || rx != 12345 || tx != 67890 {
		t.Fatalf("unexpected wg dump parse: ep=%q hs=%d rx=%d tx=%d", ep, hs, rx, tx)
	}
}

func TestParseKillswitchIfaces(t *testing.T) {
	sample := `-N transmission_killswitch
-A transmission_killswitch -p tcp -m tcp --sport 9091 -j ACCEPT
-A transmission_killswitch -p udp -m udp --dport 51820 -j ACCEPT
-A transmission_killswitch -o lo -j ACCEPT
-A transmission_killswitch -o br-lan -j ACCEPT
-A transmission_killswitch -o wgclient3 -j ACCEPT
-A transmission_killswitch -j DROP`
	got := ParseKillswitchIfaces(sample)
	if len(got) != 1 || got[0] != "wgclient3" {
		t.Fatalf("unexpected: %v", got)
	}
}

func TestEvaluateVerdict(t *testing.T) {
	safe := ProbeResult{
		UID:                224,
		RoutingTable:       "1002",
		Interface:          "wgclient2",
		TunnelIP:           "10.14.0.2",
		KillswitchActive:   true,
		BindAddressIPv4:    "10.14.0.2",
		BindMatchesTun:     true,
		HandshakeAgeSec:    15,
		KillswitchReadable: true,
		KillswitchIfaces:   []string{"wgclient2"},
		DaemonGidChecked:   true,
		DaemonGid:          2200,
		ExpectedGid:        2200,
		ExposedIP:          "45.136.155.193",
		WanIP:              "1.2.3.4",
		CheckedAt:          time.Now(),
	}
	if v, _ := EvaluateVerdict(safe); v != VerdictSafe {
		t.Fatalf("expected SAFE, got %s", v)
	}

	leak := safe
	leak.KillswitchActive = false
	if v, _ := EvaluateVerdict(leak); v != VerdictLeakRisk {
		t.Fatalf("expected LEAK_RISK, got %s", v)
	}

	wrongTun := safe
	wrongTun.KillswitchIfaces = []string{"wgclient1"}
	if v, _ := EvaluateVerdict(wrongTun); v != VerdictLeakRisk {
		t.Fatalf("killswitch on another tunnel: expected LEAK_RISK, got %s", v)
	}

	multiTun := safe
	multiTun.KillswitchIfaces = []string{"wgclient2", "wgclient1"}
	if v, _ := EvaluateVerdict(multiTun); v != VerdictLeakRisk {
		t.Fatalf("killswitch allowing two tunnels: expected LEAK_RISK, got %s", v)
	}

	wrongGid := safe
	wrongGid.DaemonGid = 0
	if v, _ := EvaluateVerdict(wrongGid); v != VerdictLeakRisk {
		t.Fatalf("wrong daemon gid: expected LEAK_RISK, got %s", v)
	}

	stale := safe
	stale.HandshakeAgeSec = 300
	if v, _ := EvaluateVerdict(stale); v != VerdictWarning {
		t.Fatalf("expected WARNING, got %s", v)
	}
}
