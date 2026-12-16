package app

import (
	"strconv"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/tr064"
)

// Diagnostic-only values. Neither agreement nor a candidate width grants
// measurement authority, and missing opposite-side evidence stays missing.
type PeerQualificationComparison struct {
	MatchKind                  string     `json:"match_kind"`
	CandidateState             string     `json:"candidate_state"`
	CandidateWidthMHz          int        `json:"candidate_width_mhz,omitempty"`
	ReferenceState             string     `json:"reference_state"`
	ReferenceWidthMHz          int        `json:"reference_width_mhz,omitempty"`
	ReferenceObservedAt        *time.Time `json:"reference_observed_at,omitempty"`
	SameSideCompare            string     `json:"same_side_compare"`
	ReciprocalCandidateCompare string     `json:"reciprocal_candidate_compare"`
	ReciprocalReferenceCompare string     `json:"reciprocal_reference_compare"`
	ReferencePairCompare       string     `json:"reference_pair_compare"`
	Qualification              string     `json:"qualification"`

	ReferenceReason string `json:"reference_reason"`
	ScopeGroup      string `json:"scope_group"`
}

func qualificationWidth(n int) bool {
	switch n {
	case 20, 40, 80, 160, 320:
		return true
	}
	return false
}

func stationCandidate(e tr064.PeerStationEvidence) (kind, state string, width int) {
	kind = "none"
	switch {
	case e.Matching > 1:
		kind = "ambiguous"
	case e.Matching == 1 && e.MACMatches == 1 && e.MLDMatches == 1:
		kind = "direct_and_mld"
	case e.Matching == 1 && e.MACMatches == 1 && e.MLDMatches == 0:
		kind = "direct"
	case e.Matching == 1 && e.MACMatches == 0 && e.MLDMatches == 1:
		kind = "mld_only"
	}
	if e.State != "candidate_only" || e.Matching != 1 || e.Active != 1 || e.FrequencyState != "match" || e.RemoteState != "0" || e.BSSIDState == "mismatch" || kind == "none" {
		return kind, "not_qualified", 0
	}
	for _, f := range e.WidthFields {
		if f.Field != "channel_width" && f.Field != "bandwidth" && f.Field != "bw" {
			continue
		}
		if f.State != "candidate_only" || !qualificationWidth(f.Value) {
			continue
		}
		if width != 0 && width != f.Value {
			return kind, "width_conflict", 0
		}
		width = f.Value
	}
	if width == 0 {
		return kind, "width_unavailable", 0
	}
	return kind, "candidate_only", width
}

func qualificationReference(ext *discovery.ExtendedReport, acquired time.Time, device string, s PeerQualificationSide) (string, string, int, *time.Time) {
	if ext.Truncated {
		return "truncated", "reference_inventory_truncated", 0, nil
	}
	var field *discovery.ExtendedField
	for i := range ext.Fields {
		f := &ext.Fields[i]
		if f.DeviceID != device || f.PeerID != s.PeerID || f.ScopeID != s.LinkID || f.Band != s.Band ||
			f.Scope != "peer" || f.Source != "tr064/GetSpecificAssociatedDeviceInfo" || f.Field != "peer_channel_width" || f.Unit != "MHz" || f.Direction != "" {
			continue
		}
		if field != nil {
			return "ambiguous", "duplicate_reference_fields", 0, nil
		}
		field = f
	}
	if field == nil {
		return "not_available", "no_reference_field", 0, nil
	}
	if field.State != "verified_read" {
		return field.State, safeQualificationReferenceReason(field.Limit), 0, nil
	}
	n, err := strconv.Atoi(field.Value)
	if err != nil || !qualificationWidth(n) || field.ObservedAt.IsZero() || field.ObservedAt.Before(acquired) {
		return "invalid_reference", "invalid_or_stale_reference", 0, nil
	}
	at := field.ObservedAt
	return "verified_read", safeQualificationReferenceReason(field.Limit), n, &at
}

func qualificationCompare(a, b int) string {
	if a == 0 || b == 0 {
		return "not_available"
	}
	if a == b {
		return "match"
	}
	return "different"
}

func (r *PeerQualificationReport) compareSources(ext *discovery.ExtendedReport) {
	for i := range r.Devices {
		d := &r.Devices[i]
		for j := range d.Sides {
			s := &d.Sides[j]
			c := &s.Comparison
			c.MatchKind, c.CandidateState, c.CandidateWidthMHz = stationCandidate(s.Evidence)
			c.ReferenceState, c.ReferenceReason, c.ReferenceWidthMHz, c.ReferenceObservedAt = qualificationReference(ext, r.AcquiredAt, d.DeviceID, *s)
			c.ScopeGroup = qualificationScopeGroup(s)
			c.SameSideCompare = qualificationCompare(c.CandidateWidthMHz, c.ReferenceWidthMHz)
		}
	}
	for i := range r.Devices {
		d := &r.Devices[i]
		for j := range d.Sides {
			s := &d.Sides[j]
			c := &s.Comparison
			c.ReciprocalCandidateCompare, c.ReciprocalReferenceCompare, c.ReferencePairCompare = "not_available", "not_available", "not_available"
			var reverse *PeerQualificationComparison
			count := 0
			for k := range r.Devices {
				other := &r.Devices[k]
				if other.DeviceID != s.PeerID || other.DeviceID == d.DeviceID {
					continue
				}
				for l := range other.Sides {
					p := &other.Sides[l]
					if p.PeerID == d.DeviceID && p.LinkID == s.LinkID && p.Band == s.Band {
						count++
						reverse = &p.Comparison
					}
				}
			}
			if count == 1 {
				c.ReciprocalCandidateCompare = qualificationCompare(c.CandidateWidthMHz, reverse.CandidateWidthMHz)
				c.ReciprocalReferenceCompare = qualificationCompare(c.CandidateWidthMHz, reverse.ReferenceWidthMHz)
				c.ReferencePairCompare = qualificationCompare(c.ReferenceWidthMHz, reverse.ReferenceWidthMHz)
			} else if count > 1 {
				c.ReciprocalCandidateCompare, c.ReciprocalReferenceCompare, c.ReferencePairCompare = "ambiguous", "ambiguous", "ambiguous"
			}
			switch {
			case c.CandidateState == "width_conflict" || c.SameSideCompare == "different" || c.ReciprocalCandidateCompare == "different" || c.ReciprocalReferenceCompare == "different":
				c.Qualification = "candidate_conflict"
			case c.CandidateWidthMHz == 0:
				c.Qualification = "no_candidate"
			case s.MLDAlias || c.MatchKind == "mld_only" || c.MatchKind == "direct_and_mld":
				c.Qualification = "mld_link_identity_unproven"
			case c.SameSideCompare == "match":
				c.Qualification = "candidate_same_side_match"
			default:
				c.Qualification = "candidate_only"
			}
		}
	}
}
