package update

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInspectPackage(t *testing.T) {
	for _, invalid := range []string{"", "../escape", "duplicate", "wrong-build"} {
		t.Run(invalid, func(t *testing.T) {
			var b bytes.Buffer
			z := zip.NewWriter(&b)
			source := strings.Repeat("a", 40)
			for _, name := range requiredFiles {
				w, err := z.Create(name)
				if err != nil {
					t.Fatal(err)
				}
				if name == "BUILD-INFO.json" {
					version := "0.10.2"
					if invalid == "wrong-build" {
						version = "0.10.3"
					}
					_, _ = w.Write([]byte(`{"version":"` + version + `","source_commit":"` + source + `","checkpoint":1,"goos":"linux","goarch":"mips","gomips":"softfloat","cgo_enabled":false}`))
				} else {
					_, _ = w.Write([]byte("fixture"))
				}
			}
			if invalid == "../escape" || invalid == "duplicate" {
				name := invalid
				if invalid == "duplicate" {
					name = "fmhc"
				}
				_, _ = z.Create(name)
			}
			if err := z.Close(); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(t.TempDir(), "package.zip")
			if err := os.WriteFile(path, b.Bytes(), 0600); err != nil {
				t.Fatal(err)
			}
			h := sha256.Sum256(b.Bytes())
			m := Manifest{Version: "0.10.2", SourceCommit: source, Checkpoint: 1, Size: int64(b.Len()), SHA256: hex.EncodeToString(h[:])}
			files, err := InspectPackage(path, m)
			if invalid != "" {
				if err == nil {
					t.Fatal("invalid package accepted")
				}
				return
			}
			if err != nil || len(files) != len(requiredFiles) {
				t.Fatalf("valid package rejected: %v", err)
			}
			m.Files = files
			m.Files["fmhc"] = strings.Repeat("0", 64)
			if _, err := InspectPackage(path, m); err == nil {
				t.Fatal("wrong file hash accepted")
			}
		})
	}
}
