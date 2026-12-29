package webui

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/app"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
)

const reconnectCooldown = 30 * time.Second
const reconnectReturnWindow = 5 * time.Minute
const reconnectAuditLimit = 128

type reconnectJob struct {
	ID           string
	Session      string
	Revision     string
	Run          string
	Profile      watchProfile
	Selection    discovery.ClientSelection
	Managed      string
	DiagnoseOnly bool
	Inventory    bool
}

type reconnectReturnEvidence struct {
	Run  string    `json:"run_id"`
	At   time.Time `json:"at"`
	AP   string    `json:"ap_id"`
	Band string    `json:"band"`
}

type reconnectEntry struct {
	ID            string                   `json:"id"`
	Identity      discovery.WatchIdentity  `json:"identity"`
	Target        string                   `json:"target"`
	At            time.Time                `json:"at"`
	State         string                   `json:"state"`
	Result        app.ReconnectResult      `json:"result"`
	BeforeBand    string                   `json:"before_band,omitempty"`
	BeforeAP      string                   `json:"before_ap,omitempty"`
	Band          string                   `json:"band_match,omitempty"`
	AP            string                   `json:"ap_match,omitempty"`
	LastCheck     string                   `json:"last_check,omitempty"`
	Session       string                   `json:"monitor_session,omitempty"`
	Managed       string                   `json:"managed_revision,omitempty"`
	WatchRevision string                   `json:"watch_revision,omitempty"`
	BeforeRun     string                   `json:"before_run,omitempty"`
	CompletedAt   *time.Time               `json:"completed_at,omitempty"`
	Followup      *reconnectReturnEvidence `json:"return_evidence,omitempty"`
}

type reconnectBook struct {
	Version     int              `json:"version"`
	Entries     []reconnectEntry `json:"entries"`
	Diagnostics []reconnectEntry `json:"diagnostics,omitempty"`
}

type reconnectView struct {
	Identity     discovery.WatchIdentity  `json:"-"`
	Target       string                   `json:"-"`
	OperationID  string                   `json:"operation_id,omitempty"`
	Active       bool                     `json:"active"`
	DiagnoseOnly bool                     `json:"diagnose_only,omitempty"`
	BeforeBand   string                   `json:"before_band,omitempty"`
	BeforeAP     string                   `json:"before_ap,omitempty"`
	LastCheck    string                   `json:"last_check,omitempty"`
	Allowed      bool                     `json:"allowed"`
	CanDiagnose  bool                     `json:"can_diagnose,omitempty"`
	Reason       string                   `json:"reason,omitempty"`
	Stage        string                   `json:"stage,omitempty"`
	Result       *app.ReconnectResult     `json:"result,omitempty"`
	Followup     *reconnectReturnEvidence `json:"return_evidence,omitempty"`
	AuditError   string                   `json:"audit_error,omitempty"`
	Band         string                   `json:"band_match,omitempty"`
	AP           string                   `json:"ap_match,omitempty"`
	At           time.Time                `json:"at,omitempty"`
}

func (s *Server) reconnectStore() *profileStore {
	if s.profile == nil || !s.profile.available() {
		return nil
	}
	return &profileStore{path: filepath.Join(filepath.Dir(s.profile.path), "client-reconnect-v1"+s.profile.protector.Info().Extension), protector: s.profile.protector}
}

func loadReconnect(store *profileStore) (reconnectBook, error) {
	if store == nil {
		return reconnectBook{}, errors.New("unavailable")
	}
	info, err := os.Lstat(store.path)
	if os.IsNotExist(err) {
		return reconnectBook{Version: 1, Entries: []reconnectEntry{}}, nil
	}
	if err != nil || !info.Mode().IsRegular() {
		return reconnectBook{}, errors.New("invalid")
	}
	raw, err := store.readProtected()
	if err != nil {
		return reconnectBook{}, err
	}
	defer clear(raw)
	var b reconnectBook
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&b) != nil || d.Decode(new(any)) != io.EOF || b.Version != 1 || len(b.Entries) > reconnectAuditLimit || len(b.Diagnostics) > 64 {
		return reconnectBook{}, errors.New("invalid")
	}
	ids := map[string]bool{}
	for _, e := range b.Entries {
		if !managedIDValid(e.ID) || ids[e.ID] || !managedIDValid(e.Target) || !e.Identity.Valid() || e.At.IsZero() ||
			(e.State != "reserved" && e.State != "verified" && e.State != "uncertain") {
			return reconnectBook{}, errors.New("invalid")
		}
		if f := e.Followup; f != nil && (e.CompletedAt == nil || !e.Result.Attempted || e.Result.Return || !e.Result.Loss || e.Result.HTTPStatus != 200 || e.Result.IdentityConflict || !managedIDValid(f.Run) || f.Run == e.BeforeRun || !f.At.After(*e.CompletedAt) || f.At.After(e.CompletedAt.Add(reconnectReturnWindow)) || f.AP == "" || f.Band == "") {
			return reconnectBook{}, errors.New("invalid follow-up")
		}
		ids[e.ID] = true
	}
	for _, e := range b.Diagnostics {
		if !managedIDValid(e.ID) || ids[e.ID] || !managedIDValid(e.Target) || !e.Identity.Valid() || e.At.IsZero() ||
			(e.State != "preflight_blocked" && e.State != "diagnostic_ready") || e.Result.Attempted || e.State == "diagnostic_ready" && !e.Result.DiagnoseOnly {
			return reconnectBook{}, errors.New("invalid")
		}
		ids[e.ID] = true
	}
	return b, nil
}

