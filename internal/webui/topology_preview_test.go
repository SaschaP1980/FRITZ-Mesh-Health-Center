package webui

import (
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/telemetry"
	"strings"
	"testing"
	"time"
)

func TestTopologyPreviewRejectsUnrootedAndCyclic(t *testing.T) {
	a, b := "dev-"+strings.Repeat("a", 24), "dev-"+strings.Repeat("b", 24)
	v := topologyPreview{Version: 1, MasterID: a, Revision: strings.Repeat("c", 32), RunID: strings.Repeat("d", 32), At: time.Now(), Nodes: []topologyPreviewNode{{ID: a, Name: "Master"}, {ID: b, Parent: a, Name: "AP"}}}
	if !validTopologyPreview(v) {
		t.Fatal("valid root rejected")
	}
	v.Nodes[1].Parent = b
	if validTopologyPreview(v) {
		t.Fatal("cycle accepted")
	}
	v.Nodes[1].Parent = ""
	if validTopologyPreview(v) {
		t.Fatal("unrooted accepted")
	}
}

func TestTopologyPreviewQualifiedSubsetAndBand(t *testing.T) {
	a, b, c := "master", "ap", "unknown"
	snap := telemetry.Snapshot{MasterID: a, Devices: []telemetry.Device{
		{ID: a, Role: "master"}, {ID: b, Role: "slave", ParentID: a, ParentEvidence: "inferred_unique_shortest_path", Uplink: "WLAN"},
		{ID: c, Role: "slave", ParentEvidence: "ambiguous"},
	}, Interfaces: []telemetry.Interface{
		{ID: "a", DeviceID: a, Band: "5 GHz", ChannelContext: "valid"}, {ID: "b", DeviceID: b, Band: "5 GHz", ChannelContext: "valid"},
	}, Links: []telemetry.Link{{Medium: "WLAN", Endpoints: [2]telemetry.Endpoint{{DeviceID: a, InterfaceID: "a"}, {DeviceID: b, InterfaceID: "b"}}}}}
	nodes := topologyPreviewNodes(snap, func(d telemetry.Device) string { return d.ID })
	if len(nodes) != 2 || nodes[0].ID != b || nodes[0].Uplink != "WLAN 5 GHz" {
		t.Fatalf("%+v", nodes)
	}
	snap.Interfaces[1].Band = "2.4 GHz"
	nodes = topologyPreviewNodes(snap, func(d telemetry.Device) string { return d.ID })
	if len(nodes) != 2 || nodes[0].Uplink != "WLAN" {
		t.Fatalf("unqualified band: %+v", nodes)
	}
	snap.Links = nil
	if nodes = topologyPreviewNodes(snap, func(d telemetry.Device) string { return d.ID }); len(nodes) != 1 || nodes[0].ID != a {
		t.Fatalf("missing edge: %+v", nodes)
	}
}
