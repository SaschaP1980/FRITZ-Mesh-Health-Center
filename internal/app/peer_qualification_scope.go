package app

import "github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"

// Safe, bounded observations from the existing reference GetInfo calls. Exact
// context agreement does not imply that the association action covers an uplink.
type PeerQualificationServiceScope struct {
	State          string `json:"state"`
	InfoReads      int    `json:"info_reads"`
	BSSIDMatches   int    `json:"bssid_matches"`
	ChannelMatches int    `json:"channel_matches"`
	ExactMatches   int    `json:"exact_matches"`
}

type qualificationServiceSide struct {
	scope       discovery.PeerStationScope
	observation *PeerQualificationServiceScope
}

type qualificationReferenceAudit struct {
	byDevice map[string][]qualificationServiceSide
}

func newQualificationReferenceAudit(r *PeerQualificationReport, ext *discovery.ExtendedReport, stable map[string]bool) *qualificationReferenceAudit {
	a := &qualificationReferenceAudit{byDevice: map[string][]qualificationServiceSide{}}
	for i := range r.Devices {
		d := &r.Devices[i]
		scopes := ext.PeerStationScopes(d.DeviceID, stable)
		for j := range d.Sides {
			side := &d.Sides[j]
			side.ReferenceServiceScope.State = "scope_unavailable"
			for _, scope := range scopes {
				p := scope.Peer
				if p.DeviceID != d.DeviceID || p.PeerID != side.PeerID || p.LinkID != side.LinkID || p.Band != side.Band || scope.MLDAlias != side.MLDAlias {
					continue
				}
				side.ReferenceServiceScope.State = "not_examined"
				a.byDevice[d.DeviceID] = append(a.byDevice[d.DeviceID], qualificationServiceSide{scope: scope, observation: &side.ReferenceServiceScope})
			}
		}
	}
	return a
}

func (a *qualificationReferenceAudit) mark(id, state string) {
	if a == nil {
		return
	}
	for _, side := range a.byDevice[id] {
		side.observation.State = state
	}
}

func (a *qualificationReferenceAudit) observe(id, bssid, channel string) {
	if a == nil {
		return
	}
	for _, side := range a.byDevice[id] {
		o := side.observation
		o.InfoReads++
		macMatch, channelMatch := side.scope.ServiceContextMatches(bssid, channel)
		if macMatch {
			o.BSSIDMatches++
		}
		if channelMatch {
			o.ChannelMatches++
		}
		if macMatch && channelMatch {
			o.ExactMatches++
		}
	}
}

// The station's reported role is evidence only. Keep ordinary uplinks separate
// from MLD candidates, without inferring an AP role from topology direction.
func qualificationScopeGroup(s *PeerQualificationSide) string {
	e := s.Evidence
	if s.Comparison.CandidateWidthMHz == 0 {
		return "role_unresolved"
	}
	mld := s.MLDAlias || s.Comparison.MatchKind == "mld_only" || s.Comparison.MatchKind == "direct_and_mld"
	switch {
	case e.APState == "1" && e.RepeaterState == "0":
		if mld {
			return "uplink_mld_context"
		}
		return "uplink_regular"
	case e.APState == "0" && e.RepeaterState == "1":
		if mld {
			return "downlink_mld_context"
		}
		return "downlink_regular"
	default:
		return "role_unresolved"
	}
}

// Limit comes from the exact scoped reference field. Do not copy arbitrary
// text to the export, including unexpected future producer values.
func safeQualificationReferenceReason(reason string) string {
	switch reason {
	case "associated_peer_not_radio", "zero_missing_or_invalid", "association_not_authenticated",
		"local_endpoint_interface_missing", "peer_endpoint_interface_missing", "duplicate_endpoint_uid",
		"local_mac_missing_or_invalid", "peer_mac_missing_or_invalid", "endpoint_mac_collision",
		"local_channel_context_unknown", "peer_channel_context_unknown", "endpoint_channel_context_disagrees",
		"local_mac_ambiguous", "peer_mac_ambiguous", "service_channel_missing_or_mismatch",
		"peer_query_budget_exhausted", "no_verified_eligible_service_match", discovery.CompletedServiceScanNoMatch,
		"ambiguous_service_match", "target_not_approved", "transport_error", "invalid_response",
		"authentication_required_or_rejected", "action_not_allowlisted", "response_limit",
		"tls_untrusted_root", "tls_hostname_mismatch", "tls_certificate_invalid", "tls_handshake_error",
		"tls_pin_invalid", "tls_pin_mismatch", "trust_store_failed", "transport_timeout",
		"tcp_connection_refused", "dns_resolution_error", "http_redirect_denied",
		"http_client_error", "http_server_error", "http_unexpected_status", "http_unauthorized",
		"auth_credentials_missing", "auth_challenge_unsupported", "auth_challenge_invalid",
		"auth_digest_rejected", "auth_retry_suppressed", "http_forbidden", "http_service_unavailable",
		"soap_fault", "soap_not_authorized", "cancelled", "budget_exceeded":
		return reason
	case "":
		return "reason_unavailable"
	default:
		return "reason_unclassified"
	}
}
