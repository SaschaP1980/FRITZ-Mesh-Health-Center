package tr064

import (
	"context"
	"errors"
	"testing"
	"time"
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

func TestReconnectTraceTiming(t *testing.T) {
	trace := &ReconnectTrace{}
	ctx := WithReconnectTrace(context.Background(), trace, "ap")
	TraceReconnect(ctx, "selection", nil)
	start := time.Now()
	traceReconnectHTTP(ctx, "http_login", nil, 200, start)
	if len(trace.Steps) != 2 || trace.Steps[0].ElapsedMS == nil || trace.Steps[1].ElapsedMS == nil || trace.Steps[1].HTTPDurationMS == nil || *trace.Steps[1].ElapsedMS < *trace.Steps[0].ElapsedMS || *trace.Steps[1].HTTPDurationMS < 0 || trace.Steps[0].HTTPDurationMS != nil {
		t.Fatal("invalid timing fields")
	}
}
