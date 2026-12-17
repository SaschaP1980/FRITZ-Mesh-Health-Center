package webui

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/app"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/telemetry"
)

func TestManualTargetsContract(t *testing.T) {
	id := func(c string) string { return "dev-" + strings.Repeat(c, 24) }
	rate, width := 400.0, 80
	target := manualTarget{MasterID: id("a"), LinkID: id("b"), Band: "5 GHz", Peers: [2]string{id("a"), id("c")}, MinRate: &rate, Width: &width}
	if !validManualTarget(target) {
		t.Fatal("valid target rejected")
	}
	b, err := nextManual(manualBook{}, target)
	if err != nil || len(b.Entries) != 1 || !validManualBook(b) {
		t.Fatal("target not stored")
	}
	bad := target
	bad.Band = "2.4 GHz"
	if validManualTarget(bad) {
		t.Fatal("80 MHz accepted for 2.4 GHz")
	}
	bad = target
	bad.Peers = [2]string{id("c"), id("a")}
	if validManualTarget(bad) {
		t.Fatal("noncanonical peer order")
	}
	other := target
	other.LinkID = id("d")
	b, err = nextManual(b, other)
	if err != nil || len(b.Entries) != 2 {
		t.Fatal("different link overwritten")
	}
	target.MinRate, target.Width = nil, nil
	b, err = nextManual(b, target)
	if err != nil || len(b.Entries) != 1 || b.Entries[0].LinkID != other.LinkID {
		t.Fatal("clear removed unrelated link")
	}
}

