package tr064

import (
	"context"
	"errors"
	"time"
)

// ReconnectTrace is bounded, contains only fixed vocabulary and counts, and
// is owned by a single synchronous reconnect operation. No device identities,
// paths, session tokens, response bodies or arbitrary error text are retained.
const ReconnectTraceLimit = 160

type ReconnectTrace struct {
	Steps     []ReconnectTraceStep `json:"steps"`
	Truncated bool                 `json:"truncated"`
	started   time.Time
}

type ReconnectTraceStep struct {
	ElapsedMS      *int64                   `json:"elapsed_ms,omitempty"`
	HTTPDurationMS *int64                   `json:"http_duration_ms,omitempty"`
	Scope          string                   `json:"scope"`
	Step           string                   `json:"step"`
	Outcome        string                   `json:"outcome"`
	Reason         string                   `json:"reason,omitempty"`
	HTTPStatus     int                      `json:"http_status,omitempty"`
	Rows           *int                     `json:"rows,omitempty"`
	Counts         *StationMatchCounts      `json:"counts,omitempty"`
	HostUIDs       *HostUIDCounts           `json:"host_uids,omitempty"`
	ParentCounts   *ParentCorrelationCounts `json:"parent_counts,omitempty"`
	DHCP           *ReconnectDHCPEvidence   `json:"dhcp_evidence,omitempty"`
}

// HostUIDCounts is anonymous classification of valid host references.
type HostUIDCounts struct {
	Total         int  `json:"total"`
	Active        int  `json:"active"`
	Inactive      int  `json:"inactive"`
	Unknown       int  `json:"unknown"`
	ActivePresent bool `json:"active_present"`
	available     bool
}

// ParentCorrelationCounts contains only anonymous observed cardinalities.
// Seen counters may be partial when a predicate rejects early. An omitted
// field means that its evidence was not reached, invalid, or out of bounds.
type ParentCorrelationCounts struct {
	HostCandidatesSeen          *int `json:"host_candidates_seen,omitempty"`
	HostMACMatchesSeen          *int `json:"host_mac_matches_seen,omitempty"`
	HostIPMatchesSeen           *int `json:"host_ip_matches_seen,omitempty"`
	HostActiveSeen              *int `json:"host_active_seen,omitempty"`
	MeshUIDs                    *int `json:"mesh_uids,omitempty"`
	LinkContainers              *int `json:"link_containers,omitempty"`
	ConnectedWLANSeen           *int `json:"connected_wlan_seen,omitempty"`
	TopologySelfSeen            *int `json:"topology_self_seen,omitempty"`
	TopologyPeerSeen            *int `json:"topology_peer_seen,omitempty"`
	MeshMACCount                *int `json:"mesh_mac_count,omitempty"`
	MeshMACConflicts            *int `json:"mesh_mac_conflicts,omitempty"`
	HostPrimaryMACMatchesSeen   *int `json:"host_primary_mac_matches_seen,omitempty"`
	HostInterfaceMACMatchesSeen *int `json:"host_interface_mac_matches_seen,omitempty"`
	HostMissingMACSeen          *int `json:"host_missing_mac_seen,omitempty"`
	HostInvalidMACSeen          *int `json:"host_invalid_mac_seen,omitempty"`
	HostUnmatchedMACSeen        *int `json:"host_unmatched_mac_seen,omitempty"`
	HostMACListMatchesSeen      *int `json:"host_maclist_matches_seen,omitempty"`
	HostMACListMissingSeen      *int `json:"host_maclist_missing_seen,omitempty"`
	HostMACListInvalidSeen      *int `json:"host_maclist_invalid_seen,omitempty"`
	HostMACListValidSeen        *int `json:"host_maclist_valid_seen,omitempty"`
}

func parentCount(n int) *int {
	if n < 0 || n > 100000 {
		return nil
	}
	return &n
}

type reconnectTraceKey struct{}
type reconnectTraceContext struct {
	trace *ReconnectTrace
	scope string
}

