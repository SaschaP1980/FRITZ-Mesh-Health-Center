package app

import (
	"context"
	"errors"
	"testing"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/tr064"
)

func TestReconnectAPDescriptionFailureDoesNotClaimDeviceInfoMismatch(t *testing.T) {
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
			got := reconnectAPDescriptionGate(ctx, tc.err, func() error {
				called = true
				return nil
			})
			if got != tc.want {
				t.Errorf("AP description failure: got %q, want %q", got, tc.want)
			}
			if called {
				t.Error("device info read attempted without an AP description")
			}
			if len(trace.Steps) != 1 || trace.Steps[0].Step != "ap_describe" || trace.Steps[0].Outcome != "fail" || trace.Steps[0].Reason != tr064.Code(tc.err) {
				t.Errorf("incorrect AP preflight trace: %+v", trace.Steps)
			}
		})
	}
}

func TestReconnectAPDescriptionGatePreservesDeviceInfoQualification(t *testing.T) {
	for _, qualified := range []bool{false, true} {
		trace := &tr064.ReconnectTrace{}
		ctx := tr064.WithReconnectTrace(context.Background(), trace, "ap")
		calls := 0
		got := reconnectAPDescriptionGate(ctx, nil, func() error {
			calls++
			if !qualified {
				return tr064.ErrResponse
			}
			return nil
		})
		want, outcome := "reconnect_device_info_unqualified", "fail"
		if qualified {
			want, outcome = "", "pass"
		}
		if got != want || calls != 1 {
			t.Errorf("device info gate: got %q, want %q, calls %d", got, want, calls)
		}
		if len(trace.Steps) != 2 || trace.Steps[0].Step != "ap_describe" || trace.Steps[0].Outcome != "pass" || trace.Steps[1].Step != "device_info" || trace.Steps[1].Outcome != outcome {
			t.Errorf("incorrect device info proof trace: %+v", trace.Steps)
		}
	}
}
