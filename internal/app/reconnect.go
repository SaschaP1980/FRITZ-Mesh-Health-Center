package app

import (
	"context"
	"errors"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/tr064"
)

// Server-owned confirmation and persistence hook, never deserialized.
// The hook must make an uncertain attempt durable before dispatch.
type ReconnectPlan struct {
	Reserve func() bool
	Stage   func(string)
}

type ReconnectResult struct {
	State             string                           `json:"state"`
	Attempted         bool                             `json:"attempted"`
	HTTPStatus        int                              `json:"http_status,omitempty"`
	Loss              bool                             `json:"loss"`
	Return            bool                             `json:"return"`
	SettingsUnchanged bool                             `json:"settings_unchanged"`
	OtherMissing      bool                             `json:"other_missing"`
	Incomplete        bool                             `json:"incomplete"`
	AfterAP           string                           `json:"after_ap,omitempty"`
	AfterBand         string                           `json:"after_band,omitempty"`
	Diagnostic        *tr064.StationQualificationError `json:"station_diagnostic,omitempty"`
	DiagnosticScope   string                           `json:"diagnostic_scope,omitempty"`
}

const (
	reconnectMasterModel = "FRITZ!Box 5690 Pro"
	reconnectMasterFW    = "279.08.51"
	reconnectAPModel     = "FRITZ!Repeater 6000"
	reconnectAPFW        = "253.08.51"
)

// Keep the result vocabulary bounded. Unrecognized private transport
// failures are deliberately not echoed into UI or diagnostics.
func reconnectFailure(err error) string {
	switch tr064.Code(err) {
	case "tls_pin_mismatch", "tls_pin_invalid", "tls_untrusted_root", "tls_hostname_mismatch", "tls_certificate_invalid", "auth_credentials_missing", "auth_digest_rejected", "authentication_required_or_rejected", "http_unauthorized", "http_forbidden", "transport_timeout":
		return tr064.Code(err)
	default:
		if err != nil {
			switch err.Error() {
			case "reconnect_host_settings_blocked", "reconnect_ui_identity_blocked", "reconnect_ui_settings_blocked", "reconnect_ui_rules_blocked", "reconnect_mac_filter_blocked", "reconnect_station_unqualified", "web_login_blocked", "web_challenge_invalid":
				return err.Error()
			}
		}
		return "reconnect_preflight_unavailable"
	}
}

