package discovery

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"
)

func q2Fixture(t *testing.T, raw string, enabled bool) *ExtendedReport {
	t.Helper()
	key := make([]byte, 32)
	at := time.Unix(1800000000, 0).UTC()
	mesh, err := ParseMesh([]byte(raw), key, at)
	if err != nil {
		t.Fatal(err)
	}
	r := NewExtendedReport()
	if enabled {
		r.EnablePeerAudit()
	}
	r.CaptureMesh([]byte(raw), mesh, key, "10.123.0.1", "FRITZ!Box 5690 Pro", at, time.Millisecond)
	return r
}

func TestQ2PeerPrefiltersAndRoleContext(t *testing.T) {
	raw := strings.Replace(extendedFixture, `"uid":"ap","type":"WLAN"`, `"uid":"ap","type":"WLAN","opmode":"AP"`, 1)
	raw = strings.Replace(raw, `"uid":"sta","type":"WLAN"`, `"uid":"sta","type":"WLAN","opmode":"REPEATER"`, 1)
	for _, name := range []string{"remote_mld_alias", "duplicate_concrete", "channel_mismatch", "unstable_identity", "opt_out"} {
		t.Run(name, func(t *testing.T) {
			fixture := raw
			switch name {
			case "remote_mld_alias":
				fixture = strings.Replace(raw, `"node_interfaces":[{"uid":"ap"`, `"node_interfaces":[{"uid":"aggregate","type":"WLAN","mac_address":"02:00:00:00:01:01","opmode":"AP_MLD"},{"uid":"ap"`, 1)
			case "duplicate_concrete":
				fixture = strings.Replace(raw, `"node_interfaces":[{"uid":"ap"`, `"node_interfaces":[{"uid":"duplicate","type":"WLAN","mac_address":"02:00:00:00:01:01","opmode":"AP","current_channel":36,"current_channel_info":{"primary_freq":5180000}},{"uid":"ap"`, 1)
			case "channel_mismatch":
				fixture = strings.Replace(raw, `"primary_freq":5180000,"channel_width":"40 MHz"`, `"primary_freq":5200000,"channel_width":"40 MHz"`, 1)
			}
			r := q2Fixture(t, fixture, name != "opt_out")
			old := q2Fixture(t, fixture, false)
			master := r.BoundDevice("10.123.0.1", "FRITZ!Box 5690 Pro")
			peer := r.BoundDevice("10.123.0.2", "FRITZ!Repeater 6000")
			stable := map[string]bool{master: true, peer: name != "unstable_identity"}
			a, truncated := r.PeerPrefilterAudits(stable)
			if truncated {
				t.Fatal("small fixture truncated")
			}
			if name == "opt_out" {
				if a != nil || len(r.peerAuditInterfaces) != 0 || len(r.peerAuditPrefilters) != 0 {
					t.Fatal("opt-out captured Q2 private inventory")
				}
				return
			}
			if len(a) != 2 || a[0].DeviceID >= a[1].DeviceID {
				t.Fatal("missing or unordered endpoint summaries")
			}
			byID := map[string]PeerPrefilterAudit{}
			for _, row := range a {
				byID[row.DeviceID] = row
			}
			m, p := byID[master], byID[peer]
			matched := r.PeerTargets("10.123.0.1", "FRITZ!Box 5690 Pro", "02:00:00:00:01:01", "36")
			baseline := old.PeerTargets("10.123.0.1", "FRITZ!Box 5690 Pro", "02:00:00:00:01:01", "36")
			if !reflect.DeepEqual(matched, baseline) || !reflect.DeepEqual(r.Fields, old.Fields) {
				t.Fatal("audit changed candidate selection or metric evidence")
			}
			c := r.PeerCorrelation(master, "02:00:00:00:01:01", "36", matched, stable)
			switch name {
			case "remote_mld_alias":
				if m.EligibleCandidates != 1 || p.IdentityRejected != 1 || p.MLDAliasCandidates != 1 || p.EligibleCandidates != 0 ||
					c.ObservedAPMatches != 1 || c.ObservedMLDMatches != 1 || c.ObservedBSSIDMatches != 2 || c.StableMatches != 1 ||
					len(r.PeerTargets("10.123.0.2", "FRITZ!Repeater 6000", "02:00:00:00:01:02", "36")) != 0 {
					t.Fatal("MLD diagnostic widened gate or lost role context")
				}
			case "duplicate_concrete":
				if m.IdentityRejected != 1 || p.IdentityRejected != 1 || m.MLDAliasCandidates != 0 || p.MLDAliasCandidates != 0 || len(matched) != 0 || c.ObservedAPMatches != 2 {
					t.Fatal("concrete ambiguity misclassified")
				}
			case "channel_mismatch":
				if m.ChannelRejected != 1 || p.ChannelRejected != 1 || len(matched) != 0 {
					t.Fatal("channel prefilter lost")
				}
			case "unstable_identity":
				if m.EligibleCandidates != 1 || p.EligibleCandidates != 1 || m.UnstableCandidates != 1 || p.UnstableCandidates != 1 ||
					c.CandidateChannelMatches != 1 || c.StableMatches != 0 {
					t.Fatal("identity prefilter context lost")
				}
			}
			data, err := json.Marshal([]any{a, c, r})
			if err != nil {
				t.Fatal(err)
			}
			for _, secret := range []string{"02:00:00:", "10.123.0.", "private-fixture-alias"} {
				if strings.Contains(string(data), secret) {
					t.Fatal("private audit inventory serialized")
				}
			}
		})
	}
}

