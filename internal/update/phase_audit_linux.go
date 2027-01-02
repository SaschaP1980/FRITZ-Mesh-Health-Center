//go:build linux

package update

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

var auditPhases = []TransactionPhase{PhaseStaging, PhaseAwaitingConfirmation, PhaseStopping, PhaseSwitching, PhaseStarting, PhasePendingVerification, PhaseCommitted, PhaseRollingBack, PhaseRolledBack, PhaseRecoveryRequired, PhaseFailed}

func (j *Journal) recordPhase(t Transaction) {
	if j.guard() != nil {
		return
	}
	// Each phase is visited at most once in the transaction state machine.
	// The job lock serializes writers. Preserve the original timestamp.
	if createPrivateJSON(j.path("phase-"+string(t.Phase)+".json"), PhaseAudit{At: time.Now().UTC(), JobID: t.JobID, Build: t.Target, Phase: t.Phase}) == nil {
		_ = j.dir.Sync()
	}
}

var stepNamePattern = regexp.MustCompile("^[a-z][a-z-]{0,40}$")

// RecordStep is independent of journal.json for backwards-compatible recovery.
// Atomic rename and fsync make completed records visible even after service stop.
func (j *Journal) RecordStep(t Transaction, step, result string, cause error, duration time.Duration) error {
	if !stepNamePattern.MatchString(step) || (result != "started" && result != "succeeded" && result != "failed") {
		return errors.New("update_audit_invalid")
	}
	if e := j.guard(); e != nil {
		return e
	}
	for n := 0; n < 64; n++ {
		name := j.path(fmt.Sprintf("step-%02d.json", n))
		if _, e := os.Lstat(name); e == nil {
			continue
		} else if !os.IsNotExist(e) {
			return e
		}
		f, e := os.CreateTemp(j.path("."), ".step-")
		if e != nil {
			return e
		}
		defer os.Remove(f.Name())
		defer f.Close()
		a := PhaseAudit{At: time.Now().UTC(), JobID: t.JobID, Build: t.Target, Phase: t.Phase, Step: step, Result: result, Reason: AuditReason(cause), ExitCode: AuditExitCode(cause), DurationMS: duration.Milliseconds()}
		if e = json.NewEncoder(f).Encode(a); e != nil {
			return e
		}
		if e = f.Sync(); e != nil {
			return e
		}
		if e = f.Close(); e != nil {
			return e
		}
		if e = j.guard(); e != nil {
			return e
		}
		if e = os.Rename(f.Name(), name); e != nil {
			return e
		}
		return j.dir.Sync()
	}
	return errors.New("update_step_audit_limit")
}

// ReadPhaseAudit uses the same pinned journal and file trust rules. Only
// actual durable phase records are exposed, not inferred missing transitions.
func ReadPhaseAudit(path string, guard func() error) ([]PhaseAudit, error) {
	if guard == nil {
		return nil, errors.New("update_guard_required")
	}
	if err := guard(); err != nil {
		return nil, err
	}
	d, err := openPrivateDir(path)
	if err != nil {
		return nil, err
	}
	defer d.Close()
	j := &Journal{dir: d, guard: guard}
	t, err := j.Load()
	if err != nil {
		return nil, err
	}
	branch := ""
	if p, e := j.Prepared(); e == nil {
		if p.Manifest.Channel == "stable" {
			branch = "main"
		} else if ValidRepositoryBranch(p.Manifest.Branch) {
			branch = p.Manifest.Branch
		}
	}
	out := []PhaseAudit{}
	for _, phase := range auditPhases {
		var a PhaseAudit
		err = readPrivateJSON(j.path("phase-"+string(phase)+".json"), &a, 2048)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil || a.At.IsZero() || a.JobID != t.JobID || a.Build != t.Target || a.Phase != phase {
			return nil, errors.New("update_phase_audit_invalid")
		}
		a.Branch = branch
		out = append(out, a)
	}
	for n := 0; n < 64; n++ {
		var a PhaseAudit
		err = readPrivateJSON(j.path(fmt.Sprintf("step-%02d.json", n)), &a, 2048)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil || a.At.IsZero() || a.JobID != t.JobID || a.Build != t.Target || !stepNamePattern.MatchString(a.Step) || (a.Result != "started" && a.Result != "succeeded" && a.Result != "failed") || (a.Reason != "" && !auditCodePattern.MatchString(a.Reason)) || a.DurationMS < 0 {
			return nil, errors.New("update_step_audit_invalid")
		}
		a.Branch = branch
		out = append(out, a)
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].At.Before(out[b].At) })
	return out, guard()
}

// Keep archived phase evidence separate from the existing 32-entry check
// history; archiving must not evict prior checks. Fail visibly at the bounded
// scan limit instead of silently reporting a complete history.
func ReadPhaseHistory(data string, guard func() error) ([]PhaseAudit, error) {
	if guard == nil {
		return nil, errors.New("update_guard_required")
	}
	if err := guard(); err != nil {
		return nil, err
	}
	parent, err := os.Open(data)
	if err != nil {
		return nil, err
	}
	defer parent.Close()
	var out []PhaseAudit
	count := 0
	for {
		entries, e := parent.ReadDir(32)
		for _, entry := range entries {
			name := entry.Name()
			if name != JobDirectory && !(strings.HasPrefix(name, JobDirectory+"-") && jobIDPattern.MatchString(strings.TrimPrefix(name, JobDirectory+"-"))) {
				continue
			}
			count++
			if count > 128 {
				return nil, errors.New("update_phase_history_limit")
			}
			if !entry.IsDir() {
				return nil, errors.New("update_phase_history_directory_invalid")
			}
			rows, err := ReadPhaseAudit(filepath.Join(data, name), guard)
			if err != nil {
				return nil, err
			}
			for _, r := range rows {
				if name != JobDirectory && name != JobDirectory+"-"+r.JobID {
					return nil, errors.New("update_phase_history_identity_invalid")
				}
				out = append(out, r)
			}
		}
		if errors.Is(e, io.EOF) {
			break
		}
		if e != nil {
			return nil, e
		}
		if err = guard(); err != nil {
			return nil, err
		}
	}
	return out, guard()
}
