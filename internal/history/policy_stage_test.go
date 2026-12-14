package history

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestHistoryPolicyStagedOnlyAndRestartRetention(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "history-v2")
	s := OpenExtended(path)
	defer s.Close()
	ready(t, s)
	for i := 1; i <= 2; i++ {
		if err := s.AppendExtended(fixture(i), nil, nil); err != nil {
			t.Fatal(err)
		}
	}
	before, err := s.Policy()
	if err != nil || before.Active != DefaultLimits() || before.Next != before.Active || before.Revision != "default" || before.RestartRequired {
		t.Fatalf("default policy: %+v %v", before, err)
	}
	newLimits := Limits{Days: 7, Records: 1, Bytes: 8 << 20}
	if _, err := s.StagePolicy("", newLimits); err == nil {
		t.Fatal("missing policy revision accepted")
	}
	if _, err := s.StagePolicy(before.Revision, Limits{Days: 0, Records: 1, Bytes: 8 << 20}); err == nil {
		t.Fatal("unsafe limits accepted")
	}
	staged, err := s.StagePolicy(before.Revision, newLimits)
	if err != nil || staged.Active != before.Active || staged.Next != newLimits || !staged.RestartRequired || staged.Revision == before.Revision {
		t.Fatalf("staging failed: %+v %v", staged, err)
	}
	if v := s.Status(); v.Records != 2 || v.Pruned != 0 || v.Limits != before.Active || v.Archive.Runs != 0 {
		t.Fatal("policy change applied live")
	}
	if _, err := s.StagePolicy(before.Revision, DefaultLimits()); err == nil {
		t.Fatal("stale policy write accepted")
	}
	newLimits.Days = 14
	staged, err = s.StagePolicy(staged.Revision, newLimits)
	if err != nil || staged.Next != newLimits || staged.Active != before.Active {
		t.Fatalf("existing policy replacement failed: %+v %v", staged, err)
	}
	s.Close()
	s = OpenExtended(path)
	defer s.Close()
	ready(t, s)
	got, err := s.Policy()
	if err != nil || got.Active != newLimits || got.Next != newLimits || got.RestartRequired {
		t.Fatalf("restart policy: %+v %v", got, err)
	}
	if v := s.Status(); v.Records != 1 || v.Pruned != 1 || v.Archive.Runs != 2 || v.Archive.MaxFiles != archiveMaxFiles ||
		v.Archive.MaxRuns != archiveMaxRuns || v.Archive.MaxBytes != archiveMaxBytes {
		t.Fatalf("restart retention missing durable archive: %+v", v)
	}
}

func TestHistoryPolicyExternalInvalidOrChangedFailsClosed(t *testing.T) {
	root := t.TempDir()
	s := OpenExtended(filepath.Join(root, "history-v2"))
	defer s.Close()
	before, err := s.Policy()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, policyName)
	data := []byte(`{"version":1,"limits":{"days":7,"records":100,"bytes":8388608}}`)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.StagePolicy(before.Revision, DefaultLimits()); err == nil {
		t.Fatal("external change overwritten")
	}
	data = []byte("damaged")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Policy(); err == nil {
		t.Fatal("invalid policy reported ready")
	}
	if _, err := s.StagePolicy(before.Revision, DefaultLimits()); err == nil {
		t.Fatal("invalid policy repaired implicitly")
	}
	actual, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(actual, data) || s.Status().Limits != DefaultLimits() {
		t.Fatal("invalid policy or active store changed")
	}
}
