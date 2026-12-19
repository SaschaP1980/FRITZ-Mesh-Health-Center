// Package report constructs shareable reports from a strictly limited evidence vocabulary.
package report

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strings"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/model"
)

var idPattern = regexp.MustCompile("^dev-[0-9a-f]{24}$")
var commitPattern = regexp.MustCompile("^[0-9a-f]{40}$")
var runPattern = regexp.MustCompile("^[0-9a-f]{32}$")
var semverPattern = regexp.MustCompile("^[0-9]{1,3}[.][0-9]{1,3}[.][0-9]{1,3}$")
var safeHashPattern = regexp.MustCompile("^(service|action)-[0-9a-f]{24}$")

func allowed(s string, values ...string) string {
	for _, v := range values {
		if s == v {
			return s
		}
	}
	return "unknown"
}
func id(s string) string {
	if idPattern.MatchString(s) {
		return s
	}
	return "unknown"
}
func status(s model.Status) model.Status {
	return model.Status(allowed(string(s), "unknown", "advertised", "verified_read", "unsupported", "inaccessible", "error", "not_tested"))
}
func finite(v *float64) *float64 {
	if v == nil || math.IsNaN(*v) || math.IsInf(*v, 0) {
		return nil
	}
	n := *v
	return &n
}
func identifier(s string, values ...string) string {
	if safeHashPattern.MatchString(s) {
		return s
	}
	return allowed(s, values...)
}

func cleanAuthentication(a *model.AuthDiagnostic) *model.AuthDiagnostic {
	if a == nil {
		return nil
	}
	v := &model.AuthDiagnostic{
		Outcome:        allowed(a.Outcome, "not_tested", "not_advertised", "read_authentication_unknown", "digest_read_verified", "read_without_challenge", "digest_http_200", "http_200_without_challenge", "authentication_required_or_rejected", "http_unauthorized", "auth_credentials_missing", "auth_challenge_unsupported", "auth_challenge_invalid", "auth_digest_rejected", "auth_retry_suppressed", "http_forbidden", "http_service_unavailable", "soap_fault", "soap_not_authorized", "invalid_response", "action_not_allowlisted", "target_not_approved", "transport_error", "transport_timeout", "cancelled", "budget_exceeded", "response_limit", "http_client_error", "http_server_error", "http_unexpected_status", "http_redirect_denied", "tls_untrusted_root", "tls_hostname_mismatch", "tls_certificate_invalid", "tls_handshake_error", "tls_pin_invalid", "tls_pin_mismatch", "tcp_connection_refused", "dns_resolution_error"),
		Scheme:         allowed(a.Scheme, "", "none", "digest", "other"),
		Algorithm:      allowed(a.Algorithm, "", "MD5", "SHA-256", "unsupported"),
		QOP:            allowed(a.QOP, "", "none", "auth", "unsupported"),
		RetryAttempted: a.RetryAttempted,
	}
	if a.InitialHTTPStatus >= 100 && a.InitialHTTPStatus <= 599 {
		v.InitialHTTPStatus = a.InitialHTTPStatus
	}
	if a.FinalHTTPStatus >= 100 && a.FinalHTTPStatus <= 599 {
		v.FinalHTTPStatus = a.FinalHTTPStatus
	}
	switch a.SOAPFaultCode {
	case 401, 402, 501, 600, 601, 602, 603, 604, 605, 606, 607, 608, 609, 610, 611, 612:
		v.SOAPFaultCode = a.SOAPFaultCode
	}
	return v
}

