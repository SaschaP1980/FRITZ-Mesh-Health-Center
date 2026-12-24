package history

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDiagnosticWindowExactRunsAndMissingWithoutMutation(t *testing.T) {
	s := open(t.TempDir(), DefaultLimits(), func() time.Time { return testTime })
	defer s.Close()
	a, b, c := fixture(1), fixture(2), fixture(3)
	add(t, s, a)
	add(t, s, b)
	ids := []string{a.Snapshot.RunID, c.Snapshot.RunID}
	out, err := s.DiagnosticWindow(context.Background(), ids)
	if err != nil || len(out.Records) != 1 || out.Missing[c.Snapshot.RunID] != "record_not_retained" || out.State != "partial" {
		t.Fatalf("window: %+v %v", out, err)
	}
	var r Record
	if json.Unmarshal(out.Records[0], &r) != nil || r.Batch.Snapshot.RunID != a.Snapshot.RunID {
		t.Fatal("different/latest run replaced requested one")
	}
	if err := os.WriteFile(filepath.Join(s.dir, a.Snapshot.RunID+suffix), []byte("corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	out, err = s.DiagnosticWindow(context.Background(), []string{a.Snapshot.RunID, b.Snapshot.RunID})
	if err != nil || len(out.Records) != 1 || out.Missing[a.Snapshot.RunID] != "record_unreadable_or_removed" {
		t.Fatalf("corruption evidence: %+v %v", out, err)
	}
	if s.Status().State != "ready" {
		t.Fatal("diagnostic read mutated store state")
	}
	if _, err := s.DiagnosticWindow(context.Background(), []string{"../../outside"}); err == nil {
		t.Fatal("invalid ID accepted")
	}
}

func TestDiagnosticCancellationAndValidationIdentity(t *testing.T) {
	dir := t.TempDir()
	s := open(dir, DefaultLimits(), func() time.Time { return testTime })
	a := fixture(1)
	add(t, s, a)
	old := s.Status().StartupID
	s.Close()
	s = open(dir, DefaultLimits(), func() time.Time { return testTime })
	defer s.Close()
	if st := s.Status(); st.StartupID == old || st.StartupID == "" || st.StartupValidated != 1 || st.StartupTotal != 1 {
		t.Fatal(st)
	}
	for cause, want := range map[error]string{context.Canceled: "client_cancelled", context.DeadlineExceeded: "request_deadline", ErrDiagnosticShutdown: "service_shutdown"} {
		ctx, cancel := context.WithCancelCause(context.Background())
		cancel(cause)
		out, err := s.DiagnosticWindow(ctx, []string{a.Snapshot.RunID})
		if err != nil || len(out.Records) != 0 || out.Missing[a.Snapshot.RunID] != want {
			t.Fatal(out, err)
		}
	}
}