func WithReconnectTrace(ctx context.Context, trace *ReconnectTrace, scope string) context.Context {
	if trace != nil && trace.started.IsZero() {
		trace.started = time.Now()
	}
	return context.WithValue(ctx, reconnectTraceKey{}, reconnectTraceContext{trace: trace, scope: scope})
}

type preflightError struct {
	reason string
	cause  error
}

func (e *preflightError) Error() string { return e.reason }
func (e *preflightError) Unwrap() error { return e.cause }

func preflightReject(reason string) error { return &preflightError{reason: reason, cause: ErrResponse} }

func traceReason(err error) string {
	var detail *preflightError
	var station *StationQualificationError
	switch {
	case errors.As(err, &detail):
		return detail.reason
	case errors.As(err, &station):
		return "reconnect_station_unqualified"
	case errors.Is(err, errWebLoginBlocked):
		return "web_login_blocked"
	case errors.Is(err, errWebChallenge):
		return "web_challenge_invalid"
	case errors.Is(err, errWebLogout):
		return "web_logout_unverified"
	default:
		for _, code := range []string{"reconnect_dhcp_evidence_conflicting", "reconnect_host_settings_blocked", "reconnect_ui_identity_blocked", "reconnect_ui_settings_blocked", "reconnect_ui_rules_blocked", "reconnect_mac_filter_blocked"} {
			if err.Error() == code {
				return code
			}
		}
		// Code deliberately returns only an allowlisted transport class.
		return Code(err)
	}
}

// TraceReconnect records an app-level check, never arbitrary error strings.
func TraceReconnect(ctx context.Context, step string, err error) {
	traceReconnect(ctx, step, err, 0, nil, nil)
}

func TraceReconnectCheck(ctx context.Context, step string, ok bool) {
	var err error
	if !ok {
		err = ErrResponse
	}
	TraceReconnect(ctx, step, err)
}

func traceReconnect(ctx context.Context, step string, err error, status int, rows *int, counts *StationMatchCounts) {
	v, ok := ctx.Value(reconnectTraceKey{}).(reconnectTraceContext)
	if !ok || v.trace == nil {
		return
	}
	switch v.scope {
	case "master", "ap", "master_recheck", "local_recheck":
	default:
		return
	}
	switch step {
	case "selection", "firmware", "device_info", "web_origin", "web_session", "challenge_parse", "challenge_response", "http_challenge", "http_login", "http_logout", "logout", "http_lan", "lan_parse", "http_wlan", "wlan_parse", "station_selection", "host_inactive_ip_history", "host_correlation", "http_item", "item_parse", "item_selection", "item_uid_match", "http_edit_device", "page_edit_device", "settings_identity", "http_wSet", "page_wSet", "settings_mac_filter", "setting_ipv4.dhcp.alwaysSameIp", "setting_netAccess.kisi.isDeviceBlocked", "setting_netAccess.portRules.ipv4.exposedHost", "setting_netAccess.portRules.ipv6.exposedHost", "setting_netAccess.portRules.ipv4.rules", "setting_netAccess.portRules.ipv6.rules", "setting_netAccess.portRules.ipv4.igd", "settings_profile", "settings", "qualification", "ap_route", "ap_connect", "ap_identity", "ap_describe", "parent_correlation", "dhcp_agreement", "dhcp_master_role", "dhcp_ap_role", "association_coverage", "master_proof_match", "local_proof_match", "final_wlan_parse", "final_item_parse", "final_station_match", "final_item_match", "final_preflight", "reservation", "http_disconnect":
	default:
		return
	}
	if len(v.trace.Steps) >= ReconnectTraceLimit {
		v.trace.Truncated = true
		return
	}
	elapsed := time.Since(v.trace.started).Milliseconds()
	r := ReconnectTraceStep{Scope: v.scope, Step: step, Outcome: "pass", ElapsedMS: &elapsed}
	if err != nil {
		r.Outcome, r.Reason = "fail", traceReason(err)
	}
	if status >= 100 && status <= 599 {
		r.HTTPStatus = status
		if status != 200 && err == nil {
			r.Outcome, r.Reason = "fail", "http_unexpected_status"
		}
	}
	if err == nil && rows != nil && *rows >= 0 && *rows <= 512 {
		n := *rows
		r.Rows = &n
	}
	if counts != nil {
		c := *counts
		r.Counts = &c
	}
	v.trace.Steps = append(v.trace.Steps, r)
}

