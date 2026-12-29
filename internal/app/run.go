// Package app orchestrates a single, cancellable discovery run.
package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/netip"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/adaptive"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/model"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/probe"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/report"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/telemetry"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/tr064"
)

type Target struct {
	Endpoint    string             `json:"endpoint"`
	Username    string             `json:"username"`
	Password    string             `json:"password"`
	Fingerprint string             `json:"fingerprint"`
	Preparation *TargetPreparation `json:"-"`
}

// TargetPreparation is an internal, server-owned hook. JSON cannot set it.
// It must persist and return an exact pin before the transport is created.
type TargetPreparation struct {
	Pin func(context.Context) (string, error)
}

func (e *Engine) connect(ctx context.Context, t Target) (Transport, error) {
	if t.Preparation != nil {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		pin, err := t.Preparation.Pin(ctx)
		if err != nil {
			return nil, err
		}
		if pin == "" {
			return nil, tr064.ErrPinInvalid
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		t.Fingerprint = pin
		t.Preparation = nil
	}
	return e.Factory(ctx, t)
}

type Config struct {
	Targets             []Target                   `json:"targets"`
	Confirmed           bool                       `json:"confirmed"`
	Probe               bool                       `json:"probe"`
	MeshOnly            bool                       `json:"mesh_only,omitempty"`
	ExtendedOnly        bool                       `json:"-"`
	PeerQualification   bool                       `json:"-"`
	MonitorPeerTrust    bool                       `json:"-"`
	CollectPeers        bool                       `json:"-"`
	PeerTargets         []Target                   `json:"-"`
	CollectClients      bool                       `json:"-"`
	ClientSelection     *discovery.ClientSelection `json:"-"`
	ClientPlan          *ClientAPPlan              `json:"-"`
	ClientTest          bool                       `json:"-"`
	ClientReconnect     *ReconnectPlan             `json:"-"`
	AuthOnly            bool                       `json:"auth_only,omitempty"`
	LatencyOnly         bool                       `json:"latency_only,omitempty"`
	ThroughputOnly      bool                       `json:"throughput_only,omitempty"`
	ThroughputConfirmed bool                       `json:"throughput_confirmed,omitempty"`
	Vantage             model.MeasurementContext   `json:"measurement_context"`

	NetworkClients    bool                      `json:"-"`
	NetworkClientPlan *ClientAPPlan             `json:"-"`
	ClientWatch       []discovery.WatchIdentity `json:"-"`
}
type LocalInventory struct {
	DeviceID string         `json:"device_id"`
	Address  string         `json:"address,omitempty"`
	Services []LocalService `json:"services"`
}
type LocalService struct {
	Type     string       `json:"type"`
	Actions  []string     `json:"actions"`
	Status   model.Status `json:"status"`
	Instance string       `json:"instance"`
}
type LocalEvidence struct {
	Mesh          json.RawMessage          `json:"mesh,omitempty"`
	Inventory     []LocalInventory         `json:"inventory"`
	ExtendedNames []discovery.ExtendedName `json:"extended_names,omitempty"`
}
type Result struct {
	Report     model.Report               `json:"report"`
	Candidates []discovery.Candidate      `json:"candidates"`
	Local      LocalEvidence              `json:"-"`
	Extended   *discovery.ExtendedReport  `json:"extended,omitempty"`
	Identities []discovery.DeviceIdentity `json:"-"`
	Collector  *telemetry.CollectorCycle  `json:"collector,omitempty"`
	Clients    *discovery.ClientSnapshot  `json:"-"`
	AD01       *adaptive.Result           `json:"-"`

	NetworkClients  *discovery.ClientSnapshot `json:"-"`
	WatchedClients  *discovery.WatchSnapshot  `json:"-"`
	PeerDiagnostics map[string]string         `json:"peer_diagnostics,omitempty"`

	PeerQualification *PeerQualificationReport `json:"peer_qualification,omitempty"`

	PeerServiceAudit *PeerReadAudit    `json:"peer_service_audit,omitempty"`
	CollectorProfile *CollectorProfile `json:"collector_profile,omitempty"`
	Reconnect        *ReconnectResult  `json:"-"`
}
type Progress struct {
	Completed int    `json:"completed"`
	Total     int    `json:"total"`
	Phase     string `json:"phase"`
}

type Transport interface {
	Describe(context.Context) (tr064.DeviceDescription, []byte, error)
	DescribeService(context.Context, tr064.Service) ([]tr064.Action, []byte, error)
	Read(context.Context, tr064.Service, string) (map[string]string, []byte, error)
	ReadMesh(context.Context, tr064.Service) ([]byte, error)
	Address() netip.Addr
	TrustMode() string
	Close()
}
type Factory func(context.Context, Target) (Transport, error)
type Engine struct {
	Key            []byte
	Version        string
	SourceCommit   string
	Factory        Factory
	Echo           probe.Echo
	AD01Echo       probe.AD01Echo
	ThroughputSend func(context.Context, netip.Addr) (uint64, time.Duration, error)
}

func NewEngine(key []byte, version, commit string) *Engine {
	return &Engine{Key: key, Version: version, SourceCommit: commit, Factory: func(ctx context.Context, t Target) (Transport, error) {
		return tr064.New(ctx, t.Endpoint, tr064.Credentials{Username: t.Username, Password: t.Password}, t.Fingerprint)
	}, Echo: probe.NativeProvider().Echo, AD01Echo: probe.NativeAD01Echo, ThroughputSend: sendBoundedTCP}
}

func ValidateConfig(cfg Config) error {
	if !cfg.Confirmed || len(cfg.Targets) < 1 || len(cfg.Targets) > 16 {
		return errors.New("confirm_own_network_and_targets")
	}
	if cfg.NetworkClientPlan != nil && !cfg.NetworkClients || cfg.NetworkClients && (!cfg.MeshOnly || cfg.ExtendedOnly || cfg.PeerQualification || cfg.CollectClients || cfg.ClientTest || cfg.ClientReconnect != nil || cfg.ClientSelection != nil || cfg.ClientPlan != nil) {
		return errors.New("network_client_scope_invalid")
	}
	if len(cfg.ClientWatch) != 0 && (!cfg.MeshOnly || cfg.ExtendedOnly || cfg.CollectClients || cfg.ClientTest || cfg.ClientSelection != nil || cfg.ClientPlan != nil || !discovery.ValidWatchScope(cfg.ClientWatch)) {
		return errors.New("client_watch_scope_invalid")
	}
	if cfg.ClientReconnect != nil && (!cfg.CollectClients || cfg.ClientSelection == nil || cfg.ClientTest || cfg.ClientReconnect.Reserve == nil || len(cfg.ClientWatch) != 0) {
		return errors.New("client_scope_invalid")
	}
	if cfg.ClientTest && (!cfg.CollectClients || cfg.ClientSelection == nil || cfg.ClientPlan != nil) {
		return errors.New("client_scope_invalid")
	}
	if cfg.CollectClients || cfg.ClientSelection != nil || cfg.ClientPlan != nil {
		if !cfg.MeshOnly || !cfg.CollectClients || cfg.CollectPeers || len(cfg.PeerTargets) != 0 || (cfg.ClientSelection != nil && !cfg.ClientSelection.Valid()) {
			return errors.New("client_scope_invalid")
		}
		if cfg.ClientPlan != nil {
			if len(cfg.ClientPlan.Targets) > 15 {
				return errors.New("client_scope_invalid")
			}
			seen := map[string]bool{strings.ToLower(cfg.Targets[0].Endpoint): true}
			for _, t := range cfg.ClientPlan.Targets {
				key := strings.ToLower(t.Endpoint)
				if key == "" || seen[key] || len(key) > 256 || t.Preparation != nil {
					return errors.New("client_scope_invalid")
				}
				seen[key] = true
				if t.Prepare != nil && (cfg.ClientSelection == nil || t.Gate != "eligible" || t.Prepare.Pin == nil || t.Fingerprint == "" || !clientLiteralAddress(t.Endpoint).IsValid()) {
					return errors.New("client_scope_invalid")
				}
				switch t.Gate {
				case "eligible":
					if !strings.HasPrefix(t.Endpoint, "https://") || tr064.ValidateEndpoint(t.Endpoint, tr064.Credentials{Username: t.Username, Password: t.Password}, t.Fingerprint) != nil {
						return errors.New("client_scope_invalid")
					}
				case "ap_https_required", "ap_trust_pending", "ap_pin_missing", "ap_credentials_missing":
					if t.Username != "" || t.Password != "" || t.Fingerprint != "" {
						return errors.New("client_scope_invalid")
					}
				default:
					return errors.New("client_scope_invalid")
				}
			}
		}
	}
	if cfg.PeerQualification && (!cfg.MeshOnly || cfg.CollectPeers || cfg.CollectClients || cfg.ClientTest || cfg.ClientSelection != nil || cfg.ClientPlan != nil || cfg.ClientReconnect != nil || len(cfg.ClientWatch) != 0) {
		return errors.New("peer_qualification_scope_invalid")
	}
	if cfg.PeerQualification {
		t := cfg.Targets[0]
		if t.Preparation != nil && (t.Preparation.Pin == nil || t.Fingerprint == "" ||
			tr064.ValidateEndpoint(t.Endpoint, tr064.Credentials{Username: t.Username, Password: t.Password}, t.Fingerprint) != nil) {
			return errors.New("peer_qualification_scope_invalid")
		}
	}
	if cfg.MonitorPeerTrust && (!cfg.CollectPeers || !cfg.NetworkClients || cfg.PeerQualification) {
		return errors.New("collector_scope_invalid")
	}
	if cfg.CollectPeers || cfg.PeerQualification || len(cfg.PeerTargets) != 0 {
		if !cfg.MeshOnly || (!cfg.CollectPeers && !cfg.PeerQualification) || len(cfg.PeerTargets) > 15 {
			return errors.New("collector_scope_invalid")
		}
		seen := map[string]bool{strings.ToLower(cfg.Targets[0].Endpoint): true}
		for _, t := range cfg.PeerTargets {
			key := strings.ToLower(t.Endpoint)
			if t.Preparation != nil && (!cfg.PeerQualification && !cfg.MonitorPeerTrust || t.Preparation.Pin == nil || t.Fingerprint == "" || !clientLiteralAddress(t.Endpoint).IsValid()) {
				return errors.New("collector_scope_invalid")
			}
			if seen[key] || !strings.HasPrefix(t.Endpoint, "https://") || tr064.ValidateEndpoint(t.Endpoint, tr064.Credentials{Username: t.Username, Password: t.Password}, t.Fingerprint) != nil {
				return errors.New("collector_scope_invalid")
			}
			seen[key] = true
		}
	}
	if cfg.ExtendedOnly {
		if cfg.MeshOnly || cfg.AuthOnly || cfg.LatencyOnly || cfg.ThroughputOnly || cfg.ThroughputConfirmed || cfg.Probe || cfg.Vantage.SourceTarget != 0 {
			return errors.New("extended_discovery_requires_https_targets")
		}
		for _, t := range cfg.Targets {
			if !strings.HasPrefix(t.Endpoint, "https://") {
				return errors.New("extended_discovery_requires_https_targets")
			}
		}
	}
	if cfg.MeshOnly && (cfg.AuthOnly || cfg.LatencyOnly || cfg.ThroughputOnly || cfg.ThroughputConfirmed || cfg.Probe || len(cfg.Targets) != 1 || cfg.Vantage.SourceTarget != 0 || !strings.HasPrefix(cfg.Targets[0].Endpoint, "https://")) {
		return errors.New("mesh_telemetry_requires_one_https_master")
	}
	if cfg.LatencyOnly && (cfg.AuthOnly || cfg.ThroughputOnly || cfg.ThroughputConfirmed || !cfg.Probe || len(cfg.Targets) != 1 || cfg.Vantage.SourceTarget != 0 || cfg.Targets[0].Username != "" || cfg.Targets[0].Password != "") {
		return errors.New("latency_requires_one_target_without_credentials")
	}
	if cfg.ThroughputConfirmed != cfg.ThroughputOnly || cfg.ThroughputOnly && (cfg.AuthOnly || cfg.Probe || len(cfg.Targets) != 1 || cfg.Vantage.SourceTarget != 0 || !strings.HasPrefix(cfg.Targets[0].Endpoint, "https://") || cfg.Targets[0].Username == "" || cfg.Targets[0].Password == "") {
		return errors.New("throughput_requires_confirmed_https_target")
	}
	if cfg.AuthOnly && (len(cfg.Targets) != 1 || cfg.Probe || cfg.Vantage.SourceTarget != 0 || !strings.HasPrefix(cfg.Targets[0].Endpoint, "https://")) {
		return errors.New("auth_test_requires_one_https_target")
	}
	if cfg.Vantage.SourceTarget < 0 || cfg.Vantage.SourceTarget > len(cfg.Targets) || (cfg.Vantage.Medium != "" && cfg.Vantage.Medium != "unknown" && cfg.Vantage.Medium != "LAN" && cfg.Vantage.Medium != "WLAN") {
		return errors.New("measurement_context_invalid")
	}
	for _, t := range cfg.Targets {
		if len(t.Endpoint) < 1 || len(t.Endpoint) > 256 || len(t.Username) > 128 || len(t.Password) > 256 || len(t.Fingerprint) > 128 {
			return errors.New("target_input_invalid")
		}
		if (t.Username == "") != (t.Password == "") {
			return errors.New("provide_both_username_and_password_or_neither")
		}
		if strings.ContainsAny(t.Endpoint, "\r\n\x00") || strings.ContainsAny(t.Username, "\r\n\x00") {
			return errors.New("target_input_invalid")
		}
	}
	return nil
}

func errClass(err error) string { return tr064.Code(err) }

func errorStatus(err error) model.Status {
	if tr064.AccessError(err) {
		return model.Inaccessible
	}
	return model.Error
}

func (e *Engine) Run(ctx context.Context, cfg Config, progress func(Progress)) Result {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Minute)
	defer cancel()
	r := Result{Report: model.Report{SchemaVersion: 1, ToolVersion: e.Version, SourceCommit: e.SourceCommit, StartedAt: time.Now().UTC(), CompletionStatus: "partial"}}
	r.Report.RunKind = "discovery"
	if cfg.ExtendedOnly {
		r.Report.RunKind = "extended_discovery"
		r.Extended = discovery.NewExtendedReport()
	}
	if cfg.MeshOnly {
		r.Report.RunKind = "mesh_telemetry"
		if cfg.PeerQualification {
			r.Report.RunKind = "peer_qualification"
		}
	}
	if cfg.ClientTest {
		r.Report.RunKind = "client_ad01"
	}
	if cfg.AuthOnly {
		r.Report.RunKind = "authentication_test"
	}
	if cfg.ThroughputOnly {
		r.Report.RunKind = "throughput_test"
	}
	if cfg.LatencyOnly {
		r.Report.RunKind = "latency_test"
	}
	r.Report.TargetScope = model.TargetScope{Confirmed: cfg.Confirmed, Requested: len(cfg.Targets)}
	r.Report.MeasurementContext = model.MeasurementContext{SourceTarget: cfg.Vantage.SourceTarget, Medium: cfg.Vantage.Medium}
	r.Report.ProbeParameters = model.ProbeParameters{Enabled: cfg.Probe, Count: probe.MaxCount, IntervalMS: int(probe.MinInterval.Milliseconds()), TimeoutMS: probe.TimeoutMilliseconds, PayloadBytes: probe.PayloadBytes}
	defer func() {
		for i := range cfg.Targets {
			cfg.Targets[i].Password = ""
			cfg.Targets[i].Username = ""
			cfg.Targets[i].Fingerprint = ""
		}
		if cfg.ClientPlan != nil {
			for i := range cfg.ClientPlan.Targets {
				cfg.ClientPlan.Targets[i].Username = ""
				cfg.ClientPlan.Targets[i].Password = ""
				cfg.ClientPlan.Targets[i].Fingerprint = ""
			}
		}
		for i := range cfg.PeerTargets {
			cfg.PeerTargets[i].Password = ""
			cfg.PeerTargets[i].Username = ""
			cfg.PeerTargets[i].Fingerprint = ""
		}
	}()
	runID := make([]byte, 16)
	if _, err := rand.Read(runID); err == nil {
		r.Report.RunID = hex.EncodeToString(runID)
	} else {
		r.Report.RunID = "unknown"
	}
	if ValidateConfig(cfg) != nil || len(e.Key) < 32 || e.Factory == nil {
		r.Report.CompletionStatus = "failed"
		r.Report.EndedAt = time.Now().UTC()
		r.Report = report.Sanitize(r.Report)
		return r
	}
	if progress == nil {
		progress = func(Progress) {}
	}
	if cfg.MeshOnly {
		return e.runMeshTelemetry(ctx, cfg.Targets[0], r, progress, cfg.CollectPeers, cfg.PeerTargets, cfg.CollectClients, cfg.ClientSelection, cfg.ClientPlan, cfg.ClientTest, cfg.ClientWatch, cfg.NetworkClients, cfg.NetworkClientPlan, cfg.ClientReconnect)
	}
	if cfg.ThroughputOnly {
		return e.runThroughput(ctx, cfg.Targets[0], r, progress)
	}
	if cfg.LatencyOnly {
		return e.runLatency(ctx, cfg.Targets[0], r, progress)
	}
	partial := false
	seen := map[string]bool{}
	meshIDs := map[string]bool{}
	for i, t := range cfg.Targets {
		if ctx.Err() != nil {
			partial = true
			break
		}
		r.Report.TargetScope.Attempted++
		phase := "device_discovery"
		if cfg.AuthOnly {
			phase = "authentication_test"
		}
		progress(Progress{i, len(cfg.Targets), phase})
		dctx, dcancel := context.WithTimeout(ctx, 2*time.Minute)
		d, inv, mesh, measurement, ok := e.inspect(dctx, t, i == 0 && !cfg.AuthOnly, r.Candidates, cfg.Probe, seen, cfg.AuthOnly, r.Extended)
		dcancel()
		if r.Extended != nil {
			extendedDirect(r.Extended, d, inv.Address)
		}
		if !ok {
			partial = true
		}
		if mesh != nil {
			r.Report.TargetScope.MeshSnapshotAvailable = true
			for _, member := range mesh.Devices {
				meshIDs[member.ID] = true
			}
			r.Report.MeshSchema = mesh.Schema
			r.Report.MeshSchemaCompatibility = mesh.Compatibility
			if mesh.Compatibility == "unverified_subset" {
				partial = true
			}
			r.Candidates = mesh.Candidates
			r.Local.Mesh = mesh.LocalEvidence
			r.Report.Devices = append(r.Report.Devices, mesh.Devices...)
			matches := 0
			matchID := ""
			for _, candidate := range mesh.Candidates {
				if candidate.Address != inv.Address || candidate.Model != d.Model || d.Model == "unknown" {
					continue
				}
				for _, x := range mesh.Devices {
					if x.ID == candidate.ID && x.Role == "master" {
						matches++
						matchID = x.ID
					}
				}
			}
			if matches == 1 {
				d.ID = matchID
				inv.DeviceID = matchID
				if measurement != nil {
					measurement.DeviceID = matchID
				}
			} else {
				partial = true
				d.Capabilities = append(d.Capabilities, capability("MeshTopology", "inventory", "master_identity", model.Unknown, "identity_conflict"))
			}
		}
		attempt := model.TargetAttempt{Index: i + 1, DeviceID: d.ID, TR064Status: d.Reachability, ProbeStatus: model.NotTested, IdentityEvidence: "unverified"}
		if inv.Address != "" {
			matches := 0
			for _, candidate := range r.Candidates {
				if candidate.Address == inv.Address {
					matches++
					attempt.CandidateID = candidate.ID
				}
			}
			if matches == 1 {
				attempt.IdentityEvidence = "snapshot_address_only"
				if attempt.CandidateID == d.ID && d.Reachability == model.VerifiedRead {
					attempt.IdentityEvidence = "direct_model_and_address"
				}
			} else {
				attempt.CandidateID = ""
			}
		}
		for _, c := range d.Capabilities {
			if c.ErrorClass != "" && attempt.ErrorClass == "" {
				attempt.ErrorClass = c.ErrorClass
			}
		}
		if measurement != nil {
			attempt.ProbeStatus = measurement.Status
		}
		r.Report.TargetAttempts = append(r.Report.TargetAttempts, attempt)
		merged := false
		for j := range r.Report.Devices {
			if r.Report.Devices[j].ID == d.ID {
				old := r.Report.Devices[j]
				old.Capabilities = append(old.Capabilities, d.Capabilities...)
				old.AuthPreflight = d.AuthPreflight
				old.Reachability = d.Reachability
				if d.Model != "unknown" {
					old.Model = d.Model
				}
				if d.Firmware != "unknown" {
					old.Firmware = d.Firmware
				}
				r.Report.Devices[j] = old
				merged = true
				break
			}
		}
		if !merged {
			r.Report.Devices = append(r.Report.Devices, d)
		}
		r.Local.Inventory = append(r.Local.Inventory, inv)
		if measurement != nil {
			r.Report.Measurements = append(r.Report.Measurements, *measurement)
		}
		progress(Progress{i + 1, len(cfg.Targets), "device_complete"})
	}
	r.Report.TargetScope.MeshMembers = len(meshIDs)
	// A topology snapshot is not a direct inspection of the devices it lists.
	for i := range r.Report.Devices {
		d := &r.Report.Devices[i]
		if meshIDs[d.ID] && d.Reachability == model.VerifiedRead {
			r.Report.TargetScope.DirectlyVerifiedMeshMembers++
		}
		if d.Reachability != model.VerifiedRead {
			partial = true
			if d.Reachability == model.Unknown {
				q := capability("TR064", "inventory", "service_description", model.NotTested, "")
				q.Source = "local_policy"
				q.Limits = "not_verified_on_device"
				d.Capabilities = append(d.Capabilities, q)
			}
		}
	}
	if ctx.Err() != nil {
		r.Report.CompletionStatus = "cancelled"
	} else if partial {
		r.Report.CompletionStatus = "partial"
	} else {
		r.Report.CompletionStatus = "complete"
	}
	if r.Extended != nil {
		r.Extended.Finalize()
		r.Local.ExtendedNames = r.Extended.PrivateNames
	}
	r.Report.EndedAt = time.Now().UTC()
	r.Report = report.Sanitize(r.Report)
	return r
}

