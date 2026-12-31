package webui

import (
	"context"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/app"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
)

func TestReconnectDismissalPersistence(t *testing.T) {
	s, p, h := monitorFixture(t, func(context.Context, app.Config, func(app.Progress)) app.Result {
		t.Error("presentation must not invoke device runner")
		return app.Result{}
	})
	identity := discovery.WatchIdentity{MasterID: "dev-1123456789abcdef01234567", ClientID: "dev-0123456789abcdef01234567"}
	profile := watchProfile{WatchIdentity: identity, TargetID: p.Devices[0].ID, Name: "Fixture", Purpose: "custom", BandPolicy: "required", APPolicy: "required"}
	id := strings.Repeat("a", 32)
	s.watchState = "ready"
	s.watchBook = watchBook{Version: 1, Revision: strings.Repeat("b", 32), Entries: []watchProfile{profile}}
	entry := reconnectEntry{ID: id, Identity: identity, Target: profile.TargetID, At: time.Now().UTC(), State: "verified", Result: app.ReconnectResult{
		State: "reconnect_loss_return_observed", Attempted: true, HTTPStatus: 200, Loss: true, Return: true, SettingsUnchanged: true, AfterAP: identity.MasterID, AfterBand: "5 GHz",
	}}
	if !s.saveReconnectLocked(reconnectBook{Version: 1, Entries: []reconnectEntry{entry}}) {
		t.Fatal("fixture save")
	}
	before, err := os.ReadFile(s.reconnectStore().path)
	if err != nil {
		t.Fatal(err)
	}
	audit := s.reconnectAuditReasonLocked(time.Now().UTC(), identity)
	path := "/api/clients/reconnect/dismiss"
	body := func(op string, who discovery.WatchIdentity, target string) string {
		b, _ := json.Marshal(map[string]any{"operation_id": op, "identity": who, "target_id": target})
		return string(b)
	}
	request := body(id, identity, profile.TargetID)
	if monitorRequestFixture(s, "POST", path, request, "wrong", "http://127.0.0.1:12345", "").Code != 403 ||
		monitorRequestFixture(s, "POST", path, request, s.token, "http://other", "").Code != 403 {
		t.Fatal("local authentication gate")
	}
	if monitorPost(s, path, body(strings.Repeat("c", 32), identity, profile.TargetID)).Code != 409 ||
		monitorPost(s, path, body(id, identity, strings.Repeat("c", 32))).Code != 409 {
		t.Fatal("stale or foreign operation accepted")
	}
	if monitorPost(s, path, request).Code != 200 || monitorPost(s, path, request).Code != 200 {
		t.Fatal("CP11 persistent dismissal unavailable")
	}
	check := func(server *Server, hidden bool) {
		t.Helper()
		view := server.watchViewLocked()
		raw, _ := json.Marshal(view.Rows[0])
		var row struct {
			Dismissed bool          `json:"reconnect_dismissed"`
			Reconnect reconnectView `json:"reconnect"`
		}
		if json.Unmarshal(raw, &row) != nil || row.Dismissed != hidden || row.Reconnect.OperationID != id || !reflect.DeepEqual(row.Reconnect.Result, &entry.Result) {
			t.Fatal("dismissal or evidence projection mismatch")
		}
	}
	check(s, true)
	after, err := os.ReadFile(s.reconnectStore().path)
	if err != nil || string(before) != string(after) || audit != s.reconnectAuditReasonLocked(time.Now().UTC(), identity) {
		t.Fatal("audit or safety changed")
	}
	restart, err := New("127.0.0.1:23456", s.run, nil)
	if err != nil {
		t.Fatal(err)
	}
	restart.profile = s.profile
	restart.SetHistory(h)
	restart.watchState, restart.watchBook = s.watchState, s.watchBook
	check(restart, true)
	s.reconnectLast = reconnectView{Identity: identity, Target: profile.TargetID, OperationID: id, Stage: "uncertain", Result: &entry.Result}
	check(s, false)
	if monitorPost(s, path, request).Code != 409 {
		t.Fatal("uncertain hidden")
	}
	s.reconnectLast.Stage = "reserved"
	if monitorPost(s, path, request).Code != 409 {
		t.Fatal("reserved hidden")
	}
	s.reconnectLast.Stage = "verified"
	s.reconnectActive = &reconnectJob{ID: id, Profile: profile}
	if monitorPost(s, path, request).Code != 409 {
		t.Fatal("active hidden")
	}
	s.reconnectActive = nil
	s.reconnectLast = reconnectView{}
	newID := strings.Repeat("d", 32)
	s.reconnectLast = reconnectView{Identity: identity, Target: profile.TargetID, OperationID: newID, Stage: "preflight_blocked", Result: &app.ReconnectResult{State: "reconnect_station_unqualified"}}
	raw, _ := json.Marshal(s.watchViewLocked().Rows[0])
	if strings.Contains(string(raw), `"reconnect_dismissed":true`) || monitorPost(s, path, request).Code != 409 {
		t.Fatal("new result inherited dismissal")
	}
	if monitorPost(s, path, body(newID, identity, profile.TargetID)).Code != 200 {
		t.Fatal("safe preflight result not dismissible")
	}
	s.reconnectLast.Result.Attempted = true
	if s.watchViewLocked().Rows[0].ReconnectDismissed || monitorPost(s, path, body(newID, identity, profile.TargetID)).Code != 409 {
		t.Fatal("attempted preflight result hidden")
	}
	s.reconnectLast = reconnectView{}
	if err := os.WriteFile(s.reconnectDismissalStore().path, []byte("corrupt presentation"), 0600); err != nil {
		t.Fatal(err)
	}
	s.initReconnectDismissalsLocked()
	check(s, false)
	after, err = os.ReadFile(s.reconnectStore().path)
	if err != nil || string(before) != string(after) || audit != s.reconnectAuditReasonLocked(time.Now().UTC(), identity) {
		t.Fatal("corrupt presentation affected safety")
	}
	if monitorPost(s, path, request).Code != 409 {
		t.Fatal("corrupt preference overwritten")
	}
}

