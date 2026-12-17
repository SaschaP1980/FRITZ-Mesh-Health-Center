package discovery

import (
	"encoding/json"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
)

func q5WLANRow(mac, channel, auth, guest, width string) string {
	return "<Item><AssociatedDeviceMACAddress>" + mac + "</AssociatedDeviceMACAddress><AssociatedDeviceChannel>" + channel +
		"</AssociatedDeviceChannel><AssociatedDeviceAuthState>" + auth + "</AssociatedDeviceAuthState><AssociatedDeviceGuest>" + guest +
		"</AssociatedDeviceGuest><X_AVM-DE_ChannelWidth>" + width + "</X_AVM-DE_ChannelWidth></Item>"
}

func q5WLANList(rows ...string) []byte {
	return []byte("<List><TotalAssociations>" + strconv.Itoa(len(rows)) + "</TotalAssociations>" + strings.Join(rows, "") + "</List>")
}

func TestQ5WLANListParserBounded(t *testing.T) {
	row := q5WLANRow("02:00:00:00:01:02", "36", "1", "0", "80")
	for _, tc := range []struct {
		name string
		raw  []byte
	}{
		{"wrong_root", []byte("<Wrong/>")},
		{"missing_count", []byte("<List/>")},
		{"count_mismatch", []byte("<List><TotalAssociations>2</TotalAssociations>" + row + "</List>")},
		{"duplicate_count", []byte("<List><TotalAssociations>0</TotalAssociations><TotalAssociations>0</TotalAssociations></List>")},
		{"trailing_document", append(q5WLANList(), []byte("<List/>")...)},
		{"duplicate_width", q5WLANList(strings.Replace(row, "</Item>", "<X_AVM-DE_ChannelWidth>40</X_AVM-DE_ChannelWidth></Item>", 1))},
		{"invalid_channel", q5WLANList(q5WLANRow("02:00:00:00:01:02", "0", "1", "0", "80"))},
		{"invalid_mac", q5WLANList(q5WLANRow("PRIVATE_Q5", "36", "1", "0", "80"))},
		{"invalid_guest", q5WLANList(q5WLANRow("02:00:00:00:01:02", "36", "1", "unknown", "80"))},
		{"over_row_limit", []byte("<List><TotalAssociations>513</TotalAssociations>" + strings.Repeat(row, 513) + "</List>")},
		{"over_byte_limit", []byte(strings.Repeat("x", (1<<20)+1))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := parseWLANList(tc.raw); err == nil {
				t.Fatal("malformed list accepted")
			}
		})
	}
	if rows, err := parseWLANList(q5WLANList()); err != nil || len(rows) != 0 {
		t.Fatal("documented empty list rejected")
	}
}

func TestQ5WLANListCandidateEvidence(t *testing.T) {
	r := q2Fixture(t, extendedFixture, true)
	master := r.BoundDevice("10.123.0.1", "FRITZ!Box 5690 Pro")
	peer := r.BoundDevice("10.123.0.2", "FRITZ!Repeater 6000")
	stable := map[string]bool{master: true, peer: true}
	peers := r.PeerTargets("10.123.0.1", "FRITZ!Box 5690 Pro", "02:00:00:00:01:01", "36")
	if len(peers) != 1 {
		t.Fatal("fixture candidate missing")
	}
	r.PeerResult(peers[0], "verified_read", "associated_peer_not_radio", "80", time.Now(), 0)
	before := append([]ExtendedField(nil), r.Fields...)
	const mac = "02:00:00:00:01:02"
	for _, tc := range []struct {
		name, want, width, compare string
		rows                       []string
	}{
		{"matching", "channel_candidate", "80", "match", []string{q5WLANRow(mac, "36", "1", "0", "80")}},
		{"different", "channel_candidate", "40", "different", []string{q5WLANRow(mac, "36", "1", "0", "40")}},
		{"unrelated", "no_mac_match", "", "not_available", []string{q5WLANRow("02:00:00:00:01:99", "36", "1", "0", "80")}},
		{"empty", "no_mac_match", "", "not_available", nil},
		{"channel", "channel_mismatch", "", "not_available", []string{q5WLANRow(mac, "40", "1", "0", "80")}},
		{"ambiguous", "ambiguous", "", "not_available", []string{q5WLANRow(mac, "36", "1", "0", "80"), q5WLANRow(mac, "40", "1", "0", "80")}},
		{"unauthenticated", "inactive_or_guest", "", "not_available", []string{q5WLANRow(mac, "36", "0", "0", "80")}},
		{"guest", "inactive_or_guest", "", "not_available", []string{q5WLANRow(mac, "36", "1", "1", "80")}},
		{"zero", "width_unavailable", "", "not_available", []string{q5WLANRow(mac, "36", "1", "0", "0")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			n, sides, err := r.ObserveWLANList(master, stable, q5WLANList(tc.rows...))
			if err != nil || n != len(tc.rows) || len(sides) != 1 || sides[0].State != tc.want ||
				sides[0].CandidateWidth != tc.width || sides[0].PrimaryCompare != tc.compare || sides[0].MLDAlias {
				t.Fatalf("wrong Q5 diagnostic: %+v / %v", sides, err)
			}
			raw, _ := json.Marshal(sides)
			if strings.Contains(string(raw), "02:00:00:") || !reflect.DeepEqual(r.Fields, before) || r.PeerQueries != 0 {
				t.Fatal("private raw data, new metric or peer read leaked")
			}
		})
	}
	if _, _, err := r.ObserveWLANList(master, map[string]bool{master: true}, q5WLANList()); err == nil {
		t.Fatal("unstable remote identity accepted")
	}
}

func TestQ5MLDAliasListEvidenceNeverAuthorizesRead(t *testing.T) {
	raw := strings.Replace(extendedFixture, `"node_interfaces":[{"uid":"ap"`, `"node_interfaces":[{"uid":"aggregate","type":"WLAN","mac_address":"02:00:00:00:01:01","opmode":"AP_MLD"},{"uid":"ap"`, 1)
	r := q2Fixture(t, raw, true)
	master := r.BoundDevice("10.123.0.1", "FRITZ!Box 5690 Pro")
	peer := r.BoundDevice("10.123.0.2", "FRITZ!Repeater 6000")
	stable := map[string]bool{master: true, peer: true}
	before := append([]ExtendedField(nil), r.Fields...)
	_, sides, err := r.ObserveWLANList(peer, stable, q5WLANList(q5WLANRow("02:00:00:00:01:01", "36", "1", "0", "80")))
	if err != nil || len(sides) != 1 || !sides[0].MLDAlias || sides[0].State != "channel_candidate" || sides[0].PrimaryCompare != "not_available" {
		t.Fatalf("MLD candidate not kept separate: %+v", sides)
	}
	if !reflect.DeepEqual(r.Fields, before) || len(r.PeerTargets("10.123.0.2", "FRITZ!Repeater 6000", "02:00:00:00:01:02", "36")) != 0 {
		t.Fatal("Q5 changed MLD gate")
	}
	if q2Fixture(t, raw, false).HasWLANListCandidate(peer, stable) {
		t.Fatal("opt-out exposed candidate")
	}
}
