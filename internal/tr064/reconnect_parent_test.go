package tr064

import (
	"context"
	"encoding/json"
	"net/netip"
	"strings"
	"testing"
)

func parentTraceFixture() (*ReconnectProof, reconnectObject, reconnectObject, reconnectObject, reconnectObject) {
	parent := reconnectObject{"UID": "landevice2", "mac": "02:aa:bb:cc:dd:ee", "ip": "10.123.0.2", "active": "1", "mesh_UIDs": []any{"PrivateMeshUID"}}
	link := reconnectObject{"is_connected": "1", "media_type": "wlan", "remote_dev_mesh_uid": "PrivateMeshUID"}
	host := reconnectObject{"UID": "landevice1", "link_list": reconnectObject{"entry": link}}
	self := reconnectObject{"UID": "landevice1", "parentuid": "landevice2"}
	peer := reconnectObject{"UID": "landevice2", "ip": "10.123.0.2"}
	path := reconnectObject{"uid": "landevice1", "path": []any{reconnectObject{"device": self}, reconnectObject{"device": peer}}}
	p := &ReconnectProof{remote: true, hostUID: "landevice1", host: host, hosts: []reconnectObject{host, parent}, device: reconnectObject{"topology": reconnectObject{"path": path}}}
	return p, parent, link, self, peer
}

