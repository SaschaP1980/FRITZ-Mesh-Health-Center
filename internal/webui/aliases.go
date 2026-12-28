package webui

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/app"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
)

const maxAliases = 256

var aliasID = regexp.MustCompile("^dev-[0-9a-f]{24}$")

type aliasRecord struct {
	MasterID string `json:"master_id"`
	DeviceID string `json:"device_id"`
	Model    string `json:"model"`
	Alias    string `json:"alias"`
}

type aliasBook struct {
	Version  int           `json:"version"`
	Revision string        `json:"revision"`
	Entries  []aliasRecord `json:"entries"`
}

type aliasObservation struct {
	RunID, MasterID, ProfileRevision string
	Devices                          map[string]discovery.DeviceIdentity
	Addresses                        map[string]string
}

type aliasRow struct {
	ID             string     `json:"id"`
	Model          string     `json:"model"`
	Name           string     `json:"name,omitempty"`
	Source         string     `json:"source"`
	Alias          string     `json:"alias,omitempty"`
	ReportedName   string     `json:"reported_name,omitempty"`
	ReportedSource string     `json:"reported_source,omitempty"`
	Address        string     `json:"address,omitempty"`
	Evidence       string     `json:"evidence"`
	CanEdit        bool       `json:"can_edit"`
	Present        bool       `json:"present"`
	Historical     bool       `json:"historical,omitempty"`
	Conflict       bool       `json:"conflict,omitempty"`
	Qualified      bool       `json:"qualified,omitempty"`
	ReportedAt     *time.Time `json:"reported_at,omitempty"`
}

type aliasView struct {
	State           string            `json:"state"`
	MasterID        string            `json:"master_id,omitempty"`
	SnapshotRunID   string            `json:"snapshot_run_id,omitempty"`
	Revision        string            `json:"revision"`
	Rows            []aliasRow        `json:"rows"`
	ProfileRevision string            `json:"profile_revision,omitempty"`
	Bindings        map[string]string `json:"bindings,omitempty"`
}

type aliasEdit struct {
	Confirmed     bool   `json:"confirmed"`
	Revision      string `json:"revision"`
	SnapshotRunID string `json:"snapshot_run_id"`
	MasterID      string `json:"master_id"`
	DeviceID      string `json:"device_id"`
	Alias         string `json:"alias"`
}

func aliasNameKey(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(s), " "))
}

func validAliasBook(b aliasBook) bool {
	if b.Version != 1 || !managedIDValid(b.Revision) || len(b.Entries) > maxAliases {
		return false
	}
	ids, names := map[[2]string]bool{}, map[[2]string]bool{}
	for _, e := range b.Entries {
		id, name := [2]string{e.MasterID, e.DeviceID}, [2]string{e.MasterID, aliasNameKey(e.Alias)}
		if !aliasID.MatchString(e.MasterID) || !aliasID.MatchString(e.DeviceID) ||
			e.Model == "unknown" || discovery.Product(e.Model) != e.Model ||
			!discovery.ValidAliasName(e.Alias) || ids[id] || names[name] {
			return false
		}
		ids[id], names[name] = true, true
	}
	return true
}

func (s *Server) aliasStore() *profileStore {
	if s.profile == nil || !s.profile.available() {
		return nil
	}
	return &profileStore{path: filepath.Join(filepath.Dir(s.profile.path), "device-aliases-v1"+s.profile.protector.Info().Extension), protector: s.profile.protector}
}

func loadAliases(store *profileStore) (aliasBook, error) {
	raw, err := store.readProtected()
	if os.IsNotExist(err) {
		rev, err := newManagedID()
		return aliasBook{Version: 1, Revision: rev}, err
	}
	if err != nil {
		return aliasBook{}, err
	}
	defer clear(raw)
	var b aliasBook
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&b) != nil || d.Decode(new(any)) != io.EOF || !validAliasBook(b) {
		return aliasBook{}, errors.New("alias_store_invalid")
	}
	return b, nil
}

