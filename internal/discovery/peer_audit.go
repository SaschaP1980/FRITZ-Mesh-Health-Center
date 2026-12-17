package discovery

import (
	"encoding/json"
	"sort"
	"strconv"
)

// Q2 audit data is transient and diagnostic-only. It does not participate in
// peer selection, trust, association authorization, or metric/history output.
const peerAuditMaxCount = 4096
const peerAuditMaxDevices = 256

type PeerCorrelationAudit struct {
	BSSIDState              string `json:"bssid_state"`
	ChannelState            string `json:"channel_state"`
	EligibleCandidates      int    `json:"eligible_candidates"`
	CandidateBSSIDMatches   int    `json:"candidate_bssid_matches"`
	CandidateChannelMatches int    `json:"candidate_channel_matches"`
	StableMatches           int    `json:"stable_matches"`
	ObservedInterfaces      int    `json:"observed_interfaces"`
	ObservedBSSIDMatches    int    `json:"observed_bssid_matches"`
	ObservedChannelMatches  int    `json:"observed_channel_matches"`
	ObservedAPMatches       int    `json:"observed_ap_matches"`
	ObservedRepeaterMatches int    `json:"observed_repeater_matches"`
	ObservedMLDMatches      int    `json:"observed_mld_matches"`
	ObservedOtherMatches    int    `json:"observed_other_matches"`
	Truncated               bool   `json:"truncated"`
}

type PeerPrefilterAudit struct {
	DeviceID           string `json:"device_id"`
	EligibleCandidates int    `json:"eligible_candidates"`
	UnstableCandidates int    `json:"unstable_candidates"`
	IdentityRejected   int    `json:"identity_rejected"`
	ChannelRejected    int    `json:"channel_rejected"`
	OtherRejected      int    `json:"other_rejected"`
	MLDAliasCandidates int    `json:"mld_alias_candidates"`
	Truncated          bool   `json:"truncated"`

	MLDAliasContext *PeerMLDAliasContext `json:"mld_alias_context,omitempty"`
}

// PeerMLDAliasContext partitions the existing blocked MLD candidates. These
// are shape/equality observations from the same topology snapshot, not an
// independent identity proof, a link-ID uniqueness proof or read permission.
type PeerMLDAliasContext struct {
	AffiliationMatch         int `json:"affiliation_match"`
	AffiliationDifferent     int `json:"affiliation_different"`
	AffiliationMissing       int `json:"affiliation_missing"`
	AffiliationInvalid       int `json:"affiliation_invalid"`
	LinkIDReported           int `json:"link_id_reported"`
	LinkIDMissing            int `json:"link_id_missing"`
	LinkIDInvalid            int `json:"link_id_invalid"`
	SingleAggregate          int `json:"single_aggregate"`
	MultipleAggregates       int `json:"multiple_aggregates"`
	ExplicitSingleWithLinkID int `json:"explicit_single_with_link_id"`
}

type peerMLDShape struct{ affiliation, link, affiliationMAC, linkNumber string }

func classifyPeerMLDShape(mac string, affiliation, linkID json.RawMessage) peerMLDShape {
	s := peerMLDShape{affiliation: "invalid", link: "invalid"}
	if missing(affiliation) {
		s.affiliation = "missing"
	} else if m := extendedMAC(rawText(affiliation)); m != "" {
		s.affiliationMAC = m
		s.affiliation = "different"
		if m == mac {
			s.affiliation = "match"
		}
	}
	if missing(linkID) {
		s.link = "missing"
	} else if n, ok := integer(linkID, 0, 15); ok {
		s.link = "reported"
		s.linkNumber = n
	}
	return s
}

// Called only after the existing remote-MAC ambiguity gate identified a
// same-node, unlinked aggregate candidate. Retain categories, never addresses
// or raw link IDs. All partitions share the existing capped candidate count.
func (r *ExtendedReport) recordPeerMLDAliasContext(p ExtendedPeer, s peerMLDShape, aggregates int) {
	if !r.peerAuditEnabled || r.peerAuditPrefiltersLimited || aggregates < 1 {
		return
	}
	a := r.peerAuditPrefilters[p.DeviceID]
	if a == nil || a.MLDAliasCandidates == 0 {
		return
	}
	if a.MLDAliasContext == nil {
		a.MLDAliasContext = &PeerMLDAliasContext{}
	}
	c := a.MLDAliasContext
	if c.AffiliationMatch+c.AffiliationDifferent+c.AffiliationMissing+c.AffiliationInvalid >= a.MLDAliasCandidates {
		return
	}
	switch s.affiliation {
	case "match":
		c.AffiliationMatch++
	case "different":
		c.AffiliationDifferent++
	case "missing":
		c.AffiliationMissing++
	default:
		c.AffiliationInvalid++
	}
	switch s.link {
	case "reported":
		c.LinkIDReported++
	case "missing":
		c.LinkIDMissing++
	default:
		c.LinkIDInvalid++
	}
	if aggregates == 1 {
		c.SingleAggregate++
		if s.affiliation == "match" && s.link == "reported" {
			c.ExplicitSingleWithLinkID++
		}
	} else {
		c.MultipleAggregates++
	}
}

// Private, bounded inventory of already parsed, unique WLAN interface keys.
// Raw addresses never appear in the audit result or any JSON field.
type peerAuditInterface struct {
	deviceID, mac, channel, mode string
	interfaceID, upstream        string
}

func (r *ExtendedReport) EnablePeerAudit() {
	r.peerAuditEnabled = true
}