func TestReconnectParentTrace(t *testing.T) {
	ap := netip.MustParseAddr("10.123.0.2")
	matches := func(mac string) bool { return mac == "02:aa:bb:cc:dd:ee" }
	type modify func(*ReconnectProof, reconnectObject, reconnectObject, reconnectObject, reconnectObject)
	for _, tc := range []struct {
		name, reason string
		change       modify
		countKey     string
		count        int
		unreached    string
	}{
		{"pass", "", nil, "topology_peer_seen", 1, ""},
		{"input", "parent_input_unqualified", func(p *ReconnectProof, _, _, _, _ reconnectObject) { p.remote = false }, "", 0, "host_candidates_seen"},
		{"no_host", "parent_host_not_found", func(p *ReconnectProof, _, _, _, _ reconnectObject) { p.hosts = []reconnectObject{p.host} }, "host_candidates_seen", 0, "mesh_uids"},
		{"ambiguous_host", "parent_host_ambiguous", func(p *ReconnectProof, _, _, _, _ reconnectObject) {
			p.hosts = append(p.hosts, reconnectObject{"UID": "landevice3", "mac": "02:aa:bb:cc:dd:ee", "ip": "10.123.0.2", "active": "1"})
		}, "host_candidates_seen", 2, "mesh_uids"},
		{"mac_only", "parent_identity_mismatch", func(_ *ReconnectProof, h, _, _, _ reconnectObject) { h["ip"] = "10.123.0.3" }, "host_ip_matches_seen", 0, "mesh_uids"},
		{"ip_only", "parent_identity_mismatch", func(_ *ReconnectProof, h, _, _, _ reconnectObject) { h["mac"] = "02:aa:bb:cc:dd:ff" }, "host_mac_matches_seen", 0, "mesh_uids"},
		{"inactive", "parent_host_inactive", func(_ *ReconnectProof, h, _, _, _ reconnectObject) { h["active"] = "0" }, "host_active_seen", 0, "mesh_uids"},
		{"mesh_invalid", "parent_mesh_uids_invalid", func(_ *ReconnectProof, h, _, _, _ reconnectObject) { h["mesh_UIDs"] = []any{123} }, "host_candidates_seen", 1, "mesh_uids"},
		{"mesh_empty", "parent_mesh_uids_empty", func(_ *ReconnectProof, h, _, _, _ reconnectObject) { h["mesh_UIDs"] = "" }, "mesh_uids", 0, "link_containers"},
		{"link_list", "parent_link_list_invalid", func(p *ReconnectProof, _, _, _, _ reconnectObject) { p.host["link_list"] = nil }, "mesh_uids", 1, "connected_wlan_seen"},
		{"link_entry", "parent_link_entry_invalid", func(p *ReconnectProof, _, _, _, _ reconnectObject) { p.host["link_list"] = reconnectObject{} }, "link_containers", 1, "topology_self_seen"},
		{"remote_invalid", "parent_remote_uid_invalid", func(_ *ReconnectProof, _, l, _, _ reconnectObject) { l["remote_dev_mesh_uid"] = []any{123} }, "connected_wlan_seen", 1, "topology_self_seen"},
		{"remote_count", "parent_remote_uid_count", func(_ *ReconnectProof, _, l, _, _ reconnectObject) {
			l["remote_dev_mesh_uid"] = []any{"PrivateMeshUID", "PrivateOtherUID"}
		}, "connected_wlan_seen", 1, "topology_self_seen"},
		{"remote_mismatch", "parent_remote_uid_mismatch", func(_ *ReconnectProof, _, l, _, _ reconnectObject) { l["remote_dev_mesh_uid"] = "PrivateOtherUID" }, "connected_wlan_seen", 1, "topology_self_seen"},
		{"remote_conflict", "parent_remote_uid_conflict", func(p *ReconnectProof, _, _, _, _ reconnectObject) {
			p.hosts = append(p.hosts, reconnectObject{"UID": "landevice3", "mesh_UIDs": "PrivateMeshUID"})
		}, "connected_wlan_seen", 1, "topology_self_seen"},
		{"no_connected", "parent_connected_link_count", func(_ *ReconnectProof, _, l, _, _ reconnectObject) { l["is_connected"] = "0" }, "connected_wlan_seen", 0, "topology_self_seen"},
		{"two_connected", "parent_connected_link_count", func(p *ReconnectProof, _, l, _, _ reconnectObject) {
			p.host["link_list"] = reconnectObject{"entry": []any{l, l}}
		}, "connected_wlan_seen", 2, "topology_self_seen"},
		{"path_uid", "parent_topology_path_uid_mismatch", func(p *ReconnectProof, _, _, _, _ reconnectObject) {
			reconnectPath(p.device, "topology.path").(reconnectObject)["uid"] = "landevice3"
		}, "connected_wlan_seen", 1, "topology_self_seen"},
		{"path_shape", "parent_topology_path_shape", func(p *ReconnectProof, _, _, _, _ reconnectObject) {
			reconnectPath(p.device, "topology.path").(reconnectObject)["path"] = nil
		}, "connected_wlan_seen", 1, "topology_self_seen"},
		{"step_shape", "parent_topology_step_shape", func(p *ReconnectProof, _, _, _, _ reconnectObject) {
			reconnectPath(p.device, "topology.path").(reconnectObject)["path"] = []any{reconnectObject{}}
		}, "topology_self_seen", 0, ""},
		{"parent_uid", "parent_topology_parent_uid_mismatch", func(_ *ReconnectProof, _, _, self, _ reconnectObject) { self["parentuid"] = "landevice3" }, "topology_self_seen", 1, ""},
		{"peer_ip", "parent_topology_ap_ip_mismatch", func(_ *ReconnectProof, _, _, _, peer reconnectObject) { peer["ip"] = "10.123.0.3" }, "topology_peer_seen", 1, ""},
		{"no_self", "parent_topology_self_count", func(_ *ReconnectProof, _, _, self, _ reconnectObject) { self["UID"] = "landevice3" }, "topology_self_seen", 0, ""},
		{"no_peer", "parent_topology_peer_count", func(_ *ReconnectProof, _, _, _, peer reconnectObject) { peer["UID"] = "landevice3" }, "topology_peer_seen", 0, ""},
		{"two_self", "parent_topology_self_count", func(p *ReconnectProof, _, _, self, peer reconnectObject) {
			reconnectPath(p.device, "topology.path").(reconnectObject)["path"] = []any{reconnectObject{"device": self}, reconnectObject{"device": self}, reconnectObject{"device": peer}}
		}, "topology_self_seen", 2, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, parent, link, self, peer := parentTraceFixture()
			if tc.change != nil {
				tc.change(p, parent, link, self, peer)
			}
			want := tc.reason == ""
			if p.VerifyParent(ap, matches) != want {
				t.Fatal("original parent safety predicate changed")
			}
			// Interface check allows the regression to fail on CP7 without a compile error.
			traced, ok := any(p).(interface {
				VerifyParentTraced(context.Context, netip.Addr, func(string) bool) bool
			})
			if !ok {
				t.Fatal("CP8 specific parent trace unavailable")
			}
			for _, scope := range []string{"ap", "master_recheck"} {
				trace := &ReconnectTrace{}
				ctx := WithReconnectTrace(context.Background(), trace, scope)
				if traced.VerifyParentTraced(ctx, ap, matches) != want || len(trace.Steps) != 1 {
					t.Fatal("traced parent result or cardinality changed")
				}
				step := trace.Steps[0]
				if step.Scope != scope || step.Step != "parent_correlation" || step.Reason != tc.reason || (step.Outcome == "pass") != want {
					t.Fatalf("wrong parent trace: %+v", step)
				}
				raw, err := json.Marshal(step)
				if err != nil {
					t.Fatal(err)
				}
				for _, secret := range []string{"Private", "landevice", "02:aa", "10.123."} {
					if strings.Contains(string(raw), secret) {
						t.Fatal("private parent evidence leaked")
					}
				}
				var decoded struct {
					Counts map[string]int `json:"parent_counts"`
				}
				if err = json.Unmarshal(raw, &decoded); err != nil {
					t.Fatal(err)
				}
				if tc.countKey != "" {
					if n, ok := decoded.Counts[tc.countKey]; !ok || n != tc.count {
						t.Fatalf("wrong anonymous count %s: %v", tc.countKey, decoded.Counts)
					}
				}
				if tc.unreached != "" {
					if _, ok := decoded.Counts[tc.unreached]; ok {
						t.Fatal("unreached stage represented as measured count")
					}
				}
			}
		})
	}
}
