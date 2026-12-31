package update

import "testing"

func TestTransactionTransitionsAndInterruptedRecovery(t *testing.T) {
	old, target := BuildIdentity{"0.10.3", 0, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}, BuildIdentity{"0.10.4", 0, "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}
	j, err := NewTransaction("0123456789abcdef0123456789abcdef", old, target)
	if err != nil {
		t.Fatal(err)
	}
	steps := []struct {
		event   TransactionEvent
		phase   TransactionPhase
		recover RecoveryDecision
	}{
		{EventStageVerified, PhaseAwaitingConfirmation, RecoverNoMutation},
		{EventConfirm, PhaseStopping, RecoverRollback},
		{EventDrained, PhaseSwitching, RecoverRollback},
		{EventSwitched, PhaseStarting, RecoverRollback},
		{EventStarted, PhasePendingVerification, RecoverRollback},
	}
	for _, step := range steps {
		j, err = j.Advance(step.event, BuildIdentity{})
		if err != nil || j.Phase != step.phase || j.Recovery() != step.recover {
			t.Fatalf("%v: %+v %v", step, j, err)
		}
	}
	if _, err := j.Advance(EventReady, old); err == nil {
		t.Fatal("wrong build accepted")
	}
	committed, err := j.Advance(EventReady, target)
	if err != nil || committed.Phase != PhaseCommitted || committed.Recovery() != RecoverNoMutation {
		t.Fatal(committed, err)
	}
	if _, err := committed.Advance(EventFailure, BuildIdentity{}); err == nil {
		t.Fatal("terminal transaction advanced")
	}
}
func TestTransactionFaultBoundaries(t *testing.T) {
	old, target := BuildIdentity{"0.10.3", 0, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}, BuildIdentity{"0.10.4", 0, "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}
	j, err := NewTransaction("0123456789abcdef0123456789abcdef", old, target)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range []TransactionEvent{EventStageVerified, EventConfirm, EventDrained, EventSwitched, EventStarted} {
		failed, err := j.Advance(EventFailure, BuildIdentity{})
		if err != nil {
			t.Fatal(err)
		}
		if j.Recovery() == RecoverRollback {
			if failed.Phase != PhaseRollingBack {
				t.Fatal(failed)
			}
			if _, err := failed.Advance(EventRollbackReady, target); err == nil {
				t.Fatal("target accepted as restored")
			}
			restored, err := failed.Advance(EventRollbackReady, old)
			if err != nil || restored.Phase != PhaseRolledBack {
				t.Fatal(restored, err)
			}
			blocked, err := failed.Advance(EventFailure, BuildIdentity{})
			if err != nil || blocked.Phase != PhaseRecoveryRequired || blocked.Recovery() != RecoverManual {
				t.Fatal(blocked, err)
			}
		} else if failed.Phase != PhaseFailed {
			t.Fatal(failed)
		}
		j, err = j.Advance(e, BuildIdentity{})
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, err := j.Advance(EventConfirm, BuildIdentity{}); err == nil {
		t.Fatal("out of order confirmation accepted")
	}
}