func (s *Server) initReconnectLocked() {
	b, err := loadReconnect(s.reconnectStore())
	s.reconnectBook, s.reconnectBlocked = b, err != nil
	if err != nil {
		s.reconnectAuditError = "load_or_schema"
	} else {
		s.reconnectAuditError = ""
	}
}

func (s *Server) saveReconnectLocked(b reconnectBook) bool {
	// Bound trace retention independently of durable dispatch reservations.
	// Keep every reservation and its outcome; discard only older trace detail.
	if b.Entries != nil {
		b.Entries = append([]reconnectEntry{}, b.Entries...)
	}
	if len(b.Diagnostics) > 0 {
		b.Diagnostics = append([]reconnectEntry{}, b.Diagnostics...)
	}
	raw, err := json.Marshal(b)
	for _, entries := range [][]reconnectEntry{b.Diagnostics, b.Entries} {
		for i := range entries {
			if err != nil || len(raw) <= 112<<10 {
				break
			}
			if entries[i].Result.Trace != nil {
				entries[i].Result.Trace = nil
				clear(raw)
				raw, err = json.Marshal(b)
			}
		}
	}
	defer clear(raw)
	fail := func(reason string) bool {
		s.reconnectBlocked = true
		s.reconnectAuditError = reason
		return false
	}
	// Never overwrite from an unverified in-memory book after a persistence failure.
	if s.reconnectBlocked {
		return false
	}
	if err != nil {
		return fail("encode")
	}
	store := s.reconnectStore()
	if store == nil {
		return fail("store_unavailable")
	}
	if s.preserveEvictedReconnect(b) != nil {
		return fail("archive")
	}
	if store.writeProtected(raw) != nil {
		return fail("write")
	}
	readback, err := loadReconnect(store)
	if err != nil {
		return fail("readback_or_schema")
	}
	verified, err := json.Marshal(readback)
	defer clear(verified)
	if err != nil || !bytes.Equal(raw, verified) {
		return fail("readback_mismatch")
	}
	s.reconnectBook = readback
	s.reconnectAuditError = ""
	return true
}

func (s *Server) reconnectAuditReasonLocked(now time.Time, identity discovery.WatchIdentity) string {
	if s.reconnectBlocked || s.reconnectBook.Version != 1 || !s.historyReadyLocked() {
		return "audit_unavailable"
	}
	// Audit outcomes describe past attempts, not the eligibility of a new
	// explicitly confirmed operation. Even an interrupted reservation only
	// imposes the same bounded cooldown. Never rewrite historical evidence.
	// Current identity, preflight, exclusivity and durable reservation still
	// have to pass before every new dispatch.
	for _, e := range s.reconnectBook.Entries {
		if e.Identity == identity && now.Sub(e.At) < reconnectCooldown {
			return "cooldown"
		}
	}
	return ""
}

// Keep the initial attempt immutable; later read-only evidence is appended
// to the same reserved operation and projected for display.
func (e reconnectEntry) projectResult() app.ReconnectResult {
	r := e.Result
	if e.Followup != nil {
		r.AfterAP, r.AfterBand = e.Followup.AP, e.Followup.Band
		r.Return, r.ReturnSource = true, "monitoring"
		if r.ActionVerified() {
			r.State = "reconnect_loss_return_observed"
		}
	}
	return r
}