func cleanCapability(c model.Capability) model.Capability {
	x := model.Capability{
		Service: identifier(c.Service, "MeshTopology", "DeviceInfo", "DeviceConfig", "Hosts", "WLANConfiguration", "LANEthernetInterfaceConfig", "X_AVM-DE_Speedtest", "TR064", "Probe", "Throughput"),
		Action:  identifier(c.Action, "snapshot", "inventory", "GetInfo", "GetStatistics", "GetDeviceLog", "GetSecurityPort", "GetTotalAssociations", "GetHostNumberOfEntries", "X_AVM-DE_GetMeshListPath", "X_AVM-DE_GetHostListPath", "Reboot", "SetConfig", "ResetStatistics", "FactoryReset"),
		Field:   allowed(c.Field, "", "current_channel", "channel_utilization", "primary_freq", "channel_width", "current_link_rate_rx", "current_link_rate_tx", "rcpi", "rsni", "uptime", "device_log_lines", "security_port", "channel", "total_associations", "total_packets_sent", "total_packets_received", "total_bytes_sent", "total_bytes_received", "errors_sent", "errors_received", "enabled_tcp", "enabled_udp", "enabled_udp_bidirect", "wan_enabled_tcp", "wan_enabled_udp", "port_tcp", "port_udp", "port_udp_bidirect", "speedtest_byte_count", "speedtest_packet_count", "speedtest_kbits_current", "speedtest_kbits_avg", "speedtest_pps_current", "speedtest_pps_avg", "cpu_load", "retries", "iperf_protocol", "actual_goodput", "service_description", "mesh_topology", "auth_transport", "master_identity"),
		Source:  allowed(c.Source, "", "manufacturer_mesh_schema", "tr064_description", "tr064_soap", "local_policy"),
		Status:  status(c.Status), ObservedAt: c.ObservedAt.UTC(),
		Unit:           allowed(c.Unit, "", "kbit/s", "percent", "channel", "kHz", "dBm", "dB", "seconds", "count", "bytes", "packets", "packets/s", "port"),
		Direction:      allowed(c.Direction, "", "rx", "tx", "local"),
		ErrorClass:     allowed(c.ErrorClass, "", "target_not_approved", "transport_error", "invalid_response", "authentication_required_or_rejected", "action_not_allowlisted", "response_limit", "cancelled", "budget_exceeded", "not_advertised", "mesh_schema_invalid", "identity_conflict", "unsupported_protocol", "tls_untrusted_root", "tls_hostname_mismatch", "tls_certificate_invalid", "tls_handshake_error", "tls_pin_invalid", "tls_pin_mismatch", "trust_store_failed", "transport_timeout", "tcp_connection_refused", "dns_resolution_error", "http_redirect_denied", "http_client_error", "http_server_error", "http_unexpected_status", "http_unauthorized", "auth_credentials_missing", "auth_challenge_unsupported", "auth_challenge_invalid", "auth_digest_rejected", "auth_retry_suppressed", "http_forbidden", "http_service_unavailable", "soap_fault", "soap_not_authorized"),
		Limits:         allowed(c.Limits, "", "management_plane_only", "not_goodput", "historical_speedtest_only", "not_executed", "unknown_semantics", "not_advertised", "content_withheld", "no_load_test", "not_verified_on_device", "firmware_counter_unavailable", "firmware_unknown", "channel_context_unknown", "conflicting_link_evidence", "auth_blocked", "service_unavailable", "preflight_already_attempted"),
		Authentication: cleanAuthentication(c.Authentication),
	}
	if c.Instance != "" {
		x.Instance = id(c.Instance)
	}
	if c.PeerID != "" && idPattern.MatchString(c.PeerID) {
		x.PeerID = c.PeerID
		x.LinkMedium = allowed(c.LinkMedium, "LAN", "WLAN", "PLC")
	}
	if c.Interface != nil && idPattern.MatchString(c.Interface.ID) {
		v := c.Interface
		ctx := &model.InterfaceContext{ID: v.ID, Mode: allowed(v.Mode, "unknown", "AP", "AP_GUEST", "ATACLIENT", "WDS_REPEATER", "REPEATER", "HS_2.0", "AP_OWE", "AP_GUEST_OWE", "HS_2.0_OWE", "STATION", "AP_UNSPECIFIED", "AP_UNSPECIFIED_MLD", "AP_MLD", "AP_GUEST_MLD", "AP_HOTSPOT_MLD", "STATION_MLD", "REPEATER_MLD"), Band: allowed(v.Band, "unknown", "2.4 GHz", "5 GHz", "6 GHz"), ChannelContext: allowed(v.ChannelContext, "unknown", "valid")}
		for _, radio := range v.RadioIDs {
			if idPattern.MatchString(radio) && len(ctx.RadioIDs) < 32 {
				ctx.RadioIDs = append(ctx.RadioIDs, radio)
			}
		}
		x.Interface = ctx
	}
	switch x.Source {
	case "manufacturer_mesh_schema":
		x.EvidenceRef = "mesh_snapshot"
	case "tr064_description", "tr064_soap":
		x.EvidenceRef = "local_inventory"
		if idPattern.MatchString(x.Instance) {
			x.EvidenceRef = x.Instance
		}
	}
	if x.Status == model.VerifiedRead && x.Field != "unknown" && x.Field != "" {
		x.Value = finite(c.Value)
	}
	if c.Text != nil && x.Status == model.VerifiedRead {
		v := allowed(*c.Text, "20 MHz", "40 MHz", "80 MHz", "160 MHz", "80+80 MHz", "320 MHz", "enabled", "disabled", "http_unauthenticated", "https", "https_pki", "https_pinned")
		if v != "unknown" {
			x.Text = &v
		}
	}
	return x
}