func saveAliases(store *profileStore, b aliasBook) error {
	if !validAliasBook(b) {
		return errors.New("alias_store_invalid")
	}
	raw, err := json.Marshal(b)
	if err != nil {
		return err
	}
	defer clear(raw)
	return store.writeProtected(raw)
}

func (s *Server) initAliasesLocked() {
	s.aliasState = "unavailable"
	s.aliasBook = aliasBook{}
	s.aliasCache = aliasCache{}
	if !s.historyCollectLocked() || s.aliasStore() == nil {
		return
	}
	b, err := loadAliases(s.aliasStore())
	if err != nil {
		s.aliasState = "blocked"
		return
	}
	s.aliasBook, s.aliasState = b, "ready"
	cache, err := loadAliasCache(s.aliasCacheStore())
	if err != nil {
		s.aliasState = "blocked"
		return
	}
	s.aliasCache = cache
}

// Only accepted, persisted telemetry can supply current alias evidence.
// Addresses are local display hints, not identity or matching inputs.
func (s *Server) observeAliasesLocked(revision string, r app.Result) {
	s.aliasObservation = aliasObservation{}
	if revision == "" || s.state.normalized == nil || !s.historyCollectLocked() {
		return
	}
	n := s.state.normalized.Snapshot
	status := s.history.Status()
	if n.Status != "available" || n.RunID != r.Report.RunID ||
		(status.LastWrite != "saved" && status.LastWrite != "duplicate") || !aliasID.MatchString(n.MasterID) {
		return
	}
	o := aliasObservation{RunID: n.RunID, MasterID: n.MasterID, ProfileRevision: revision,
		Devices: map[string]discovery.DeviceIdentity{}, Addresses: map[string]string{}}
	models, counts := map[string]string{}, map[string]int{}
	for _, d := range n.Devices {
		models[d.ID] = d.Model
	}
	for _, d := range r.Identities {
		counts[d.ID]++
	}
	for _, d := range r.Identities {
		if !aliasID.MatchString(d.ID) || counts[d.ID] != 1 || models[d.ID] != d.Model || d.Model == "unknown" || discovery.Product(d.Model) != d.Model {
			continue
		}
		if !discovery.ValidAliasName(d.Name) || (d.NameSource != "device_name" && d.NameSource != "device_friendly_name") {
			d.Name, d.NameSource = "", ""
		}
		o.Devices[d.ID] = d
	}
	counts = map[string]int{}
	for _, c := range r.Candidates {
		counts[c.ID]++
	}
	for _, c := range r.Candidates {
		if d, ok := o.Devices[c.ID]; ok && d.Model == c.Model && counts[c.ID] == 1 {
			o.Addresses[c.ID] = c.Address
		}
	}
	s.aliasObservation = o
	s.cacheAliasObservationLocked(o, n.AcquiredAt, models, r)
}

