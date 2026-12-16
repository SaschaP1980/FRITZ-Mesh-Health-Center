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
	SchemaVersion int                `json:"schema_version"`
	RunID         string             `json:"run_id"`
	MasterID      string             `json:"master_id"`
	SourceCommit  string             `json:"source_commit"`
	AcquiredAt    time.Time          `json:"acquired_at"`
	DeadlineScope string             `json:"deadline_scope"`
	BudgetStop    string             `json:"budget_stop"`
	ElapsedMS     int64              `json:"elapsed_ms"`
	Truncated     bool               `json:"truncated"`
	Services      []PeerServiceAudit `json:"services"`

	CandidatePrefilters []discovery.PeerPrefilterAudit `json:"candidate_prefilters,omitempty"`
}

type PeerServiceAudit struct {
	DeviceID        string   `json:"device_id"`
	ServiceVersion  int      `json:"service_version"`
	ControlInstance int      `json:"control_instance"`
	Stage           string   `json:"stage"`
	MatchedLinks    []string `json:"matched_links"`

	Correlation *discovery.PeerCorrelationAudit `json:"correlation,omitempty"`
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
