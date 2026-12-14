package webui

import (
	"bytes"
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
