package webui

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/app"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/tr064"
)

// Synthetic runner exercises the real queued reconnect lifecycle, protected
// pin persistence, reservation guard and immediate next monitoring cycle.
// The engine's separate fresh AP-identity gate remains independently tested.
func TestReconnectScopedAutomaticTrustAndFollowup(t *testing.T) {
	for _, mode := range []string{"manual", "unchanged", "master_rotation", "ap_rotation", "diagnostic_master_rotation", "diagnostic_ap_rotation", "diagnostic_master_rotation_retry_failure", "diagnostic_ap_rotation_retry_failure"} {
		t.Run(mode, func(t *testing.T) {
			diagnosticRotation := strings.HasPrefix(mode, "diagnostic_")
			retryFailure := strings.HasSuffix(mode, "_retry_failure")
			mode = strings.TrimSuffix(strings.TrimPrefix(mode, "diagnostic_"), "_retry_failure")
			master := "dev-1123456789abcdef01234567"
			ap := "dev-2123456789abcdef01234567"
			client := "dev-0123456789abcdef01234567"
			identity := discovery.WatchIdentity{MasterID: master, ClientID: client}
			masterPin, apPin, rotated := strings.Repeat("a", 64), strings.Repeat("b", 64), strings.Repeat("c", 64)
			var masterEndpoint, apEndpoint string
			var lateHook *app.TargetPreparation
			var reconnectCalls, apObservations int
			s, p, _ := monitorFixture(t, func(ctx context.Context, cfg app.Config, _ func(app.Progress)) app.Result {
				if cfg.ClientReconnect == nil {
					if cfg.Targets[0].Preparation != nil {
						if _, err := cfg.Targets[0].Preparation.Pin(ctx); err != nil {
							t.Errorf("monitor trust failed: %v", err)
							return syntheticMonitorResult("partial")
						}
					}
					r := syntheticMonitorResult("complete")
					r.WatchedClients = &discovery.WatchSnapshot{MasterID: master, AcquiredAt: time.Now().UTC(), Rows: []discovery.WatchObservation{{ClientID: client, State: "observed", APID: ap, Medium: "WLAN", Band: "5 GHz", AssociationID: "dev-3123456789abcdef01234567"}}}
					return r
				}
				reconnectCalls++
				blocked := app.Result{Reconnect: &app.ReconnectResult{State: "tls_pin_mismatch"}}
				ready := app.Result{Reconnect: &app.ReconnectResult{State: "reconnect_diagnostic_ready", DiagnoseOnly: true}}
				if cfg.ClientPlan == nil || len(cfg.ClientPlan.Targets) != 3 {
					t.Error("selected AP plan missing")
					return blocked
				}
				m, a := cfg.Targets[0].Preparation, cfg.ClientPlan.Targets[0].Prepare
				if mode == "manual" {
					if m != nil || a != nil || cfg.ClientReconnect.Reserve() {
						t.Error("manual trust or diagnostic reservation gate weakened")
					}
					return ready
				}
				if diagnosticRotation && reconnectCalls == 2 {
					if m != nil || a != nil || cfg.ClientReconnect.Reserve() {
						t.Error("retry allowed trust preparation or dispatch")
						return blocked
					}
					if retryFailure {
						return blocked
					}
					return ready
				}
				if m == nil || a == nil || cfg.ClientPlan.Targets[1].Prepare != nil || cfg.ClientPlan.Targets[2].Prepare != nil {
					t.Error("scoped automatic reconnect preparation missing or unpinned AP admitted")
					return blocked
				}
				lateHook = a
				if mode == "master_rotation" && reconnectCalls == 1 {
					masterPin = rotated
				}
				pin, err := m.Pin(ctx)
				if mode == "master_rotation" && reconnectCalls == 1 {
					if pin != "" || !errors.Is(err, tr064.ErrPinMismatch) || cfg.ClientReconnect.Reserve() {
						t.Error("changed master pin released old confirmation")
					}
					return blocked
				}
				if err != nil || pin != masterPin {
					t.Errorf("unchanged master trust failed: %v", err)
					return blocked
				}
				if mode == "ap_rotation" && reconnectCalls == 1 {
					apPin = rotated
				}
				pin, err = a.Pin(ctx)
				if mode == "ap_rotation" && reconnectCalls == 1 {
					if pin != "" || !errors.Is(err, tr064.ErrPinMismatch) || cfg.ClientReconnect.Reserve() {
						t.Error("changed AP pin released old confirmation")
					}
					return blocked
				}
				if err != nil || pin != apPin || cfg.ClientReconnect.Reserve() {
					t.Error("unchanged AP trust failed or diagnostic reserved")
				}
				return ready
			})
			masterEndpoint, apEndpoint = p.Devices[0].Endpoint, p.Devices[1].Endpoint
			if mode != "manual" {
				p.TrustPolicy = "automatic"
				if err := saveManaged(s.managedStore(), p); err != nil {
					t.Fatal(err)
				}
			}
			s.observeCertificate = func(_ context.Context, endpoint string) (tr064.CertificateObservation, error) {
				switch endpoint {
				case masterEndpoint:
					return testTrustObservation(masterPin), nil
				case apEndpoint:
					apObservations++
					return testTrustObservation(apPin), nil
				default:
					t.Error("unselected or unpinned endpoint observed")
					return tr064.CertificateObservation{}, tr064.ErrTarget
				}
			}
			s.mu.Lock()
			s.watchState = "ready"
			s.watchBook = watchBook{Version: 1, Revision: strings.Repeat("b", 32), Entries: []watchProfile{{WatchIdentity: identity, TargetID: p.Devices[0].ID, Name: "Fixture", Purpose: "custom", BandPolicy: "required", APPolicy: "required"}}}
			s.startMonitorLocked(monitorStart{Confirmed: true, Revision: p.Revision, IntervalSeconds: 60}, strings.Repeat("d", 32), time.Minute)
			s.mu.Unlock()
			first := waitMonitor(t, s, func(v monitorStatus) bool { return v.Cycles == 1 && v.Phase == "waiting" })
			rotation := mode == "master_rotation" || mode == "ap_rotation"
			q := map[string]any{"confirmed": true, "risk_acknowledged": rotation && !diagnosticRotation, "diagnose_only": !rotation || diagnosticRotation, "revision": strings.Repeat("b", 32), "run_id": first.LastRunID, "identity": identity}
			body, _ := json.Marshal(q)
			if monitorPost(s, "/api/clients/reconnect", string(body)).Code != 200 {
				t.Fatal("reconnect not queued")
			}
			// No 60-second interval may elapse: reconnect must trigger a new cycle.
			after := waitMonitor(t, s, func(v monitorStatus) bool { return v.Cycles >= 2 && v.Phase == "waiting" || !v.Active })
			s.mu.Lock()
			saved, err := loadManaged(s.managedStore())
			book, auditErr := loadReconnect(s.reconnectStore())
			latest := s.watchLatestRunID
			s.mu.Unlock()
			wantCalls := 1
			if diagnosticRotation {
				wantCalls = 2
			}
			if !after.Active || after.Cycles != 2 || after.LastRunID == first.LastRunID || latest != after.LastRunID || reconnectCalls != wantCalls {
				t.Errorf("immediate fresh monitoring cycle missing: %+v", after)
			}
			if err != nil || auditErr != nil || len(book.Entries) != 0 || len(book.Diagnostics) != 1 || book.Diagnostics[0].Result.Attempted {
				t.Fatal("preflight or diagnostic created a dispatch reservation")
			}
			if rotation {
				if saved.Revision == p.Revision || saved.Revision != after.ProfileRevision || saved.Devices[0].Fingerprint != masterPin || saved.Devices[1].Fingerprint != apPin || len(saved.TrustEvents) != 1 || (!diagnosticRotation && book.Diagnostics[0].Result.State != "reconnect_trust_refreshed" || diagnosticRotation && !retryFailure && book.Diagnostics[0].State != "diagnostic_ready" || retryFailure && (book.Diagnostics[0].State != "preflight_blocked" || book.Diagnostics[0].Result.State != "tls_pin_mismatch")) {
					t.Error("rotation not durably recorded and old confirmation not invalidated")
				}
			} else if saved.Revision != p.Revision || len(saved.TrustEvents) != 0 || book.Diagnostics[0].State != "diagnostic_ready" {
				t.Error("unchanged trust unnecessarily revised or diagnostic unavailable")
			}
			wantAP := 0
			if mode == "ap_rotation" || mode == "unchanged" {
				wantAP = 1
			}
			if apObservations != wantAP {
				t.Errorf("AP observation count=%d, want %d", apObservations, wantAP)
			}
			if lateHook != nil {
				if pin, err := lateHook.Pin(context.Background()); pin != "" || !errors.Is(err, tr064.ErrPinMismatch) || apObservations != wantAP {
					t.Error("completed reconnect hook accepted or contacted endpoint")
				}
			}
			if monitorPost(s, "/api/clients/reconnect", string(body)).Code != 409 {
				t.Error("stale confirmation accepted after new cycle")
			}
			s.Stop()
		})
	}
}
