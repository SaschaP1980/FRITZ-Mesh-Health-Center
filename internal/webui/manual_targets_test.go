package webui

import (
	"strings"
	"testing"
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
