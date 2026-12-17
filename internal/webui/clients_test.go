package webui

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/app"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/model"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/tr064"
)

func TestClientReadHTTPGatesAndIsolation(t *testing.T) {
	legacy := testProfile(t)
	if err := legacy.save(legacyFixture(), true); err != nil {
		t.Fatal(err)
	}
	calls := 0
	s, err := New("127.0.0.1:12345", func(ctx context.Context, cfg app.Config, _ func(app.Progress)) app.Result {
		calls++
		if !cfg.MeshOnly || !cfg.CollectClients || cfg.CollectPeers || cfg.Probe || len(cfg.Targets) != 1 || cfg.Targets[0].Preparation != nil {
			t.Fatal("incorrect dedicated client scope")
		}
		if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) > 35*time.Second {
			t.Fatal("client read has no deadline")
		}
		return app.Result{Report: model.Report{CompletionStatus: "complete"}, Clients: &discovery.ClientSnapshot{SchemaVersion: 1, State: "ready", MasterID: "dev-" + strings.Repeat("a", 24), AcquiredAt: time.Now().UTC(), Rows: []discovery.ClientRow{}}}
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	s.profile = legacy
	req := func(path, body, token, origin string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "http://127.0.0.1:12345"+path, strings.NewReader(body))
		r.RemoteAddr = "127.0.0.1:12346"
		r.Header.Set("Origin", origin)
		r.Header.Set("X-FMHC-Token", token)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}
	origin := "http://127.0.0.1:12345"
	w := req("/api/managed/enable", `{"confirmed":true,"mode":"legacy","endpoint":""}`, s.token, origin)
	var view managedView
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &view) != nil || view.State != "ready" {
		t.Fatal("fixture adoption failed")
	}
	body := `{"confirmed":true,"revision":"` + view.Revision + `","selection":null}`
	if req("/api/clients/snapshot", body, "wrong", origin).Code != 403 ||
		req("/api/clients/snapshot", body, s.token, "http://invalid").Code != 403 ||
		req("/api/clients/snapshot", strings.Replace(body, "true", "false", 1), s.token, origin).Code != 400 {
		t.Fatal("request security boundary failed")
	}
	s.monitor.status.Active = true
	if req("/api/clients/snapshot", body, s.token, origin).Code != 409 {
		t.Fatal("active monitoring not protected")
	}
	s.monitor.status.Active = false
	before, err := os.ReadFile(s.managedStore().path)
	if err != nil {
		t.Fatal(err)
	}
	s.state.RunID = "prior"
	w = req("/api/clients/snapshot", body, s.token, origin)
	after, err := os.ReadFile(s.managedStore().path)
	if w.Code != 200 || calls != 1 || err != nil || !bytes.Equal(before, after) || s.state.RunID != "prior" || s.state.Running || s.observing || s.cancel != nil {
		t.Fatal("client read changed ordinary run or profile")
	}
	if strings.Contains(w.Body.String(), "fixture-secret") || strings.Contains(w.Body.String(), "10.123.") || !strings.Contains(w.Body.String(), "selected_state") {
		t.Fatal("incorrect transient projection")
	}
}

func TestClientPlanIndependentOfDashboardAndTrustGates(t *testing.T) {
	m, a := "dev-"+strings.Repeat("a", 24), "dev-"+strings.Repeat("b", 24)
	rev, masterTarget, apTarget := strings.Repeat("1", 32), strings.Repeat("2", 32), strings.Repeat("3", 32)
	p := managedProfile{Version: 2, Revision: rev, Common: credentialPair{Username: "fixture", Password: "fixture-secret"},
		Devices: []managedDevice{{ID: masterTarget, Endpoint: "https://10.123.0.1:49443"}, {ID: apTarget, Endpoint: "https://10.123.0.2:49443", Mode: "shared", Fingerprint: strings.Repeat("a", 64)}}}
	s := &Server{aliasState: "ready", aliasCache: aliasCache{Version: 1, MasterID: m, ProfileRevision: rev, RunID: strings.Repeat("4", 32), ObservedAt: time.Now().UTC(),
		Devices: map[string]cachedIdentity{}, Bindings: map[string]string{masterTarget: m, apTarget: a}}}
	// The dashboard is intentionally absent: CP5 used aliasViewLocked,
	// which dropped these existing bindings in that situation.
	if s.aliasViewLocked().Bindings != nil {
		t.Fatal("fixture unexpectedly has dashboard bindings")
	}
	plan := s.clientPlanLocked(p)
	if plan.State != "current_cache" || plan.MasterID != m || len(plan.Targets) != 1 || plan.Targets[0].BoundID != a || plan.Targets[0].Gate != "eligible" {
		t.Fatal("protected binding lost without dashboard")
	}
	p.Revision = strings.Repeat("5", 32)
	plan = s.clientPlanLocked(p)
	if plan.State != "stale_cache" || plan.MasterID != "" || plan.Targets[0].BoundID != "" {
		t.Fatal("stale binding used")
	}
	p.Devices[1].TrustOrigin = "pending_manual"
	plan = s.clientPlanLocked(p)
	if plan.Targets[0].Gate != "ap_trust_pending" || plan.Targets[0].Password != "" || plan.Targets[0].Fingerprint != "" {
		t.Fatal("pending trust route exposed credentials")
	}
	p.Devices[1].TrustOrigin = ""
	p.Common = credentialPair{}
	plan = s.clientPlanLocked(p)
	if plan.Targets[0].Gate != "ap_credentials_missing" {
		t.Fatal("missing credential reason lost")
	}
	s.aliasState = "blocked"
	if plan := s.clientPlanLocked(p); plan.State != "identity_store_blocked" || len(plan.Targets) != 0 {
		t.Fatal("corrupt identity store bypassed")
	}
}