func reconnectSoll(p watchProfile, r app.ReconnectResult) (string, string) {
	match := false
	for _, b := range p.Bands {
		match = match || b == r.AfterBand
	}
	return watchComparison(len(p.Bands) > 0, r.AfterBand != "", match, p.BandPolicy),
		watchComparison(p.PreferredAP != "", r.AfterAP != "", p.PreferredAP == r.AfterAP, p.APPolicy)
}

func (s *Server) reconnectRowLocked(row watchRow) reconnectView {
	v := reconnectView{}
	for _, entries := range [][]reconnectEntry{s.reconnectBook.Entries, s.reconnectBook.Diagnostics} {
		for i := len(entries) - 1; i >= 0; i-- {
			e := entries[i]
			if e.Identity == row.Profile.WatchIdentity && e.Target == row.Profile.TargetID {
				if e.At.After(v.At) {
					r := e.projectResult()
					v.Followup = e.Followup
					v.Stage, v.Result, v.At, v.OperationID = e.State, &r, e.At, e.ID
					v.DiagnoseOnly = r.DiagnoseOnly
					v.BeforeBand, v.BeforeAP, v.Band, v.AP, v.LastCheck = e.BeforeBand, e.BeforeAP, e.Band, e.AP, e.LastCheck
				}
				break
			}
		}
	}
	if s.reconnectLast.Identity == row.Profile.WatchIdentity && s.reconnectLast.Target == row.Profile.TargetID {
		v = s.reconnectLast
	}
	for _, job := range []*reconnectJob{s.reconnectPending, s.reconnectActive} {
		if job != nil && job.Profile.WatchIdentity == row.Profile.WatchIdentity && job.Profile.TargetID == row.Profile.TargetID {
			v.Active = true
		}
	}
	now := time.Now().UTC()
	o := row.Observation
	m := s.monitor.status
	switch {
	case s.stopping || !m.Active:
		v.Reason = "monitor_inactive"
	case s.reconnectPending != nil || s.reconnectActive != nil || m.Phase != "waiting" || s.state.Running || s.observing:
		v.Reason = "busy"
	case o == nil || row.AcquiredAt == nil || o.State != "observed" || o.Medium != "WLAN":
		v.Reason = "wlan_required"
	case row.RunID == "" || row.RunID != m.LastRunID || now.Before(*row.AcquiredAt) || now.Sub(*row.AcquiredAt) > time.Duration(m.IntervalSeconds+75)*time.Second:
		v.Reason = "snapshot_stale"
	default:
		sel := discovery.ClientSelection{ID: row.Profile.ClientID, MasterID: row.Profile.MasterID, APID: o.APID, Band: o.Band, AssociationID: o.AssociationID}
		if !sel.Valid() {
			v.Reason = "association_unqualified"
		} else {
			v.Reason = s.reconnectAuditReasonLocked(now, row.Profile.WatchIdentity)
		}
	}
	v.Allowed = v.Reason == ""
	v.CanDiagnose = v.Allowed || v.Reason == "cooldown"
	return v
}

func (s *Server) reconnectRequest(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Confirmed    bool                    `json:"confirmed"`
		Risk         bool                    `json:"risk_acknowledged"`
		DiagnoseOnly bool                    `json:"diagnose_only"`
		Revision     string                  `json:"revision"`
		RunID        string                  `json:"run_id"`
		Identity     discovery.WatchIdentity `json:"identity"`
	}
	if decode(w, r, &req) != nil || !req.Confirmed || (!req.DiagnoseOnly && !req.Risk) || !managedIDValid(req.Revision) || !managedIDValid(req.RunID) || !req.Identity.Valid() {
		http.Error(w, "reconnect_invalid", 400)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.watchState != "ready" || s.watchBook.Revision != req.Revision || s.monitor.wake == nil {
		http.Error(w, "reconnect_stale", 409)
		return
	}
	rows := s.watchViewLocked().Rows
	if s.networkRunID == req.RunID {
		rows = s.networkReconnectRowsLocked()
	}
	for _, row := range rows {
		if row.Profile.WatchIdentity != req.Identity || row.RunID != req.RunID || (!row.Reconnect.Allowed && !(req.DiagnoseOnly && row.Reconnect.CanDiagnose)) {
			continue
		}
		p, err := loadManaged(s.managedStore())
		if err != nil || len(p.Devices) == 0 || p.Revision != s.monitor.status.ProfileRevision || p.Devices[0].ID != row.Profile.TargetID {
			break
		}
		id, err := newManagedID()
		if err != nil {
			break
		}
		o := row.Observation
		s.reconnectPending = &reconnectJob{ID: id, Session: s.monitor.status.SessionID, Revision: req.Revision, Run: req.RunID, Profile: row.Profile,
			Selection: discovery.ClientSelection{ID: req.Identity.ClientID, MasterID: req.Identity.MasterID, APID: o.APID, Band: o.Band, AssociationID: o.AssociationID}, Managed: p.Revision, DiagnoseOnly: req.DiagnoseOnly, Inventory: s.networkRunID == req.RunID}
		s.reconnectLast = reconnectView{Identity: req.Identity, Target: row.Profile.TargetID, OperationID: id, DiagnoseOnly: req.DiagnoseOnly, Stage: "queued", At: time.Now().UTC(), BeforeBand: o.Band, BeforeAP: o.APID}
		s.beginNetworkFollowupLocked(s.reconnectPending)
		s.monitor.status.Phase, s.monitor.status.NextAt = "reconnect_queued", nil
		select {
		case s.monitor.wake <- struct{}{}:
		default:
		}
		writeJSON(w, map[string]any{"accepted": true, "operation_id": id})
		return
	}
	http.Error(w, "reconnect_not_eligible", 409)
}

