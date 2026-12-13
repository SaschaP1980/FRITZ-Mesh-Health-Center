package webui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/app"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/tr064"
)

func testTrustObservation(pin string) tr064.CertificateObservation {
	return tr064.CertificateObservation{Fingerprint: pin, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), Trust: "unverified"}
}

func trustPolicyBody(p managedProfile, policy string, risk bool) string {
	b := "false"
	if risk {
		b = "true"
	}
	return `{"confirmed":true,"revision":"` + p.Revision + `","policy":"` + policy + `","risk_acknowledged":` + b + `}`
}

func TestTrustPolicyAndPinLifecycle(t *testing.T) {
	s, p, _ := monitorFixture(t, func(context.Context, app.Config, func(app.Progress)) app.Result {
		t.Error("policy changes must not run a device request")
		return app.Result{}
	})
	path := "/api/managed/trust-policy"
	if p.policy() != "manual" || p.Devices[0].origin() != "legacy_manual" || p.Devices[2].origin() != "none" {
		t.Fatal("legacy default altered")
	}
	calls := 0
	pin := strings.Repeat("c", 64)
	s.observeCertificate = func(_ context.Context, endpoint string) (tr064.CertificateObservation, error) {
		calls++
		if endpoint != p.Devices[0].Endpoint {
			t.Fatal("wrong endpoint")
		}
		return testTrustObservation(pin), nil
	}
	if monitorPost(s, path, trustPolicyBody(p, "automatic", false)).Code != 400 ||
		monitorRequestFixture(s, "POST", path, trustPolicyBody(p, "automatic", true), "", "http://127.0.0.1:12345", "").Code != 403 {
		t.Fatal("missing policy approval accepted")
	}
	if monitorPost(s, path, trustPolicyBody(p, "automatic", true)).Code != 200 || calls != 0 {
		t.Fatal("policy not saved locally")
	}
	prior := p.Revision
	p, _ = loadManaged(s.managedStore())
	if p.policy() != "automatic" || p.Revision == prior || len(p.TrustEvents) != 1 {
		t.Fatal("policy not persisted")
	}
	if monitorPost(s, path, trustPolicyBody(managedProfile{Revision: prior}, "manual", false)).Code != 409 {
		t.Fatal("stale policy accepted")
	}
	rev := p.Revision
	cfg, err := managedConfig(p, managedRun{Confirmed: true, Revision: rev, Kind: "auth", DeviceID: p.Devices[0].ID})
	if err != nil {
		t.Fatal(err)
	}
	s.attachManagedTrust(&cfg, p, &rev)
	if cfg.Targets[0].Preparation == nil {
		t.Fatal("automatic target hook missing")
	}
	s.state.Running = true
	got, err := cfg.Targets[0].Preparation.Pin(context.Background())
	s.state.Running = false
	if err != nil || got != pin || calls != 1 || rev == p.Revision {
		t.Fatal("automatic observation failed")
	}
	p, _ = loadManaged(s.managedStore())
	if p.Revision != rev || p.Devices[0].Fingerprint != pin || p.Devices[0].origin() != "automatic" || p.TrustEvents[1].Action != "automatic_changed" {
		t.Fatal("pin not persisted before protected access")
	}
	if p.Devices[1].Fingerprint != strings.Repeat("b", 64) {
		t.Fatal("unselected device changed")
	}
	s.state.Running = true
	if monitorPost(s, path, trustPolicyBody(p, "manual", false)).Code != 409 {
		t.Fatal("policy change during run")
	}
	s.state.Running = false
	if monitorPost(s, path, trustPolicyBody(p, "manual", false)).Code != 200 {
		t.Fatal("manual return failed")
	}
	p, _ = loadManaged(s.managedStore())
	if p.policy() != "manual" || p.Devices[0].origin() != "pending_manual" {
		t.Fatal("automatic pin silently trusted")
	}
	rev = p.Revision
	cfg, _ = managedConfig(p, managedRun{Confirmed: true, Revision: rev, Kind: "auth", DeviceID: p.Devices[0].ID})
	s.attachManagedTrust(&cfg, p, &rev)
	s.state.Running = true
	if _, err := cfg.Targets[0].Preparation.Pin(context.Background()); !errors.Is(err, tr064.ErrPinMismatch) || calls != 1 {
		t.Fatal("pending pin allowed network traffic")
	}
	s.state.Running = false
	edit := editFixture(p)
	edit.Devices[0].Fingerprint = ""
	if _, err := applyManagedEdit(p, edit); err == nil {
		t.Fatal("pending trust cleared without confirmation")
	}
	edit = editFixture(p)
	edit.Devices[0].Trust = true
	next, err := applyManagedEdit(p, edit)
	if err != nil || next.Devices[0].origin() != "manual" || next.Devices[0].Fingerprint != pin {
		t.Fatal("same-pin independent confirmation failed")
	}
	rev = next.Revision
	cfg, _ = managedConfig(next, managedRun{Confirmed: true, Revision: rev, Kind: "auth", DeviceID: next.Devices[0].ID})
	s.attachManagedTrust(&cfg, next, &rev)
	if cfg.Targets[0].Preparation != nil {
		t.Fatal("confirmed strict pin requires observation")
	}
}

