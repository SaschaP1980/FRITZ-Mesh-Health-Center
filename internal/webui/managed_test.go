package webui

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/app"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/model"
)

func legacyFixture() app.Config {
	return app.Config{Probe: true, Vantage: model.MeasurementContext{SourceTarget: 2, Medium: "LAN"}, Targets: []app.Target{
		{Endpoint: "https://10.123.0.1:49443", Username: "fixture-user", Password: "fixture-secret", Fingerprint: strings.Repeat("a", 64)},
		{Endpoint: "https://10.123.0.2:49443", Username: "fixture-user", Password: "fixture-secret", Fingerprint: strings.Repeat("b", 64)},
		{Endpoint: "https://10.123.0.3:49443", Username: "other", Password: "override-secret"},
		{Endpoint: "https://10.123.0.4:49443"},
	}}
}

func testProfile(t *testing.T) *profileStore {
	t.Helper()
	// Explicit synthetic seal, never a production fallback.
	transform := func(raw []byte) ([]byte, error) {
		out := bytes.Clone(raw)
		for i := range out {
			out[i] ^= 0xa5
		}
		return out, nil
	}
	return &profileStore{path: filepath.Join(t.TempDir(), "setup-v1.dpapi"), protector: &testProtector{protect: transform, open: transform}}
}

func editFixture(p managedProfile) managedEdit {
	r := managedEdit{Confirmed: true, Revision: p.Revision, Probe: p.Probe, SourceID: p.SourceID, Medium: p.Medium}
	for _, d := range p.Devices {
		r.Devices = append(r.Devices, managedDeviceEdit{ID: d.ID, Name: d.Name, Endpoint: d.Endpoint, Fingerprint: d.Fingerprint, Mode: d.Mode})
	}
	return r
}

func TestManagedMigrationAndRunResolution(t *testing.T) {
	cfg := legacyFixture()
	p, err := adoptLegacy(cfg)
	if err != nil || len(p.Devices) != 4 || p.Common.Password != "fixture-secret" || p.Devices[0].Mode != "shared" || p.Devices[1].Mode != "shared" || p.Devices[2].Mode != "override" || p.Devices[3].Mode != "none" || p.SourceID != p.Devices[1].ID {
		t.Fatal("migration lost credentials or measurement context")
	}
	b, err := json.Marshal(p.view())
	if err != nil || bytes.Contains(b, []byte("fixture-secret")) || bytes.Contains(b, []byte("override-secret")) || bytes.Contains(b, []byte("password")) {
		t.Fatal("secret in redacted view")
	}
	for i := 0; i < 2; i++ {
		got, err := managedConfig(p, managedRun{Confirmed: true, Revision: p.Revision, Kind: "discovery"})
		if err != nil || len(got.Targets) != 4 || got.Targets[1] != cfg.Targets[1] || got.Targets[2] != cfg.Targets[2] || got.Vantage.SourceTarget != 2 || !got.Probe {
			t.Fatal("repeated run lost stored scope")
		}
	}
	got, err := managedConfig(p, managedRun{Confirmed: true, Revision: p.Revision, Kind: "auth", DeviceID: p.Devices[2].ID})
	if err != nil || !got.AuthOnly || got.Probe || len(got.Targets) != 1 || got.Targets[0] != cfg.Targets[2] {
		t.Fatal("individual auth scope incorrect")
	}
	for _, r := range []managedRun{
		{Revision: p.Revision, Kind: "discovery"},
		{Confirmed: true, Revision: "stale", Kind: "discovery"},
		{Confirmed: true, Revision: p.Revision, Kind: "auth", DeviceID: "unknown"},
		{Confirmed: true, Revision: p.Revision, Kind: "discovery", DeviceID: p.Devices[1].ID},
		{Confirmed: true, Revision: p.Revision, Kind: "throughput", DeviceID: p.Devices[1].ID},
		{Confirmed: true, Revision: p.Revision, Kind: "auth", DeviceID: p.Devices[1].ID, ThroughputConfirmed: true},
	} {
		if _, err := managedConfig(p, r); err == nil {
			t.Fatal("unsafe run accepted")
		}
	}
	got, err = managedConfig(p, managedRun{Confirmed: true, Revision: p.Revision, Kind: "latency", DeviceID: p.Devices[1].ID})
	if err != nil || !got.LatencyOnly || !got.Probe || len(got.Targets) != 1 || got.Targets[0].Username != "" || got.Targets[0].Password != "" || got.Targets[0].Endpoint != cfg.Targets[1].Endpoint {
		t.Fatal("direct latency scope or credential suppression incorrect")
	}
	got, err = managedConfig(p, managedRun{Confirmed: true, Revision: p.Revision, Kind: "throughput", DeviceID: p.Devices[1].ID, ThroughputConfirmed: true})
	if err != nil || !got.ThroughputOnly || !got.ThroughputConfirmed || len(got.Targets) != 1 || got.Targets[0] != cfg.Targets[1] {
		t.Fatal("explicit throughput scope lost")
	}
}

