package update

import (
	"errors"
	"regexp"
	"time"
)

// Transaction is a platform-independent transition contract, not an installer.
// The future independent helper must durably persist each returned intent before
// its side effect, authenticate the job and independently verify readiness.
// This package cannot prove those facts or perform any native actions.
type BuildIdentity struct {
	Version      string
	Checkpoint   int
	SourceCommit string
}

type TransactionPhase string

const (
	PhaseStaging              TransactionPhase = "staging"
	PhaseAwaitingConfirmation TransactionPhase = "awaiting-confirmation"
	PhaseStopping             TransactionPhase = "stopping"
	PhaseSwitching            TransactionPhase = "switching"
	PhaseStarting             TransactionPhase = "starting"
	PhasePendingVerification  TransactionPhase = "pending-verification"
	PhaseCommitted            TransactionPhase = "committed"
	PhaseRollingBack          TransactionPhase = "rolling-back"
	PhaseRolledBack           TransactionPhase = "rolled-back"
	PhaseRecoveryRequired     TransactionPhase = "recovery-required"
	PhaseFailed               TransactionPhase = "failed"
)

type TransactionEvent string

const (
	EventStageVerified TransactionEvent = "stage-verified"
	EventConfirm       TransactionEvent = "confirm"
	EventDrained       TransactionEvent = "drained"
	EventSwitched      TransactionEvent = "switched"
	EventStarted       TransactionEvent = "started"
	EventReady         TransactionEvent = "ready"
	EventFailure       TransactionEvent = "failure"
	EventRollbackReady TransactionEvent = "rollback-ready"
)

type RecoveryDecision string

const (
	RecoverNoMutation RecoveryDecision = "no-mutation"
	RecoverRollback   RecoveryDecision = "rollback"
	RecoverManual     RecoveryDecision = "manual"
)

type Transaction struct {
	JobID    string
	Previous BuildIdentity
	Target   BuildIdentity
	Phase    TransactionPhase
}

var jobIDPattern = regexp.MustCompile("^[0-9a-f]{32}$")

func (b BuildIdentity) valid() bool {
	return versionPattern.MatchString(b.Version) && b.Checkpoint >= 0 && commitPattern.MatchString(b.SourceCommit)
}

func NewTransaction(id string, previous, target BuildIdentity) (Transaction, error) {
	if !jobIDPattern.MatchString(id) || !previous.valid() || !target.valid() || previous == target {
		return Transaction{}, errors.New("update_transaction_identity_invalid")
	}
	cmp, err := compareVersion(target.Version, previous.Version)
	if err != nil || cmp < 0 || (cmp == 0 && target.Checkpoint <= previous.Checkpoint) {
		return Transaction{}, errors.New("update_transaction_version_invalid")
	}
	return Transaction{JobID: id, Previous: previous, Target: target, Phase: PhaseStaging}, nil
}

// Recovery is conservative: after confirmation, effects may have occurred even
// when their completion event did not reach durable storage. Never infer commit.
func (j Transaction) Recovery() RecoveryDecision {
	switch j.Phase {
	case PhaseStaging, PhaseAwaitingConfirmation, PhaseFailed, PhaseCommitted, PhaseRolledBack:
		return RecoverNoMutation
	case PhaseStopping, PhaseSwitching, PhaseStarting, PhasePendingVerification, PhaseRollingBack:
		return RecoverRollback
	default:
		return RecoverManual
	}
}

// Advance is pure. An EventReady is admissible only after the external helper's
// full local readiness gate (not merely PID or HTTP 200). Build readback is
// compared here as an additional independent invariant.
func (j Transaction) Advance(event TransactionEvent, observed BuildIdentity) (Transaction, error) {
	bad := errors.New("update_transaction_transition_invalid")
	if _, err := NewTransaction(j.JobID, j.Previous, j.Target); err != nil {
		return j, err
	}
	var next TransactionPhase
	if event == EventFailure {
		switch j.Phase {
		case PhaseStaging, PhaseAwaitingConfirmation:
			next = PhaseFailed
		case PhaseStopping, PhaseSwitching, PhaseStarting, PhasePendingVerification:
			next = PhaseRollingBack
		case PhaseRollingBack:
			next = PhaseRecoveryRequired
		default:
			return j, bad
		}
	} else {
		switch {
		case j.Phase == PhaseStaging && event == EventStageVerified:
			next = PhaseAwaitingConfirmation
		case j.Phase == PhaseAwaitingConfirmation && event == EventConfirm:
			next = PhaseStopping
		case j.Phase == PhaseStopping && event == EventDrained:
			next = PhaseSwitching
		case j.Phase == PhaseSwitching && event == EventSwitched:
			next = PhaseStarting
		case j.Phase == PhaseStarting && event == EventStarted:
			next = PhasePendingVerification
		case j.Phase == PhasePendingVerification && event == EventReady && observed == j.Target:
			next = PhaseCommitted
		case j.Phase == PhaseRollingBack && event == EventRollbackReady && observed == j.Previous:
			next = PhaseRolledBack
		default:
			return j, bad
		}
	}
	j.Phase = next
	return j, nil
}

// PhaseAudit is supplemental diagnostic evidence. The journal remains the
// authority for recovery and the format of journal.json is unchanged, so old
// helpers can still roll back. Missing audit events must not imply success.
type PhaseAudit struct {
	At         time.Time
	JobID      string
	Build      BuildIdentity
	Phase      TransactionPhase
	Branch     string `json:"Branch,omitempty"`
	Step       string `json:"Step,omitempty"`
	Result     string `json:"Result,omitempty"`
	Reason     string `json:"Reason,omitempty"`
	ExitCode   *int   `json:"ExitCode,omitempty"`
	DurationMS int64  `json:"DurationMS,omitempty"`
}
