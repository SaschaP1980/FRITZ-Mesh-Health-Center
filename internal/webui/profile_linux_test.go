//go:build linux

package webui

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func privateTestDir(t *testing.T) string {
	t.Helper()
	d := t.TempDir()
	if err := os.Chmod(d, 0700); err != nil {
		t.Fatal(err)
	}
	return d
}

func TestLinuxProtectorPersistence(t *testing.T) {
	keyDir, dataDir := privateTestDir(t), privateTestDir(t)
	p, err := openLinuxProtector(keyDir, dataDir, false)
	if err != nil {
		t.Fatal(err)
	}
	raw := []byte("synthetic-profile-secret")
	store := profileStoreAt(dataDir, 1, p)
	if err := store.writeProtected(raw); err != nil {
		t.Fatal(err)
	}
	c1, err := os.ReadFile(store.path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(c1, raw) {
		t.Fatal("plaintext")
	}
	if err := store.writeProtected(raw); err != nil {
		t.Fatal(err)
	}
	c2, _ := os.ReadFile(store.path)
	if bytes.Equal(c1, c2) {
		t.Fatal("nonce reuse")
	}
	p2, err := openLinuxProtector(keyDir, dataDir, false)
	if err != nil {
		t.Fatal(err)
	}
	got, err := profileStoreAt(dataDir, 1, p2).readProtected()
	if err != nil || !bytes.Equal(got, raw) {
		t.Fatal("restart roundtrip", err)
	}
	c2[len(c2)-1] ^= 1
	if _, err := p2.(*linuxProtector).unprotectFor(filepath.Base(store.path), c2); err == nil {
		t.Fatal("tampered ciphertext accepted")
	}
	if _, err := p2.Unprotect(raw); err == nil {
		t.Fatal("plaintext accepted")
	}
	if err := os.Remove(filepath.Join(keyDir, linuxKeyName)); err != nil {
		t.Fatal(err)
	}
	if _, err := openLinuxProtector(keyDir, dataDir, false); err == nil {
		t.Fatal("missing key silently recreated")
	}
	if _, err := os.Stat(filepath.Join(keyDir, linuxKeyName)); !os.IsNotExist(err) {
		t.Fatal("unexpected key")
	}
}

func TestLinuxProtectorInvalidKeyAndPermissions(t *testing.T) {
	keyDir, dataDir := privateTestDir(t), privateTestDir(t)
	if _, err := openLinuxProtector(keyDir, dataDir, false); err != nil {
		t.Fatal(err)
	}
	key := filepath.Join(keyDir, linuxKeyName)
	original, _ := os.ReadFile(key)
	if err := os.Chmod(key, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := openLinuxProtector(keyDir, dataDir, false); err == nil {
		t.Fatal("unsafe key mode")
	}
	if err := os.Chmod(key, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(key, []byte("short"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := openLinuxProtector(keyDir, dataDir, false); err == nil {
		t.Fatal("invalid key accepted")
	}
	got, _ := os.ReadFile(key)
	if bytes.Equal(got, original) || string(got) != "short" {
		t.Fatal("invalid key overwritten")
	}
	if err := os.Remove(key); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dataDir, "other")
	if err := os.WriteFile(target, original, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, key); err != nil {
		t.Fatal(err)
	}
	if _, err := openLinuxProtector(keyDir, dataDir, false); err == nil {
		t.Fatal("symlink accepted")
	}
}

func TestLinuxSeparateFilesystemRequired(t *testing.T) {
	if _, err := openLinuxProtector(privateTestDir(t), privateTestDir(t), true); err == nil {
		t.Fatal("same filesystem accepted")
	}
}

func TestLinuxProtectorWrongKeyModeAndSwappedProfile(t *testing.T) {
	keyDir, dataDir := privateTestDir(t), privateTestDir(t)
	p, err := openLinuxProtector(keyDir, dataDir, false)
	if err != nil {
		t.Fatal(err)
	}
	one, two := profileStoreAt(dataDir, 1, p), profileStoreAt(dataDir, 2, p)
	if err = one.writeProtected([]byte("synthetic-v1")); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(one.path)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(two.path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = two.readProtected(); err == nil {
		t.Fatal("swapped file accepted")
	}
	if _, err = openLinuxProtector(keyDir, dataDir, false); err == nil {
		t.Fatal("swapped profile accepted at startup")
	}
	if err = os.Remove(two.path); err != nil {
		t.Fatal(err)
	}
	if err = os.Chmod(one.path, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err = one.readProtected(); err == nil {
		t.Fatal("unsafe profile permissions")
	}
	if err = os.Chmod(one.path, 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(keyDir, linuxKeyName), bytes.Repeat([]byte{7}, 32), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = openLinuxProtector(keyDir, dataDir, false); err == nil {
		t.Fatal("wrong key accepted")
	}
}

func TestLinuxProviderManagedAndLegacyIntegration(t *testing.T) {
	keyDir, dataDir := privateTestDir(t), privateTestDir(t)
	p, err := openLinuxProtector(keyDir, dataDir, false)
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{}
	s.SetDataDirectoryWithProtector(dataDir, p)
	if s.profile.protector != s.managedStore().protector || !s.managedStore().available() {
		t.Fatal("provider not shared")
	}
	legacy := legacyFixture()
	if err = s.profile.save(legacy, true); err != nil {
		t.Fatal(err)
	}
	managed, err := adoptLegacy(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if err = saveManaged(s.managedStore(), managed); err != nil {
		t.Fatal(err)
	}
	p2, err := openLinuxProtector(keyDir, dataDir, false)
	if err != nil {
		t.Fatal(err)
	}
	s.SetDataDirectoryWithProtector(dataDir, p2)
	got, err := s.profile.load()
	if err != nil || got.Targets[0] != legacy.Targets[0] {
		t.Fatal("legacy roundtrip", err)
	}
	m, err := loadManaged(s.managedStore())
	if err != nil || m.Common != managed.Common || m.Revision != managed.Revision {
		t.Fatal("managed roundtrip", err)
	}
	for _, store := range []*profileStore{s.profile, s.managedStore()} {
		raw, err := os.ReadFile(store.path)
		if err != nil || bytes.Contains(raw, []byte("fixture-secret")) || bytes.Contains(raw, []byte("10.123.0.1")) {
			t.Fatal("plaintext profile", err)
		}
	}
}
