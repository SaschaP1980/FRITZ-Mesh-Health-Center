package tr064

import (
	"context"
	"strconv"
	"time"
)

// PeerStationTarget contains private topology identifiers. They must never be
// exported. A station-list match is diagnostic evidence, not metric authority.
type PeerStationTarget struct {
	MAC               string `json:"-"`
	LocalInterfaceMAC string `json:"-"`
	Band              string `json:"-"`
	Channel           string `json:"-"`
	MLDLocalLinkID    string `json:"-"`
	MLDPeerLinkID     string `json:"-"`
	MLDResearch       bool   `json:"-"`
}

type PeerStationWidthShape struct {
	Field string `json:"field"`
	State string `json:"state"`
	Value int    `json:"value,omitempty"`
}

type PeerStationEvidence struct {
	State             string                  `json:"state"`
	MACMatches        int                     `json:"mac_matches"`
	MLDMatches        int                     `json:"mld_matches"`
	Matching          int                     `json:"matching"`
	Active            int                     `json:"active"`
	FrequencyState    string                  `json:"frequency_state,omitempty"`
	RemoteState       string                  `json:"remote_state,omitempty"`
	RepeaterState     string                  `json:"repeater_state,omitempty"`
	APState           string                  `json:"ap_state,omitempty"`
	BSSIDState        string                  `json:"bssid_state,omitempty"`
	LinkIDState       string                  `json:"link_id_state,omitempty"`
	WidthFields       []PeerStationWidthShape `json:"width_fields,omitempty"`
	MLDLinkComparison string                  `json:"mld_link_comparison,omitempty"`
}

func peerStationFrequency(t PeerStationTarget) int {
	ch, err := strconv.Atoi(t.Channel)
	if err != nil {
		return 0
	}
	switch t.Band {
	case "2.4", "2.4GHz", "2.4 GHz":
		if ch == 14 {
			return 2484
		}
		if ch >= 1 && ch <= 13 {
			return 2407 + 5*ch
		}
	case "5", "5GHz", "5 GHz":
		if ch >= 32 && ch <= 177 {
			return 5000 + 5*ch
		}
	case "6", "6GHz", "6 GHz":
		if ch == 2 {
			return 5935
		}
		if ch >= 1 && ch <= 233 && ch%4 == 1 {
			return 5950 + 5*ch
		}
	}
	return 0
}

func peerStationWidth(field string, v any) PeerStationWidthShape {
	w := PeerStationWidthShape{Field: field, State: "missing"}
	if v == nil {
		return w
	}
	w.State = "unqualified_shape"
	n, err := strconv.Atoi(reconnectText(v))
	if err == nil {
		switch n {
		case 20, 40, 80, 160, 320:
			w.State, w.Value = "candidate_only", n
		}
	}
	return w
}

func classifyPeerStationEvidence(raw []byte, targets []PeerStationTarget) ([]PeerStationEvidence, error) {
	if len(targets) == 0 || len(targets) > 64 {
		return nil, ErrLimit
	}
	rows, err := reconnectRows(raw, "wlanlist", false)
	if err != nil {
		return nil, err
	}
	out := make([]PeerStationEvidence, len(targets))
	for i, t := range targets {
		e := &out[i]
		e.State = "no_match"
		mac := reconnectMAC(t.MAC)
		if mac == "" {
			e.State = "invalid_target"
			continue
		}
		var match reconnectObject
		for _, row := range rows {
			direct := reconnectMAC(row["mac"]) == mac
			mld := reconnectMAC(row["mld_mac_addr"]) == mac
			if direct {
				e.MACMatches++
			}
			if mld {
				e.MLDMatches++
			}
			if direct || mld {
				e.Matching++
				match = row
				if reconnectText(row["state"]) == "5" {
					e.Active++
				}
			}
		}
		if e.Matching == 0 {
			continue
		}
		if e.Matching != 1 {
			e.State = "ambiguous"
			continue
		}
		e.RemoteState = stationFlagClass(match["is_remote"])
		e.RepeaterState = stationFlagClass(match["is_repeater"])
		e.APState = stationFlagClass(match["is_ap"])
		e.FrequencyState = "unqualified"
		expected := peerStationFrequency(t)
		reported, err := strconv.Atoi(reconnectText(match["freq"]))
		if expected != 0 && err == nil {
			e.FrequencyState = "mismatch"
			if expected == reported {
				e.FrequencyState = "match"
			}
		}
		e.BSSIDState = "missing"
		if match["bssid"] != nil {
			e.BSSIDState = "unqualified"
			bssid, local := reconnectMAC(match["bssid"]), reconnectMAC(t.LocalInterfaceMAC)
			if bssid != "" && local != "" {
				e.BSSIDState = "mismatch"
				if bssid == local {
					e.BSSIDState = "candidate_match"
				}
			}
		}
		e.LinkIDState = "missing"
		if match["link_id"] != nil {
			e.LinkIDState = "present_unqualified"
		}
		if t.MLDResearch {
			e.MLDLinkComparison = mldStationLinkComparison(match["link_id"], t.MLDLocalLinkID, t.MLDPeerLinkID)
		}
		for _, field := range []string{"channel_width", "bandwidth", "bw"} {
			e.WidthFields = append(e.WidthFields, peerStationWidth(field, match[field]))
		}
		switch {
		case e.Active != 1:
			e.State = "inactive"
		case e.RemoteState != "0":
			e.State = "local_scope_unproven"
		case e.FrequencyState != "match":
			e.State = "frequency_unproven"
		case e.BSSIDState == "mismatch":
			e.State = "interface_conflict"
		default:
			e.State = "candidate_only"
		}
	}
	return out, nil
}

type peerStationSession interface {
	ReadWLANStations(context.Context) ([]byte, error)
	Close(context.Context) error
}

func readPeerStationEvidence(ctx context.Context, s peerStationSession, targets []PeerStationTarget) ([]PeerStationEvidence, error) {
	raw, err := s.ReadWLANStations(ctx)
	defer clear(raw)
	// Closing the session must still be attempted after cancellation.
	closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
	closeErr := s.Close(closeCtx)
	cancel()
	if err != nil {
		return nil, err
	}
	if closeErr != nil {
		return nil, closeErr
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return classifyPeerStationEvidence(raw, targets)
}

// ReadPeerStationEvidence uses only the existing pinned WebSession and its
// fixed WLAN-list endpoint. It never grants reconnect or measurement authority.
func (c *Client) ReadPeerStationEvidence(ctx context.Context, targets []PeerStationTarget) ([]PeerStationEvidence, error) {
	if len(targets) == 0 || len(targets) > 64 {
		return nil, ErrLimit
	}
	s, err := OpenWebSession(ctx, c)
	if err != nil {
		return nil, err
	}
	return readPeerStationEvidence(ctx, s, targets)
}

// Equality of a reported station value with snapshot link-ID hints is a
// shape observation only; neither endpoint's link-ID semantics is assumed.
func mldStationLinkComparison(value any, local, peer string) string {
	if value == nil {
		return "missing"
	}
	v := reconnectText(value)
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 || n > 15 || strconv.Itoa(n) != v {
		return "invalid"
	}
	switch {
	case local == "" && peer == "":
		return "topology_unknown"
	case v == local && v == peer:
		return "both_equal"
	case v == local:
		return "local_equal"
	case v == peer:
		return "peer_equal"
	default:
		return "different"
	}
}
