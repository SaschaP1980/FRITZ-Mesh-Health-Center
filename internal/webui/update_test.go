package webui

import (
	"encoding/json"
	"runtime"
	"strings"
	"testing"
)

func TestUpdateCheckAuditRedaction(t *testing.T) {
	if updateCheckAuditReason("update_channel_http_404") != "update_channel_http_404" ||
		updateCheckAuditReason("https://private.example/path?secret=secret") != "update_check_failed" {
		t.Fatal("update audit did not redact arbitrary details")
	}
}

func TestUpdateHTTPBoundary(t *testing.T) {
	s, _ := authFixture(t)
	defer s.Stop()
	c, token := loginFixture(t, s, samplePassword)
	if w := authRequest(s, "GET", "/api/update/history", "", nil, ""); w.Code != 401 {
		t.Fatalf("anonymous update history: %d", w.Code)
	}
	for _, path := range []string{"/api/update/check", "/api/update/execute", "/api/update/verify", "/api/update/install", "/api/update/archive"} {
		body := `{"branch":"work/FMHC-99"}`
		if w := authRequest(s, "POST", path, body, nil, ""); w.Code != 401 {
			t.Fatalf("anonymous %s: %d", path, w.Code)
		}
		if w := authRequest(s, "POST", path, body, c, "bad-token"); w.Code != 403 {
			t.Fatalf("CSRF %s: %d", path, w.Code)
		}
	}
	if w := authRequest(s, "GET", "/api/update/check?branch=work%2FFMHC-99", "", c, token); w.Code != 403 {
		t.Fatalf("query accepted: %d", w.Code)
	}
	if runtime.GOARCH != "mips" {
		if w := authRequest(s, "POST", "/api/update/check", `{"branch":"work/FMHC-99"}`, c, token); w.Code != 409 || !strings.Contains(w.Body.String(), "update_unsupported_platform") {
			t.Fatalf("branch POST not routed: %d %s", w.Code, w.Body)
		}
	}
	if w := authRequest(s, "POST", "/api/update/verify", `{"confirmed":false}`, c, token); w.Code != 400 {
		t.Fatalf("unconfirmed %d", w.Code)
	}
	if w := authRequest(s, "POST", "/api/update/verify", `{"confirmed":true,"branch":"work/FMHC-99","sha256":"fake","archive_commit":"fake","url":"https://example.test"}`, c, token); w.Code != 400 {
		t.Fatalf("arbitrary URL %d", w.Code)
	}
	if w := authRequest(s, "POST", "/api/update/verify", `{"confirmed":true,"sha256":"fake","archive_commit":"fake"}`, c, token); w.Code != 409 {
		t.Fatalf("unguarded storage %d", w.Code)
	}
}

func TestUpdateProgressAuthenticated(t *testing.T) {
	s, _ := authFixture(t)
	defer s.Stop()
	c, token := loginFixture(t, s, samplePassword)
	const path = "/api/update/progress"
	if w := authRequest(s, "GET", path, "", nil, ""); w.Code != 401 {
		t.Fatalf("anonymous progress: %d", w.Code)
	}
	if w := authRequest(s, "GET", path, "", c, "bad-token"); w.Code != 403 {
		t.Fatalf("CSRF progress: %d", w.Code)
	}
	s.setUpdateProgress(updateProgress{Phase: "downloading", Bytes: 5, Total: 9})
	w := authRequest(s, "GET", path, "", c, token)
	var got updateProgress
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &got) != nil || got.Phase != "downloading" || got.Bytes != 5 || got.Total != 9 {
		t.Fatalf("progress response: %d %s", w.Code, w.Body.String())
	}
}

func TestUpdateInstallExplicitConfirmation(t *testing.T) {
	s, _ := authFixture(t)
	defer s.Stop()
	c, token := loginFixture(t, s, samplePassword)
	for _, path := range []string{"/api/update/install", "/api/update/archive"} {
		if w := authRequest(s, "POST", path, `{"confirmed":false,"job_id":"fake"}`, c, token); w.Code != 400 {
			t.Fatalf("unconfirmed %s: %d", path, w.Code)
		}
		if w := authRequest(s, "POST", path, `{"confirmed":true,"job_id":"fake","command":"reboot"}`, c, token); w.Code != 400 {
			t.Fatalf("arbitrary command %s: %d", path, w.Code)
		}
		if w := authRequest(s, "POST", path, `{"confirmed":true,"job_id":"fake"}`, c, token); w.Code != 409 {
			t.Fatalf("unsupported platform %s: %d", path, w.Code)
		}
	}
	if w := authRequest(s, "GET", "/api/update/status", "", nil, ""); w.Code != 401 {
		t.Fatal(w.Code)
	}
}

func TestSimpleUpdaterBoundary(t *testing.T) {
	s, _ := authFixture(t)
	defer s.Stop()
	c, token := loginFixture(t, s, samplePassword)
	if w := authRequest(s, "GET", "/api/update/branches", "", nil, ""); w.Code != 401 {
		t.Fatal(w.Code)
	}
	for _, body := range []string{`{"confirmed":false}`, `{"confirmed":true,"branch":"main","sha256":"x","archive_commit":"x","url":"https://example.test"}`} {
		if w := authRequest(s, "POST", "/api/update/execute", body, c, token); w.Code != 400 {
			t.Fatal(w.Code)
		}
	}
	if runtime.GOARCH != "mips" {
		if w := authRequest(s, "POST", "/api/update/execute", `{"confirmed":true,"branch":"main","sha256":"x","archive_commit":"x"}`, c, token); w.Code != 409 {
			t.Fatal(w.Code)
		}
	}
}

func TestUpdateHistoryPersistsSelectedBranch(t *testing.T) {
	store := testProfile(t)
	entries := []updateHistoryEntry{{Action: "check", Result: "current", Channel: "development"}, {Action: "check", Result: "available", Branch: auditBranch("work/FMHC-99"), Version: "0.10.8", Checkpoint: 1}, {Action: "check", Result: "no_packages", Branch: auditBranch("main"), Reason: "update_no_versions"}}
	raw, e := json.Marshal(entries)
	if e != nil {
		t.Fatal(e)
	}
	if e = store.writeProtected(raw); e != nil {
		t.Fatal(e)
	}
	got, e := readUpdateHistory(store)
	if e != nil || len(got) != 3 {
		t.Fatal(got, e)
	}
	if got[0].Branch != "" || got[0].Channel != "development" || got[1].Branch != "work/FMHC-99" || got[1].Checkpoint != 1 || got[2].Branch != "main" || auditBranch("https://private.example/path?secret=secret") != "" {
		t.Fatal(got)
	}
}
