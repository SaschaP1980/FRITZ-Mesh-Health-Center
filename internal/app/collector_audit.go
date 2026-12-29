package app

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/tr064"
)

// PeerReadAudit is transient diagnostic evidence, not a history metric or
// permission to use a service. No raw service paths, addresses or responses.
type PeerReadAudit struct {
	SchemaVersion        int                `json:"schema_version"`
	RunID                string             `json:"run_id"`
	MasterID             string             `json:"master_id"`
	SourceCommit         string             `json:"source_commit"`
	AcquiredAt           time.Time          `json:"acquired_at"`
	DeadlineScope        string             `json:"deadline_scope"`
	ServiceCacheMisses   int                `json:"service_cache_misses,omitempty"`
	ServiceCacheMaxAgeMS int64              `json:"service_cache_max_age_ms,omitempty"`
	BlockedStage         string             `json:"blocked_stage,omitempty"`
	BlockedDevice        string             `json:"blocked_device_id,omitempty"`
	BlockedTarget        int                `json:"blocked_target_position,omitempty"`
	PrimaryWorkers       int                `json:"primary_workers"`
	PrimaryPeakInFlight  int                `json:"primary_peak_in_flight"`
	ListWorkers          int                `json:"list_workers"`
	ListPeakInFlight     int                `json:"list_peak_in_flight"`
	ListReservedOps      int                `json:"list_reserved_ops"`
	ListActualOps        int                `json:"list_actual_ops"`
	ListWallMS           int64              `json:"list_wall_ms"`
	ListRequestMS        int64              `json:"list_request_ms"`
	ServiceCacheHits     int                `json:"service_cache_hits,omitempty"`
	BlockedReason        string             `json:"blocked_reason,omitempty"`
	BudgetStop           string             `json:"budget_stop"`
	ElapsedMS            int64              `json:"elapsed_ms"`
	ConfiguredBudgetMS   int64              `json:"configured_budget_ms,omitempty"`
	EffectiveBudgetMS    int64              `json:"effective_budget_ms"`
	OperationLimit       int                `json:"operation_limit"`
	OperationsStarted    int                `json:"operations_started"`
	OperationsSucceeded  int                `json:"operations_succeeded"`
	OperationsFailed     int                `json:"operations_failed"`
	OperationsAborted    int                `json:"operations_aborted"`
	OperationsUnknown    int                `json:"operations_unknown"`
	Truncated            bool               `json:"truncated"`
	Services             []PeerServiceAudit `json:"services"`

	CandidatePrefilters []discovery.PeerPrefilterAudit `json:"candidate_prefilters,omitempty"`
	WLANListProbes      []WLANListProbe                `json:"wlan_list_probes,omitempty"`
}

type PeerServiceAudit struct {
	DeviceID        string   `json:"device_id"`
	ServiceVersion  int      `json:"service_version"`
	ControlInstance int      `json:"control_instance"`
	Stage           string   `json:"stage"`
	MatchedLinks    []string `json:"matched_links"`

	Correlation        *discovery.PeerCorrelationAudit `json:"correlation,omitempty"`
	AlternativeActions *PeerAlternativeActionAudit     `json:"alternative_actions,omitempty"`
}

// PeerAlternativeActionAudit is a description-only capability inventory.
// A contract candidate is not a verified source, an allowed call, or evidence
// that an AP association action covers the device's own repeater uplink.
type PeerAlternativeActionAudit struct {
	AssociationCount string `json:"association_count"`
	ByIndex          string `json:"by_index"`
	ByIP             string `json:"by_ip"`
	DeviceListPath   string `json:"device_list_path"`
	CallerConnection string `json:"caller_connection"`
	CallerMLOList    string `json:"caller_mlo_list"`
}

func alternativeActionShape(actions []tr064.Action, name, input string, requiredOutputs ...string) string {
	count := 0
	for _, action := range actions {
		if action.Name != name {
			continue
		}
		count++
		seen := map[string]string{}
		for _, arg := range action.Arguments {
			if _, duplicate := seen[arg.Name]; duplicate || arg.Name == "" {
				return "contract_rejected"
			}
			if arg.Direction != "out" && (arg.Direction != "in" || input == "" || arg.Name != input) {
				return "contract_rejected"
			}
			seen[arg.Name] = arg.Direction
		}
		if input != "" && seen[input] != "in" {
			return "contract_rejected"
		}
		for _, output := range requiredOutputs {
			if seen[output] != "out" {
				return "contract_rejected"
			}
		}
	}
	if count == 0 {
		return "not_advertised"
	}
	if count != 1 {
		return "contract_rejected"
	}
	return "contract_candidate"
}