func TestManualTargetsPersistenceAndScope(t *testing.T) {
	id := func(c string) string { return "dev-" + strings.Repeat(c, 24) }
	a, b, l, ia, ib := id("a"), id("b"), id("c"), id("d"), id("e")
	rate, width := 400.0, 80
	target := manualTarget{MasterID: a, LinkID: l, Band: "5 GHz", Peers: [2]string{a, b}, MinRate: &rate, Width: &width}
	p := &testProtector{protect: func(b []byte) ([]byte, error) { return append([]byte("sealed:"), b...), nil },
		open: func(b []byte) ([]byte, error) { return bytes.Clone(bytes.TrimPrefix(b, []byte("sealed:"))), nil }}
	store := &profileStore{path: filepath.Join(t.TempDir(), "targets.dpapi"), protector: p}
	book, err := loadManual(store)
	if err != nil || len(book.Entries) != 0 {
		t.Fatal("empty target store")
	}
	next, err := nextManual(book, target)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(next)
	if err != nil || store.writeProtected(raw) != nil {
		t.Fatal("protected save failed")
	}
	got, err := loadManual(store)
	if err != nil || got.Revision != next.Revision || len(got.Entries) != 1 || *got.Entries[0].MinRate != rate || *got.Entries[0].Width != width {
		t.Fatal("protected reload failed")
	}
	if err := os.WriteFile(store.path, []byte("corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadManual(store); err == nil {
		t.Fatal("corrupt target store accepted")
	}
	v := dashboardView{State: "ready", MasterID: a, SnapshotRunID: "run", Links: []telemetry.Link{{ID: l, Medium: "WLAN", Endpoints: [2]telemetry.Endpoint{{DeviceID: a, InterfaceID: ia}, {DeviceID: b, InterfaceID: ib}}}},
		Interfaces: []telemetry.Interface{{ID: ia, DeviceID: a, Band: "5 GHz", ChannelContext: "valid"}, {ID: ib, DeviceID: b, Band: "5 GHz", ChannelContext: "valid"}}}
	aliases := aliasView{MasterID: a, SnapshotRunID: "run", Rows: []aliasRow{{ID: a, Qualified: true, Present: true, CanEdit: true}, {ID: b, Qualified: true, Present: true, CanEdit: true}}}
	if !manualMatches(v, aliases, target) {
		t.Fatal("exact scope rejected")
	}
	aliases.Rows[1].Name = "renamed"
	if !manualMatches(v, aliases, target) {
		t.Fatal("alias changed measurement identity")
	}
	aliases.Rows[1].Qualified = false
	if manualMatches(v, aliases, target) {
		t.Fatal("unqualified peer accepted")
	}
	aliases.Rows[1].Qualified = true
	v.Interfaces[1].Band = "2.4 GHz"
	if manualMatches(v, aliases, target) {
		t.Fatal("conflicting band accepted")
	}
}

func TestQ24ManualLiveTransaction(t *testing.T) {
	s, profile, _ := monitorFixture(t, func(context.Context, app.Config, func(app.Progress)) app.Result {
		t.Error("rule edit must not call device")
		return app.Result{}
	})
	id := func(c string) string { return "dev-" + strings.Repeat(c, 24) }
	a, b, l, ia, ib := id("a"), id("b"), id("c"), id("d"), id("e")
	now := time.Now().UTC()
	run, session := strings.Repeat("a", 32), strings.Repeat("b", 32)
	s.mu.Lock()
	s.initManualLocked()
	s.aliasState = "ready"
	s.dashboard = dashboardView{State: "ready", MasterID: a, RunID: run, SnapshotRunID: run, AcquiredAt: &now,
		Devices:    []telemetry.Device{{ID: a, Model: "Master"}, {ID: b, Model: "AP"}},
		Links:      []telemetry.Link{{ID: l, Medium: "WLAN", Endpoints: [2]telemetry.Endpoint{{DeviceID: a, InterfaceID: ia}, {DeviceID: b, InterfaceID: ib}}}},
		Interfaces: []telemetry.Interface{{ID: ia, DeviceID: a, Band: "5 GHz", ChannelContext: "valid"}, {ID: ib, DeviceID: b, Band: "5 GHz", ChannelContext: "valid"}}}
	s.aliasObservation = aliasObservation{RunID: run, MasterID: a, ProfileRevision: profile.Revision, Devices: map[string]discovery.DeviceIdentity{
		a: {ID: a, Model: "Master"}, b: {ID: b, Model: "AP"},
	}}
	s.monitor.status = monitorStatus{Active: true, Phase: "waiting", SessionID: session, ProfileRevision: profile.Revision, LastRunID: run, IntervalSeconds: 60}
	revision := s.manualBook.Revision
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.monitor.status.Active = false
		s.mu.Unlock()
	}()
	rate, width := 400.0, 80
	req := manualEdit{Confirmed: true, Revision: revision, SnapshotRunID: run, Target: manualTarget{
		MasterID: a, LinkID: l, Band: "5 GHz", Peers: [2]string{a, b}, MinRate: &rate, Width: &width,
	}}
	post := func(r manualEdit, want int) manualView {
		t.Helper()
		raw, _ := json.Marshal(r)
		w := monitorPost(s, "/api/manual-targets/edit", string(raw))
		if w.Code != want {
			t.Fatalf("wanted %d got %d: %s", want, w.Code, w.Body.String())
		}
		var v manualView
		if want == 200 && json.Unmarshal(w.Body.Bytes(), &v) != nil {
			t.Fatal("invalid readback")
		}
		return v
	}
	bad := req
	bad.SnapshotRunID = strings.Repeat("c", 32)
	post(bad, 409)
	s.mu.Lock()
	s.monitor.status.Phase = "collecting"
	s.mu.Unlock()
	post(req, 409)
	s.mu.Lock()
	s.monitor.status.Phase = "waiting"
	s.mu.Unlock()
	v := post(req, 200)
	if len(v.Entries) != 1 || v.Entries[0].EffectiveAfter == nil || v.Entries[0].EffectiveAfter.Before(now) || v.Revision == revision {
		t.Fatal("missing rule boundary")
	}
	post(req, 409)
	req.Revision = v.Revision
	again := post(req, 200)
	if again.Revision != v.Revision || !again.Entries[0].EffectiveAfter.Equal(*v.Entries[0].EffectiveAfter) {
		t.Fatal("unchanged rule created new boundary")
	}
	// Atomic pair edit: add a second qualified band; invalid sibling must
	// leave the first saved target and revision untouched.
	l2, ia2, ib2 := id("f"), id("1"), id("2")
	s.mu.Lock()
	s.dashboard.Links = append(s.dashboard.Links, telemetry.Link{ID: l2, Medium: "WLAN", Endpoints: [2]telemetry.Endpoint{{DeviceID: a, InterfaceID: ia2}, {DeviceID: b, InterfaceID: ib2}}})
	s.dashboard.Interfaces = append(s.dashboard.Interfaces, telemetry.Interface{ID: ia2, DeviceID: a, Band: "2.4 GHz", ChannelContext: "valid"}, telemetry.Interface{ID: ib2, DeviceID: b, Band: "2.4 GHz", ChannelContext: "valid"})
	s.mu.Unlock()
	changed, sibling := req.Target, req.Target
	newRate, smallWidth := 200.0, 20
	changed.MinRate = &newRate
	sibling.LinkID, sibling.Band, sibling.Width = l2, "2.4 GHz", &smallWidth
	batch := func(targets []manualTarget) int {
		raw, _ := json.Marshal(map[string]any{"confirmed": true, "revision": v.Revision, "snapshot_run_id": run, "targets": targets})
		return monitorPost(s, "/api/manual-targets/edit", string(raw)).Code
	}
	invalid := sibling
	invalid.Width = &width
	if batch([]manualTarget{changed, invalid}) != 400 {
		t.Fatal("Q24 invalid sibling accepted")
	}
	if book, err := loadManual(s.manualStore()); err != nil || book.Revision != v.Revision || *book.Entries[0].MinRate != rate {
		t.Fatal("Q24 partial transaction")
	}
	if batch([]manualTarget{changed, sibling}) != 200 {
		t.Fatal("Q24 atomic pair save rejected")
	}
	if batch([]manualTarget{changed, sibling}) != 409 {
		t.Fatal("Q24 stale batch accepted")
	}
	if m := monitorView(s); !m.Active || m.SessionID != session || m.LastRunID != run || m.Phase != "waiting" {
		t.Fatal("session changed")
	}
	got, err := loadManual(s.manualStore())
	if err != nil || got.Revision == v.Revision || len(got.Entries) != 2 || !got.Entries[0].EffectiveAfter.Equal(*got.Entries[1].EffectiveAfter) {
		t.Fatal("protected readback")
	}
}
