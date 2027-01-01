//go:build linux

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

func stageFixture(t *testing.T) (*os.File, Manifest) {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	source := strings.Repeat("a", 40)
	for _, name := range requiredFiles {
		w, e := z.Create(name)
		if e != nil {
			t.Fatal(e)
		}
		content := "fixture"
		if name == "BUILD-INFO.json" {
			content = `{"version":"0.10.4","source_commit":"` + source + `","checkpoint":1,"goos":"linux","goarch":"mips","gomips":"softfloat","cgo_enabled":false}`
		}
		if _, e = w.Write([]byte(content)); e != nil {
			t.Fatal(e)
		}
	}
	if e := z.Close(); e != nil {
		t.Fatal(e)
	}
	f, e := os.CreateTemp(t.TempDir(), "package")
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { f.Close() })
	if _, e = f.Write(b.Bytes()); e != nil {
		t.Fatal(e)
	}
	h := sha256.Sum256(b.Bytes())
	m := Manifest{Version: "0.10.4", SourceCommit: source, Checkpoint: 1, Size: int64(b.Len()), SHA256: hex.EncodeToString(h[:])}
	m.Files, e = InspectPackageFile(f, m)
	if e != nil {
		t.Fatal(e)
	}
	return f, m
}
func TestStagePackage(t *testing.T) {
	f, m := stageFixture(t)
	parent := t.TempDir()
	if e := os.Chmod(parent, 0700); e != nil {
		t.Fatal(e)
	}
	job := "0123456789abcdef0123456789abcdef"
	guard := func() error { return nil }
	if e := StagePackage(f, m, parent, job, 1, guard); e == nil {
		t.Fatal("insufficient extraction budget accepted")
	}
	if _, e := os.Stat(filepath.Join(parent, "stage-"+job)); !os.IsNotExist(e) {
		t.Fatal("partial staging left")
	}
	if e := StagePackage(f, m, parent, job, 64<<20, guard); e != nil {
		t.Fatal(e)
	}
	data, e := os.ReadFile(filepath.Join(parent, "stage-"+job, "fmhc"))
	if e != nil || string(data) != "fixture" {
		t.Fatal(e)
	}
	if e = StagePackage(f, m, parent, job, 64<<20, guard); e == nil {
		t.Fatal("existing slot overwritten")
	}
}
