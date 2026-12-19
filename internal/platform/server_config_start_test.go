package platform

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadOrCreateServerConfig(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "fmhc")
	if err := os.WriteFile(exe, []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	cfg, err := LoadOrCreateServerConfig(exe)
	if err != nil || cfg != (ServerConfig{LocalhostOnly: true, Port: 8080}) {
		t.Fatalf("default = %+v, err = %v", cfg, err)
	}
	path, err := ServerConfigPath(exe)
	if err != nil {
		t.Fatal(err)
	}
	custom := "[Server]\nLocalhostOnly=false\nPort=50786\n"
	if err := os.WriteFile(path, []byte(custom), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err = LoadOrCreateServerConfig(exe)
	if err != nil || cfg != (ServerConfig{Port: 50786}) {
		t.Fatalf("custom = %+v, err = %v", cfg, err)
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != custom {
		t.Fatal("custom file overwritten")
	}
	invalid := "[Server]\nPort=0\n"
	if err := os.WriteFile(path, []byte(invalid), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadOrCreateServerConfig(exe); err == nil {
		t.Fatal("invalid file accepted")
	}
	got, err = os.ReadFile(path)
	if err != nil || string(got) != invalid {
		t.Fatal("invalid file overwritten")
	}
}
