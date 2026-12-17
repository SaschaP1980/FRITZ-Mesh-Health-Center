package discovery

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"sort"
	"strconv"
	"strings"
)

// Q5 list rows are diagnostic candidates only: the manufacturer list is
// device-wide, reports channel but not BSSID or an unambiguous band/MLD link.
// Never feed this result into PeerTargets, PeerResult or history.
const wlanListMaxRows = 512
const wlanListMaxSides = 64

var errWLANList = errors.New("invalid_wlan_list")

type PeerWLANListSide struct {
	PeerID         string `json:"peer_id"`
	LinkID         string `json:"link_id"`
	Band           string `json:"band"`
	MLDAlias       bool   `json:"mld_alias"`
	State          string `json:"state"`
	MACMatches     int    `json:"mac_matches"`
	ChannelMatches int    `json:"channel_matches"`
	CandidateWidth string `json:"candidate_width"`
	PrimaryCompare string `json:"primary_compare"`
}

type wlanListRow struct {
	mac, channel, auth, guest, width string
}

type wlanListXMLItem struct {
	MAC     []string `xml:"AssociatedDeviceMACAddress"`
	Channel []string `xml:"AssociatedDeviceChannel"`
	Auth    []string `xml:"AssociatedDeviceAuthState"`
	Guest   []string `xml:"AssociatedDeviceGuest"`
	Width   []string `xml:"X_AVM-DE_ChannelWidth"`
}

func wlanListNumber(s string, min, max int) bool {
	n, err := strconv.Atoi(s)
	return err == nil && n >= min && n <= max && strconv.Itoa(n) == s
}

func parseWLANList(data []byte) ([]wlanListRow, error) {
	if len(data) == 0 || len(data) > 1<<20 {
		return nil, errWLANList
	}
	var root struct {
		XMLName xml.Name          `xml:"List"`
		Total   []string          `xml:"TotalAssociations"`
		Items   []wlanListXMLItem `xml:"Item"`
	}
	d := xml.NewDecoder(bytes.NewReader(data))
	if d.Decode(&root) != nil || root.XMLName.Space != "" || len(root.Total) != 1 ||
		len(root.Items) > wlanListMaxRows || !wlanListNumber(root.Total[0], 0, wlanListMaxRows) ||
		root.Total[0] != strconv.Itoa(len(root.Items)) {
		return nil, errWLANList
	}
	for {
		t, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, errWLANList
		}
		if c, ok := t.(xml.CharData); !ok || strings.TrimSpace(string(c)) != "" {
			return nil, errWLANList
		}
	}
	rows := make([]wlanListRow, 0, len(root.Items))
	for _, item := range root.Items {
		if len(item.MAC) != 1 || len(item.Channel) != 1 || len(item.Auth) != 1 || len(item.Guest) != 1 || len(item.Width) > 1 {
			return nil, errWLANList
		}
		mac := extendedMAC(item.MAC[0])
		if mac == "" || !wlanListNumber(item.Channel[0], 1, 233) || !oneOf(item.Auth[0], "0|1") || !oneOf(item.Guest[0], "0|1") {
			return nil, errWLANList
		}
		row := wlanListRow{mac: mac, channel: item.Channel[0], auth: item.Auth[0], guest: item.Guest[0]}
		if len(item.Width) == 1 && oneOf(item.Width[0], "20|40|80|160|320") {
			row.width = item.Width[0]
		}
		rows = append(rows, row)
	}
	return rows, nil
}

type wlanListCandidate struct {
	peer  ExtendedPeer
	alias bool
}

func (r *ExtendedReport) wlanListCandidates(id string, stable map[string]bool) []wlanListCandidate {
	if !r.peerAuditEnabled || !stable[id] || r.Truncated || r.peerAuditPrefiltersLimited || r.peerListAliasLimited {
		return nil
	}
	prefilter := r.peerAuditPrefilters[id]
	if prefilter == nil || prefilter.Truncated {
		return nil
	}
	out := []wlanListCandidate{}
	seen := map[string]bool{}
	add := func(peers []ExtendedPeer, alias bool) bool {
		for _, p := range peers {
			if p.DeviceID != id || !stable[p.PeerID] {
				continue
			}
			if len(out) >= wlanListMaxSides || seen[p.LinkID] || p.MAC == "" || p.Channel == "" {
				return false
			}
			seen[p.LinkID] = true
			out = append(out, wlanListCandidate{peer: p, alias: alias})
		}
		return true
	}
	if !add(r.peers, false) || !add(r.peerListAliasCandidates, true) {
		return nil
	}
	sort.Slice(out, func(i, j int) bool { return out[i].peer.LinkID < out[j].peer.LinkID })
	return out
}

func (r *ExtendedReport) HasWLANListCandidate(id string, stable map[string]bool) bool {
	return len(r.wlanListCandidates(id, stable)) != 0
}

// Prefer devices with missing primary reads over positive AP controls.
func (r *ExtendedReport) WLANListMissingPrimary(id string, stable map[string]bool) bool {
	for _, c := range r.wlanListCandidates(id, stable) {
		if c.alias || !r.queried[peerKey(c.peer)] {
			return true
		}
	}
	return false
}

// ObserveWLANList produces only scoped, pseudonymized evidence. No row for an
// unrelated client survives. A single MAC/channel observation is not a
// qualified association even if its width agrees with an existing metric.
func (r *ExtendedReport) ObserveWLANList(id string, stable map[string]bool, data []byte) (int, []PeerWLANListSide, error) {
	rows, err := parseWLANList(data)
	if err != nil {
		return 0, nil, err
	}
	candidates := r.wlanListCandidates(id, stable)
	if len(candidates) == 0 {
		return 0, nil, errWLANList
	}
	out := make([]PeerWLANListSide, 0, len(candidates))
	for _, c := range candidates {
		p := c.peer
		side := PeerWLANListSide{PeerID: p.PeerID, LinkID: p.LinkID, Band: p.Band, MLDAlias: c.alias, State: "no_mac_match", PrimaryCompare: "not_available"}
		var match wlanListRow
		for _, row := range rows {
			if row.mac == p.MAC {
				side.MACMatches++
				if row.channel == p.Channel {
					side.ChannelMatches++
					match = row
				}
			}
		}
		switch {
		case side.MACMatches == 0:
		case side.MACMatches > 1:
			side.State = "ambiguous"
		case side.ChannelMatches == 0:
			side.State = "channel_mismatch"
		case match.auth != "1" || match.guest != "0":
			side.State = "inactive_or_guest"
		case match.width == "":
			side.State = "width_unavailable"
		default:
			side.State, side.CandidateWidth = "channel_candidate", match.width
			for _, f := range r.Fields {
				if f.DeviceID == id && f.PeerID == p.PeerID && f.ScopeID == p.LinkID && f.Band == p.Band &&
					f.Field == "peer_channel_width" && f.State == "verified_read" && f.Source == "tr064/GetSpecificAssociatedDeviceInfo" {
					side.PrimaryCompare = "different"
					if f.Value == match.width {
						side.PrimaryCompare = "match"
					}
				}
			}
		}
		out = append(out, side)
	}
	return len(rows), out, nil
}
