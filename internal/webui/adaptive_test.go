package webui

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/adaptive"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/app"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
)

func TestAD01HTTPIdleProgressAndCancellation(t *testing.T) {
	legacy := testProfile(t)
	if err := legacy.save(legacyFixture(), true); err != nil {
		t.Fatal(err)
	}
	started := make(chan struct{})
	s, err := New("127.0.0.1:12345", func(ctx context.Context, cfg app.Config, progress func(app.Progress)) app.Result {
		if !cfg.MeshOnly || !cfg.CollectClients || !cfg.ClientTest || cfg.ClientSelection == nil || cfg.CollectPeers || cfg.Probe || cfg.ClientPlan != nil || len(cfg.Targets) != 1 {
			t.Error("incorrect AD01 scope")
			return app.Result{}
		}
		progress(app.Progress{Completed: 3, Total: 10, Phase: "client_ad01"})
		close(started)
		<-ctx.Done()
		return app.Result{AD01: &adaptive.Result{Scope: *cfg.ClientSelection, State: "cancelled", Completed: 3}}
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	s.profile = legacy
	req := func(method, path, body, id string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://127.0.0.1:12345"+path, strings.NewReader(body))
		r.RemoteAddr = "127.0.0.1:12346"
		r.Header.Set("Origin", "http://127.0.0.1:12345")
		r.Header.Set("X-FMHC-Token", s.token)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-FMHC-Run-ID", id)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}
	w := req("POST", "/api/managed/enable", `{"confirmed":true,"mode":"legacy","endpoint":""}`, "")
	var view managedView
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &view) != nil || view.State != "ready" {
		t.Fatal("fixture adoption failed")
	}
	id := func(c string) string { return "dev-" + strings.Repeat(c, 24) }
	q := discovery.ClientSelection{ID: id("a"), MasterID: id("b"), APID: id("c"), AssociationID: id("d"), Band: "5 GHz"}
	b, _ := json.Marshal(clientRequest{Confirmed: true, Revision: view.Revision, Selection: &q})
	body := string(b)
	if req("POST", "/api/clients/test", strings.Replace(body, "true", "false", 1), "").Code != 400 {
		t.Fatal("unconfirmed AD01 accepted")
	}
	s.monitor.status.Active = true
	if req("POST", "/api/clients/test", body, "").Code != 409 {
		t.Fatal("monitor overlap permitted")
	}
	s.monitor.status.Active = false
	s.state.RunID = "prior"
	w = req("POST", "/api/clients/test", body, "")
	var run clientAD01View
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &run) != nil || run.State != "running" || !managedIDValid(run.ID) {
		t.Fatal("AD01 did not start")
	}
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("AD01 not dispatched")
	}
	if req("POST", "/api/clients/test", body, "").Code != 409 || req("POST", "/api/clients/snapshot", body, "").Code != 409 {
		t.Fatal("concurrent read accepted")
	}
	if req("POST", "/api/clients/test-cancel", "", strings.Repeat("0", 32)).Code != 409 {
		t.Fatal("foreign cancellation accepted")
	}
	w = req("GET", "/api/clients/test-status", "", run.ID)
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &run) != nil || run.Completed != 3 {
		t.Fatal("progress not exposed")
	}
	if req("POST", "/api/clients/test-cancel", "", run.ID).Code != 200 {
		t.Fatal("cancel failed")
	}
	s.mu.Lock()
	done := s.done
	s.mu.Unlock()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("cancel did not release idle boundary")
	}
	w = req("GET", "/api/clients/test-status", "", run.ID)
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &run) != nil || run.State != "cancelled" || run.Result == nil || run.Result.Completed != 3 || s.state.RunID != "prior" || s.observing {
		t.Fatal("partial result or idle isolation lost")
	}
}
