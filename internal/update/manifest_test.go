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
