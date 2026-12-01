package main

import (
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

func isolateClientHome(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
}

func TestMalformedCertificatePinDoesNotPanic(t *testing.T) {
	for _, pin := range []string{"1", strings.Repeat("z", 64), strings.Repeat("a", 63)} {
		c := &client{certFingerprint: pin}
		cfg := c.buildTLSConfig()
		if cfg.VerifyConnection == nil {
			t.Fatal("resumed sessions have no pin verifier")
		}
		if err := cfg.VerifyConnection(tls.ConnectionState{PeerCertificates: []*x509.Certificate{{Raw: []byte("cert")}}}); err == nil {
			t.Fatalf("malformed pin %q accepted", pin)
		}
	}
}

func TestCertificatePinCheckedOnResumedSession(t *testing.T) {
	raw := []byte("certificate")
	sum := sha256.Sum256(raw)
	c := &client{certFingerprint: hex.EncodeToString(sum[:])}
	cfg := c.buildTLSConfig()
	state := tls.ConnectionState{DidResume: true, PeerCertificates: []*x509.Certificate{{Raw: raw}}}
	if err := cfg.VerifyConnection(state); err != nil {
		t.Fatal(err)
	}
	state.PeerCertificates = []*x509.Certificate{{Raw: []byte("different certificate")}}
	if err := cfg.VerifyConnection(state); !errors.Is(err, errCertChanged) {
		t.Fatalf("changed cert: %v", err)
	}
}

func TestConcurrentFirstUseOnlyTrustsOneCertificate(t *testing.T) {
	isolateClientHome(t)
	c := &client{serverAddr: "self-hosted.test:8882"}
	pins := []string{strings.Repeat("a", 64), strings.Repeat("b", 64)}
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for _, pin := range pins {
		wg.Add(1)
		go func(pin string) { defer wg.Done(); results <- c.rememberPin(pin) }(pin)
	}
	wg.Wait()
	close(results)
	accepted := 0
	for err := range results {
		if err == nil {
			accepted++
		} else if !errors.Is(err, errCertChanged) {
			t.Fatal(err)
		}
	}
	if accepted != 1 {
		t.Fatalf("trusted %d certificates on first use", accepted)
	}
}

func TestPrivateConfigReplacementPermissions(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte(`{"server":"custom.test:1"}`), 0644); err != nil {
		t.Fatal(err)
	}
	if err := writePrivateJSON(path, map[string]string{"token": "secret"}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	// Windows permissions use ACLs, which os.FileMode does not represent.
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
		t.Fatalf("config permissions %o, want 600", info.Mode().Perm())
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("temporary credentials remain: %v", entries)
	}
}

func TestInvalidExistingConfigIsPreserved(t *testing.T) {
	isolateClientHome(t)
	path := userConfigPath()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	original := []byte(`{"server":`)
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := updateUserConfig(func(m map[string]any) { m["token"] = "secret" }); err == nil {
		t.Fatal("invalid config overwritten")
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(original) {
		t.Fatal("invalid config was destroyed")
	}
}

func TestCorruptTrustStoreNeverFallsBackToFirstUse(t *testing.T) {
	isolateClientHome(t)
	path := knownServersFile()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	for _, content := range []string{"null", "{broken"} {
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		c := &client{serverAddr: "custom.example:8882"}
		if err := c.buildTLSConfig().VerifyConnection(tls.ConnectionState{PeerCertificates: []*x509.Certificate{{Raw: []byte("certificate")}}}); err == nil {
			t.Fatal("corrupt trust store accepted a new certificate")
		}
		got, _ := os.ReadFile(path)
		if string(got) != content {
			t.Fatal("corrupt trust store was overwritten")
		}
	}
}
