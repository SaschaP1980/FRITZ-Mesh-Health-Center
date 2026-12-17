package discovery

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestQ29TopologyExactScope(t *testing.T) {
	raw := strings.Replace(extendedFixture, `"node_interfaces":[{"uid":"ap"`, `"node_interfaces":[{"uid":"aggregate","type":"WLAN","mac_address":"02:00:00:00:01:01","opmode":"AP_MLD"},{"uid":"ap"`, 1)
	raw = strings.Replace(raw, `"uid":"ap","type":"WLAN"`, `"uid":"ap","type":"WLAN","mld_mac_address":"02:00:00:00:01:01","link_id":0`, 1)
	r := q2Fixture(t, raw, true)
	master := r.BoundDevice("10.123.0.1", "FRITZ!Box 5690 Pro")
	peer := r.BoundDevice("10.123.0.2", "FRITZ!Repeater 6000")
	stable := map[string]bool{master: true, peer: true}
	scopes := r.PeerStationScopes(peer, stable)
	if len(scopes) != 1 || !scopes[0].MLDAlias {
		t.Fatal("fixture alias missing")
	}
	s := scopes[0]
	x := r.MLDTopology(s)
	if x.State != "snapshot_only" || x.Peer.MACOccurrences != 2 || x.Peer.APAggregates != 1 || x.Peer.LinkOccurrences != 1 || s.MLDPeerLinkID != "0" {
		t.Fatalf("missing MLD shape: %+v", x)
	}
	for _, changed := range []PeerStationScope{
		{Peer: s.Peer},
		{Peer: ExtendedPeer{DeviceID: s.Peer.DeviceID, LinkID: s.Peer.LinkID, InterfaceID: s.Peer.InterfaceID, Band: "2.4"}, MLDAlias: true},
	} {
		if r.MLDTopology(changed).State != "unavailable" {
			t.Fatal("cross-scope evidence accepted")
		}
	}
	b, err := json.Marshal([]any{x, s})
	if err != nil || strings.Contains(string(b), "02:00:") || strings.Contains(string(b), "10.123.") || strings.Contains(string(b), "aggregate\"") {
		t.Fatal("private shape escaped")
	}
	if len(r.PeerTargets("10.123.0.2", "FRITZ!Repeater 6000", "02:00:00:00:01:02", "36")) != 0 {
		t.Fatal("MLD audit widened strict read gate")
	}
}