// Diagnostics never enter the dispatch reservation list or cooldown logic.
func (s *Server) saveReconnectPreflightLocked(job *reconnectJob) {
	v := &s.reconnectLast
	if v.Result == nil {
		v.Result = &app.ReconnectResult{State: "reconnect_preflight_unavailable"}
	}
	v.Result.DiagnoseOnly = job.DiagnoseOnly
	if v.Result.Attempted {
		s.reconnectBlocked = true
		v.Stage = "uncertain"
		return
	}
	if job.DiagnoseOnly && v.Result.State == "reconnect_diagnostic_ready" {
		v.Stage = "diagnostic_ready"
	}
	b := s.reconnectBook
	b.Diagnostics = append(append([]reconnectEntry(nil), b.Diagnostics...), reconnectEntry{
		ID: job.ID, Identity: job.Profile.WatchIdentity, Target: job.Profile.TargetID, At: v.At, State: v.Stage,
		Result: *v.Result, BeforeBand: v.BeforeBand, BeforeAP: v.BeforeAP, LastCheck: v.LastCheck,
	})
	if len(b.Diagnostics) > 64 {
		b.Diagnostics = b.Diagnostics[len(b.Diagnostics)-64:]
	}
	if !s.saveReconnectLocked(b) {
		v.AuditError = s.reconnectAuditError
	}
}