func (e *Engine) inspect(ctx context.Context, t Target, master bool, candidates []discovery.Candidate, doProbe bool, seen map[string]bool, authOnly bool, extension ...*discovery.ExtendedReport) (model.Device, LocalInventory, *discovery.Mesh, *model.Measurement, bool) {
	var ext *discovery.ExtendedReport
	if len(extension) == 1 {
		ext = extension[0]
	}
	d := model.Device{ID: discovery.Pseudonym(e.Key, "unverified_target", t.Endpoint), Model: "unknown", Firmware: "unknown", Role: "manual", Reachability: model.Unknown, Uplink: "unknown", ParentEvidence: "unknown"}
	if master {
		d.Role = "master"
	}
	inv := LocalInventory{DeviceID: d.ID}
	c, err := e.connect(ctx, t)
	if err != nil {
		d.Reachability = errorStatus(err)
		d.Capabilities = append(d.Capabilities, capability("TR064", "inventory", "auth_transport", d.Reachability, errClass(err)))
		return d, inv, nil, nil, false
	}
	defer c.Close()
	addr := c.Address()
	inv.Address = addr.String()
	if seen[addr.String()] {
		d.Capabilities = append(d.Capabilities, capability("TR064", "inventory", "auth_transport", model.Error, "identity_conflict"))
		return d, inv, nil, nil, false
	}
	seen[addr.String()] = true
	desc, _, err := c.Describe(ctx)
	if err != nil {
		d.Reachability = errorStatus(err)
		d.Capabilities = append(d.Capabilities, capability("TR064", "inventory", "service_description", d.Reachability, errClass(err)))
		// The factory resolved a unique private address and the target was
		// explicitly authorized. ICMP does not authenticate device identity.
		return d, inv, nil, e.measure(ctx, d.ID, addr, doProbe), false
	}
	d.Reachability = model.VerifiedRead
	d.Model = discovery.Product(desc.Model)
	mode := c.TrustMode()
	if mode == "https_pki" || mode == "https_pinned" || mode == "http_unauthenticated" {
		trust := capability("TR064", "inventory", "auth_transport", model.VerifiedRead, "")
		trust.Source = "local_policy"
		trust.Text = &mode
		d.Capabilities = append(d.Capabilities, trust)
	}
	if desc.UDN != "" {
		d.ID = discovery.Pseudonym(e.Key, "udn", desc.UDN)
	}
	if !master {
		matches := 0
		matchID := ""
		for _, x := range candidates {
			if x.Address == addr.String() && x.Model != "unknown" && x.Model == d.Model {
				matches++
				matchID = x.ID
			}
		}
		if matches == 1 {
			d.ID = matchID
		}
	}
	inv.DeviceID = d.ID
	services := desc.AllServices()
	sort.SliceStable(services, func(i, j int) bool { return servicePriority(services[i].Type) < servicePriority(services[j].Type) })
	partial := false
	protectedBlocked, soapBlocked, preflightAttempted := false, false, false
	d.AuthPreflight = &model.AuthDiagnostic{Outcome: "not_advertised"}
	var mesh *discovery.Mesh
	for i, s := range services {
		if authOnly && s.Type != "urn:dslforum-org:service:DeviceInfo:1" {
			continue
		}
		if authOnly && preflightAttempted {
			break
		}
		if ctx.Err() != nil {
			partial = true
			break
		}
		name := e.serviceName(s.Type)
		instance := discovery.Pseudonym(e.Key, "service_instance", fmt.Sprintf("%s|%d", d.ID, i))
		actions, _, err := c.DescribeService(ctx, s)
		local := LocalService{Type: s.Type, Status: model.Advertised, Instance: instance}
		if err != nil {
			if name == "DeviceInfo" && !preflightAttempted {
				d.AuthPreflight = &model.AuthDiagnostic{Outcome: "not_tested"}
			}
			local.Status = errorStatus(err)
			inv.Services = append(inv.Services, local)
			q := capability(name, "inventory", "service_description", local.Status, errClass(err))
			q.Instance = instance
			d.Capabilities = append(d.Capabilities, q)
			partial = true
			continue
		}
		s.Actions = actions
		local.Status = model.VerifiedRead
		q := capability(name, "inventory", "service_description", model.VerifiedRead, "")
		q.Instance = instance
		d.Capabilities = append(d.Capabilities, q)
		// Reuse the first allowlisted GetInfo read as the authentication preflight.
		if name == "DeviceInfo" {
			sort.SliceStable(actions, func(i, j int) bool {
				return actions[i].Name == "GetInfo" && actions[j].Name != "GetInfo"
			})
		}
		bssid, channel := "", ""
		for _, a := range actions {
			local.Actions = append(local.Actions, a.Name)
			if authOnly && a.Name != "GetInfo" {
				continue
			}
			an := e.actionName(a.Name)
			q := capability(name, an, "", model.Advertised, "")
			q.Source = "tr064_description"
			q.Instance = instance
			q.Limits = "not_executed"
			preflight := s.Type == "urn:dslforum-org:service:DeviceInfo:1" && a.Name == "GetInfo"
			if tr064.ReadAllowed(s.Type, a.Name) && a.Name != "X_AVM-DE_GetHostListPath" {
				if preflight && preflightAttempted {
					q.Status = model.NotTested
					q.Limits = "preflight_already_attempted"
				} else if soapBlocked || (protectedBlocked && !publicReadCandidate(s.Type, a.Name)) {
					q.Status = model.NotTested
					q.Limits = "auth_blocked"
					if soapBlocked {
						q.Limits = "service_unavailable"
					}
					partial = true
				} else if a.Name == "X_AVM-DE_GetMeshListPath" {
					if master && mesh == nil {
						started := time.Now()
						raw, re := c.ReadMesh(ctx, s)
						q.Authentication = lastAuthentication(c, re)
						if tr064.AuthTerminal(re) {
							protectedBlocked = true
						}
						if errors.Is(re, tr064.ErrHTTPUnavailable) {
							soapBlocked = true
						}
						if re != nil {
							q.Status = errorStatus(re)
							q.ErrorClass = errClass(re)
							partial = true
						} else {
							parsed, pe := discovery.ParseMesh(raw, e.Key, time.Now().UTC())
							if pe != nil {
								q.Status = model.Error
								q.ErrorClass = "mesh_schema_invalid"
								partial = true
							} else {
								mesh = &parsed
								if ext != nil {
									at := time.Now()
									ext.CaptureMesh(raw, parsed, e.Key, inv.Address, d.Model, at.UTC(), at.Sub(started))
								}
								q.Status = model.VerifiedRead
								q.Source = "tr064_soap"
								q.Limits = ""
							}
						}
					}
				} else {
					started := time.Now()
					values, _, re := c.Read(ctx, s, a.Name)
					q.Authentication = lastAuthentication(c, re)
					if preflight {
						preflightAttempted = true
						d.AuthPreflight = q.Authentication
					}
					if tr064.AuthTerminal(re) {
						protectedBlocked = true
					}
					if errors.Is(re, tr064.ErrHTTPUnavailable) {
						soapBlocked = true
					}
					if re != nil {
						q.Status = errorStatus(re)
						q.ErrorClass = errClass(re)
						partial = true
					} else {
						q.Status = model.VerifiedRead
						q.Source = "tr064_soap"
						q.Limits = ""
						e.extract(&d, name, a.Name, instance, values)
						if ext != nil && name == "WLANConfiguration" && a.Name == "GetInfo" {
							bssid, channel = values["NewBSSID"], values["NewChannel"]
							id := ext.BoundDevice(inv.Address, d.Model)
							if id == "" {
								id = d.ID
							}
							at := time.Now()
							ext.ObserveWLANService(id, instance, values, at.UTC(), at.Sub(started))
						}
					}
				}
			}
			d.Capabilities = append(d.Capabilities, q)
		}
		if ext != nil && !protectedBlocked && !soapBlocked && bssid != "" {
			if peerErr := extendedPeers(ctx, ext, c, s, d.Model, bssid, channel); peerErr != nil {
				protectedBlocked = true
				soapBlocked = errors.Is(peerErr, tr064.ErrHTTPUnavailable)
				partial = true
			}
		}
		inv.Services = append(inv.Services, local)
	}
	if authOnly {
		if !preflightAttempted || ctx.Err() != nil {
			partial = true
		}
		return d, inv, nil, nil, !partial
	}
	for _, field := range []string{"cpu_load", "retries", "iperf_protocol", "actual_goodput"} {
		q := capability("Throughput", "inventory", field, model.NotTested, "")
		q.Source = "local_policy"
		q.Limits = "not_verified_on_device"
		if field == "actual_goodput" {
			q.Limits = "no_load_test"
		}
		d.Capabilities = append(d.Capabilities, q)
	}
	measurement := e.measure(ctx, d.ID, addr, doProbe)
	if doProbe && (measurement == nil || measurement.Status != model.VerifiedRead || measurement.Attempted != probe.MaxCount || measurement.Errors != 0) {
		partial = true
	}
	if (master && mesh == nil) || ctx.Err() != nil || len(services) == 0 {
		partial = true
	}
	return d, inv, mesh, measurement, !partial
}