func (e *Engine) runClientReconnect(ctx context.Context, snap *discovery.ClientSnapshot, selection discovery.ClientSelection, mesh discovery.Mesh, master Transport, desc tr064.DeviceDescription, meshService tr064.Service, apPlan *ClientAPPlan, plan *ReconnectPlan) (out ReconnectResult) {
	out.State = "reconnect_selection_changed"
	row := snap.Selected(selection)
	if row == nil || !row.WatchEligible || !row.TestReady || !row.DiagnosticAddress.Is4() || row.ID != discovery.Pseudonym(e.Key, "client_mac", row.Query.MAC) || plan == nil || plan.Reserve == nil {
		return
	}
	stage := func(s string) {
		if plan.Stage != nil {
			plan.Stage(s)
		}
	}
	m, ok := master.(*tr064.Client)
	out.State = "reconnect_firmware_unqualified"
	if !ok || discovery.Product(desc.Model) != reconnectMasterModel || !m.ReconnectFirmware(ctx, desc, reconnectMasterModel, reconnectMasterFW) {
		return
	}
	stage("master_preflight")
	remote := selection.APID != snap.MasterID
	mw, err := tr064.OpenWebSession(ctx, m)
	if err != nil {
		out.State = reconnectFailure(err)
		return
	}
	logout := func(w *tr064.WebSession) bool {
		c, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		return w.Close(c) == nil
	}
	defer func() {
		if !logout(mw) && out.Attempted {
			out.Incomplete, out.State = true, "reconnect_unverified"
		}
	}()
	stationDiagnostic := func(err error, scope string) {
		var d *tr064.StationQualificationError
		if errors.As(err, &d) {
			out.Diagnostic, out.DiagnosticScope = d, scope
		}
	}
	mp, err := mw.QualifyReconnectClient(ctx, row.Query.MAC, row.DiagnosticAddress, remote, true)
	if err != nil {
		out.State = reconnectFailure(err)
		stationDiagnostic(err, "master")
		return
	}
	w, proof, local, localDesc := mw, mp, m, desc
	if remote {
		stage("ap_preflight")
		target, route := resolveClientAP(snap, row, mesh, apPlan)
		out.State = route
		if target == nil || !clientRouteEligible(route) || row.APModel != reconnectAPModel {
			return
		}
		c, err := e.connect(ctx, *target)
		if err != nil {
			out.State = reconnectFailure(err)
			return
		}
		defer c.Close()
		stable := map[string]bool{}
		for _, v := range mesh.Identities {
			stable[v.ID] = true
		}
		candidate := collectorTarget(mesh, c.Address().String(), stable)
		if !collectorTrust(c) || candidate.ID != row.APID || candidate.Model != row.APModel {
			out.State = "reconnect_parent_unqualified"
			return
		}
		local, ok = c.(*tr064.Client)
		out.State = "reconnect_firmware_unqualified"
		if !ok {
			return
		}
		localDesc, _, err = local.Describe(ctx)
		if err != nil || discovery.Product(localDesc.Model) != reconnectAPModel || !local.ReconnectFirmware(ctx, localDesc, reconnectAPModel, reconnectAPFW) {
			return
		}
		parent := func(mac string) bool { return discovery.Pseudonym(e.Key, "mac", mac) == row.APID }
		if !mp.VerifyParent(local.Address(), parent) {
			out.State = "reconnect_parent_unqualified"
			return
		}
		w, err = tr064.OpenWebSession(ctx, local)
		if err != nil {
			out.State = reconnectFailure(err)
			return
		}
		defer func() {
			if !logout(w) && out.Attempted {
				out.Incomplete, out.State = true, "reconnect_unverified"
			}
		}()
		proof, err = w.QualifyReconnectClient(ctx, row.Query.MAC, row.DiagnosticAddress, false, false)
		if err != nil {
			out.State = reconnectFailure(err)
			stationDiagnostic(err, "ap")
			return
		}
	}
	stage("association_preflight")
	if !local.ReconnectAssociationCoverage(ctx, localDesc, row.Query.MAC) {
		out.State = "reconnect_association_coverage_unqualified"
		return
	}
	// Recheck Master settings and all three parent references immediately
	// before the final AP proof and durable one-attempt reservation.
	fresh, err := mw.QualifyReconnectClient(ctx, row.Query.MAC, row.DiagnosticAddress, remote, true)
	if err != nil || !mp.Matches(fresh) || remote && !fresh.VerifyParent(local.Address(), func(mac string) bool { return discovery.Pseudonym(e.Key, "mac", mac) == row.APID }) {
		out.State = "reconnect_preflight_changed"
		stationDiagnostic(err, "master_recheck")
		return
	}
	stage("dispatch_preflight")
	observed := w.ExecuteReconnect(ctx, proof, !remote, func() bool {
		if ctx.Err() != nil || !plan.Reserve() {
			return false
		}
		stage("observing_return")
		return true
	})
	out = ReconnectResult{State: observed.Reason, Attempted: observed.Attempted, HTTPStatus: observed.HTTPStatus, Loss: observed.Loss, Return: observed.Return, SettingsUnchanged: observed.SettingsUnchanged, OtherMissing: observed.OtherMissing, Incomplete: observed.Incomplete, Diagnostic: observed.Diagnostic}
	if observed.Diagnostic != nil {
		out.DiagnosticScope = "local_recheck"
	}
	if !out.Attempted {
		return
	}
	stage("verifying_result")
	// The Master snapshot verifies the new AP and band independently of
	// the local loss/return. Never equate HTTP success with Soll recovery.
	raw, err := m.ReadMesh(ctx, meshService)
	if err != nil {
		out.Incomplete, out.State = true, "reconnect_unverified"
		return
	}
	at := time.Now().UTC()
	afterMesh, err := discovery.ParseMesh(raw, e.Key, at)
	if err != nil {
		out.Incomplete, out.State = true, "reconnect_unverified"
		return
	}
	after, err := discovery.ParseClients(raw, e.Key, afterMesh, selection.MasterID, at)
	if err != nil || after == nil {
		out.Incomplete, out.State = true, "reconnect_unverified"
		return
	}
	count := 0
	for _, v := range after.Rows {
		if v.ID == selection.ID && v.WatchEligible && v.QueryReady && v.Medium == "WLAN" && v.DiagnosticAddress == row.DiagnosticAddress {
			out.AfterAP, out.AfterBand = v.APID, v.Band
			count++
		}
	}
	if count != 1 || out.AfterAP != selection.APID {
		out.Incomplete, out.State = true, "reconnect_unverified"
		return
	}
	// Compare sampled Master settings independently; a changed remote
	// station UID is not promoted into a proven result.
	mAfter, err := mw.QualifyReconnectClient(ctx, row.Query.MAC, row.DiagnosticAddress, remote, true)
	if err != nil || !mp.Matches(mAfter) || remote && !mAfter.VerifyParent(local.Address(), func(mac string) bool { return discovery.Pseudonym(e.Key, "mac", mac) == row.APID }) {
		out.SettingsUnchanged, out.State = false, "reconnect_unverified"
		stationDiagnostic(err, "master_after")
	}
	return
}