// Sanitize never copies arbitrary error strings, endpoints, device names, SSIDs,
// serial numbers, SOAP output maps, or credential fields.
func Sanitize(r model.Report) model.Report {
	out := model.Report{SchemaVersion: 1, StartedAt: r.StartedAt.UTC(), EndedAt: r.EndedAt.UTC(), CompletionStatus: allowed(r.CompletionStatus, "complete", "partial", "cancelled", "failed"), ToolVersion: "unknown", SourceCommit: "unknown", RunID: "unknown"}
	out.RunKind = allowed(r.RunKind, "discovery", "authentication_test", "throughput_test", "latency_test", "mesh_telemetry", "extended_discovery", "peer_qualification")
	if out.RunKind == "throughput_test" && r.Throughput != nil {
		out.Throughput = cleanThroughput(r.Throughput)
	}
	if out.RunKind == "throughput_test" && out.CompletionStatus == "complete" &&
		(out.Throughput == nil || out.Throughput.SenderKbitS == nil || out.Throughput.ReceiverAggregateKbitS == nil) {
		out.CompletionStatus = "partial"
	}
	out.TargetScope = r.TargetScope
	out.TargetScope.Authorization = allowed(r.TargetScope.Authorization, "", "explicit_start_request", "explicit_monitoring_session")
	out.ProbeParameters = r.ProbeParameters
	out.MeasurementContext = model.MeasurementContext{Medium: "unknown", Provenance: "unknown"}
	if r.MeasurementContext.SourceTarget > 0 && r.MeasurementContext.SourceTarget <= r.TargetScope.Requested && r.MeasurementContext.SourceTarget <= 16 {
		out.MeasurementContext.SourceTarget = r.MeasurementContext.SourceTarget
		out.MeasurementContext.Provenance = "owner_declared"
		out.MeasurementContext.Medium = allowed(r.MeasurementContext.Medium, "LAN", "WLAN", "unknown")
	}
	for _, a := range r.TargetAttempts {
		if a.Index < 1 || a.Index > 16 {
			continue
		}
		v := model.TargetAttempt{Index: a.Index, DeviceID: id(a.DeviceID), IdentityEvidence: allowed(a.IdentityEvidence, "unverified", "snapshot_address_only", "direct_model_and_address"), TR064Status: status(a.TR064Status), ProbeStatus: status(a.ProbeStatus)}
		if idPattern.MatchString(a.CandidateID) {
			v.CandidateID = a.CandidateID
		}
		v.ErrorClass = cleanCapability(model.Capability{ErrorClass: a.ErrorClass}).ErrorClass
		out.TargetAttempts = append(out.TargetAttempts, v)
	}
	if runPattern.MatchString(r.RunID) {
		out.RunID = r.RunID
	}
	if semverPattern.MatchString(r.ToolVersion) {
		out.ToolVersion = r.ToolVersion
	}
	if commitPattern.MatchString(r.SourceCommit) {
		out.SourceCommit = r.SourceCommit
	}
	if r.MeshSchema != "" {
		out.MeshSchema = discovery.Firmware(r.MeshSchema)
		out.MeshSchemaCompatibility = discovery.SchemaCompatibility(out.MeshSchema)
	}
	for _, d := range r.Devices {
		v := model.Device{ID: id(d.ID), Model: discovery.Product(d.Model), Firmware: discovery.Firmware(d.Firmware), Role: allowed(d.Role, "master", "slave", "manual", "unknown"), Reachability: status(d.Reachability), Uplink: allowed(d.Uplink, "LAN", "WLAN", "PLC", "unknown"), ParentEvidence: allowed(d.ParentEvidence, "mesh_master", "inferred_unique_shortest_path", "ambiguous", "unknown", "identity_conflict")}
		v.AuthPreflight = cleanAuthentication(d.AuthPreflight)
		if d.ParentID != "" {
			v.ParentID = id(d.ParentID)
		}
		for _, c := range d.Capabilities {
			v.Capabilities = append(v.Capabilities, cleanCapability(c))
		}
		out.Devices = append(out.Devices, v)
	}
	for _, m := range r.Measurements {
		v := model.Measurement{DeviceID: id(m.DeviceID), Metric: allowed(m.Metric, "icmp_rtt", "tcp_connect"), Unit: allowed(m.Unit, "ms"), Status: status(m.Status), Sent: m.Sent, Received: m.Received, Timeouts: m.Timeouts, Attempted: m.Attempted, Errors: m.Errors, StartedAt: m.StartedAt.UTC(), EndedAt: m.EndedAt.UTC(), LossPercent: finite(m.LossPercent), MeanRTT: finite(m.MeanRTT), MeanAdjacentVariation: finite(m.MeanAdjacentVariation)}
		for _, n := range m.Samples {
			if !math.IsNaN(n) && !math.IsInf(n, 0) {
				v.Samples = append(v.Samples, n)
			}
		}
		out.Measurements = append(out.Measurements, v)
	}
	// Always communicate the measurement boundary, with no free-form input copied.
	out.Limitations = []string{
		"Read-only discovery; no reboot, configuration write, service activation or throughput load test.",
		"Management-plane ICMP and reported link rates are not application goodput.",
		"Successful reads without a Digest challenge do not prove credential acceptance. Digest rejection does not establish whether credentials, rights or server compatibility caused it.",
		"After terminal authentication failure, further protected reads are not tested; HTTP 503 stops remaining SOAP reads for that target. Service descriptions and ICMP remain independent.",
		"ICMP to a resolved private address does not verify its device identity. Snapshot-address-only correlations are not authenticated identities.",
		"Measurement attachment is owner-declared, not a verified forwarding path.",
		"Mesh parent relationships are inferred from connected graph paths, not independently verified.",
		"Radio IDs identify reported associations, not a verified number of physical radios. Logical interfaces are retained separately.",
		"Schema 9.5 uses observed compatible fields only; schema 9.6 is provisionally enabled pending full qualification (#51). Full manufacturer schema compatibility is not asserted.",
		"Missing, denied or untested capabilities are not healthy or zero-valued measurements.",
		"Future client Wi-Fi paths without connected clients cannot be directly measured.",
	}
	if out.RunKind == "throughput_test" {
		out.Limitations[0] = "Explicitly confirmed bounded TCP upload experiment; no reboot, configuration write, service activation or counter reset."
		out.Limitations = append(out.Limitations, "TCP socket-write rate is sender-side, can include buffering and a 24-byte legacy header, and is not receiver goodput. Receiver statistics aggregate incoming speedtest traffic across ports/clients, including possible overhead; no per-flow attribution. Counter reset/wrap or unchanged counters are inconclusive. The finite byte/time budget does not establish maximum capacity. No reverse, UDP, or automatic test.")
	}
	if out.RunKind == "mesh_telemetry" {
		out.Limitations = append(out.Limitations, "Master-only snapshot; no direct slave reachability or authentication, no ICMP, no full discovery. Observed_at is local snapshot acquisition time, not manufacturer measurement time; freshness and update cadence unknown. Complete means snapshot acquisition, not healthy mesh.")
	}
	if out.RunKind == "latency_test" {
		out.Limitations = append(out.Limitations, "Targeted bounded ICMP only; no HTTPS, SOAP, authentication or mesh discovery. A reply is not verified physical device identity.")
	}
	if out.RunKind == "authentication_test" {
		out.Limitations = append(out.Limitations, "Targeted authentication test only: one device description, DeviceInfo service and GetInfo read; no mesh discovery or ICMP.")
	}
	if out.CompletionStatus != "complete" {
		out.Limitations = append(out.Limitations, "The run is partial, failed or cancelled; unobserved values remain unknown.")
	}
	return out
}

