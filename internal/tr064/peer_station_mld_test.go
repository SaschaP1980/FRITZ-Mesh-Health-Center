package tr064

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestQ29StationLinkIDComparison(t *testing.T) {
	row := `{"UID":"private-row","mac":"02:00:00:00:00:01","state":5,"freq":5180,"is_remote":0,"is_ap":1,"is_repeater":0,"channel_width":80`
	for _, tc := range []struct {
		name, local, peer, field, want string
	}{
		{"missing", "1", "3", "", "missing"},
		{"local", "1", "3", `,"link_id":1`, "local_equal"},
		{"peer", "1", "3", `,"link_id":3`, "peer_equal"},
		{"both", "0", "0", `,"link_id":0`, "both_equal"},
		{"different", "1", "3", `,"link_id":2`, "different"},
		{"invalid", "1", "3", `,"link_id":16`, "invalid"},
		{"unknown", "", "", `,"link_id":3`, "topology_unknown"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			target := PeerStationTarget{MAC: "02:00:00:00:00:01", LocalInterfaceMAC: "02:00:00:00:00:02", Band: "5", Channel: "36",
				MLDResearch: true, MLDLocalLinkID: tc.local, MLDPeerLinkID: tc.peer}
			raw := []byte(`{"wlanlist":[` + row + tc.field + `}]}`)
			got, err := classifyPeerStationEvidence(raw, []PeerStationTarget{target})
			if err != nil || len(got) != 1 || got[0].MLDLinkComparison != tc.want || got[0].State != "candidate_only" {
				t.Fatalf("unexpected link-ID shape or candidate state: %+v %v", got, err)
			}
			b, err := json.Marshal([]any{target, got})
			if err != nil || strings.Contains(string(b), "02:00:") || strings.Contains(string(b), "private-row") {
				t.Fatal("private evidence leaked")
			}
			target.MLDResearch = false
			ordinary, err := classifyPeerStationEvidence(raw, []PeerStationTarget{target})
			if err != nil || ordinary[0].MLDLinkComparison != "" || ordinary[0].State != got[0].State {
				t.Fatal("ordinary station semantics changed")
			}
		})
	}
}