// Record the actual elapsed HTTP call, distinct from the cumulative
// monotonic step offset. Older persisted traces omit both timing fields.
func traceReconnectHTTP(ctx context.Context, step string, err error, status int, start time.Time) {
	v, ok := ctx.Value(reconnectTraceKey{}).(reconnectTraceContext)
	if !ok || v.trace == nil {
		return
	}
	before := len(v.trace.Steps)
	traceReconnect(ctx, step, err, status, nil, nil)
	if len(v.trace.Steps) == before+1 {
		ms := time.Since(start).Milliseconds()
		v.trace.Steps[before].HTTPDurationMS = &ms
	}
}

func traceHostUIDs(ctx context.Context, err error, stats *HostUIDCounts) {
	v, ok := ctx.Value(reconnectTraceKey{}).(reconnectTraceContext)
	if !ok || v.trace == nil {
		return
	}
	before := len(v.trace.Steps)
	TraceReconnect(ctx, "host_correlation", err)
	if len(v.trace.Steps) == before+1 && stats != nil && stats.available {
		c := *stats
		c.available = false
		v.trace.Steps[before].HostUIDs = &c
	}
}

func traceParentCounts(ctx context.Context, err error, stats *ParentCorrelationCounts) {
	v, ok := ctx.Value(reconnectTraceKey{}).(reconnectTraceContext)
	if !ok || v.trace == nil {
		return
	}
	before := len(v.trace.Steps)
	TraceReconnect(ctx, "parent_correlation", err)
	if len(v.trace.Steps) == before+1 && stats != nil && *stats != (ParentCorrelationCounts{}) {
		c := *stats
		v.trace.Steps[before].ParentCounts = &c
	}
}

type ReconnectDHCPEvidence struct {
	MasterHost string `json:"master_host"`
	MasterUI   string `json:"master_ui"`
	APHost     string `json:"ap_host"`
	APUI       string `json:"ap_ui"`
}

func reconnectDHCPState(v any, present bool) string {
	switch {
	case !present:
		return "missing"
	case reconnectFlag(v, "1"):
		return "reserved"
	case reconnectFlag(v, "0"):
		return "dynamic"
	default:
		return "invalid"
	}
}

func reconnectDHCPStates(p *ReconnectProof) (string, string) {
	if p == nil {
		return "missing", "missing"
	}
	host, hostPresent := p.host["static_dhcp"]
	dhcp, _ := reconnectPath(p.device, "ipv4.dhcp").(reconnectObject)
	ui, uiPresent := dhcp["alwaysSameIp"]
	return reconnectDHCPState(host, hostPresent), reconnectDHCPState(ui, uiPresent)
}

// TraceReconnectDHCPAgreement records only normalized DHCP classifications.
func TraceReconnectDHCPAgreement(ctx context.Context, master, ap *ReconnectProof, err error) {
	v, ok := ctx.Value(reconnectTraceKey{}).(reconnectTraceContext)
	if !ok || v.trace == nil {
		return
	}
	before := len(v.trace.Steps)
	TraceReconnect(ctx, "dhcp_agreement", err)
	if len(v.trace.Steps) == before+1 {
		mh, mu := reconnectDHCPStates(master)
		ah, au := reconnectDHCPStates(ap)
		v.trace.Steps[before].DHCP = &ReconnectDHCPEvidence{MasterHost: mh, MasterUI: mu, APHost: ah, APUI: au}
	}
}