func TestManagedEditBoundaries(t *testing.T) {
	p, err := adoptLegacy(legacyFixture())
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		mutate func(*managedEdit)
	}{
		{"stale", func(r *managedEdit) { r.Revision = "stale" }},
		{"unconfirmed", func(r *managedEdit) { r.Confirmed = false }},
		{"endpoint_changed_pin", func(r *managedEdit) { r.Devices[1].Endpoint = "https://10.123.0.8:49443" }},
		{"unconfirmed_pin", func(r *managedEdit) { r.Devices[1].Fingerprint = strings.Repeat("c", 64) }},
		{"override_without_pair", func(r *managedEdit) { r.Devices[1].Mode = "override" }},
		{"duplicate_endpoint", func(r *managedEdit) {
			r.Devices[1].Endpoint = r.Devices[0].Endpoint
			r.Devices[1].Fingerprint = ""
			r.Devices[1].Mode = "none"
		}},
		{"master_removal", func(r *managedEdit) { r.Devices = r.Devices[1:] }},
		{"invalid_common", func(r *managedEdit) { r.Common = &credentialPair{Username: "one"} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := editFixture(p)
			tc.mutate(&r)
			if _, err := applyManagedEdit(p, r); err == nil {
				t.Fatal("unsafe edit accepted")
			}
		})
	}
	r := editFixture(p)
	r.Devices[2].Name = "Office"
	r.Devices[1].Endpoint, r.Devices[1].Fingerprint, r.Devices[1].Mode = "https://10.123.0.8:49443", "", "none"
	next, err := applyManagedEdit(p, r)
	if err != nil || next.Revision == p.Revision || next.Devices[2].Override != p.Devices[2].Override || next.Devices[1].ID != p.Devices[1].ID || next.Devices[1].Fingerprint != "" || next.Devices[1].Mode != "none" || next.SourceID != "" || p.Devices[1].Fingerprint == "" {
		t.Fatal("endpoint reset or nonmutating merge incorrect")
	}
	r = editFixture(next)
	r.Devices[1].Fingerprint, r.Devices[1].Trust, r.Devices[1].Mode = strings.Repeat("c", 64), true, "shared"
	r.Common = &credentialPair{"new-user", "new-secret"}
	updated, err := applyManagedEdit(next, r)
	if err != nil || updated.credentials(updated.Devices[1]).Password != "new-secret" || updated.credentials(updated.Devices[2]).Password != "override-secret" {
		t.Fatal("shared update overwrote override")
	}
}