// Public-read candidates observed in CP-13; access is not guaranteed.
// The real transport will not send another credential retry after a block.
func publicReadCandidate(service, action string) bool {
	return service == "urn:dslforum-org:service:DeviceInfo:1" && action == "GetSecurityPort" ||
		service == "urn:dslforum-org:service:Hosts:1" && action == "GetHostNumberOfEntries"
}

func lastAuthentication(c Transport, err error) *model.AuthDiagnostic {
	if x, ok := c.(interface{ LastAuthentication() *model.AuthDiagnostic }); ok {
		if d := x.LastAuthentication(); d != nil {
			return d
		}
	}
	outcome := "read_authentication_unknown"
	if err != nil {
		outcome = tr064.Code(err)
	}
	return &model.AuthDiagnostic{Outcome: outcome}
}

func (e *Engine) measure(ctx context.Context, id string, addr netip.Addr, enabled bool) *model.Measurement {
	if !enabled || e.Echo == nil || ctx.Err() != nil || !addr.Is4() || !addr.IsPrivate() || addr.IsLoopback() {
		return nil
	}
	m := probe.Measure(ctx, id, addr, e.Echo, probe.MaxCount, probe.MinInterval)
	return &m
}

func servicePriority(s string) int {
	switch s {
	case "urn:dslforum-org:service:DeviceInfo:1":
		return 0
	case "urn:dslforum-org:service:Hosts:1":
		return 1
	case "urn:dslforum-org:service:DeviceConfig:1":
		return 2
	case "urn:dslforum-org:service:X_AVM-DE_Speedtest:1":
		return 3
	}
	if strings.Contains(s, ":WLANConfiguration:") {
		return 4
	}
	return 5
}

