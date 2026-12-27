package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGenerateFingerprintSignVerify(t *testing.T) {
	dir := t.TempDir()
	pub := filepath.Join(dir, "opkg.pub")
	sec := filepath.Join(dir, "opkg.sec")
	msg := filepath.Join(dir, "Packages")
	sig := filepath.Join(dir, "Packages.sig")

	if err := generate(pub, sec); err != nil {
		t.Fatalf("generate: %v", err)
	}

	fp, err := fingerprint(pub)
	if err != nil {
		t.Fatalf("fingerprint: %v", err)
	}
	if len(fp) != 16 {
		t.Fatalf("expected 16-char hex fingerprint, got %q", fp)
	}

	if err := os.WriteFile(msg, []byte("Package: transmission-vpn-ui\nVersion: 1.0.0\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := signFile(msg, sec, sig); err != nil {
		t.Fatalf("signFile: %v", err)
	}
	if err := verifyFile(msg, pub, sig); err != nil {
		t.Fatalf("verifyFile valid: %v", err)
	}

	// Tamper check must fail.
	if err := os.WriteFile(msg, []byte("Package: transmission-vpn-ui\nVersion: 9.9.9\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := verifyFile(msg, pub, sig); err == nil {
		t.Fatalf("expected verifyFile to fail on tampered message")
	}

	// Wrong key check must fail.
	pub2 := filepath.Join(dir, "other.pub")
	sec2 := filepath.Join(dir, "other.sec")
	if err := generate(pub2, sec2); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(msg, []byte("Package: transmission-vpn-ui\nVersion: 1.0.0\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := verifyFile(msg, pub2, sig); err == nil {
		t.Fatalf("expected verifyFile to fail with wrong public key")
	}
}
