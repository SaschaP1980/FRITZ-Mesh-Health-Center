package discovery

import (
	"encoding/hex"
	"strings"
)

// PeerStationScope is private input for a separate diagnostic request.
// It must not be used to relax PeerTargets or exported as raw addresses.
type PeerStationScope struct {
	Peer           ExtendedPeer `json:"-"`
	MLDAlias       bool         `json:"mld_alias"`
	MLDLocalLinkID string       `json:"-"`
	MLDPeerLinkID  string       `json:"-"`
}

func (r *ExtendedReport) PeerStationScopes(id string, stable map[string]bool) []PeerStationScope {
	var out []PeerStationScope
	for _, c := range r.wlanListCandidates(id, stable) {
		s := PeerStationScope{Peer: c.peer, MLDAlias: c.alias}
		s.MLDLocalLinkID, s.MLDPeerLinkID = r.MLDLinkHints(s)
		out = append(out, s)
	}
	return out
}

// ServiceContextMatches compares the actual GetInfo context to this exact
// diagnostic side. It never grants association permission, including MLD
// aliases. Neither raw MAC nor channel is returned.
func (s PeerStationScope) ServiceContextMatches(bssid, channel string) (bool, bool) {
	mac := extendedMAC(bssid)
	return mac != "" && mac == s.Peer.BSSID, channel != "" && channel == s.Peer.Channel
}

// PeerStationInterfaceContext is a projection of the master snapshot, not an
// independent read of the local radio or proof of a station association.
// Identifiers are pseudonyms. RadioWidth is never a peer-width substitute.
type PeerStationInterfaceContext struct {
	State       string   `json:"state"`
	InterfaceID string   `json:"interface_id,omitempty"`
	Mode        string   `json:"mode"`
	Upstream    string   `json:"upstream"`
	Channel     string   `json:"channel,omitempty"`
	RadioWidth  string   `json:"radio_width,omitempty"`
	RadioIDs    []string `json:"radio_ids,omitempty"`
}

func stationPseudonym(s string) bool {
	if len(s) != 28 || !strings.HasPrefix(s, "dev-") {
		return false
	}
	_, err := hex.DecodeString(s[4:])
	return err == nil
}

func (r *ExtendedReport) PeerStationInterface(s PeerStationScope) PeerStationInterfaceContext {
	out := PeerStationInterfaceContext{State: "unavailable", Mode: "unknown", Upstream: "unknown"}
	p := s.Peer
	if s.MLDAlias || r.Truncated || r.peerAuditInventoryLimited || !stationPseudonym(p.InterfaceID) {
		return out
	}
	count, macCount := 0, 0
	var matched peerAuditInterface
	for _, i := range r.peerAuditInterfaces {
		if i.mac == p.BSSID {
			macCount++
		}
		if i.deviceID == p.DeviceID && i.interfaceID == p.InterfaceID {
			count++
			matched = i
		}
	}
	if count != 1 || macCount != 1 || matched.mac != p.BSSID || matched.channel == "" || matched.channel != p.Channel {
		return out
	}
	out.State, out.InterfaceID, out.Mode, out.Upstream, out.Channel = "snapshot_bound", p.InterfaceID, matched.mode, matched.upstream, matched.channel
	for _, f := range r.Fields {
		if f.DeviceID != p.DeviceID || f.ScopeID != p.InterfaceID || f.Scope != "interface" || f.Source != "mesh_json" ||
			f.Band != p.Band || f.State != "reported" || !f.ObservedAt.Equal(r.ObservedAt) {
			continue
		}
		if f.Field == "radio_channel_width" && f.Limit == "not_peer_width" && validWidth(f.Value) {
			out.RadioWidth = f.Value
		}
		if f.Field == "radio_ids" && f.Limit == "pseudonymized_radio_association" {
			ids := strings.Split(f.Value, "; ")
			valid := len(ids) <= 32
			for _, id := range ids {
				valid = valid && stationPseudonym(id)
			}
			if valid {
				out.RadioIDs = ids
			}
		}
	}
	return out
}
