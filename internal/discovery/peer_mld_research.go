package discovery

// MLDTopologyEndpoint is a bounded snapshot observation, not an independently
// established association. Link occurrences count reported IDs only within
// the same node and reported affiliation. Zero does not establish uniqueness.
type MLDTopologyEndpoint struct {
	InterfaceID       string `json:"interface_id,omitempty"`
	Mode              string `json:"mode,omitempty"`
	Upstream          string `json:"upstream,omitempty"`
	Channel           string `json:"channel,omitempty"`
	MACOccurrences    int    `json:"mac_occurrences"`
	AggregateCount    int    `json:"aggregate_count"`
	APAggregates      int    `json:"ap_aggregates"`
	StationAggregates int    `json:"station_aggregates"`
	OtherAggregates   int    `json:"other_aggregates"`
	Affiliation       string `json:"affiliation,omitempty"`
	LinkIDState       string `json:"link_id_state,omitempty"`
	LinkOccurrences   int    `json:"link_id_occurrences"`
}

type MLDTopologyContext struct {
	State     string              `json:"state"`
	Local     MLDTopologyEndpoint `json:"local"`
	Peer      MLDTopologyEndpoint `json:"peer"`
	localLink string
	peerLink  string
	scopePeer ExtendedPeer
}

// EnableMLDResearch is only called for the explicit manual Q7 run.
func (r *ExtendedReport) EnableMLDResearch() {
	r.mldResearchEnabled = true
}

// MLDTopology returns only the exact existing blocked diagnostic alias.
// It never supplies a new PeerTarget or relaxes a MAC gate.
func (r *ExtendedReport) MLDTopology(s PeerStationScope) MLDTopologyContext {
	if !s.MLDAlias || !r.peerAuditEnabled || !r.mldResearchEnabled || r.mldResearchLimited ||
		r.Truncated || r.peerAuditInventoryLimited || r.peerAuditPrefiltersLimited || r.peerListAliasLimited {
		return MLDTopologyContext{State: "unavailable"}
	}
	x, ok := r.mldResearch[peerKey(s.Peer)]
	if !ok || x.scopePeer != s.Peer || !stationPseudonym(x.Local.InterfaceID) || !stationPseudonym(x.Peer.InterfaceID) {
		return MLDTopologyContext{State: "unavailable"}
	}
	return x
}

// MLDLinkHints are raw numeric comparison inputs only. They are never
// exported and cannot establish the meaning of the station's link_id field.
func (r *ExtendedReport) MLDLinkHints(s PeerStationScope) (string, string) {
	x := r.MLDTopology(s)
	return x.localLink, x.peerLink
}
