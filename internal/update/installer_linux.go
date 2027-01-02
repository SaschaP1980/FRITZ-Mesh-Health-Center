//go:build linux

package update

import (
	"errors"
	"time"
)

// Deployment is the narrow native lifecycle adapter. Implementations must verify
// mount, prior/target slot provenance, schema compatibility and worker drain
// independently; Ready must prove the exact build and local store readiness.
// No caller-controlled command lines or paths cross this interface.
type Deployment interface {
	Stop() error
	Select(BuildIdentity) error
	Start() error
	Ready(BuildIdentity) error
}

func advance(j *Journal, t Transaction, event TransactionEvent, observed BuildIdentity) (Transaction, error) {
	next, e := t.Advance(event, observed)
	if e != nil {
		return t, e
	}
	if e = j.save(next); e != nil {
		return t, e
	}
	return next, nil
}
func guarded(j *Journal, f func() error) error {
	if e := j.guard(); e != nil {
		return e
	}
	if e := f(); e != nil {
		return e
	}
	return j.guard()
}

// audited runs a guarded operation. An audit failure cannot prevent rollback.
func audited(j *Journal, t Transaction, step string, op func() error, recovery bool) (error, error) {
	started := time.Now()
	auditErr := j.RecordStep(t, step, "started", nil, 0)
	if auditErr != nil && !recovery {
		return errors.New("update_step_audit_write_failed"), auditErr
	}
	e := guarded(j, op)
	result := "succeeded"
	if e != nil {
		result = "failed"
	}
	auditErr = errors.Join(auditErr, j.RecordStep(t, step, result, e, time.Since(started)))
	return e, auditErr
}

// Install persists each intent before stopping, selecting or starting. It is
// deliberately not exposed to HTTP until the actual native adapter is qualified.
func Install(j *Journal, d Deployment) (Transaction, error) {
	t, e := j.Load()
	if e != nil {
		return t, e
	}
	if t.Phase != PhaseAwaitingConfirmation {
		return t, errors.New("update_not_awaiting_confirmation")
	}
	t, e = advance(j, t, EventConfirm, BuildIdentity{})
	if e != nil {
		_ = j.RecordStep(t, "journal-confirm", "failed", e, 0)
		return t, e
	}
	steps := []struct {
		name      string
		operation func() error
		event     TransactionEvent
		identity  BuildIdentity
	}{
		{"service-stop", d.Stop, EventDrained, BuildIdentity{}},
		{"release-switch", func() error { return d.Select(t.Target) }, EventSwitched, BuildIdentity{}},
		{"service-start", d.Start, EventStarted, BuildIdentity{}},
		{"readiness", func() error { return d.Ready(t.Target) }, EventReady, t.Target},
	}
	for _, s := range steps {
		operation, audit := audited(j, t, s.name, s.operation, false)
		if e = errors.Join(operation, audit); e != nil {
			recovered, rollbackErr := rollback(j, d, t)
			return recovered, errors.Join(e, rollbackErr)
		}
		t, e = advance(j, t, s.event, s.identity)
		if e != nil {
			_ = j.RecordStep(t, "journal-transition", "failed", e, 0)
			return t, e
		}
	}
	return t, nil
}

// Recover never resumes a partially confirmed update. It verifies the old
// service after rollback; failure persists recovery-required, never success.
func Recover(j *Journal, d Deployment) (Transaction, error) {
	t, e := j.Load()
	if e != nil {
		return t, e
	}
	switch t.Recovery() {
	case RecoverNoMutation:
		return t, nil
	case RecoverRollback:
		return rollback(j, d, t)
	default:
		return t, errors.New("update_recovery_manual_required")
	}
}
func rollback(j *Journal, d Deployment, t Transaction) (Transaction, error) {
	var e error
	if t.Phase != PhaseRollingBack {
		t, e = advance(j, t, EventFailure, BuildIdentity{})
		if e != nil {
			return t, e
		}
	}
	var auditErr error
	for _, step := range []struct {
		name string
		op   func() error
	}{
		{"rollback-stop", d.Stop}, {"rollback-select", func() error { return d.Select(t.Previous) }}, {"rollback-start", d.Start}, {"rollback-readiness", func() error { return d.Ready(t.Previous) }},
	} {
		operation, audit := audited(j, t, step.name, step.op, true)
		auditErr = errors.Join(auditErr, audit)
		if operation != nil {
			next, err := advance(j, t, EventFailure, BuildIdentity{})
			return next, errors.Join(operation, auditErr, err)
		}
	}
	next, err := advance(j, t, EventRollbackReady, t.Previous)
	return next, errors.Join(auditErr, err)
}
