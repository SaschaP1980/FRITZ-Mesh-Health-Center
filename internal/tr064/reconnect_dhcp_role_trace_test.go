package tr064

import (
	"context"
	"errors"
	"testing"
)

func TestReconnectDHCPRoleTrace(t *testing.T) {
	trace := &ReconnectTrace{}
	ctx := WithReconnectTrace(context.Background(), trace, "ap")
	TraceReconnect(ctx, "dhcp_master_role", nil)
	TraceReconnect(ctx, "dhcp_ap_role", errors.New("PRIVATE_ROLE_ERROR"))
	if len(trace.Steps) != 2 {
		t.Fatalf("expected two role steps, got %d", len(trace.Steps))
	}
	if trace.Steps[0].Outcome != "pass" || trace.Steps[1].Outcome != "fail" || trace.Steps[1].Reason == "PRIVATE_ROLE_ERROR" {
		t.Fatal("unexpected role trace outcome or private error")
	}
}