func TestQ2AuditBounds(t *testing.T) {
	r := NewExtendedReport()
	r.EnablePeerAudit()
	p := ExtendedPeer{DeviceID: "test"}
	for i := 0; i <= peerAuditMaxCount; i++ {
		r.recordPeerAuditSide(p, "peer_mac_ambiguous", true)
	}
	a, truncated := r.PeerPrefilterAudits(nil)
	if !truncated || len(a) != 1 || a[0].IdentityRejected != peerAuditMaxCount || a[0].MLDAliasCandidates != peerAuditMaxCount {
		t.Fatal("counter cap bypass")
	}
	r = NewExtendedReport()
	r.EnablePeerAudit()
	for i := 0; i <= peerAuditMaxDevices; i++ {
		r.recordPeerAuditSide(ExtendedPeer{DeviceID: Pseudonym(make([]byte, 32), "fixture", string(rune(i+1)))}, "", false)
	}
	a, truncated = r.PeerPrefilterAudits(nil)
	if !truncated || len(a) != 0 {
		t.Fatal("device cap returned arbitrary partial set")
	}
	r.peerAuditInventoryLimited = true
	c := r.PeerCorrelation("test", "", "", nil, nil)
	if !c.Truncated || c.ObservedInterfaces != 0 {
		t.Fatal("missing inventory limit signal")
	}
}

