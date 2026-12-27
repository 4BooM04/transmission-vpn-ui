// Pure-Go subset of OpenWrt's usign (Ed25519 signing/verification/fingerprint).
// Binary format matches OpenWrt usign / OpenBSD signify for unencrypted keys.
package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha512"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"flag"
	"fmt"
	"os"
	"strings"
)

const (
	pubLen = 2 + 8 + ed25519.PublicKeySize                  // 42
	secLen = 2 + 2 + 4 + 16 + 8 + 8 + ed25519.PrivateKeySize // 104
	sigLen = 2 + 8 + ed25519.SignatureSize                  // 74
)

var magicEd = [2]byte{'E', 'd'}

func writeArmored(path, comment string, payload []byte) error {
	content := fmt.Sprintf("untrusted comment: %s\n%s\n", comment, base64.StdEncoding.EncodeToString(payload))
	perm := os.FileMode(0644)
	if strings.Contains(comment, "secret") {
		perm = 0600
	}
	return os.WriteFile(path, []byte(content), perm)
}

func readArmored(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) < 2 {
		return nil, fmt.Errorf("%s: invalid usign file format", path)
	}
	return base64.StdEncoding.DecodeString(strings.TrimSpace(lines[1]))
}

func generate(pubPath, secPath string) error {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	var keynum [8]byte
	if _, err := rand.Read(keynum[:]); err != nil {
		return err
	}

	pubBuf := make([]byte, pubLen)
	copy(pubBuf[0:2], magicEd[:])
	copy(pubBuf[2:10], keynum[:])
	copy(pubBuf[10:42], pub)

	sum := sha512.Sum512(priv)
	secBuf := make([]byte, secLen)
	copy(secBuf[0:2], magicEd[:])
	// bytes 2..4: kdfalg = \x00\x00 (unencrypted)
	// bytes 4..8: kdfrounds = 0
	binary.BigEndian.PutUint32(secBuf[4:8], 0)
	// bytes 8..24: salt = zeros
	copy(secBuf[24:32], sum[:8])
	copy(secBuf[32:40], keynum[:])
	copy(secBuf[40:104], priv)

	if err := writeArmored(pubPath, "public key", pubBuf); err != nil {
		return err
	}
	return writeArmored(secPath, "secret key", secBuf)
}

func signFile(msgPath, secPath, sigPath string) error {
	sec, err := readArmored(secPath)
	if err != nil {
		return err
	}
	if len(sec) != secLen || sec[0] != 'E' || sec[1] != 'd' {
		return fmt.Errorf("invalid secret key")
	}
	if sec[2] != 0 || sec[3] != 0 {
		return fmt.Errorf("encrypted secret keys are not supported")
	}
	keynum := sec[32:40]
	priv := ed25519.PrivateKey(sec[40:104])
	sum := sha512.Sum512(priv)
	if !bytes.Equal(sum[:8], sec[24:32]) {
		return fmt.Errorf("secret key checksum mismatch")
	}

	msg, err := os.ReadFile(msgPath)
	if err != nil {
		return err
	}
	sig := ed25519.Sign(priv, msg)
	sigBuf := make([]byte, sigLen)
	copy(sigBuf[0:2], magicEd[:])
	copy(sigBuf[2:10], keynum)
	copy(sigBuf[10:74], sig)
	return writeArmored(sigPath, "signed by transmission-vpn-ui usign", sigBuf)
}

func verifyFile(msgPath, pubPath, sigPath string) error {
	pubBuf, err := readArmored(pubPath)
	if err != nil {
		return err
	}
	if len(pubBuf) != pubLen || pubBuf[0] != 'E' || pubBuf[1] != 'd' {
		return fmt.Errorf("invalid public key")
	}
	sigBuf, err := readArmored(sigPath)
	if err != nil {
		return err
	}
	if len(sigBuf) != sigLen || sigBuf[0] != 'E' || sigBuf[1] != 'd' {
		return fmt.Errorf("invalid signature")
	}
	if !bytes.Equal(pubBuf[2:10], sigBuf[2:10]) {
		return fmt.Errorf("signature key fingerprint mismatch")
	}
	msg, err := os.ReadFile(msgPath)
	if err != nil {
		return err
	}
	if !ed25519.Verify(ed25519.PublicKey(pubBuf[10:42]), msg, sigBuf[10:74]) {
		return fmt.Errorf("verification failed")
	}
	return nil
}

func fingerprint(pubPath string) (string, error) {
	pubBuf, err := readArmored(pubPath)
	if err != nil {
		return "", err
	}
	if len(pubBuf) != pubLen || pubBuf[0] != 'E' || pubBuf[1] != 'd' {
		return "", fmt.Errorf("invalid public key")
	}
	return hex.EncodeToString(pubBuf[2:10]), nil
}

func main() {
	gen := flag.Bool("G", false, "generate keypair")
	sign := flag.Bool("S", false, "sign message")
	verify := flag.Bool("V", false, "verify signature")
	fp := flag.Bool("F", false, "print public key fingerprint")
	pub := flag.String("p", "", "public key file")
	sec := flag.String("s", "", "secret key file")
	msg := flag.String("m", "", "message file")
	sig := flag.String("x", "", "signature file")
	flag.Parse()

	var err error
	switch {
	case *gen:
		if *pub == "" || *sec == "" {
			err = fmt.Errorf("-G requires -p and -s")
		} else {
			err = generate(*pub, *sec)
		}
	case *sign:
		if *msg == "" || *sec == "" || *sig == "" {
			err = fmt.Errorf("-S requires -m, -s, and -x")
		} else {
			err = signFile(*msg, *sec, *sig)
		}
	case *verify:
		if *msg == "" || *pub == "" || *sig == "" {
			err = fmt.Errorf("-V requires -m, -p, and -x")
		} else {
			err = verifyFile(*msg, *pub, *sig)
			if err == nil {
				fmt.Println("OK")
			}
		}
	case *fp:
		if *pub == "" {
			err = fmt.Errorf("-F requires -p")
		} else {
			var f string
			f, err = fingerprint(*pub)
			if err == nil {
				fmt.Println(f)
			}
		}
	default:
		err = fmt.Errorf("specify one of -G, -S, -V, -F")
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
