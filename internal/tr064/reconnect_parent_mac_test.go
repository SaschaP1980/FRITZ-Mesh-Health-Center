package tr064

import (
	"context"
	"encoding/json"
	"net/netip"
	"strings"
	"testing"
)

func TestReconnectParentMultiMAC(t *testing.T) {
	const primary = "02:aa:bb:cc:dd:ee"
	const alternate = "02:aa:bb:cc:dd:11"
	ap := netip.MustParseAddr("10.123.0.2")
	canonical := func(mac string) bool { return mac == primary }
	for _, tc := range []struct {
		name, reason string
		change       func(*ReconnectProof, reconnectObject, reconnectObject, reconnectObject, reconnectObject)
		conflicts    int
		countKey     string
		count        int
	}{
		{"canonical", "", nil, 0, "host_primary_mac_matches_seen", 1},
		{"interface", "", func(_ *ReconnectProof, h, _, _, _ reconnectObject) { h["mac"] = alternate }, 0, "host_interface_mac_matches_seen", 1},
		{"ip_only", "parent_identity_mismatch", func(_ *ReconnectProof, h, _, _, _ reconnectObject) { h["mac"] = "02:aa:bb:cc:dd:ff" }, 0, "host_unmatched_mac_seen", 1},
		{"missing", "parent_identity_mismatch", func(_ *ReconnectProof, h, _, _, _ reconnectObject) { delete(h, "mac") }, 0, "host_missing_mac_seen", 1},
		{"invalid", "parent_identity_mismatch", func(_ *ReconnectProof, h, _, _, _ reconnectObject) { h["mac"] = "not-a-mac" }, 0, "host_invalid_mac_seen", 1},
		{"maclist_not_proof", "parent_identity_mismatch", func(_ *ReconnectProof, h, _, _, _ reconnectObject) {
			h["mac"], h["maclist"] = "02:aa:bb:cc:dd:ff", []any{primary, alternate}
		}, 0, "host_maclist_matches_seen", 1},
		{"foreign_owner", "parent_mesh_mac_conflict", nil, 1, "mesh_mac_conflicts", 1},
		{"unqualified_set", "parent_mesh_mac_set_unqualified", nil, -1, "", 0},
		{"other_host_mac", "parent_host_ambiguous", func(p *ReconnectProof, _, _, _, _ reconnectObject) {
			p.hosts = append(p.hosts, reconnectObject{"UID": "landevice3", "mac": alternate, "ip": "10.123.0.2", "active": "1"})
		}, 0, "host_candidates_seen", 2},
		{"other_host_maclist", "parent_maclist_conflict", func(p *ReconnectProof, _, _, _, _ reconnectObject) {
			p.hosts = append(p.hosts, reconnectObject{"UID": "landevice3", "maclist": []any{alternate}, "ip": "10.123.0.3"})
		}, 0, "host_maclist_matches_seen", 1},
		{"oversized_competing_maclist", "parent_maclist_conflict", func(p *ReconnectProof, _, _, _, _ reconnectObject) {
			values := make([]any, 513)
			for i := range values {
				values[i] = "invalid"
			}
			values[512] = alternate
			p.hosts = append(p.hosts, reconnectObject{"UID": "landevice3", "maclist": values, "ip": "10.123.0.3"})
		}, 0, "host_maclist_invalid_seen", 1},
		{"mixed_competing_maclist", "parent_maclist_conflict", func(p *ReconnectProof, _, _, _, _ reconnectObject) {
			p.hosts = append(p.hosts, reconnectObject{"UID": "landevice3", "maclist": []any{123, alternate}, "ip": "10.123.0.3"})
		}, 0, "host_maclist_invalid_seen", 1},
		{"interface_wrong_ip", "parent_identity_mismatch", func(_ *ReconnectProof, h, _, _, _ reconnectObject) {
			h["mac"], h["ip"] = alternate, "10.123.0.3"
		}, 0, "host_ip_matches_seen", 0},
		{"interface_inactive", "parent_host_inactive", func(_ *ReconnectProof, h, _, _, _ reconnectObject) {
			h["mac"], h["active"] = alternate, "0"
		}, 0, "host_active_seen", 0},
		{"interface_wrong_link", "parent_remote_uid_mismatch", func(_ *ReconnectProof, h, l, _, _ reconnectObject) {
			h["mac"], l["remote_dev_mesh_uid"] = alternate, "PrivateWrongUID"
		}, 0, "host_interface_mac_matches_seen", 1},
		{"interface_wrong_path", "parent_topology_parent_uid_mismatch", func(_ *ReconnectProof, h, _, self, _ reconnectObject) {
			h["mac"], self["parentuid"] = alternate, "landevice3"
		}, 0, "host_interface_mac_matches_seen", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, host, link, self, peer := parentTraceFixture()
			if tc.change != nil {
				tc.change(p, host, link, self, peer)
			}
			checker, ok := any(p).(interface {
				VerifyParentMACsTraced(context.Context, netip.Addr, map[string]bool, int, func(string) bool) bool
			})
			if !ok {
				t.Fatal("CP9 multi-MAC parent gate unavailable")
			}
			for _, scope := range []string{"ap", "master_recheck"} {
				trace := &ReconnectTrace{}
				ctx := WithReconnectTrace(context.Background(), trace, scope)
				macs := map[string]bool{primary: true, alternate: true}
				if tc.conflicts != 0 {
					macs = nil
				}
				if checker.VerifyParentMACsTraced(ctx, ap, macs, tc.conflicts, canonical) != (tc.reason == "") || len(trace.Steps) != 1 || trace.Steps[0].Reason != tc.reason {
					t.Fatalf("wrong multi-MAC verdict or trace: %+v", trace.Steps)
				}
				raw, err := json.Marshal(trace)
				if err != nil {
					t.Fatal(err)
				}
				for _, secret := range []string{"02:aa", "10.123.", "Private", "landevice", "not-a-mac"} {
					if strings.Contains(string(raw), secret) {
						t.Fatal("private evidence leaked")
					}
				}
				var decoded struct {
					Steps []struct {
						Counts map[string]int `json:"parent_counts"`
					} `json:"steps"`
				}
				if json.Unmarshal(raw, &decoded) != nil {
					t.Fatal("trace decode failed")
				}
				if tc.countKey != "" {
					if n, ok := decoded.Steps[0].Counts[tc.countKey]; !ok || n != tc.count {
						t.Fatal("unexpected observed count")
					}
				}
			}
		})
	}
}