func JSON(r model.Report) ([]byte, error) { return json.MarshalIndent(Sanitize(r), "", "  ") }

func Markdown(r model.Report) []byte {
	r = Sanitize(r)
	var b strings.Builder
	fmt.Fprintf(&b, "# FMHC Capability Discovery\n\nVersion: %s · Source: %s\n\nRun: %s · Status: %s · Mesh schema: %s\n\n", r.ToolVersion, r.SourceCommit, r.RunID, r.CompletionStatus, r.MeshSchema)
	fmt.Fprintf(&b, "Run kind: %s · Mesh schema coverage: %s\n\n", r.RunKind, r.MeshSchemaCompatibility)
	fmt.Fprintf(&b, "Started: %s · Ended: %s\n\n", r.StartedAt.Format("2006-01-02T15:04:05Z"), r.EndedAt.Format("2006-01-02T15:04:05Z"))
	s := r.TargetScope
	fmt.Fprintf(&b, "Target scope: confirmed=%t, requested=%d, attempted=%d; mesh snapshot=%t, directly verified members=%d/%d. Authorization: %s.\n\n", s.Confirmed, s.Requested, s.Attempted, s.MeshSnapshotAvailable, s.DirectlyVerifiedMeshMembers, s.MeshMembers, s.Authorization)
	p := r.ProbeParameters
	fmt.Fprintf(&b, "ICMP requested=%t; configured count=%d, interval=%d ms, timeout=%d ms, payload=%d bytes.\n\n", p.Enabled, p.Count, p.IntervalMS, p.TimeoutMS, p.PayloadBytes)
	fmt.Fprintf(&b, "Measurement attachment: target %d, medium %s, provenance %s.\n\n", r.MeasurementContext.SourceTarget, r.MeasurementContext.Medium, r.MeasurementContext.Provenance)
	b.WriteString("| Target | Attempt identity | Candidate | Identity evidence | TR-064 | Error | ICMP |\n|---|---|---|---|---|---|---|\n")
	for _, a := range r.TargetAttempts {
		fmt.Fprintf(&b, "| %d | %s | %s | %s | %s | %s | %s |\n", a.Index, a.DeviceID, a.CandidateID, a.IdentityEvidence, a.TR064Status, a.ErrorClass, a.ProbeStatus)
	}
	b.WriteString("\n| Device | Model | Firmware | Role | Parent | Uplink | Evidence | Reachability |\n|---|---|---|---|---|---|---|---|\n")
	for _, d := range r.Devices {
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s | %s | %s |\n", d.ID, d.Model, d.Firmware, d.Role, d.ParentID, d.Uplink, d.ParentEvidence, d.Reachability)
	}
	for _, d := range r.Devices {
		fmt.Fprintf(&b, "\n## %s\n\n", d.ID)
		if a := d.AuthPreflight; a != nil {
			fmt.Fprintf(&b, "Authentication preflight: %s; HTTP %d → %d; scheme=%s algorithm=%s qop=%s retry attempted=%t SOAP fault=%d. Zero status/fault means no observed code.\n\n", a.Outcome, a.InitialHTTPStatus, a.FinalHTTPStatus, a.Scheme, a.Algorithm, a.QOP, a.RetryAttempted, a.SOAPFaultCode)
		}
		fmt.Fprintf(&b, "| Service | Action | Field | Status | Value | Unit | Direction | Source | Observed (UTC) | Evidence | Error / limits | Peer / medium | Interface / radio | Authentication |\n|---|---|---|---|---|---|---|---|---|---|---|---|---|---|\n")
		for _, c := range d.Capabilities {
			v := "—"
			if c.Value != nil {
				v = fmt.Sprintf("%g", *c.Value)
			} else if c.Text != nil {
				v = *c.Text
			}
			ctx := ""
			if c.Interface != nil {
				ctx = strings.Join([]string{c.Interface.ID, c.Interface.Mode, c.Interface.Band, c.Interface.ChannelContext, strings.Join(c.Interface.RadioIDs, ", ")}, " / ")
			}
			auth := ""
			if a := c.Authentication; a != nil {
				auth = fmt.Sprintf("%s; HTTP %d → %d; %s/%s/%s; retry=%t; SOAP=%d", a.Outcome, a.InitialHTTPStatus, a.FinalHTTPStatus, a.Scheme, a.Algorithm, a.QOP, a.RetryAttempted, a.SOAPFaultCode)
			}
			fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s | %s | %s | %s | %s | %s | %s | %s | %s |\n", c.Service, c.Action, c.Field, c.Status, v, c.Unit, c.Direction, c.Source, c.ObservedAt.Format("2006-01-02T15:04:05Z"), c.EvidenceRef, strings.TrimSpace(c.ErrorClass+" "+c.Limits), strings.TrimSpace(c.PeerID+" "+c.LinkMedium), ctx, auth)
		}
	}
	if t := r.Throughput; t != nil {
		fmt.Fprintf(&b, "\n## Bounded TCP upload\n\nOutcome: %s; port=%d; budget=%d bytes / %d s; written=%d bytes; write interval=%.3f s; receiver evidence=%s.\n\n", t.Outcome, t.Port, t.MaxBytes, t.MaxSeconds, t.BytesWritten, t.WriteSeconds, t.ReceiverEvidence)
		if t.SenderKbitS != nil {
			fmt.Fprintf(&b, "Sender socket-write rate: %.2f kbit/s (not receiver goodput).\n\n", *t.SenderKbitS)
		}
		if t.ReceiverDeltaBytes != nil && t.ReceiverAggregateKbitS != nil {
			fmt.Fprintf(&b, "Aggregate receiver counter delta: %d bytes over %.3f s, %.2f kbit/s (not per-flow goodput).\n\n", *t.ReceiverDeltaBytes, t.ReceiverWindowSeconds, *t.ReceiverAggregateKbitS)
		}
	}
	b.WriteString("\n## Measurements\n\n| Device | Metric | Status | Attempted | Sent | Received | Timeouts | Errors | Mean RTT (ms) | Loss (%) | Mean adjacent variation (ms) |\n|---|---|---|---:|---:|---:|---:|---:|---:|---:|---:|\n")
	value := func(v *float64) string {
		if v == nil {
			return "—"
		}
		return fmt.Sprintf("%.2f", *v)
	}
	for _, m := range r.Measurements {
		fmt.Fprintf(&b, "| %s | %s | %s | %d | %d | %d | %d | %d | %s | %s | %s |\n", m.DeviceID, m.Metric, m.Status, m.Attempted, m.Sent, m.Received, m.Timeouts, m.Errors, value(m.MeanRTT), value(m.LossPercent), value(m.MeanAdjacentVariation))
	}
	b.WriteString("\n## Limits\n")
	for _, l := range r.Limitations {
		fmt.Fprintf(&b, "- %s\n", l)
	}
	return []byte(b.String())
}
