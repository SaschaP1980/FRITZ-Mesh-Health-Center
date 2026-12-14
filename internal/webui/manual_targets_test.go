package webui

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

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
