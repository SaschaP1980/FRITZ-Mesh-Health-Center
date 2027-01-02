package update

import (
	"context"
	"errors"
	"os"
	"regexp"
)

// Only bounded technical codes leave the helper; raw command output may contain
// secrets or paths and must never enter the exported diagnostic log.
var auditCodePattern = regexp.MustCompile("^update_[a-z0-9_]{1,80}$")

type codedOperation struct {
	code  string
	cause error
}

func (e codedOperation) Error() string              { return e.code }
func (e codedOperation) Unwrap() error              { return e.cause }
func operationError(code string, cause error) error { return codedOperation{code, cause} }
func AuditReason(err error) string {
	if err == nil {
		return ""
	}
	if auditCodePattern.MatchString(err.Error()) {
		return err.Error()
	}
	var coded codedOperation
	if errors.As(err, &coded) {
		return coded.code
	}
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return "update_command_timeout"
	case errors.Is(err, os.ErrPermission):
		return "update_permission_denied"
	case errors.Is(err, os.ErrNotExist):
		return "update_file_missing"
	}
	return "update_operation_failed"
}
func AuditExitCode(err error) *int {
	var status interface{ ExitCode() int }
	if errors.As(err, &status) {
		n := status.ExitCode()
		return &n
	}
	return nil
}