func (a *PeerReadAudit) observeAlternativeActions(i int, actions []tr064.Action) {
	if a == nil || i < 0 || i >= len(a.Services) {
		return
	}
	const caller = "X_AVM-DE_GetWLANConnectionInfo"
	callerOutputs := []string{"NewAssociatedDeviceMACAddress", "NewBSSID", "NewChannel", "NewX_AVM-DE_ChannelWidth", "NewX_AVM-DE_FrequencyBand"}
	a.Services[i].AlternativeActions = &PeerAlternativeActionAudit{
		AssociationCount: alternativeActionShape(actions, "GetTotalAssociations", "", "NewTotalAssociations"),
		ByIndex:          alternativeActionShape(actions, "GetGenericAssociatedDeviceInfo", "NewAssociatedDeviceIndex", "NewAssociatedDeviceMACAddress", "NewAssociatedDeviceIPAddress", "NewAssociatedDeviceAuthState", "NewX_AVM-DE_ChannelWidth"),
		ByIP:             alternativeActionShape(actions, "X_AVM-DE_GetSpecificAssociatedDeviceInfoByIp", "NewAssociatedDeviceIPAddress", "NewAssociatedDeviceMACAddress", "NewAssociatedDeviceAuthState", "NewX_AVM-DE_ChannelWidth"),
		DeviceListPath:   alternativeActionShape(actions, "X_AVM-DE_GetWLANDeviceListPath", "", "NewX_AVM-DE_WLANDeviceListPath"),
		CallerConnection: alternativeActionShape(actions, caller, "", callerOutputs...),
		CallerMLOList:    alternativeActionShape(actions, caller, "", append(callerOutputs, "NewX_AVM-DE_MLDMACAddress", "NewX_AVM-DE_APMLDMACAddress", "NewX_AVM-DE_MLOModes", "NewX_AVM-DE_MLOList")...),
	}
}

const auditWLANPrefix = "urn:dslforum-org:service:WLANConfiguration:"

var (
	auditID       = regexp.MustCompile("^dev-[0-9a-f]{24}$")
	auditVersion  = regexp.MustCompile("^[1-9][0-9]?$")
	auditInstance = regexp.MustCompile("^/upnp/control/wlanconfig([1-9][0-9]?)$")
)

func (a *PeerReadAudit) addService(id string, s tr064.Service) int {
	if a == nil || !strings.HasPrefix(s.Type, auditWLANPrefix) {
		return -1
	}
	if len(a.Services) >= 256 || !auditID.MatchString(id) {
		a.Truncated = true
		return -1
	}
	row := PeerServiceAudit{DeviceID: id, Stage: "not_examined", MatchedLinks: []string{}}
	if v := strings.TrimPrefix(s.Type, auditWLANPrefix); auditVersion.MatchString(v) {
		row.ServiceVersion, _ = strconv.Atoi(v)
	}
	if m := auditInstance.FindStringSubmatch(s.ControlURL); len(m) == 2 {
		row.ControlInstance, _ = strconv.Atoi(m[1])
	}
	a.Services = append(a.Services, row)
	return len(a.Services) - 1
}

func (a *PeerReadAudit) mark(i int, stage string) {
	if a != nil && i >= 0 && i < len(a.Services) {
		a.Services[i].Stage = stage
	}
}

func (a *PeerReadAudit) match(i int, link string) {
	if a == nil || i < 0 || i >= len(a.Services) {
		return
	}
	row := &a.Services[i]
	row.Stage = "matched"
	for _, existing := range row.MatchedLinks {
		if existing == link {
			return
		}
	}
	if len(row.MatchedLinks) >= 64 || !auditID.MatchString(link) {
		a.Truncated = true
		return
	}
	row.MatchedLinks = append(row.MatchedLinks, link)
}

func (a *PeerReadAudit) observeCorrelation(i int, correlation discovery.PeerCorrelationAudit) {
	if a == nil || i < 0 || i >= len(a.Services) {
		return
	}
	a.Services[i].Correlation = &correlation
	a.Truncated = a.Truncated || correlation.Truncated
}

func (b *collectorBudget) exhaust(reason string) {
	if b.state == "blocked" {
		return
	}
	b.state = "budget_exhausted"
	if b.audit != nil && b.audit.BudgetStop == "none" {
		b.audit.BudgetStop = reason
	}
}

func (b *collectorBudget) exhaustContext(ctx context.Context) {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		b.exhaust("context_deadline")
	} else {
		b.exhaust("context_cancelled")
	}
}
