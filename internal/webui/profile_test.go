package webui

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/app"
)

type testProtector struct {
	protect func([]byte) ([]byte, error)
	open    func([]byte) ([]byte, error)
}

func (p *testProtector) Protect(b []byte) ([]byte, error)   { return p.protect(b) }
func (p *testProtector) Unprotect(b []byte) ([]byte, error) { return p.open(b) }
func (*testProtector) Info() CredentialInfo {
	return CredentialInfo{Provider: "test", Available: true, Extension: ".dpapi"}
}

func TestProtectedProfileRoundTrip(t *testing.T) {
	s := &profileStore{path: filepath.Join(t.TempDir(), "setup.dpapi"), protector: nativeCredentialProtector()}
	cfg := app.Config{Confirmed: true, Targets: []app.Target{{Endpoint: "https://10.123.0.1:49443", Username: "fixture-user", Password: "fixture-secret", Fingerprint: strings.Repeat("a", 64)}}}
	err := s.save(cfg, true)
	if runtime.GOOS != "windows" {
		if err == nil {
			t.Fatal("plaintext fallback")
		}
		if _, err := os.Stat(s.path); !os.IsNotExist(err) {
			t.Fatal("unexpected file")
		}
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(s.path)
	if err != nil || bytes.Contains(b, []byte("fixture-secret")) || bytes.Contains(b, []byte("10.123.0.1")) {
		t.Fatal("plaintext profile")
	}
	got, err := s.load()
	if err != nil || got.Confirmed || got.Targets[0] != cfg.Targets[0] {
		t.Fatal("profile round trip")
	}
	if err := s.save(cfg, false); err != nil {
		t.Fatal("profile replacement failed")
	}
	got, err = s.load()
	if err != nil || got.Targets[0].Password != "" || got.Targets[0].Username != "" || cfg.Targets[0].Password == "" {
		t.Fatal("credential opt-out or mutation")
	}
	if err := os.WriteFile(s.path, []byte("corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.load(); err == nil {
		t.Fatal("corrupt profile accepted")
	}
	if err := s.remove(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.load(); err == nil {
		t.Fatal("deleted profile loaded")
	}
}

func TestProfileRejectsUnsafeEndpoint(t *testing.T) {
	for _, endpoint := range []string{"http://10.123.0.1:49000", "https://user:pass@10.123.0.1:49443", "https://10.123.0.1:443"} {
		if validateProfile(app.Config{Targets: []app.Target{{Endpoint: endpoint, Username: "u", Password: "p"}}}) == nil {
			t.Fatal("unsafe profile accepted")
		}
	}
}

func TestCredentialProviderPathCompatibility(t *testing.T) {
	dir := t.TempDir()
	p := nativeCredentialProtector()
	one, two := profileStoreAt(dir, 1, p), profileStoreAt(dir, 2, p)
	if one.protector != p || two.protector != p {
		t.Fatal("provider not shared")
	}
	if runtime.GOOS == "windows" {
		if !p.Info().Available || filepath.Base(one.path) != "setup-v1.dpapi" || filepath.Base(two.path) != "setup-v2.dpapi" {
			t.Fatal("Windows profile compatibility lost")
		}
	} else if p.Info().Available || one.writeProtected([]byte("secret")) == nil {
		t.Fatal("unsupported provider did not fail closed")
	}
	if _, err := os.Stat(one.path); !os.IsNotExist(err) {
		t.Fatal("unexpected file")
	}
}
