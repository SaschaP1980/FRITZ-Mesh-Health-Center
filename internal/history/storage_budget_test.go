package history

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBudgetUpdateStagesAndRestart(t *testing.T) {
	root := t.TempDir()
	defer budgets.Delete(root)
	id := strings.Repeat("a", 32)
	for _, job := range []string{".fmhc-update", ".fmhc-update-" + id} {
		dir := filepath.Join(root, job, "stage-"+id, "licenses/go/src/vendor/golang.org/x/crypto")
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "LICENSE"), []byte("license"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for restart := 0; restart < 2; restart++ {
		b := NewStorageBudget(context.Background(), root)
		if !b.ready || b.used != int64(14+restart*3) {
			t.Fatalf("inventory ready=%v used=%d", b.ready, b.used)
		}
		for i := 0; i < 3; i++ {
			path := filepath.Join(root, fmt.Sprintf("history-%d-%d", restart, i))
			done, e := ReserveFileWrite(path, 1)
			if e != nil {
				t.Fatal(e)
			}
			if e = os.WriteFile(path, []byte("x"), 0600); e != nil {
				done(false)
				t.Fatal(e)
			}
			done(true)
		}
	}
}
func TestBudgetScanDistinctFromLimit(t *testing.T) {
	root := t.TempDir()
	defer budgets.Delete(root)
	if err := os.MkdirAll(filepath.Join(root, "unrelated/a/b/c/d/e/f/g/h"), 0700); err != nil {
		t.Fatal(err)
	}
	b := NewStorageBudget(context.Background(), root)
	if b.ready {
		t.Fatal("unbounded unrelated tree")
	}
	if _, err := ReserveFileWrite(filepath.Join(root, "one"), 1); err == nil || err.Error() == "history_storage_budget_limit" {
		t.Fatalf("scan failure reported as limit: %v", err)
	}
}

func TestBudgetHistoryRecordsAfterUpdateRestart(t *testing.T) {
	root := t.TempDir()
	defer budgets.Delete(root)
	id := strings.Repeat("b", 32)
	stage := filepath.Join(root, ".fmhc-update", "stage-"+id, "licenses/go/src/vendor/golang.org/x/crypto")
	if err := os.MkdirAll(stage, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stage, "LICENSE"), []byte("license"), 0600); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		b := NewStorageBudget(context.Background(), root)
		if !b.ready {
			t.Fatal(b.scanError)
		}
		s := beginOpenMode(context.Background(), filepath.Join(root, "history"), DefaultLimits(), func() time.Time { return testTime.Add(time.Hour) }, SchemaVersion, "", true)
		s.budget = b
		s.EnableQualifiedStartupCache([]byte(strings.Repeat("k", 32)))
		s.ValidateStartup(context.Background())
		ready(t, s)
		for n := 1; n <= 3; n++ {
			add(t, s, fixture(i*3+n))
		}
		if s.Status().Records != (i+1)*3 {
			t.Fatalf("records: %+v", s.Status())
		}
		s.Close()
		if i == 0 {
			if e := os.Rename(filepath.Join(root, ".fmhc-update"), filepath.Join(root, ".fmhc-update-"+id)); e != nil {
				t.Fatal(e)
			}
		}
	}
}