func (e *Engine) serviceName(s string) string {
	for _, n := range []string{"DeviceInfo", "DeviceConfig", "Hosts", "WLANConfiguration", "LANEthernetInterfaceConfig", "X_AVM-DE_Speedtest"} {
		for _, v := range []string{"1", "2", "3"} {
			if s == "urn:dslforum-org:service:"+n+":"+v {
				return n
			}
		}
	}
	return "service-" + strings.TrimPrefix(discovery.Pseudonym(e.Key, "service", s), "dev-")
}
func (e *Engine) actionName(s string) string {
	for _, n := range []string{"GetInfo", "GetStatistics", "GetDeviceLog", "GetSecurityPort", "GetTotalAssociations", "GetHostNumberOfEntries", "X_AVM-DE_GetMeshListPath", "X_AVM-DE_GetHostListPath", "Reboot", "SetConfig", "ResetStatistics", "FactoryReset"} {
		if s == n {
			return n
		}
	}
	return "action-" + strings.TrimPrefix(discovery.Pseudonym(e.Key, "action", s), "dev-")
}
func capability(s, a, f string, st model.Status, err string) model.Capability {
	return model.Capability{Service: s, Action: a, Field: f, Status: st, ErrorClass: err, Source: "tr064_description", ObservedAt: time.Now().UTC()}
}