func (s *Server) aliasViewLocked() aliasView {
	v := aliasView{State: s.aliasState, Revision: s.aliasBook.Revision, Rows: []aliasRow{}}
	if v.State == "" {
		v.State = "unavailable"
	}
	if !s.historyCollectLocked() || s.dashboard.State != "ready" || !aliasID.MatchString(s.dashboard.MasterID) {
		return v
	}
	status, ok := s.history.TryUIStatus()
	if !ok || status.LastWrite == "not_saved" || status.LastWrite == "committed_with_error" {
		return v
	}
	v.MasterID, v.SnapshotRunID = s.dashboard.MasterID, s.dashboard.SnapshotRunID
	o, cache := s.aliasObservation, s.aliasCache
	current := o.RunID == v.SnapshotRunID && o.MasterID == v.MasterID
	masterVerified := current && o.Devices[v.MasterID].ID != ""
	cached := cache.MasterID == v.MasterID && cache.Devices[v.MasterID].ID != "" && (!current || cache.ProfileRevision == o.ProfileRevision)
	cacheMasterValid := cached && !cache.Devices[v.MasterID].Invalid
	if cached && cache.Devices[v.MasterID].Invalid {
		masterVerified = false
	}
	if cached {
		v.ProfileRevision = cache.ProfileRevision
		v.Bindings = cache.Bindings
	}
	if current {
		v.ProfileRevision = o.ProfileRevision
	}
	editable := s.historyReadyLocked() && v.State == "ready" && (masterVerified || !current && cacheMasterValid) &&
		!s.state.Running && !s.stopping && !s.observing && !s.monitor.status.Active
	if editable && s.profile != nil {
		p, err := loadManaged(s.managedStore())
		editable = err == nil && p.Revision == v.ProfileRevision
		if !editable {
			v.Bindings = nil
		}
	}
	records := map[string]aliasRecord{}
	for _, e := range s.aliasBook.Entries {
		if e.MasterID == v.MasterID {
			records[e.DeviceID] = e
		}
	}
	present := map[string]bool{}
	for _, d := range s.dashboard.Devices {
		present[d.ID] = true
		row := aliasRow{ID: d.ID, Model: d.Model, Source: "fallback", Evidence: "historical", Present: true, Historical: !current}
		e, saved := records[d.ID]
		if current {
			row.Evidence = "unverified"
		}
		fresh, verified := o.Devices[d.ID]
		verified = verified && masterVerified && fresh.Model == d.Model
		old, known := cache.Devices[d.ID]
		known = cacheMasterValid && !old.Invalid && old.Model == d.Model && (!current || verified)
		if cached && old.Invalid {
			verified = false
		}
		if verified {
			row.Evidence = "reported_mac"
			row.ReportedName, row.ReportedSource, row.Address = fresh.Name, fresh.NameSource, o.Addresses[d.ID]
			row.Qualified = true
			if s.state.normalized != nil && s.state.normalized.Snapshot.RunID == o.RunID {
				row.ReportedAt = s.state.normalized.Snapshot.AcquiredAt
			}
		}
		if known {
			row.Qualified = true
			if row.ReportedName == "" && old.Name != "" {
				row.ReportedName, row.ReportedSource, row.Historical, row.ReportedAt = old.Name, old.NameSource, true, old.NameAt
			}
		}
		if cached && old.Invalid {
			row.Evidence = "identity_conflict"
			row.ReportedName, row.ReportedSource, row.Historical, row.ReportedAt = old.Name, old.NameSource, true, old.NameAt
		}
		row.CanEdit = editable && row.Qualified
		if saved {
			row.Alias = e.Alias
			if e.Model != d.Model {
				row.Evidence, row.CanEdit, row.Qualified = "identity_conflict", false, false
			} else if verified || !current && (!cached || !old.Invalid) {
				row.Name, row.Source = e.Alias, "local"
			}
		}
		if row.Name == "" && row.Qualified && row.ReportedName != "" {
			row.Name, row.Source = row.ReportedName, row.ReportedSource
		}
		v.Rows = append(v.Rows, row)
	}
	if cached {
		for id, d := range cache.Devices {
			if present[id] {
				continue
			}
			e := records[id]
			row := aliasRow{ID: id, Model: d.Model, Alias: e.Alias, ReportedName: d.Name, ReportedSource: d.NameSource,
				Evidence: "not_present", Historical: true, Qualified: cacheMasterValid && !d.Invalid, CanEdit: editable && !d.Invalid && (e.Model == "" || e.Model == d.Model), Source: "fallback", ReportedAt: d.NameAt}
			if d.Invalid || e.Model != "" && e.Model != d.Model {
				row.Evidence, row.Qualified = "identity_conflict", false
			} else if e.Alias != "" {
				row.Name, row.Source = e.Alias, "local"
			} else if d.Name != "" {
				row.Name, row.Source = d.Name, d.NameSource
			}
			present[id] = true
			v.Rows = append(v.Rows, row)
		}
	}
	for id, e := range records {
		if !present[id] {
			v.Rows = append(v.Rows, aliasRow{ID: id, Model: e.Model, Alias: e.Alias, Name: e.Alias, Source: "local",
				Evidence: "not_present", Historical: true, CanEdit: editable && masterVerified})
		}
	}
	// Detect collisions across all reserved local and manufacturer names.
	// Keep local assignments intact and expose existing conflicts on both
	// rows. Duplicate reported names alone have no unique automatic label.
	owners := map[string]map[string]bool{}
	for _, row := range v.Rows {
		for _, name := range []string{row.Alias, row.ReportedName} {
			if name == "" {
				continue
			}
			key := aliasNameKey(name)
			if owners[key] == nil {
				owners[key] = map[string]bool{}
			}
			owners[key][row.ID] = true
		}
	}
	for i := range v.Rows {
		row := &v.Rows[i]
		for _, name := range []string{row.Alias, row.ReportedName} {
			if name != "" && len(owners[aliasNameKey(name)]) > 1 {
				row.Conflict = true
			}
		}
		if row.Conflict && row.Evidence != "identity_conflict" && row.Evidence != "unverified" {
			row.Evidence = "name_collision"
		}
		if row.Conflict && row.Source != "local" {
			// Preserve the reported name as explicit conflict evidence;
			// the visible automatic label falls back to the unique ID.
			row.Name, row.Source = "", "fallback"
		}
	}
	sort.Slice(v.Rows, func(i, j int) bool { return v.Rows[i].ID < v.Rows[j].ID })
	return v
}

