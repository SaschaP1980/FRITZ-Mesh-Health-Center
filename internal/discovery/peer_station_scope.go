package discovery

// PeerStationScope is private input for a separate diagnostic request.
// It must not be used to relax PeerTargets or exported as raw addresses.
type PeerStationScope struct {
	Peer     ExtendedPeer `json:"-"`
	MLDAlias bool         `json:"mld_alias"`
}

func (r *ExtendedReport) PeerStationScopes(id string, stable map[string]bool) []PeerStationScope {
	var out []PeerStationScope
	for _, c := range r.wlanListCandidates(id, stable) {
		out = append(out, PeerStationScope{Peer: c.peer, MLDAlias: c.alias})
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
