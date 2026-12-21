package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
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

func TestReconnectMeshReturnIndependentOfAttachment(t *testing.T) {
	at := time.Now().UTC()
	for _, link := range []struct {
		ap   string
		band string
	}{{"original", "5 GHz"}, {"original", "2.4 GHz"}, {"target", "5 GHz"}, {"other", "2.4 GHz"}} {
		snap := &discovery.ClientSnapshot{State: "ready", MasterID: "master", AcquiredAt: at, Rows: []discovery.ClientRow{
			{ID: "client", APID: link.ap, Band: link.band, State: "observed", Medium: "WLAN", ReconnectEligible: true},
		}}
		row, ok := ReconnectReturnRow(snap, "master", "client")
		if !ok || row.APID != link.ap || row.Band != link.band {
			t.Fatalf("qualified attachment rejected: %+v", row)
		}
		snap.Rows = append(snap.Rows, snap.Rows[0])
		if _, ok := ReconnectReturnRow(snap, "master", "client"); ok {
			t.Fatal("duplicate identity accepted")
		}
		snap.Rows = snap.Rows[:1]
		snap.Rows[0].ReconnectEligible = false
		if _, ok := ReconnectReturnRow(snap, "master", "client"); ok {
			t.Fatal("unqualified association accepted")
		}
	}
}

func TestReconnectActionAndConfigurationIndependent(t *testing.T) {
	r := ReconnectResult{Attempted: true, HTTPStatus: 200, Loss: true, Return: true, AfterAP: "other", AfterBand: "2.4 GHz"}
	for _, state := range []string{"changed", "unverified", "unchanged"} {
		r.SettingsState, r.SettingsUnchanged = state, state == "unchanged"
		if !r.ActionVerified() || r.AuditVerified() != r.SettingsUnchanged {
			t.Fatalf("configuration incorrectly changes action status: %s", state)
		}
	}
	r.IdentityConflict = true
	if r.ActionVerified() {
		t.Fatal("conflicting identity promoted")
	}
	r.IdentityConflict, r.Return = false, false
	if r.ActionVerified() {
		t.Fatal("HTTP success promoted without return")
	}
	r.Return, r.HTTPStatus = true, 403
	if r.ActionVerified() {
		t.Fatal("rejected dispatch promoted")
	}
}
