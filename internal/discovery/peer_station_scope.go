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
