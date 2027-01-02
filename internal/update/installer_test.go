//go:build linux

package update

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

type fakeDeployment struct {
	active BuildIdentity
	calls  []string
	fail   string
}

func (f *fakeDeployment) call(s string) error {
	f.calls = append(f.calls, s)
	if f.fail == s {
		return errors.New("injected")
	}
	return nil
}
func (f *fakeDeployment) Stop() error { return f.call("stop") }
func (f *fakeDeployment) Select(b BuildIdentity) error {
	if err := f.call("select:" + b.Version); err != nil {
		return err
	}
	f.active = b
	return nil
}
func (f *fakeDeployment) Start() error { return f.call("start") }
func (f *fakeDeployment) Ready(b BuildIdentity) error {
	if f.active != b {
		return errors.New("identity mismatch")
	}
	return f.call("ready:" + b.Version)
}
func TestInstallerDurableRollback(t *testing.T) {
	old := BuildIdentity{"0.10.3", 1, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}
	target := BuildIdentity{"0.10.4", 1, "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}
	for _, failure := range []string{"", "select:0.10.4", "ready:0.10.4", "stop", "start"} {
		t.Run(failure, func(t *testing.T) {
			j, e := NewTransaction("0123456789abcdef0123456789abcdef", old, target)
			if e != nil {
				t.Fatal(e)
			}
			j, e = j.Advance(EventStageVerified, BuildIdentity{})
			if e != nil {
				t.Fatal(e)
			}
			dir := t.TempDir()
			if e = os.Chmod(dir, 0700); e != nil {
				t.Fatal(e)
			}
			store, e := OpenJournal(dir, func() error { return nil })
			if e != nil {
				t.Fatal(e)
			}
			defer store.Close()
			if e = store.Create(j); e != nil {
				t.Fatal(e)
			}
			service := &fakeDeployment{active: old, fail: failure}
			result, e := Install(store, service)
			if (failure == "") != (e == nil) {
				t.Fatal(e)
			}
			rows, err := ReadPhaseAudit(dir, func() error { return nil })
			if err != nil {
				t.Fatal(err)
			}
			failed := false
			for _, r := range rows {
				if r.Result == "failed" && r.Reason == "update_operation_failed" {
					failed = true
				}
			}
			if failed != (failure != "") {
				t.Fatal(rows)
			}
			persisted, e := store.Load()
			if e != nil || persisted != result {
				t.Fatal(persisted, e)
			}
			switch failure {
			case "":
				if result.Phase != PhaseCommitted || service.active != target {
					t.Fatal(result, service.calls)
				}
			case "stop", "start":
				if result.Phase != PhaseRecoveryRequired {
					t.Fatal(result, service.calls)
				}
			default:
				if result.Phase != PhaseRolledBack || service.active != old {
					t.Fatal(result, service.calls)
				}
			}
		})
	}
}
func TestInstallerRecoveryAndJournalGuard(t *testing.T) {
	old := BuildIdentity{"0.10.3", 1, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}
	target := BuildIdentity{"0.10.4", 1, "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}
	j, _ := NewTransaction("0123456789abcdef0123456789abcdef", old, target)
	j, _ = j.Advance(EventStageVerified, BuildIdentity{})
	j, _ = j.Advance(EventConfirm, BuildIdentity{})
	j, _ = j.Advance(EventDrained, BuildIdentity{})
	dir := t.TempDir()
	if e := os.Chmod(dir, 0700); e != nil {
		t.Fatal(e)
	}
	blocked := false
	guard := func() error {
		if blocked {
			return errors.New("mount lost")
		}
		return nil
	}
	s, e := OpenJournal(dir, guard)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if e = s.Create(j); e != nil {
		t.Fatal(e)
	}
	if _, e = OpenJournal(dir, guard); e == nil {
		t.Fatal("concurrent lock accepted")
	}
	service := &fakeDeployment{active: target}
	blocked = true
	if _, e = Recover(s, service); e == nil || len(service.calls) != 0 {
		t.Fatal("mutation on mount loss", e, service.calls)
	}
	blocked = false
	got, e := Recover(s, service)
	if e != nil || got.Phase != PhaseRolledBack || service.active != old {
		t.Fatal(got, e, service.calls)
	}
	if e = os.WriteFile(filepath.Join(dir, "journal.json"), []byte("{bad"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Load(); e == nil {
		t.Fatal("corruption accepted")
	}
}

func TestPhaseAuditSurvivesJournalArchive(t *testing.T) {
	old := BuildIdentity{"0.10.5", 1, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}
	target := BuildIdentity{"0.10.6", 1, "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}
	tr, _ := NewTransaction("0123456789abcdef0123456789abcdef", old, target)
	data := t.TempDir()
	path := filepath.Join(data, JobDirectory)
	if e := os.Mkdir(path, 0700); e != nil {
		t.Fatal(e)
	}
	guard := func() error { return nil }
	j, e := OpenJournal(path, guard)
	if e != nil {
		t.Fatal(e)
	}
	if e = j.Create(tr); e != nil {
		t.Fatal(e)
	}
	// The source is recovered from the same durable prepared job after archive.
	if e = createPrivateJSON(j.path("prepared.json"), Prepared{Transaction: tr, Manifest: Manifest{Version: target.Version, Checkpoint: target.Checkpoint, SourceCommit: target.SourceCommit, Channel: "development", Branch: "work/FMHC-99"}}); e != nil {
		t.Fatal(e)
	}
	if _, e = advance(j, tr, EventStageVerified, BuildIdentity{}); e != nil {
		t.Fatal(e)
	}
	service := &fakeDeployment{active: old}
	if _, e = Install(j, service); e != nil {
		t.Fatal(e)
	}
	j.Close()
	if e = ArchivePrepared(data, tr.JobID, guard); e != nil {
		t.Fatal(e)
	}
	rows, e := ReadPhaseHistory(data, guard)
	if e != nil || len(rows) != 15 || rows[len(rows)-1].Phase != PhaseCommitted || rows[len(rows)-1].Branch != "work/FMHC-99" {
		t.Fatalf("audit: %+v %v", rows, e)
	}
}

func TestAuditReasonDoesNotExposeRawError(t *testing.T) {
	if got := AuditReason(errors.New("secret=abc /private/path")); got != "update_operation_failed" {
		t.Fatal(got)
	}
	err := operationError("update_service_stop_probe_failed", failedPID{})
	if AuditReason(err) != "update_service_stop_probe_failed" || AuditExitCode(err) == nil || *AuditExitCode(err) != 1 {
		t.Fatal(err)
	}
}
