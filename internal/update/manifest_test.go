package update

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestVerifySignedManifest(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 31, 8, 0, 0, 0, time.UTC)
	m := Manifest{Schema: 1, Product: "FMHC", Channel: "stable", Version: "0.10.2", Checkpoint: 1, SourceCommit: strings.Repeat("a", 40), ArchiveCommit: strings.Repeat("b", 40), Target: Target, Size: 123, SHA256: strings.Repeat("c", 64), ReleasedAt: now.Add(-time.Hour), ExpiresAt: now.Add(time.Hour), MinUpdater: "0.10.1", DataSchema: 1, Notes: "Test", Files: map[string]string{"fmhc": strings.Repeat("d", 64)}}
	for _, name := range requiredFiles {
		m.Files[name] = strings.Repeat("d", 64)
	}
	raw, _ := json.Marshal(m)
	sig := ed25519.Sign(priv, raw)
	if _, err := Verify(raw, sig, pub, "0.10.1", now); err != nil {
		t.Fatal(err)
	}
	for name, run := range map[string]func() error{
		"tamper":      func() error { _, e := Verify(append(append([]byte{}, raw...), ' '), sig, pub, "0.10.1", now); return e },
		"missing key": func() error { _, e := Verify(raw, sig, nil, "0.10.1", now); return e },
		"downgrade":   func() error { _, e := Verify(raw, sig, pub, "0.11.0", now); return e },
		"expiry":      func() error { _, e := Verify(raw, sig, pub, "0.10.1", now.Add(2*time.Hour)); return e },
		"future":      func() error { _, e := Verify(raw, sig, pub, "0.10.1", now.Add(-2*time.Hour)); return e },
		"wrong platform": func() error {
			bad := m
			bad.Target = "windows-x64"
			r, _ := json.Marshal(bad)
			_, e := Verify(r, ed25519.Sign(priv, r), pub, "0.10.1", now)
			return e
		},
		"path traversal": func() error {
			bad := m
			bad.Files = map[string]string{"../fmhc": strings.Repeat("d", 64)}
			r, _ := json.Marshal(bad)
			_, e := Verify(r, ed25519.Sign(priv, r), pub, "0.10.1", now)
			return e
		},
	} {
		t.Run(name, func(t *testing.T) {
			if run() == nil {
				t.Fatal("unsafe manifest accepted")
			}
		})
	}
}

func TestDevelopmentChannelBinding(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	m := Manifest{Schema: 1, Product: "FMHC", Channel: "development", Branch: "work/FMHC-99", Version: "0.10.1", Checkpoint: 2, SourceCommit: strings.Repeat("a", 40), ArchiveCommit: strings.Repeat("b", 40), Target: Target, Size: 1, SHA256: strings.Repeat("c", 64), ReleasedAt: now.Add(-time.Hour), ExpiresAt: now.Add(time.Hour), MinUpdater: "0.10.1", DataSchema: 1, Files: map[string]string{}}
	for _, name := range requiredFiles {
		m.Files[name] = strings.Repeat("d", 64)
	}
	raw, _ := json.Marshal(m)
	sig := ed25519.Sign(priv, raw)
	if _, err := VerifyChannel(raw, sig, pub, "0.10.1", m.Branch, now); err != nil {
		t.Fatal(err)
	}
	for _, branch := range []string{"", "work/FMHC-100"} {
		if _, err := VerifyChannel(raw, sig, pub, "0.10.1", branch, now); err == nil {
			t.Fatal("wrong catalog accepted")
		}
	}
	for _, branch := range []string{"main", "../escape", "foo/.bar", "a//b", "https://evil", "x.lock"} {
		if _, err := CatalogURL(branch); err == nil {
			t.Fatalf("invalid branch accepted: %s", branch)
		}
	}
	a, err := CatalogURL(m.Branch)
	if err != nil || strings.Contains(a, m.Branch) || !strings.HasPrefix(a, rawRoot+"main/versions/update-channel/development/") {
		t.Fatal("invalid catalog URL")
	}
}

func TestAssessBuild(t *testing.T) {
	m := Manifest{Version: "0.10.1", Checkpoint: 2, SourceCommit: strings.Repeat("a", 40)}
	for _, tc := range []struct {
		version      string
		cp           int
		commit, want string
	}{
		{"0.10.0", 9, "", "available"},
		{"0.10.1", 1, "", "available"},
		{"0.10.1", 2, m.SourceCommit, "current"},
		{"0.10.1", 2, "other", ""},
		{"0.10.1", 0, "", ""},
		{"0.10.1", 3, "", ""},
		{"0.11.0", 1, "", ""},
	} {
		got, err := AssessBuild(m, tc.version, tc.cp, tc.commit)
		if got != tc.want || (err != nil) != (tc.want == "") {
			t.Fatalf("%+v: %q %v", tc, got, err)
		}
	}
}