func editAliases(b aliasBook, v aliasView, req aliasEdit) (aliasBook, error) {
	if !req.Confirmed || v.State != "ready" || req.Revision != b.Revision || req.Revision != v.Revision ||
		req.MasterID != v.MasterID || req.SnapshotRunID != v.SnapshotRunID || !aliasID.MatchString(req.DeviceID) {
		return b, errors.New("alias_stale_or_unconfirmed")
	}
	req.Alias = strings.TrimSpace(req.Alias)
	if req.Alias != "" && !discovery.ValidAliasName(req.Alias) {
		return b, errors.New("alias_name_invalid")
	}
	var row aliasRow
	for _, r := range v.Rows {
		if r.ID == req.DeviceID {
			row = r
			break
		}
	}
	if !row.CanEdit || (!row.Present && !row.Qualified && req.Alias != "") {
		return b, errors.New("alias_identity_unverified")
	}
	if req.Alias != "" {
		for _, other := range v.Rows {
			if other.ID != req.DeviceID && other.ReportedName != "" && aliasNameKey(other.ReportedName) == aliasNameKey(req.Alias) {
				return b, errors.New("alias_name_collision")
			}
		}
	}
	next := aliasBook{Version: 1}
	for _, e := range b.Entries {
		if e.MasterID == req.MasterID && e.DeviceID == req.DeviceID {
			continue
		}
		if req.Alias != "" && e.MasterID == req.MasterID && aliasNameKey(e.Alias) == aliasNameKey(req.Alias) {
			return b, errors.New("alias_name_collision")
		}
		next.Entries = append(next.Entries, e)
	}
	if req.Alias != "" {
		next.Entries = append(next.Entries, aliasRecord{MasterID: req.MasterID, DeviceID: row.ID, Model: row.Model, Alias: req.Alias})
	}
	rev, err := newManagedID()
	if err != nil {
		return b, err
	}
	next.Revision = rev
	if !validAliasBook(next) {
		return b, errors.New("alias_store_limit")
	}
	return next, nil
}

func (s *Server) aliasRequest(w http.ResponseWriter, r *http.Request) {
	var req aliasEdit
	if decode(w, r, &req) != nil {
		http.Error(w, "alias_request_invalid", 400)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	v := s.aliasViewLocked()
	p, err := loadManaged(s.managedStore())
	if err != nil || p.Revision != v.ProfileRevision {
		http.Error(w, "alias_profile_changed", 409)
		return
	}
	next, err := editAliases(s.aliasBook, v, req)
	if err != nil {
		http.Error(w, err.Error(), 409)
		return
	}
	if err := saveAliases(s.aliasStore(), next); err != nil {
		http.Error(w, "alias_save_failed", 500)
		return
	}
	s.aliasBook = next
	writeJSON(w, s.aliasViewLocked())
}
