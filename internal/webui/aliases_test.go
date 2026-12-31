package webui

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/app"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/history"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/model"
)

func TestAliasEditIdentityAndCollision(t *testing.T) {
	m, a, b := "dev-"+strings.Repeat("a", 24), "dev-"+strings.Repeat("b", 24), "dev-"+strings.Repeat("c", 24)
	book := aliasBook{Version: 1, Revision: strings.Repeat("a", 32)}
	v := aliasView{State: "ready", MasterID: m, Revision: book.Revision, SnapshotRunID: strings.Repeat("b", 32),
		Rows: []aliasRow{{ID: a, Model: "FRITZ!Repeater 6000", Present: true, CanEdit: true},
			{ID: b, Model: "FRITZ!Repeater 6000", Present: true, CanEdit: true}}}
	req := aliasEdit{Confirmed: true, MasterID: m, DeviceID: a, Revision: v.Revision, SnapshotRunID: v.SnapshotRunID, Alias: "AP Test A"}
	next, err := editAliases(book, v, req)
	if err != nil || len(next.Entries) != 1 || next.Entries[0].DeviceID != a || next.Revision == book.Revision || len(book.Entries) != 0 {
		t.Fatalf("assignment invalid: %v", err)
	}
	if _, err := editAliases(next, v, req); err == nil {
		t.Fatal("stale revision accepted")
	}
	v.Revision, req.Revision, req.DeviceID, req.Alias = next.Revision, next.Revision, b, "ap  test a"
	if _, err := editAliases(next, v, req); err == nil {
		t.Fatal("case/space alias collision")
	}
	req.DeviceID, req.Alias = a, "AP Renamed"
	renamed, err := editAliases(next, v, req)
	if err != nil || renamed.Entries[0].DeviceID != a || renamed.Entries[0].MasterID != m || next.Entries[0].Alias != "AP Test A" {
		t.Fatal("rename altered identity or original state")
	}
	v.Rows[0].Present = false
	v.Revision, req.Revision = renamed.Revision, renamed.Revision
	if _, err := editAliases(renamed, v, req); err == nil {
		t.Fatal("absent hardware reassignment")
	}
	req.Alias = ""
	cleared, err := editAliases(renamed, v, req)
	if err != nil || len(cleared.Entries) != 0 {
		t.Fatal("explicit removal of absent alias failed")
	}
}

