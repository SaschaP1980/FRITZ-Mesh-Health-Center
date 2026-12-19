package platform

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseServerConfig(t *testing.T) {
	tests := []struct {
		name, input, address string
	}{
		{"loopback", "[Server]\nLocalhostOnly=true\nPort=8080\n", "127.0.0.1:8080"},
		{"wildcard", "[Server]\nLocalhostOnly=false\nPort=50786\n", "0.0.0.0:50786"},
		{"Windows text", "\uFEFF; comment\r\n[Server]\r\n Port = 65535\r\n LocalhostOnly = false\r\n", "0.0.0.0:65535"},
		{"minimum port", "[Server]\nLocalhostOnly=true\nPort=1", "127.0.0.1:1"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := ParseServerConfig(strings.NewReader(tc.input))
			if err != nil {
				t.Fatal(err)
			}
			got, err := cfg.ListenAddress()
			if err != nil || got != tc.address {
				t.Fatalf("address = %q, err = %v; want %q", got, err, tc.address)
			}
		})
	}
}

func TestParseServerConfigRejectsInvalid(t *testing.T) {
	const prefix = "[Server]\nLocalhostOnly=true\nPort="
	valid := prefix + "8080\n"
	tests := []struct{ name, input string }{
		{"empty", ""},
		{"missing section", "LocalhostOnly=true\nPort=8080"},
		{"missing bool", "[Server]\nPort=8080"},
		{"missing port", "[Server]\nLocalhostOnly=true"},
		{"invalid bool", "[Server]\nLocalhostOnly=1\nPort=8080"},
		{"unknown key", valid + "BindAddress=0.0.0.0"},
		{"duplicate bool", valid + "LocalhostOnly=false"},
		{"duplicate port", valid + "Port=8081"},
		{"duplicate section", valid + "[Server]"},
		{"unknown section", valid + "[Other]"},
		{"zero port", prefix + "0"},
		{"large port", prefix + "65536"},
		{"negative port", prefix + "-1"},
		{"plus port", prefix + "+8080"},
		{"fractional port", prefix + "1.5"},
		{"overflow port", prefix + "99999999999999999999999999"},
		{"empty port", prefix},
		{"malformed entry", valid + "Port"},
		{"oversize", valid + "#" + strings.Repeat("x", maxServerConfigBytes)},
		{"null", valid + "\x00"},
		{"invalid UTF-8", valid + "\xff"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := ParseServerConfig(strings.NewReader(tc.input))
			if err == nil || cfg != (ServerConfig{}) {
				t.Fatalf("expected rejection with zero config, got %+v, %v", cfg, err)
			}
		})
	}
}

func TestListenAddressRejectsUnvalidatedPort(t *testing.T) {
	for _, port := range []int{0, -1, 65536} {
		if _, err := (ServerConfig{Port: port}).ListenAddress(); err == nil {
			t.Fatalf("accepted port %d", port)
		}
	}
}

func TestLoadServerConfigExecutableRelative(t *testing.T) {
	dir := t.TempDir()
	executable := filepath.Join(dir, "fmhc")
	if err := os.WriteFile(executable, []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadServerConfig(executable); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing config error = %v", err)
	}
	path := filepath.Join(dir, ServerConfigFilename)
	if err := os.WriteFile(path, []byte("[Server]\nLocalhostOnly=false\nPort=50786\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadServerConfig(executable)
	if err != nil || cfg != (ServerConfig{Port: 50786}) {
		t.Fatalf("config = %+v, err = %v", cfg, err)
	}
	if err := os.WriteFile(path, []byte("[Server]\nLocalhostOnly=true\nPort=8080\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err = LoadServerConfig(executable)
	if err != nil || cfg != (ServerConfig{LocalhostOnly: true, Port: 8080}) {
		t.Fatalf("updated config = %+v, err = %v", cfg, err)
	}
	if _, err := ServerConfigPath("fmhc"); err == nil {
		t.Fatal("relative executable path accepted")
	}
}

func TestServerConfigPathFollowsExecutableSymlink(t *testing.T) {
	target := filepath.Join(t.TempDir(), "fmhc")
	if err := os.WriteFile(target, []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "launcher")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	got, err := ServerConfigPath(link)
	resolved, resolveErr := filepath.EvalSymlinks(target)
	if resolveErr != nil {
		t.Fatal(resolveErr)
	}
	want := filepath.Join(filepath.Dir(resolved), ServerConfigFilename)
	if err != nil || got != want {
		t.Fatalf("path = %q, err = %v; want %q", got, err, want)
	}
}
