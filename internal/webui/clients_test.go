package webui

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/app"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/model"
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
