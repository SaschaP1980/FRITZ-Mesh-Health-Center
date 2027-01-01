//go:build linux

package update

import (
	"errors"
	"io"
	"os"
	"path/filepath"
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
