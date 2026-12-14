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
	ID             string `json:"id"`
	Model          string `json:"model"`
	Name           string `json:"name,omitempty"`
	Source         string `json:"source"`
	Alias          string `json:"alias,omitempty"`
	ReportedName   string `json:"reported_name,omitempty"`
	ReportedSource string `json:"reported_source,omitempty"`
	Address        string `json:"address,omitempty"`
	Evidence       string `json:"evidence"`
	CanEdit        bool   `json:"can_edit"`
	Present        bool   `json:"present"`
}

type aliasView struct {
	State         string     `json:"state"`
	MasterID      string     `json:"master_id,omitempty"`
	SnapshotRunID string     `json:"snapshot_run_id,omitempty"`
	Revision      string     `json:"revision"`
	Rows          []aliasRow `json:"rows"`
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
	if !s.historyReadyLocked() || s.aliasStore() == nil {
		return
	}
	b, err := loadAliases(s.aliasStore())
	if err != nil {
		s.aliasState = "blocked"
		return
	}
	s.aliasBook, s.aliasState = b, "ready"
}

// Only accepted, persisted telemetry can supply current alias evidence.
// Addresses are local display hints, not identity or matching inputs.
func (s *Server) observeAliasesLocked(revision string, r app.Result) {
	s.aliasObservation = aliasObservation{}
	if revision == "" || s.state.normalized == nil || !s.historyReadyLocked() {
		return
	}
	n := s.state.normalized.Snapshot
	if n.Status != "available" || n.RunID != r.Report.RunID || n.RunID != s.dashboard.SnapshotRunID ||
		n.RunID != s.dashboard.RunID || !aliasID.MatchString(n.MasterID) {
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
}

func (s *Server) aliasViewLocked() aliasView {
	v := aliasView{State: s.aliasState, Revision: s.aliasBook.Revision, Rows: []aliasRow{}}
	if v.State == "" {
		v.State = "unavailable"
	}
	if !s.historyReadyLocked() || s.dashboard.State != "ready" || !aliasID.MatchString(s.dashboard.MasterID) {
		return v
	}
	status := s.history.Status()
	if status.LastWrite == "not_saved" || status.LastWrite == "committed_with_error" {
		return v
	}
	v.MasterID, v.SnapshotRunID = s.dashboard.MasterID, s.dashboard.SnapshotRunID
	o := s.aliasObservation
	current := o.RunID == v.SnapshotRunID && o.MasterID == v.MasterID
	masterVerified := current && o.Devices[v.MasterID].ID != ""
	editable := v.State == "ready" && masterVerified && s.dashboard.RunID == o.RunID &&
		!s.state.Running && !s.stopping && !s.observing
	records, reserved := map[string]aliasRecord{}, map[string]string{}
	for _, e := range s.aliasBook.Entries {
		if e.MasterID == v.MasterID {
			records[e.DeviceID], reserved[aliasNameKey(e.Alias)] = e, e.DeviceID
		}
	}
	names := map[string]int{}
	for _, d := range o.Devices {
		if d.Name != "" {
			names[aliasNameKey(d.Name)]++
		}
	}
	for _, d := range s.dashboard.Devices {
		row := aliasRow{ID: d.ID, Model: d.Model, Source: "fallback", Evidence: "historical", Present: true}
		e, saved := records[d.ID]
		if current {
			row.Evidence = "unverified"
		}
		i, verified := o.Devices[d.ID]
		verified = verified && masterVerified && i.Model == d.Model
		if verified {
			row.Evidence = "reported_mac"
			row.ReportedName, row.ReportedSource, row.Address = i.Name, i.NameSource, o.Addresses[d.ID]
			row.CanEdit = editable
		}
		if saved {
			delete(records, d.ID)
			row.Alias = e.Alias
			if e.Model != d.Model {
				row.Evidence, row.CanEdit = "identity_conflict", false
			} else if verified || !current {
				row.Name, row.Source = e.Alias, "local"
			}
		} else if verified && i.Name != "" {
			key := aliasNameKey(i.Name)
			if names[key] == 1 && (reserved[key] == "" || reserved[key] == d.ID) {
				row.Name, row.Source = i.Name, i.NameSource
			} else {
				row.Evidence = "name_collision"
			}
		}
		v.Rows = append(v.Rows, row)
	}
	for _, e := range records {
		v.Rows = append(v.Rows, aliasRow{ID: e.DeviceID, Model: e.Model, Alias: e.Alias, Name: e.Alias, Source: "local",
			Evidence: "not_present", CanEdit: editable})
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
	if !row.CanEdit || (!row.Present && req.Alias != "") {
		return b, errors.New("alias_identity_unverified")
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
	p, err := loadManaged(s.managedStore())
	if err != nil || p.Revision != s.aliasObservation.ProfileRevision {
		http.Error(w, "alias_profile_changed", 409)
		return
	}
	next, err := editAliases(s.aliasBook, s.aliasViewLocked(), req)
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