// Explicit schema fields refine the diagnosis only. Even the strongest
// fixture cannot change a remote-MAC rejection into a queryable peer.
func TestQ4MLDAliasContext(t *testing.T) {
	for _, tc := range []struct {
		name, properties string
		secondAggregate  bool
		want             PeerMLDAliasContext
	}{
		{"explicit", `,"mld_mac_address":"02:00:00:00:01:01","link_id":0`, false, PeerMLDAliasContext{AffiliationMatch: 1, LinkIDReported: 1, SingleAggregate: 1, ExplicitSingleWithLinkID: 1}},
		{"different", `,"mld_mac_address":"02:00:00:00:01:99","link_id":3`, false, PeerMLDAliasContext{AffiliationDifferent: 1, LinkIDReported: 1, SingleAggregate: 1}},
		{"missing", "", false, PeerMLDAliasContext{AffiliationMissing: 1, LinkIDMissing: 1, SingleAggregate: 1}},
		{"null", `,"mld_mac_address":null,"link_id":null`, false, PeerMLDAliasContext{AffiliationMissing: 1, LinkIDMissing: 1, SingleAggregate: 1}},
		{"invalid", `,"mld_mac_address":"PRIVATE_Q4","link_id":-1`, false, PeerMLDAliasContext{AffiliationInvalid: 1, LinkIDInvalid: 1, SingleAggregate: 1}},
		{"invalid_types", `,"mld_mac_address":42,"link_id":"0"`, false, PeerMLDAliasContext{AffiliationInvalid: 1, LinkIDInvalid: 1, SingleAggregate: 1}},
		{"multiple", `,"mld_mac_address":"02:00:00:00:01:01","link_id":1`, true, PeerMLDAliasContext{AffiliationMatch: 1, LinkIDReported: 1, MultipleAggregates: 1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			aggregate := `{"uid":"aggregate","type":"WLAN","mac_address":"02:00:00:00:01:01","opmode":"AP_MLD"},`
			if tc.secondAggregate {
				aggregate += `{"uid":"aggregate2","type":"WLAN","mac_address":"02:00:00:00:01:01","opmode":"AP_MLD"},`
			}
			raw := strings.Replace(extendedFixture, `"node_interfaces":[{"uid":"ap"`, `"node_interfaces":[`+aggregate+`{"uid":"ap"`, 1)
			raw = strings.Replace(raw, `"uid":"ap","type":"WLAN"`, `"uid":"ap","type":"WLAN"`+tc.properties, 1)
			r, baseline := q2Fixture(t, raw, true), q2Fixture(t, raw, false)
			master := r.BoundDevice("10.123.0.1", "FRITZ!Box 5690 Pro")
			peer := r.BoundDevice("10.123.0.2", "FRITZ!Repeater 6000")
			a, truncated := r.PeerPrefilterAudits(map[string]bool{master: true, peer: true})
			if truncated || len(a) != 2 || !reflect.DeepEqual(r.peers, baseline.peers) || !reflect.DeepEqual(r.Fields, baseline.Fields) {
				t.Fatal("Q4 changed existing candidate or metric evidence")
			}
			for _, row := range a {
				if row.DeviceID == peer {
					if row.MLDAliasCandidates != 1 || row.IdentityRejected != 1 || row.EligibleCandidates != 0 || !reflect.DeepEqual(row.MLDAliasContext, &tc.want) {
						t.Fatalf("unexpected MLD shape: %+v / %+v", row, row.MLDAliasContext)
					}
				} else if row.MLDAliasContext != nil {
					t.Fatal("context attached to wrong side")
				}
			}
			if len(r.PeerTargets("10.123.0.2", "FRITZ!Repeater 6000", "02:00:00:00:01:02", "36")) != 0 {
				t.Fatal("diagnosis widened remote MAC gate")
			}
			if optOut, _ := baseline.PeerPrefilterAudits(nil); optOut != nil {
				t.Fatal("opt-out exposed Q4 context")
			}
			data, err := json.Marshal(a)
			if err != nil || strings.Contains(string(data), "02:00:00:") || strings.Contains(string(data), "PRIVATE_Q4") {
				t.Fatal("private MLD value exported")
			}
		})
	}
}

func TestQ4MLDAliasContextBound(t *testing.T) {
	r := NewExtendedReport()
	r.EnablePeerAudit()
	p := ExtendedPeer{DeviceID: "test"}
	for i := 0; i <= peerAuditMaxCount; i++ {
		r.recordPeerAuditSide(p, "peer_mac_ambiguous", true)
		r.recordPeerMLDAliasContext(p, peerMLDShape{affiliation: "match", link: "reported"}, 1)
	}
	a, truncated := r.PeerPrefilterAudits(nil)
	if !truncated || len(a) != 1 || a[0].MLDAliasCandidates != peerAuditMaxCount ||
		a[0].MLDAliasContext == nil || a[0].MLDAliasContext.AffiliationMatch != peerAuditMaxCount ||
		a[0].MLDAliasContext.LinkIDReported != peerAuditMaxCount || a[0].MLDAliasContext.ExplicitSingleWithLinkID != peerAuditMaxCount {
		t.Fatal("Q4 partition exceeded Q2 count cap")
	}
}
