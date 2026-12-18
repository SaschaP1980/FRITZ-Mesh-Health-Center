package app

import (
	"context"
	"errors"
	"testing"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/tr064"
)

func TestReconnectAPDescriptionFailureDoesNotClaimFirmwareMismatch(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		want string
	}{
		{"pin mismatch", tr064.ErrPinMismatch, "tls_pin_mismatch"},
		{"timeout", tr064.ErrTimeout, "transport_timeout"},
		{"unknown", errors.New("private transport detail"), "reconnect_preflight_unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			trace := &tr064.ReconnectTrace{}
			ctx := tr064.WithReconnectTrace(context.Background(), trace, "ap")
			called := false
			got := reconnectAPDescriptionGate(ctx, tc.err, func() bool {
				called = true
				return true
			})
			if got != tc.want {
				t.Errorf("AP description failure: got %q, want %q", got, tc.want)
			}
			if called {
				t.Error("firmware proof attempted without an AP description")
			}
			if len(trace.Steps) != 1 || trace.Steps[0].Step != "ap_describe" || trace.Steps[0].Outcome != "fail" || trace.Steps[0].Reason != tr064.Code(tc.err) {
				t.Errorf("incorrect AP preflight trace: %+v", trace.Steps)
			}
		})
	}
}

func TestReconnectAPDescriptionGatePreservesFirmwareQualification(t *testing.T) {
	for _, qualified := range []bool{false, true} {
		trace := &tr064.ReconnectTrace{}
		ctx := tr064.WithReconnectTrace(context.Background(), trace, "ap")
		calls := 0
		got := reconnectAPDescriptionGate(ctx, nil, func() bool {
			calls++
			return qualified
		})
		want, outcome := "reconnect_firmware_unqualified", "fail"
		if qualified {
			want, outcome = "", "pass"
		}
		if got != want || calls != 1 {
			t.Errorf("firmware gate: got %q, want %q, calls %d", got, want, calls)
		}
		if len(trace.Steps) != 2 || trace.Steps[0].Step != "ap_describe" || trace.Steps[0].Outcome != "pass" || trace.Steps[1].Step != "firmware" || trace.Steps[1].Outcome != outcome {
			t.Errorf("incorrect firmware proof trace: %+v", trace.Steps)
		}
	}
}