func peerAuditIncrement(n *int, truncated *bool) {
	if *n < peerAuditMaxCount {
		(*n)++
	} else {
		*truncated = true
	}
}

// Record the existing endpoint gate result, before any service lookup. A
// potential remote MLD alias is a subset of identity rejections, not a match.
func (r *ExtendedReport) recordPeerAuditSide(p ExtendedPeer, reason string, mldAlias bool) {
	if !r.peerAuditEnabled || r.peerAuditPrefiltersLimited {
		return
	}
	if r.peerAuditPrefilters == nil {
		r.peerAuditPrefilters = map[string]*PeerPrefilterAudit{}
	}
	a := r.peerAuditPrefilters[p.DeviceID]
	if a == nil {
		if len(r.peerAuditPrefilters) >= peerAuditMaxDevices {
			// Do not return an arbitrary partial device set from map iteration.
			r.peerAuditPrefilters = nil
			r.peerAuditPrefiltersLimited = true
			return
		}
		a = &PeerPrefilterAudit{DeviceID: p.DeviceID}
		r.peerAuditPrefilters[p.DeviceID] = a
	}
	switch reason {
	case "":
		peerAuditIncrement(&a.EligibleCandidates, &a.Truncated)
	case "local_endpoint_interface_missing", "peer_endpoint_interface_missing",
		"duplicate_endpoint_uid", "local_mac_missing_or_invalid", "peer_mac_missing_or_invalid",
		"endpoint_mac_collision", "local_mac_ambiguous", "peer_mac_ambiguous":
		peerAuditIncrement(&a.IdentityRejected, &a.Truncated)
		if mldAlias && reason == "peer_mac_ambiguous" {
			peerAuditIncrement(&a.MLDAliasCandidates, &a.Truncated)
		}
	case "local_channel_context_unknown", "peer_channel_context_unknown", "endpoint_channel_context_disagrees":
		peerAuditIncrement(&a.ChannelRejected, &a.Truncated)
	default:
		peerAuditIncrement(&a.OtherRejected, &a.Truncated)
	}
}

// PeerPrefilterAudits describes sides that reached the existing endpoint
// checks. It is not a complete inventory of links rejected upstream.
func (r *ExtendedReport) PeerPrefilterAudits(stable map[string]bool) ([]PeerPrefilterAudit, bool) {
	if !r.peerAuditEnabled || r.peerAuditPrefiltersLimited {
		return nil, r.peerAuditPrefiltersLimited
	}
	keys := make([]string, 0, len(r.peerAuditPrefilters))
	for id := range r.peerAuditPrefilters {
		keys = append(keys, id)
	}
	sort.Strings(keys)
	out := make([]PeerPrefilterAudit, 0, len(keys))
	index := map[string]int{}
	truncated := false
	for _, id := range keys {
		index[id] = len(out)
		out = append(out, *r.peerAuditPrefilters[id])
		truncated = truncated || out[len(out)-1].Truncated
	}
	for _, p := range r.peers {
		if i, ok := index[p.DeviceID]; ok && (!stable[p.DeviceID] || !stable[p.PeerID]) {
			peerAuditIncrement(&out[i].UnstableCandidates, &out[i].Truncated)
			truncated = truncated || out[i].Truncated
		}
	}
	return out, truncated
}

// PeerCorrelation consumes the actual result of PeerTargets. Its observations
// explain the service values but never supply or widen a candidate.
func (r *ExtendedReport) PeerCorrelation(id, bssid, channel string, matched []ExtendedPeer, stable map[string]bool) PeerCorrelationAudit {
	a := PeerCorrelationAudit{BSSIDState: "invalid", ChannelState: "invalid", Truncated: r.peerAuditInventoryLimited}
	mac := extendedMAC(bssid)
	if bssid == "" {
		a.BSSIDState = "missing"
	} else if mac != "" {
		a.BSSIDState = "valid"
	}
	if channel == "" {
		a.ChannelState = "missing"
	} else if n, err := strconv.Atoi(channel); err == nil && n >= 1 && n <= 233 && strconv.Itoa(n) == channel {
		a.ChannelState = "valid"
	}
	for _, p := range r.peers {
		if p.DeviceID != id {
			continue
		}
		peerAuditIncrement(&a.EligibleCandidates, &a.Truncated)
		if mac != "" && p.BSSID == mac {
			peerAuditIncrement(&a.CandidateBSSIDMatches, &a.Truncated)
		}
	}
	for _, p := range matched {
		if p.DeviceID != id {
			continue
		}
		peerAuditIncrement(&a.CandidateChannelMatches, &a.Truncated)
		if stable[p.PeerID] {
			peerAuditIncrement(&a.StableMatches, &a.Truncated)
		}
	}
	for _, i := range r.peerAuditInterfaces {
		if i.deviceID != id {
			continue
		}
		a.ObservedInterfaces++
		if mac == "" || i.mac != mac {
			continue
		}
		a.ObservedBSSIDMatches++
		if channel != "" && i.channel == channel {
			a.ObservedChannelMatches++
		}
		switch i.mode {
		case "AP":
			a.ObservedAPMatches++
		case "REPEATER":
			a.ObservedRepeaterMatches++
		case "AP_MLD", "AP_UNSPECIFIED_MLD", "AP_GUEST_MLD", "AP_HOTSPOT_MLD", "STATION_MLD", "REPEATER_MLD":
			a.ObservedMLDMatches++
		default:
			a.ObservedOtherMatches++
		}
	}
	return a
}
