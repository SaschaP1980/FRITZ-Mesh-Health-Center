//go:build linux

package update

import "errors"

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
		return t, e
	}
	steps := []struct {
		operation func() error
		event     TransactionEvent
		identity  BuildIdentity
	}{
		{d.Stop, EventDrained, BuildIdentity{}},
		{func() error { return d.Select(t.Target) }, EventSwitched, BuildIdentity{}},
		{d.Start, EventStarted, BuildIdentity{}},
		{func() error { return d.Ready(t.Target) }, EventReady, t.Target},
	}
	for _, s := range steps {
		if e = guarded(j, s.operation); e != nil {
			return rollback(j, d, t)
		}
		t, e = advance(j, t, s.event, s.identity)
		if e != nil {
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
	for _, op := range []func() error{d.Stop, func() error { return d.Select(t.Previous) }, d.Start, func() error { return d.Ready(t.Previous) }} {
		if e = guarded(j, op); e != nil {
			return advance(j, t, EventFailure, BuildIdentity{})
		}
	}
	return advance(j, t, EventRollbackReady, t.Previous)
}