func TestTrustPreparationFailClosed(t *testing.T) {
	for _, mode := range []string{"expired", "invalid", "stale", "persist_failure", "unselected", "cancelled"} {
		t.Run(mode, func(t *testing.T) {
			s, p, _ := monitorFixture(t, func(context.Context, app.Config, func(app.Progress)) app.Result { return app.Result{} })
			p.TrustPolicy = "automatic"
			if saveManaged(s.managedStore(), p) != nil {
				t.Fatal("fixture")
			}
			rev, endpoint := p.Revision, p.Devices[0].Endpoint
			calls := 0
			s.observeCertificate = func(context.Context, string) (tr064.CertificateObservation, error) {
				calls++
				o := testTrustObservation(strings.Repeat("c", 64))
				switch mode {
				case "expired":
					o.NotAfter = time.Now().Add(-time.Minute)
				case "invalid":
					o.Fingerprint = "invalid"
				case "stale":
					p.Revision = strings.Repeat("e", 32)
					if saveManaged(s.managedStore(), p) != nil {
						t.Fatal("revision fixture")
					}
				case "persist_failure":
					s.profile.protector.(*testProtector).protect = func([]byte) ([]byte, error) { return nil, errors.New("fixture failure") }
				}
				return o, nil
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if mode == "cancelled" {
				cancel()
			}
			if mode == "unselected" {
				endpoint = "https://10.123.0.99:49443"
			}
			s.state.Running = true
			got, err := s.prepareManagedPin(ctx, &rev, p.Devices[0].ID, endpoint)
			s.state.Running = false
			if got != "" || err == nil || mode == "persist_failure" && !errors.Is(err, tr064.ErrTrustStore) {
				t.Fatal("failed preparation allowed a pin")
			}
			if (mode == "unselected" || mode == "cancelled") && calls != 0 {
				t.Fatal("unauthorized observation")
			}
			saved, err := loadManaged(s.managedStore())
			if err != nil || saved.Devices[0].Fingerprint != strings.Repeat("a", 64) {
				t.Fatal("old pin corrupted")
			}
		})
	}
}

func TestTrustDiagnosticsTargetCorrelation(t *testing.T) {
	p, err := adoptLegacy(legacyFixture())
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := managedConfig(p, managedRun{Confirmed: true, Revision: p.Revision, Kind: "auth", DeviceID: p.Devices[1].ID})
	if err != nil {
		t.Fatal(err)
	}
	r := syntheticMonitorResult("partial").Report
	r.TargetAttempts[0].ErrorClass = "tls_pin_mismatch"
	got := targetDiagnostics(p, cfg, r)
	if len(got) != 1 || got[0].DeviceID != p.Devices[1].ID || got[0].ErrorClass != "tls_pin_mismatch" {
		t.Fatal("target diagnostic not correlated")
	}
}

func TestMonitorAutomaticTrustRevisionContinues(t *testing.T) {
	var prepared int
	pin := strings.Repeat("c", 64)
	s, p, h := monitorFixture(t, func(ctx context.Context, cfg app.Config, _ func(app.Progress)) app.Result {
		if len(cfg.Targets) != 1 || cfg.Targets[0].Preparation == nil {
			t.Error("monitor automatic preparation missing")
			return syntheticMonitorResult("partial")
		}
		got, err := cfg.Targets[0].Preparation.Pin(ctx)
		if err != nil || got != pin {
			t.Error("monitor preparation failed")
			return syntheticMonitorResult("partial")
		}
		prepared++
		return syntheticMonitorResult("complete")
	})
	p.TrustPolicy = "automatic"
	if err := saveManaged(s.managedStore(), p); err != nil {
		t.Fatal(err)
	}
	s.observeCertificate = func(context.Context, string) (tr064.CertificateObservation, error) {
		return testTrustObservation(pin), nil
	}
	s.mu.Lock()
	s.startMonitorLocked(monitorStart{Confirmed: true, Revision: p.Revision, IntervalSeconds: 60}, strings.Repeat("a", 32), 200*time.Millisecond)
	s.mu.Unlock()
	v := waitMonitor(t, s, func(v monitorStatus) bool { return v.Cycles >= 2 && v.Phase == "waiting" })
	s.Stop()
	saved, err := loadManaged(s.managedStore())
	if err != nil || saved.Revision == p.Revision || saved.Revision != v.ProfileRevision || saved.Devices[0].Fingerprint != pin || len(saved.TrustEvents) != 1 || prepared != 2 || h.Status().Records != 2 {
		t.Fatal("automatic trust update disrupted monitoring or rewrote unchanged pin")
	}
}