func (s *Server) runReconnect(ctx context.Context, job *reconnectJob) (updatedRevision string) {
	s.mu.Lock()
	defer func() {
		s.reconnectActive = nil
		s.mu.Unlock()
	}()
	p, err := loadManaged(s.managedStore())
	if err != nil || len(p.Devices) == 0 || p.Revision != job.Managed || p.Devices[0].ID != job.Profile.TargetID || p.Devices[0].origin() == "pending_manual" || (p.policy() == "automatic" && p.Devices[0].Fingerprint == "") || ctx.Err() != nil {
		s.reconnectLast.Stage = "preflight_blocked"
		s.saveReconnectPreflightLocked(job)
		return
	}
	cfg, err := managedConfig(p, managedRun{Confirmed: true, Revision: p.Revision, Kind: "telemetry"})
	if err != nil {
		s.reconnectLast.Stage = "preflight_blocked"
		s.saveReconnectPreflightLocked(job)
		return
	}
	retried := false
	reserved := false
	trustRevision := p.Revision
retry:
	cfg.CollectClients, cfg.ClientSelection, cfg.ClientPlan = true, &job.Selection, s.clientPlanLocked(p)
	cfg.ClientReconnect = &app.ReconnectPlan{
		DiagnoseOnly: job.DiagnoseOnly,
		Stage: func(stage string) {
			s.mu.Lock()
			defer s.mu.Unlock()
			if s.reconnectActive == job {
				s.reconnectLast.Stage, s.reconnectLast.LastCheck = stage, stage
			}
		},
		Reserve: func() bool {
			s.mu.Lock()
			defer s.mu.Unlock()
			if job.DiagnoseOnly || reserved || trustRevision != job.Managed || ctx.Err() != nil || s.stopping || s.reconnectActive != job || !s.monitor.status.Active || s.monitor.status.SessionID != job.Session ||
				s.monitor.status.Phase != "reconnecting" || s.watchBook.Revision != job.Revision || !s.reconnectRunCurrentLocked(job) ||
				s.reconnectAuditReasonLocked(time.Now().UTC(), job.Profile.WatchIdentity) != "" {
				return false
			}
			current, err := loadManaged(s.managedStore())
			if err != nil || current.Revision != job.Managed || len(current.Devices) == 0 || current.Devices[0].ID != job.Profile.TargetID {
				return false
			}
			entries := append([]reconnectEntry{}, s.reconnectBook.Entries...)
			if len(entries) >= reconnectAuditLimit {
				entries = entries[1:]
			}
			entries = append(entries, reconnectEntry{ID: job.ID, Identity: job.Profile.WatchIdentity, Target: job.Profile.TargetID, At: time.Now().UTC(), State: "reserved", BeforeBand: job.Selection.Band, BeforeAP: job.Selection.APID, Session: job.Session, Managed: job.Managed, WatchRevision: job.Revision, BeforeRun: job.Run})
			reserved = s.saveReconnectLocked(reconnectBook{Version: 1, Entries: entries, Diagnostics: s.reconnectBook.Diagnostics})
			if reserved {
				s.interruptWatchHistoryLocked(job.Profile.WatchIdentity, job.Profile.TargetID)
			}
			return reserved
		},
	}
	if !retried {
		s.attachReconnectTrust(&cfg, p, job, &trustRevision, func() bool { return !reserved && !retried })
	}
	if app.ValidateConfig(cfg) != nil {
		s.reconnectLast.Stage = "preflight_blocked"
		s.saveReconnectPreflightLocked(job)
		return
	}
	s.reconnectLast.Stage = "preflight"
	s.mu.Unlock()
	runCtx, cancel := context.WithTimeout(ctx, 200*time.Second)
	result := s.run(runCtx, cfg, func(app.Progress) {})
	cancel()
	s.mu.Lock()
	v := &s.reconnectLast
	v.Stage, v.Result = "preflight_blocked", result.Reconnect
	// A pin update performed only by this exclusive guarded operation is
	// handed back to the monitoring loop. The old snapshot/confirmation
	// is never eligible for a dispatch on the changed configuration.
	if !retried && trustRevision != job.Managed && s.monitor.status.SessionID == job.Session && s.reconnectActive == job {
		current, err := loadManaged(s.managedStore())
		if err == nil && current.Revision == trustRevision && len(current.Devices) > 0 && current.Devices[0].ID == job.Profile.TargetID {
			updatedRevision = trustRevision
			s.monitor.status.ProfileRevision = trustRevision
			s.publishTrustView(job.Managed, trustRevision)
			if job.DiagnoseOnly && !retried && !reserved && (v.Result == nil || !v.Result.Attempted) &&
				ctx.Err() == nil && !s.stopping && s.monitor.status.Active && s.monitor.status.Phase == "reconnecting" &&
				s.watchBook.Revision == job.Revision && s.reconnectRunCurrentLocked(job) && s.historyReadyLocked() {
				// Rebuild the read-only plan from the persisted revision.
				// The engine collects fresh mesh evidence before qualification.
				next, err := managedConfig(current, managedRun{Confirmed: true, Revision: current.Revision, Kind: "telemetry"})
				if err == nil {
					retried = true
					p, cfg = current, next
					s.watchLatest, s.watchTargetID, s.watchLatestRunID = nil, "", ""
					goto retry
				}
			}
			s.watchLatest, s.watchTargetID, s.watchLatestRunID = nil, "", ""
			if !reserved && (v.Result == nil || !v.Result.Attempted) {
				if v.Result == nil {
					v.Result = &app.ReconnectResult{}
				}
				v.Result.State = "reconnect_trust_refreshed"
			}
		}
	}
	if !reserved {
		s.saveReconnectPreflightLocked(job)
		return
	}
	// A persisted reservation is never silently discarded, including on stop.
	entries := append([]reconnectEntry{}, s.reconnectBook.Entries...)
	last := &entries[len(entries)-1]
	last.State = "uncertain"
	completed := time.Now().UTC()
	last.CompletedAt = &completed
	if result.Reconnect != nil {
		last.Result = *result.Reconnect
		r := result.Reconnect
		if r.AuditVerified() {
			last.State = "verified"
		}
		if r.ActionVerified() {
			v.Band, v.AP = reconnectSoll(job.Profile, *r)
		}
	}
	last.Band, last.AP, last.LastCheck = v.Band, v.AP, v.LastCheck
	v.Stage, v.At = last.State, last.At
	if !s.saveReconnectLocked(reconnectBook{Version: 1, Entries: entries, Diagnostics: s.reconnectBook.Diagnostics}) {
		v.Stage = "uncertain"
	}
	return
}