func TestManagedHTTPPersistence(t *testing.T) {
	legacy := testProfile(t)
	if err := legacy.save(legacyFixture(), true); err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(legacy.path)
	if err != nil {
		t.Fatal(err)
	}
	calls := make(chan app.Config, 4)
	makeServer := func() *Server {
		s, err := New("127.0.0.1:12345", func(_ context.Context, c app.Config, _ func(app.Progress)) app.Result {
			calls <- c
			return app.Result{}
		}, nil)
		if err != nil {
			t.Fatal(err)
		}
		s.profile = legacy
		return s
	}
	req := func(s *Server, method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://127.0.0.1:12345"+path, strings.NewReader(body))
		r.RemoteAddr = "127.0.0.1:12346"
		r.Header.Set("Origin", "http://127.0.0.1:12345")
		r.Header.Set("X-FMHC-Token", s.token)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}
	s := makeServer()
	defer s.Stop()
	w := req(s, "GET", "/api/managed", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "legacy") {
		t.Fatal("legacy discovery unavailable")
	}
	if _, err := os.Stat(s.managedStore().path); !os.IsNotExist(err) {
		t.Fatal("GET mutated storage")
	}
	w = req(s, "POST", "/api/managed/enable", `{"confirmed":true,"mode":"legacy","endpoint":""}`)
	var view managedView
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &view) != nil || view.State != "ready" || len(view.Devices) != 4 || strings.Contains(w.Body.String(), "fixture-secret") {
		t.Fatal("adoption failed or leaked secret")
	}
	if w := req(s, "POST", "/api/profile/load", `{"confirmed":true}`); w.Code != 409 {
		t.Fatal("legacy API exposed obsolete saved credentials")
	}
	after, err := os.ReadFile(legacy.path)
	if err != nil || !bytes.Equal(original, after) {
		t.Fatal("legacy rollback altered")
	}
	select {
	case <-calls:
		t.Fatal("automatic network run")
	default:
	}
	s.Stop()
	s = makeServer()
	defer s.Stop()
	w = req(s, "GET", "/api/managed", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), view.Revision) || strings.Contains(w.Body.String(), "fixture-secret") {
		t.Fatal("restart loses redacted profile")
	}
	body := `{"confirmed":true,"revision":"` + view.Revision + `","kind":"auth","device_id":"` + view.Devices[1].ID + `"}`
	for i := 0; i < 2; i++ {
		if w := req(s, "POST", "/api/managed/start", body); w.Code != 200 {
			t.Fatal("stored run rejected", w.Code, w.Body.String())
		}
		select {
		case cfg := <-calls:
			if len(cfg.Targets) != 1 || cfg.Targets[0].Password != "fixture-secret" || !cfg.AuthOnly {
				t.Fatal("server did not resolve credentials")
			}
		case <-time.After(time.Second):
			t.Fatal("run missing")
		}
		s.mu.Lock()
		done := s.done
		s.mu.Unlock()
		<-done
	}
	p, err := loadManaged(s.managedStore())
	if err != nil {
		t.Fatal(err)
	}
	edit := editFixture(p)
	edit.Devices[1].Name = "Saved office"
	encoded, err := json.Marshal(edit)
	if err != nil {
		t.Fatal(err)
	}
	if w := req(s, "POST", "/api/managed/edit", string(encoded)); w.Code != 200 {
		t.Fatal("edit rejected", w.Body.String())
	}
	if w := req(s, "POST", "/api/managed/edit", string(encoded)); w.Code != 409 {
		t.Fatal("stale edit accepted")
	}
	if w := req(s, "POST", "/api/managed/start", body); w.Code != 409 {
		t.Fatal("stale run accepted")
	}
	latest, err := loadManaged(s.managedStore())
	if err != nil || latest.Devices[1].Name != "Saved office" || latest.Common.Password != "fixture-secret" {
		t.Fatal("persisted edit lost")
	}
	legacy.protector.(*testProtector).protect = func([]byte) ([]byte, error) { return nil, errors.New("fixture failure") }
	edit = editFixture(latest)
	edit.Devices[1].Name = "Must not persist"
	encoded, _ = json.Marshal(edit)
	if w := req(s, "POST", "/api/managed/edit", string(encoded)); w.Code != 400 {
		t.Fatal("failed storage reported success")
	}
	retained, err := loadManaged(s.managedStore())
	if err != nil || retained.Revision != latest.Revision || retained.Devices[1].Name != "Saved office" {
		t.Fatal("failed persistence altered old profile")
	}
}