func TestCP53ScopedClientTrustLifecycle(t *testing.T) {
	s, p, _ := monitorFixture(t, func(context.Context, app.Config, func(app.Progress)) app.Result { return app.Result{} })
	p.TrustPolicy = "automatic"
	if err := saveManaged(s.managedStore(), p); err != nil {
		t.Fatal(err)
	}
	rev := p.Revision
	done := make(chan struct{})
	calls := 0
	s.observeCertificate = func(_ context.Context, endpoint string) (tr064.CertificateObservation, error) {
		calls++
		if endpoint != p.Devices[1].Endpoint {
			t.Fatal("unselected endpoint contacted")
		}
		return testTrustObservation(strings.Repeat("c", 64)), nil
	}
	cfg := app.Config{Targets: []app.Target{{Endpoint: p.Devices[0].Endpoint}}, ClientSelection: &discovery.ClientSelection{}, ClientPlan: s.clientPlanLocked(p)}
	s.attachClientTrust(&cfg, p, &rev, done)
	if cfg.Targets[0].Preparation == nil || cfg.ClientPlan.Targets[0].Prepare == nil || calls != 0 {
		t.Fatal("scoped preparation missing or prematurely invoked")
	}
	hook := cfg.ClientPlan.Targets[0].Prepare
	if _, err := hook.Pin(context.Background()); !errors.Is(err, tr064.ErrPinMismatch) || calls != 0 {
		t.Fatal("inactive session accepted")
	}
	s.observing, s.done = true, make(chan struct{})
	if _, err := hook.Pin(context.Background()); !errors.Is(err, tr064.ErrPinMismatch) || calls != 0 {
		t.Fatal("other session accepted")
	}
	s.done = done
	if pin, err := hook.Pin(context.Background()); err != nil || pin != strings.Repeat("c", 64) || calls != 1 {
		t.Fatal("selected scoped preparation failed")
	}
	s.observing, s.done = false, nil
	saved, err := loadManaged(s.managedStore())
	if err != nil || saved.Revision != rev || rev == p.Revision || saved.Devices[1].Fingerprint != strings.Repeat("c", 64) || saved.Devices[0].Fingerprint != p.Devices[0].Fingerprint || len(saved.TrustEvents) != len(p.TrustEvents)+1 {
		t.Fatal("trust update not exactly scoped")
	}
	p.TrustPolicy = "manual"
	cfg = app.Config{Targets: []app.Target{{Endpoint: p.Devices[0].Endpoint}}, ClientSelection: &discovery.ClientSelection{}, ClientPlan: s.clientPlanLocked(p)}
	s.attachClientTrust(&cfg, p, &rev, done)
	if cfg.Targets[0].Preparation != nil || cfg.ClientPlan.Targets[0].Prepare != nil {
		t.Fatal("manual policy weakened")
	}
}

func TestCP53FreshNamesIgnoreTrustRevisionNotIdentity(t *testing.T) {
	m, a, other := "dev-"+strings.Repeat("a", 24), "dev-"+strings.Repeat("b", 24), "dev-"+strings.Repeat("c", 24)
	master := discovery.DeviceIdentity{ID: m, Model: "FRITZ!Box 5690 Pro", Name: "Master"}
	ap := discovery.DeviceIdentity{ID: a, Model: "FRITZ!Repeater 6000", Name: "Reported AP"}
	s := &Server{aliasState: "ready", aliasBook: aliasBook{Version: 1, Revision: strings.Repeat("1", 32), Entries: []aliasRecord{{MasterID: m, DeviceID: a, Model: ap.Model, Alias: "Local AP"}}}}
	snap := &discovery.ClientSnapshot{MasterID: m, Rows: []discovery.ClientRow{{APID: a, APModel: ap.Model}, {APID: m, APModel: master.Model}}}
	if names := s.clientDisplayNamesLocked(snap, []discovery.DeviceIdentity{master, ap}); names[a] != "Local AP" || names[m] != "Master" {
		t.Fatal("fresh alias unavailable without dashboard")
	}
	if names := s.clientDisplayNamesLocked(snap, []discovery.DeviceIdentity{master, ap, ap}); names[a] != "" {
		t.Fatal("duplicate identity accepted")
	}
	collision := discovery.DeviceIdentity{ID: other, Model: ap.Model, Name: "Local AP"}
	if names := s.clientDisplayNamesLocked(snap, []discovery.DeviceIdentity{master, ap, collision}); names[a] != "" {
		t.Fatal("name collision ignored")
	}
	s.aliasBook.Entries[0].MasterID = other
	if names := s.clientDisplayNamesLocked(snap, []discovery.DeviceIdentity{master, ap}); names[a] != "Reported AP" {
		t.Fatal("foreign mesh alias leaked")
	}
	s.aliasState = "blocked"
	if names := s.clientDisplayNamesLocked(snap, []discovery.DeviceIdentity{master, ap}); len(names) != 0 {
		t.Fatal("blocked alias store bypassed")
	}
}