func TestAliasStoreProtectedRoundTrip(t *testing.T) {
	p := &testProtector{protect: func(b []byte) ([]byte, error) { return append([]byte("sealed:"), b...), nil },
		open: func(b []byte) ([]byte, error) { return bytes.Clone(bytes.TrimPrefix(b, []byte("sealed:"))), nil }}
	store := &profileStore{path: filepath.Join(t.TempDir(), "aliases.dpapi"), protector: p}
	book, err := loadAliases(store)
	if err != nil || !validAliasBook(book) {
		t.Fatal("empty store failed")
	}
	id := "dev-" + strings.Repeat("a", 24)
	book.Entries = []aliasRecord{{MasterID: id, DeviceID: id, Model: "FRITZ!Box 5690 Pro", Alias: "Fixture Master"}}
	if err := saveAliases(store, book); err != nil {
		t.Fatal(err)
	}
	loaded, err := loadAliases(store)
	if err != nil || !reflect.DeepEqual(loaded, book) {
		t.Fatal("alias persistence mismatch")
	}
	if err := os.WriteFile(store.path, []byte("corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadAliases(store); err == nil {
		t.Fatal("corrupt store accepted")
	}
}

func TestAliasObservationAndHistoryIsolation(t *testing.T) {
	h := history.Open(t.TempDir())
	defer h.Close()
	s := &Server{host: "127.0.0.1:12345", token: "test-token"}
	s.SetHistory(h)
	r := normalizedFixture()
	m := r.Devices[0].ID
	r.Devices[0].Model = "FRITZ!Box 5690 Pro"
	a := "dev-" + strings.Repeat("c", 24)
	b := "dev-" + strings.Repeat("d", 24)
	for _, id := range []string{a, b} {
		r.Devices = append(r.Devices, model.Device{ID: id, Model: "FRITZ!Repeater 6000", Role: "slave", ParentID: m})
	}
	r.TargetScope.MeshMembers = 3
	s.recordTelemetry("rev", r)
	s.observeAliasesLocked("rev", app.Result{Report: r, Identities: []discovery.DeviceIdentity{
		{ID: m, Model: "FRITZ!Box 5690 Pro"},
		{ID: a, Model: "FRITZ!Repeater 6000", Name: "Same Name", NameSource: "device_name"},
		{ID: b, Model: "FRITZ!Repeater 6000", Name: "Same Name", NameSource: "device_name"},
	}})
	s.aliasState = "ready"
	s.aliasBook = aliasBook{Version: 1, Revision: strings.Repeat("a", 32)}
	v := s.aliasViewLocked()
	if len(v.Rows) != 3 || v.MasterID != m || v.Rows[1].Name != "" || v.Rows[1].Evidence != "name_collision" || !v.Rows[1].CanEdit {
		t.Fatalf("unexpected identity view: %+v", v)
	}
	before, _ := json.Marshal(s.state.normalized)
	next, err := editAliases(s.aliasBook, v, aliasEdit{Confirmed: true, MasterID: m, DeviceID: a, Revision: v.Revision, SnapshotRunID: v.SnapshotRunID, Alias: "Fixture A"})
	if err != nil {
		t.Fatal(err)
	}
	s.aliasBook = next
	after, _ := json.Marshal(s.state.normalized)
	if !bytes.Equal(before, after) || s.previousTelemetryRevision != "rev" || h.Status().Records != 1 || s.aliasViewLocked().Rows[1].Name != "Fixture A" {
		t.Fatal("alias mutation affected telemetry or did not resolve")
	}
	raw, err := h.ExportRecent()
	if err != nil || bytes.Contains(raw, []byte("Fixture A")) || bytes.Contains(raw, []byte("Same Name")) {
		t.Fatal("alias leaked into history")
	}
	delete(s.aliasObservation.Devices, a)
	if row := s.aliasViewLocked().Rows[1]; row.Name != "" || row.CanEdit {
		t.Fatal("unverified current identity reused")
	}
	s.aliasObservation = aliasObservation{}
	if row := s.aliasViewLocked().Rows[1]; row.Name != "Fixture A" || row.CanEdit || row.Evidence != "historical" {
		t.Fatal("historic alias not explicitly distinguished")
	}
	req := httptest.NewRequest("POST", "http://127.0.0.1:12345/api/aliases/edit", strings.NewReader("{}"))
	req.RemoteAddr = "127.0.0.1:12346"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://127.0.0.1:12345")
	w := httptest.NewRecorder()
	s.ServeHTTP(w, req)
	if w.Code != 403 {
		t.Fatal("alias API token boundary bypassed")
	}
}

func TestAliasNativeProtection(t *testing.T) {
	store := &profileStore{path: filepath.Join(t.TempDir(), "aliases.dpapi"), protector: nativeCredentialProtector()}
	m := "dev-" + strings.Repeat("a", 24)
	book := aliasBook{Version: 1, Revision: strings.Repeat("b", 32), Entries: []aliasRecord{
		{MasterID: m, DeviceID: m, Model: "FRITZ!Box 5690 Pro", Alias: "Fixture Native Alias"},
	}}
	err := saveAliases(store, book)
	if runtime.GOOS != "windows" {
		if err == nil {
			t.Fatal("plaintext fallback")
		}
		if _, err := os.Stat(store.path); !os.IsNotExist(err) {
			t.Fatal("unexpected file")
		}
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(store.path)
	if err != nil || bytes.Contains(raw, []byte("Fixture Native Alias")) {
		t.Fatal("plaintext alias")
	}
	loaded, err := loadAliases(store)
	if err != nil || !reflect.DeepEqual(loaded, book) {
		t.Fatal("native alias round trip failed")
	}
}

func TestAliasAPIConfirmedEditAndRestart(t *testing.T) {
	dir := t.TempDir()
	h := history.Open(filepath.Join(dir, "history"))
	defer h.Close()
	p := &testProtector{protect: func(b []byte) ([]byte, error) { return bytes.Clone(b), nil },
		open: func(b []byte) ([]byte, error) { return bytes.Clone(b), nil }}
	s := &Server{host: "127.0.0.1:12345", token: "test-token", profile: profileStoreAt(dir, 1, p)}
	s.SetHistory(h)
	profile, err := adoptLegacy(app.Config{Confirmed: true, Targets: []app.Target{{Endpoint: "https://10.123.0.1:49443"}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := saveManaged(s.managedStore(), profile); err != nil {
		t.Fatal(err)
	}
	r := normalizedFixture()
	r.Devices[0].Model = "FRITZ!Box 5690 Pro"
	m := r.Devices[0].ID
	s.recordTelemetry(profile.Revision, r)
	s.observeAliasesLocked(profile.Revision, app.Result{Report: r, Identities: []discovery.DeviceIdentity{
		{ID: m, Model: "FRITZ!Box 5690 Pro", Name: "Fixture Reported", NameSource: "device_friendly_name"},
	}})
	v := s.aliasViewLocked()
	if len(v.Rows) != 1 || !v.Rows[0].CanEdit || v.Rows[0].Name != "Fixture Reported" {
		t.Fatalf("no edit-ready device: %+v", v)
	}
	req := aliasEdit{Confirmed: true, MasterID: m, DeviceID: m, Revision: v.Revision, SnapshotRunID: v.SnapshotRunID, Alias: "Fixture Local"}
	post := func(req aliasEdit, token, origin string) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(req)
		r := httptest.NewRequest("POST", "http://127.0.0.1:12345/api/aliases/edit", bytes.NewReader(raw))
		r.RemoteAddr = "127.0.0.1:12346"
		r.Header.Set("X-FMHC-Token", token)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", origin)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}
	origin := "http://127.0.0.1:12345"
	if post(req, "", origin).Code != 403 || post(req, s.token, "http://127.0.0.1:9999").Code != 403 {
		t.Fatal("local authorization boundary bypass")
	}
	req.Confirmed = false
	if post(req, s.token, origin).Code != 409 {
		t.Fatal("confirmation gate bypass")
	}
	req.Confirmed = true
	w := post(req, s.token, origin)
	var got aliasView
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &got) != nil || len(got.Rows) != 1 || got.Rows[0].Name != "Fixture Local" {
		t.Fatalf("save failed: %d %s", w.Code, w.Body.String())
	}
	if post(req, s.token, origin).Code != 409 {
		t.Fatal("stale edit accepted")
	}
	storedProfile, err := loadManaged(s.managedStore())
	if err != nil || storedProfile.Revision != profile.Revision || h.Status().Records != 1 {
		t.Fatal("profile or history altered by alias save")
	}
	restarted := &Server{profile: profileStoreAt(dir, 1, p)}
	restarted.SetHistory(h)
	reloaded := restarted.aliasViewLocked()
	if len(reloaded.Rows) != 1 || reloaded.Rows[0].Name != "Fixture Local" || !reloaded.Rows[0].CanEdit || reloaded.Rows[0].Evidence != "historical" || reloaded.Rows[0].ReportedName != "Fixture Reported" || !reloaded.Rows[0].Historical {
		t.Fatalf("restart did not restore historical alias: %+v", reloaded)
	}
	// Edit after restart without a new observation, and preserve the profile/history.
	restarted.host, restarted.token = s.host, s.token
	s = restarted
	req.Revision, req.SnapshotRunID, req.Alias = reloaded.Revision, reloaded.SnapshotRunID, "Fixture Offline"
	w = post(req, s.token, origin)
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &got) != nil || got.Rows[0].Name != "Fixture Offline" || h.Status().Records != 1 {
		t.Fatalf("offline edit failed: %d %s", w.Code, w.Body.String())
	}
	// Changing the managed profile must invalidate offline edit authority.
	profile.Revision, err = newManagedID()
	if err != nil || saveManaged(s.managedStore(), profile) != nil {
		t.Fatal("profile change fixture failed")
	}
	req.Revision = got.Revision
	if post(req, s.token, origin).Code != 409 || s.aliasViewLocked().Rows[0].CanEdit {
		t.Fatal("offline edit permitted across profile revision change")
	}
}

func TestAliasRejectsReportedNameCollision(t *testing.T) {
	m, a, b := "dev-"+strings.Repeat("a", 24), "dev-"+strings.Repeat("b", 24), "dev-"+strings.Repeat("c", 24)
	book := aliasBook{Version: 1, Revision: strings.Repeat("a", 32)}
	v := aliasView{State: "ready", MasterID: m, Revision: book.Revision, SnapshotRunID: strings.Repeat("b", 32),
		Rows: []aliasRow{{ID: a, Model: "FRITZ!Repeater 6000", Present: true, CanEdit: true},
			{ID: b, Model: "FRITZ!Repeater 6000", Present: true, CanEdit: true, ReportedName: "Fixture Other"}}}
	req := aliasEdit{Confirmed: true, MasterID: m, DeviceID: a, Revision: v.Revision, SnapshotRunID: v.SnapshotRunID, Alias: "fixture  other"}
	next, err := editAliases(book, v, req)
	if err == nil || err.Error() != "alias_name_collision" || !reflect.DeepEqual(next, book) {
		t.Fatal("reported name collision accepted or state mutated")
	}
}

func TestAliasHistoricalNamesAndConflictEvidence(t *testing.T) {
	dir := t.TempDir()
	h := history.Open(filepath.Join(dir, "history"))
	defer h.Close()
	p := &testProtector{protect: func(b []byte) ([]byte, error) { return bytes.Clone(b), nil },
		open: func(b []byte) ([]byte, error) { return bytes.Clone(b), nil }}
	s := &Server{profile: profileStoreAt(dir, 1, p)}
	s.SetHistory(h)
	profile, err := adoptLegacy(app.Config{Confirmed: true, Targets: []app.Target{{Endpoint: "https://10.123.0.1:49443"}}})
	if err != nil || saveManaged(s.managedStore(), profile) != nil {
		t.Fatal("profile fixture failed")
	}
	r := normalizedFixture()
	m := r.Devices[0].ID
	r.Devices[0].Model = "FRITZ!Box 5690 Pro"
	a := "dev-" + strings.Repeat("c", 24)
	r.Devices = append(r.Devices, model.Device{ID: a, Model: "FRITZ!Repeater 6000", Role: "slave", ParentID: m})
	r.TargetScope.MeshMembers = 2
	s.recordTelemetry(profile.Revision, r)
	s.observeAliasesLocked(profile.Revision, app.Result{Report: r, Identities: []discovery.DeviceIdentity{
		{ID: m, Model: "FRITZ!Box 5690 Pro", Name: "Fixture Master", NameSource: "device_name"},
		{ID: a, Model: "FRITZ!Repeater 6000", Name: "Fixture AP", NameSource: "device_friendly_name"},
	}})
	restarted := &Server{profile: profileStoreAt(dir, 1, p)}
	restarted.SetHistory(h)
	v := restarted.aliasViewLocked()
	if len(v.Rows) != 2 || v.Rows[1].Name != "Fixture AP" || v.Rows[1].ReportedAt == nil || !v.Rows[1].Historical || !v.Rows[1].CanEdit {
		t.Fatalf("historical names lost or not editable: %+v", v)
	}
	req := aliasEdit{Confirmed: true, MasterID: m, DeviceID: m, Revision: v.Revision, SnapshotRunID: v.SnapshotRunID, Alias: "fixture ap"}
	if _, err := editAliases(restarted.aliasBook, v, req); err == nil || err.Error() != "alias_name_collision" {
		t.Fatal("historical name collision accepted")
	}
	restarted.aliasBook.Entries = []aliasRecord{{MasterID: m, DeviceID: m, Model: "FRITZ!Box 5690 Pro", Alias: "Fixture AP"}}
	v = restarted.aliasViewLocked()
	if !v.Rows[0].Conflict || !v.Rows[1].Conflict || v.Rows[1].ReportedName != "Fixture AP" || v.Rows[0].Alias != "Fixture AP" {
		t.Fatal("existing collision not explicitly represented")
	}
	restarted.state.normalized = s.state.normalized
	restarted.observeAliasesLocked(profile.Revision, app.Result{Report: r, Identities: []discovery.DeviceIdentity{
		{ID: m, Model: "FRITZ!Box 5690 Pro", Name: "Fixture Master", NameSource: "device_name"},
	}})
	again := &Server{profile: profileStoreAt(dir, 1, p)}
	again.SetHistory(h)
	v = again.aliasViewLocked()
	if v.Rows[1].CanEdit || v.Rows[1].Qualified || v.Rows[1].Evidence != "identity_conflict" {
		t.Fatalf("ambiguous current identity regained edit authority after restart: %+v", v)
	}
}

func TestAliasVerifiedInventoryBinding(t *testing.T) {
	dir := t.TempDir()
	h := history.Open(filepath.Join(dir, "history"))
	defer h.Close()
	p := &testProtector{protect: func(b []byte) ([]byte, error) { return bytes.Clone(b), nil },
		open: func(b []byte) ([]byte, error) { return bytes.Clone(b), nil }}
	s := &Server{profile: profileStoreAt(dir, 1, p)}
	s.SetHistory(h)
	profile, err := adoptLegacy(legacyFixture())
	if err != nil || saveManaged(s.managedStore(), profile) != nil {
		t.Fatal("profile fixture failed")
	}
	r := observationFixture(profile)
	r.TargetAttempts[1].IdentityEvidence = "snapshot_address_only"
	if _, state := s.persistObservation(profile.Revision, r); state != "not_verified" || len(s.aliasCache.Bindings) != 0 {
		t.Fatal("unverified binding accepted")
	}
	r = observationFixture(profile)
	if _, state := s.persistObservation(profile.Revision, r); state != "saved" || len(s.aliasCache.Bindings) != len(profile.Devices) {
		t.Fatal("qualified direct inventory binding not saved")
	}
	for i, d := range profile.Devices {
		if s.aliasCache.Bindings[d.ID] != r.TargetAttempts[i].DeviceID {
			t.Fatal("binding does not correspond to verified target")
		}
	}
	restarted := &Server{profile: profileStoreAt(dir, 1, p)}
	restarted.SetHistory(h)
	if !reflect.DeepEqual(restarted.aliasCache, s.aliasCache) {
		t.Fatal("verified binding not persisted")
	}
	// The separate cache must not become alias edit authority without
	// independently qualified mesh identity evidence.
	if len(restarted.aliasCache.Devices) != 0 {
		t.Fatal("inventory discovery promoted unqualified MAC evidence")
	}
}

func TestAliasLiveDuringHistoryValidation(t *testing.T) {
	h := history.BeginOpenContext(context.Background(), t.TempDir())
	defer h.Close()
	s := &Server{}
	s.SetHistory(h)
	r := normalizedFixture()
	r.Devices[0].Model = "FRITZ!Box 5690 Pro"
	master := r.Devices[0].ID
	s.recordTelemetryDeferredHealth("rev", r)
	s.observeAliasesLocked("rev", app.Result{Report: r, Identities: []discovery.DeviceIdentity{{ID: master, Model: r.Devices[0].Model, Name: "Fixture Master", NameSource: "device_name"}}})
	s.refreshHealthLocked(60, r.RunID)
	s.aliasState = "ready"
	v := s.aliasViewLocked()
	if len(v.Rows) == 0 || v.Rows[0].Name != "Fixture Master" || v.Rows[0].CanEdit {
		t.Fatalf("live label/edit gate: %+v", v)
	}
	s.observeAliasesLocked("rev", app.Result{Report: r, Identities: []discovery.DeviceIdentity{
		{ID: master, Model: r.Devices[0].Model, Name: "Fixture Master", NameSource: "device_name"},
		{ID: master, Model: r.Devices[0].Model, Name: "Conflicting Master", NameSource: "device_name"},
	}})
	v = s.aliasViewLocked()
	if len(v.Rows) == 0 || v.Rows[0].Name != "" || v.Rows[0].CanEdit || v.Rows[0].Qualified {
		t.Fatalf("ambiguous current identity promoted: %+v", v)
	}

}
