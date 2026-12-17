package tr064

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestPeerStationCandidateEvidence(t *testing.T) {
	target := PeerStationTarget{MAC: "02:00:00:00:00:01", LocalInterfaceMAC: "02:00:00:00:00:02", Band: "5", Channel: "36"}
	row := `{"UID":"wlan0","mac":"02:00:00:00:00:01","state":5,"freq":5180,"is_remote":0,"is_repeater":1,"bssid":"02:00:00:00:00:02","link_id":3,"channel_width":80}`
	for _, tc := range []struct {
		name, rows, want string
	}{
		{"candidate", row, "candidate_only"},
		{"remote", strings.Replace(row, `"is_remote":0`, `"is_remote":1`, 1), "local_scope_unproven"},
		{"inactive", strings.Replace(row, `"state":5`, `"state":0`, 1), "inactive"},
		{"wrong frequency", strings.Replace(row, "5180", "5200", 1), "frequency_unproven"},
		{"wrong interface", strings.Replace(row, "00:00:00:00:02", "00:00:00:00:03", 1), "interface_conflict"},
		{"ambiguous", row + "," + strings.Replace(row, "wlan0", "wlan1", 1), "ambiguous"},
		{"absent", strings.Replace(row, "00:00:00:00:01", "00:00:00:00:04", 1), "no_match"},
		{"MLD only", strings.Replace(row, `"mac":`, `"mld_mac_addr":`, 1), "candidate_only"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := classifyPeerStationEvidence([]byte(`{"wlanlist":[`+tc.rows+`]}`), []PeerStationTarget{target})
			if err != nil || len(got) != 1 || got[0].State != tc.want {
				t.Fatalf("got %+v, %v; want %s", got, err, tc.want)
			}
			b, err := json.Marshal(got)
			if err != nil || strings.Contains(string(b), "02:00:") || strings.Contains(string(b), "wlan0") || strings.Contains(string(b), "verified") {
				t.Fatalf("unsafe export: %s (%v)", b, err)
			}
		})
	}
}

type peerStationTestSession struct {
	reads, closes int
	closeErr      error
}

func (s *peerStationTestSession) ReadWLANStations(context.Context) ([]byte, error) {
	s.reads++
	return []byte(`{"wlanlist":[]}`), nil
}

func (s *peerStationTestSession) Close(context.Context) error {
	s.closes++
	return s.closeErr
}

func TestPeerStationLogoutFailureDiscardsEvidence(t *testing.T) {
	s := &peerStationTestSession{closeErr: errors.New("logout failed")}
	got, err := readPeerStationEvidence(context.Background(), s, []PeerStationTarget{{MAC: "02:00:00:00:00:01"}})
	if err == nil || got != nil || s.reads != 1 || s.closes != 1 {
		t.Fatalf("got %v, %v, reads=%d closes=%d", got, err, s.reads, s.closes)
	}
}

func TestPeerStationStrictParsing(t *testing.T) {
	for _, raw := range []string{
		`{"wlanlist":[{"UID":"a","UID":"b"}]}`,
		`{"wlanlist":[{"UID":"a"},{"UID":"a"}]}`,
		`{"wlanlist":[]}` + `{}`,
	} {
		if got, err := classifyPeerStationEvidence([]byte(raw), []PeerStationTarget{{MAC: "02:00:00:00:00:01"}}); err == nil || got != nil {
			t.Fatalf("accepted malformed list: %s", raw)
		}
	}
}