func TestManagedNativeProtection(t *testing.T) {
	s := &profileStore{path: filepath.Join(t.TempDir(), "setup-v2.dpapi"), protector: nativeCredentialProtector()}
	p, err := adoptLegacy(legacyFixture())
	if err != nil {
		t.Fatal(err)
	}
	err = saveManaged(s, p)
	if runtime.GOOS != "windows" {
		if err == nil {
			t.Fatal("non-Windows plaintext fallback")
		}
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(s.path)
	if err != nil || bytes.Contains(raw, []byte("fixture-secret")) || bytes.Contains(raw, []byte("10.123.0.1")) {
		t.Fatal("plaintext managed file")
	}
	got, err := loadManaged(s)
	if err != nil || got.Revision != p.Revision || got.Common != p.Common || got.Devices[2] != p.Devices[2] {
		t.Fatal("DPAPI managed round trip")
	}
}

func TestManagedTelemetryUsesOnlyStoredMaster(t *testing.T) {
	p, err := adoptLegacy(legacyFixture())
	if err != nil {
		t.Fatal(err)
	}
	req := managedRun{Confirmed: true, Revision: p.Revision, Kind: "telemetry"}
	cfg, err := managedConfig(p, req)
	if err != nil || !cfg.MeshOnly || cfg.Probe || cfg.AuthOnly || cfg.LatencyOnly || cfg.ThroughputOnly || cfg.ThroughputConfirmed || len(cfg.Targets) != 1 || cfg.Targets[0] != legacyFixture().Targets[0] || cfg.Vantage.SourceTarget != 0 {
		t.Fatal("collector did not resolve exactly the stored master")
	}
	if validateProfile(cfg) == nil {
		t.Fatal("collector run could be persisted as legacy profile")
	}
	for _, bad := range []managedRun{
		{Revision: p.Revision, Kind: "telemetry"},
		{Confirmed: true, Revision: "stale", Kind: "telemetry"},
		{Confirmed: true, Revision: p.Revision, Kind: "telemetry", DeviceID: p.Devices[1].ID},
		{Confirmed: true, Revision: p.Revision, Kind: "telemetry", ThroughputConfirmed: true},
	} {
		if _, err := managedConfig(p, bad); err == nil {
			t.Fatal("unsafe collector request accepted")
		}
	}
}

func TestManagedExtendedUsesStoredHTTPSDevices(t *testing.T) {
	p, err := adoptLegacy(legacyFixture())
	if err != nil {
		t.Fatal(err)
	}
	for i := range p.Devices {
		p.Devices[i].Endpoint = "https://" + strings.Split(strings.TrimPrefix(strings.TrimPrefix(p.Devices[i].Endpoint, "https://"), "http://"), ":")[0] + ":49443"
	}
	cfg, err := managedConfig(p, managedRun{Confirmed: true, Revision: p.Revision, Kind: "extended"})
	if err != nil || !cfg.ExtendedOnly || cfg.Probe || cfg.MeshOnly || cfg.ThroughputOnly || cfg.LatencyOnly || len(cfg.Targets) != len(p.Devices) {
		t.Fatalf("extended config: %v", err)
	}
	if validateProfile(cfg) == nil {
		t.Fatal("extended run persisted as profile")
	}
	for _, bad := range []managedRun{
		{Revision: p.Revision, Kind: "extended"},
		{Confirmed: true, Revision: "stale", Kind: "extended"},
		{Confirmed: true, Revision: p.Revision, Kind: "extended", DeviceID: p.Devices[0].ID},
		{Confirmed: true, Revision: p.Revision, Kind: "extended", ThroughputConfirmed: true},
	} {
		if _, err := managedConfig(p, bad); err == nil {
			t.Fatal("unsafe request accepted")
		}
	}
}