func TestReconnectDismissalHistoricalReturnOnly(t *testing.T) {
	s, p, h := monitorFixture(t, func(context.Context, app.Config, func(app.Progress)) app.Result {
		t.Error("presentation must not invoke device runner")
		return app.Result{}
	})
	identity := discovery.WatchIdentity{MasterID: "dev-1123456789abcdef01234567", ClientID: "dev-0123456789abcdef01234567"}
	profile := watchProfile{WatchIdentity: identity, TargetID: p.Devices[0].ID, Name: "Fixture", Purpose: "custom", BandPolicy: "required", APPolicy: "required"}
	id := strings.Repeat("a", 32)
	s.watchState = "ready"
	s.watchBook = watchBook{Version: 1, Revision: strings.Repeat("b", 32), Entries: []watchProfile{profile}}
	entry := reconnectEntry{ID: id, Identity: identity, Target: profile.TargetID, At: time.Now().UTC(), State: "uncertain", Result: app.ReconnectResult{
		State: "reconnect_loss_return_observed", Attempted: true, HTTPStatus: 200, DispatchState: "accepted", Loss: true, Return: true,
		SettingsState: "unverified", MasterSettingsState: "unchanged", SourceSettingsState: "unverified", AfterAP: identity.MasterID, AfterBand: "5 GHz",
	}}
	if !s.saveReconnectLocked(reconnectBook{Version: 1, Entries: []reconnectEntry{entry}}) {
		t.Fatal("fixture save")
	}
	before, err := os.ReadFile(s.reconnectStore().path)
	if err != nil {
		t.Fatal(err)
	}
	reason := s.reconnectAuditReasonLocked(time.Now().UTC(), identity)
	raw, _ := json.Marshal(map[string]any{"operation_id": id, "identity": identity, "target_id": profile.TargetID})
	if !s.watchViewLocked().Rows[0].ReconnectDismissible || monitorPost(s, "/api/clients/reconnect/dismiss", string(raw)).Code != 200 {
		t.Fatal("historical return with missing settings proof must be acknowledgeable")
	}
	restart, err := New("127.0.0.1:23456", s.run, nil)
	if err != nil {
		t.Fatal(err)
	}
	restart.profile = s.profile
	restart.SetHistory(h)
	restart.watchState, restart.watchBook = s.watchState, s.watchBook
	row := restart.watchViewLocked().Rows[0]
	if !row.ReconnectDismissed || row.Reconnect.Stage != "uncertain" || row.Reconnect.Result.AuditVerified() || !reflect.DeepEqual(row.Reconnect.Result, &entry.Result) {
		t.Fatal("historical audit changed or dismissal lost")
	}
	after, err := os.ReadFile(s.reconnectStore().path)
	if err != nil || string(before) != string(after) || reason != restart.reconnectAuditReasonLocked(time.Now().UTC(), identity) {
		t.Fatal("audit or authorization changed")
	}
	for _, mutate := range []func(*app.ReconnectResult){
		func(r *app.ReconnectResult) { r.OtherMissing = true },
		func(r *app.ReconnectResult) { r.Incomplete = true },
		func(r *app.ReconnectResult) { r.IdentityConflict = true },
		func(r *app.ReconnectResult) { r.Return = false },
		func(r *app.ReconnectResult) { r.SettingsState = "changed" },
		func(r *app.ReconnectResult) { r.MasterSettingsState = "changed" },
		func(r *app.ReconnectResult) { r.SourceSettingsState = "changed" },
		func(r *app.ReconnectResult) { r.DispatchState = "rejected" },
	} {
		result := entry.Result
		mutate(&result)
		v := reconnectView{OperationID: id, Stage: "uncertain", Result: &result}
		if reconnectDismissible(v) || restart.reconnectDismissedLocked(v) {
			t.Fatal("actual warning hidden")
		}
	}
}
