//go:build linux

package update

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPreparedRejectsNonExecutable(t *testing.T) {
	f, m := stageFixture(t)
	data := t.TempDir()
	guard := func() error { return nil }
	prev := BuildIdentity{"0.10.3", 1, strings.Repeat("b", 40)}
	if _, e := Prepare(f, m, prev, data, guard); e == nil {
		t.Fatal("non-MIPS executable prepared")
	}
	if _, e := os.Stat(filepath.Join(data, JobDirectory)); !os.IsNotExist(e) {
		t.Fatal("partial job retained after ordinary failure", e)
	}
}
func TestPreparedJournalAndQualification(t *testing.T) {
	data := t.TempDir()
	path := filepath.Join(data, JobDirectory)
	if e := os.Mkdir(path, 0700); e != nil {
		t.Fatal(e)
	}
	guard := func() error { return nil }
	prev := BuildIdentity{"0.10.3", 1, strings.Repeat("b", 40)}
	target := BuildIdentity{"0.10.4", 1, strings.Repeat("a", 40)}
	tr, e := NewTransaction(strings.Repeat("0", 32), prev, target)
	if e != nil {
		t.Fatal(e)
	}
	p := Prepared{tr, Manifest{Version: target.Version, Checkpoint: target.Checkpoint, SourceCommit: target.SourceCommit, SHA256: strings.Repeat("c", 64)}}
	j, e := OpenJournal(path, guard)
	if e != nil {
		t.Fatal(e)
	}
	if e = j.Create(tr); e != nil {
		t.Fatal(e)
	}
	if e = createPrivateJSON(j.path("prepared.json"), p); e != nil {
		t.Fatal(e)
	}
	if tr, e = advance(j, tr, EventStageVerified, BuildIdentity{}); e != nil {
		t.Fatal(e)
	}
	got, e := j.Prepared()
	if e != nil || got.Transaction.Phase != PhaseAwaitingConfirmation {
		t.Fatal(got, e)
	}
	if got, e := ReadPreparedStatus(data, guard); e != nil || got != tr {
		t.Fatal(got, e)
	}
	qpath := filepath.Join(data, "qualification.json")
	if _, e = CheckQualification(qpath, p); e == nil {
		t.Fatal("missing proof accepted")
	}
	q := NativeQualification{prev, target, p.Manifest.SHA256, 120, 16000}
	if e = createPrivateJSON(qpath, q); e != nil {
		t.Fatal(e)
	}
	if _, e = CheckQualification(qpath, p); e != nil {
		t.Fatal(e)
	}
	bad := p
	bad.Manifest.SHA256 = strings.Repeat("d", 64)
	if _, e = CheckQualification(qpath, bad); e == nil {
		t.Fatal("wrong digest accepted")
	}
	if e = ArchivePrepared(data, tr.JobID, guard); e == nil {
		t.Fatal("locked job archived")
	}
	if tr, e = advance(j, tr, EventConfirm, BuildIdentity{}); e != nil {
		t.Fatal(e)
	}
	j.Close()
	if e = ArchivePrepared(data, tr.JobID, guard); e == nil {
		t.Fatal("confirmed job archived")
	}
}
func TestPreparedRealMIPS(t *testing.T) {
	exe := os.Getenv("FMHC_TEST_MIPS_ELF")
	if exe == "" {
		t.Skip("actual MIPS executable provided in artifact CI")
	}
	f, e := os.CreateTemp(t.TempDir(), "zip")
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	z := zip.NewWriter(f)
	m := Manifest{Version: "0.10.4", Checkpoint: 1, SourceCommit: strings.Repeat("a", 40), Files: map[string]string{}}
	for _, name := range requiredFiles {
		w, e := z.Create(name)
		if e != nil {
			t.Fatal(e)
		}
		h := sha256.New()
		dst := io.MultiWriter(w, h)
		if name == "fmhc" {
			b, e := os.Open(exe)
			if e != nil {
				t.Fatal(e)
			}
			_, e = io.Copy(dst, b)
			b.Close()
			if e != nil {
				t.Fatal(e)
			}
		} else {
			value := "fixture"
			if name == "BUILD-INFO.json" {
				value = `{"version":"0.10.4","source_commit":"` + m.SourceCommit + `","checkpoint":1,"goos":"linux","goarch":"mips","gomips":"softfloat","cgo_enabled":false}`
			}
			if _, e = io.WriteString(dst, value); e != nil {
				t.Fatal(e)
			}
		}
		m.Files[name] = hex.EncodeToString(h.Sum(nil))
	}
	if e = z.Close(); e != nil {
		t.Fatal(e)
	}
	if _, e = f.Seek(0, 0); e != nil {
		t.Fatal(e)
	}
	h := sha256.New()
	m.Size, e = io.Copy(h, f)
	if e != nil {
		t.Fatal(e)
	}
	m.SHA256 = hex.EncodeToString(h.Sum(nil))
	data := t.TempDir()
	mount := t.TempDir()
	guard := func() error { return nil }
	p, e := Prepare(f, m, BuildIdentity{"0.10.3", 1, strings.Repeat("b", 40)}, data, guard)
	if e != nil {
		t.Fatal(e)
	}
	j, e := OpenJournal(filepath.Join(data, JobDirectory), guard)
	if e != nil {
		t.Fatal(e)
	}
	defer j.Close()
	if e = Promote(j, p, mount, strings.NewReader("[Server]\nfoo=bar\n")); e != nil {
		t.Fatal(e)
	}
	name, _ := ReleaseName(p.Transaction.Target)
	st, e := os.Stat(filepath.Join(mount, name, "fmhc"))
	if e != nil || st.Mode().Perm() != 0700 {
		t.Fatal(st, e)
	}
	if e = Promote(j, p, mount, strings.NewReader("other")); e == nil {
		t.Fatal("stage reused")
	}
}