// wlanPacketCounterStatus describes the metric, not the success of the SOAP action.
// Manufacturer WLANConfiguration §2.27/2.28: packet counters are fixed zero
// from FRITZ!OS 8.10. Mesh schema documents hardware-prefixed firmware strings.
func wlanPacketCounterStatus(firmware string) model.Status {
	if discovery.Firmware(firmware) == "unknown" {
		return model.Unknown
	}
	parts := strings.Split(strings.SplitN(firmware, "-", 2)[0], ".")
	if len(parts) == 3 && len(parts[0]) == 3 {
		parts = parts[1:]
	}
	if len(parts) != 2 || len(parts[0]) > 2 || len(parts[1]) != 2 {
		return model.Unknown
	}
	major, err1 := strconv.Atoi(parts[0])
	minor, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil {
		return model.Unknown
	}
	if major > 8 || (major == 8 && minor >= 10) {
		return model.Unsupported
	}
	return model.VerifiedRead
}

func (e *Engine) extract(d *model.Device, service, action, instance string, v map[string]string) {
	add := func(field, unit, dir, key, limit string) {
		q := capability(service, action, field, model.Unknown, "")
		q.Source = "tr064_soap"
		q.Instance = instance
		q.Unit = unit
		q.Direction = dir
		q.Limits = limit
		if n, err := strconv.ParseFloat(v[key], 64); err == nil && !math.IsNaN(n) && !math.IsInf(n, 0) && n >= 0 {
			q.Status = model.VerifiedRead
			q.Value = &n
		}
		if service == "WLANConfiguration" && (field == "total_packets_sent" || field == "total_packets_received") {
			switch wlanPacketCounterStatus(d.Firmware) {
			case model.Unsupported:
				q.Status = model.Unsupported
				q.Value = nil
				q.Limits = "firmware_counter_unavailable"
			case model.Unknown:
				q.Status = model.Unknown
				q.Value = nil
				q.Limits = "firmware_unknown"
			}
		}
		d.Capabilities = append(d.Capabilities, q)
	}
	if service == "DeviceInfo" && action == "GetInfo" {
		if m := discovery.Product(v["NewModelName"]); m != "unknown" {
			d.Model = m
		}
		if fw := discovery.Firmware(v["NewSoftwareVersion"]); fw != "unknown" {
			d.Firmware = fw
		}
		add("uptime", "seconds", "local", "NewUpTime", "")
	}
	if service == "DeviceInfo" && action == "GetDeviceLog" {
		q := capability(service, action, "device_log_lines", model.Unknown, "")
		q.Source = "tr064_soap"
		q.Instance = instance
		q.Unit = "count"
		q.Limits = "content_withheld"
		if log, ok := v["NewDeviceLog"]; ok {
			n := 0
			for _, line := range strings.Split(log, "\n") {
				if strings.TrimSpace(line) != "" {
					n++
				}
			}
			f := float64(n)
			q.Status = model.VerifiedRead
			q.Value = &f
		}
		d.Capabilities = append(d.Capabilities, q)
	}
	if service == "DeviceInfo" && action == "GetSecurityPort" {
		add("security_port", "port", "local", "NewSecurityPort", "")
	}
	if service == "WLANConfiguration" && action == "GetInfo" {
		add("channel", "channel", "local", "NewChannel", "")
	}
	if service == "WLANConfiguration" && action == "GetTotalAssociations" {
		add("total_associations", "count", "local", "NewTotalAssociations", "")
	}
	if service == "WLANConfiguration" && action == "GetStatistics" {
		add("total_packets_sent", "packets", "tx", "NewTotalPacketsSent", "not_goodput")
		add("total_packets_received", "packets", "rx", "NewTotalPacketsReceived", "not_goodput")
	}
	if service == "LANEthernetInterfaceConfig" && action == "GetStatistics" {
		add("total_bytes_sent", "bytes", "tx", "NewBytesSent", "not_goodput")
		add("total_bytes_received", "bytes", "rx", "NewBytesReceived", "not_goodput")
		add("total_packets_sent", "packets", "tx", "NewPacketsSent", "not_goodput")
		add("total_packets_received", "packets", "rx", "NewPacketsReceived", "not_goodput")
	}
	if service == "X_AVM-DE_Speedtest" && action == "GetInfo" {
		for _, f := range []struct{ name, key string }{{"enabled_tcp", "NewEnableTcp"}, {"enabled_udp", "NewEnableUdp"}, {"enabled_udp_bidirect", "NewEnableUdpBidirect"}, {"wan_enabled_tcp", "NewWANEnableTcp"}, {"wan_enabled_udp", "NewWANEnableUdp"}} {
			q := capability(service, action, f.name, model.Unknown, "")
			q.Source = "tr064_soap"
			q.Instance = instance
			q.Limits = "no_load_test"
			x := strings.ToLower(v[f.key])
			if x == "1" || x == "true" || x == "0" || x == "false" {
				s := "disabled"
				if x == "1" || x == "true" {
					s = "enabled"
				}
				q.Text = &s
				q.Status = model.VerifiedRead
			}
			d.Capabilities = append(d.Capabilities, q)
		}
		for _, f := range []struct{ name, key string }{{"port_tcp", "NewPortTcp"}, {"port_udp", "NewPortUdp"}, {"port_udp_bidirect", "NewPortUdpBidirect"}} {
			add(f.name, "port", "local", f.key, "no_load_test")
		}
	}
	if service == "X_AVM-DE_Speedtest" && action == "GetStatistics" {
		for _, f := range []struct{ name, unit, key string }{{"speedtest_byte_count", "bytes", "NewByteCount"}, {"speedtest_packet_count", "packets", "NewPacketCount"}, {"speedtest_kbits_current", "kbit/s", "NewKbitsCurrent"}, {"speedtest_kbits_avg", "kbit/s", "NewKbitsAvg"}, {"speedtest_pps_current", "packets/s", "NewPPSCurrent"}, {"speedtest_pps_avg", "packets/s", "NewPPSAvg"}} {
			add(f.name, f.unit, "rx", f.key, "historical_speedtest_only")
		}
	}
}
