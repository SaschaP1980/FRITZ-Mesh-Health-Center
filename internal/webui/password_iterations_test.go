package webui

import (
	"bytes"
	"crypto/pbkdf2"
	"crypto/sha256"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestEmbeddedNewVerifier(t *testing.T) {
	dir := t.TempDir()
	if err := ConfigureAuth(dir, samplePassword, false); err != nil {
		t.Fatal(err)
	}
	a, err := LoadAuth(dir)
	if err != nil {
		t.Fatal(err)
	}
	if a.state.Iterations != 20000 || a.state.Version != 2 {
		t.Fatalf("new verifier version=%d iterations=%d", a.state.Version, a.state.Iterations)
	}
	if !a.state.matches(samplePassword) || a.state.matches(nextPassword) {
		t.Fatal("password verification mismatch")
	}
}

func TestEmbeddedLegacyVerifier(t *testing.T) {
	dir := t.TempDir()
	path := authPath(dir)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	salt := bytes.Repeat([]byte{77}, 32)
	verifier, err := pbkdf2.Key(sha256.New, "short", salt, 600000, 32)
	if err != nil {
		t.Fatal(err)
	}
	state := passwordState{Version: 1, Iterations: 600000, Salt: salt, Verifier: verifier}
	raw, _ := json.Marshal(state)
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	a, err := LoadAuth(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !a.state.matches("short") || a.state.matches("wrong") {
		t.Fatal("legacy verification failed")
	}
	after, _ := os.ReadFile(path)
	if !bytes.Equal(raw, after) {
		t.Fatal("legacy record rewritten")
	}
	for _, pair := range [][2]int{{1, 20000}, {2, 600000}, {2, 19999}, {2, 20001}, {2, 0}, {2, -1}, {99, 20000}} {
		state.Version, state.Iterations = pair[0], pair[1]
		raw, _ = json.Marshal(state)
		if err := os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadAuth(dir); err == nil {
			t.Fatalf("invalid pair accepted: %v", pair)
		}
	}
}

func TestEmbeddedNewPasswordPolicy(t *testing.T) {
	for _, p := range []string{"x", "short", " ", "ä", "12345678901234"} {
		dir := t.TempDir()
		if err := ConfigureAuth(dir, p, false); err != nil {
			t.Fatal(err)
		}
		auth, err := LoadAuth(dir)
		if err != nil || !auth.state.matches(p) {
			t.Fatal("valid nonempty password rejected")
		}
	}
	for _, p := range []string{"", string([]byte{0xff})} {
		if err := ConfigureAuth(t.TempDir(), p, false); err == nil {
			t.Fatal("invalid password accepted")
		}
	}
}

func TestEmbeddedNewPasswordSaltAndLength(t *testing.T) {
	for _, p := range []string{"123456789012345", "äöüäöüäöüäöüäöü", string(bytes.Repeat([]byte("x"), 64))} {
		first, err := makePasswordState(p)
		if err != nil {
			t.Fatal(err)
		}
		second, err := makePasswordState(p)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Equal(first.Salt, second.Salt) || bytes.Equal(first.Verifier, second.Verifier) || !first.matches(p) {
			t.Fatal("salt or verification mismatch")
		}
	}
}
