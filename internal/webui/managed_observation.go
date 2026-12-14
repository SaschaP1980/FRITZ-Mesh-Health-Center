package webui

import (
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/model"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/report"
)

// A historical, explicitly obtained discovery observation. This is not a
// live status, a credential assignment or authorization for device traffic.
type managedObservation struct {
	Model          string    `json:"model"`
	Firmware       string    `json:"firmware"`
	Role           string    `json:"role"`
	ParentID       string    `json:"parent_id,omitempty"`
	Uplink         string    `json:"uplink"`
	ParentEvidence string    `json:"parent_evidence"`
	ObservedAt     time.Time `json:"observed_at"`
	RunID          string    `json:"run_id"`
}

func validObservation(o *managedObservation, self string, ids map[string]bool) bool {
	if o == nil {
		return true
	}
	if discovery.Product(o.Model) != o.Model || o.Model == "unknown" || discovery.Firmware(o.Firmware) != o.Firmware || !managedIDValid(o.RunID) || o.ObservedAt.IsZero() {
		return false
	}
	if o.Role != "master" && o.Role != "slave" {
		return false
	}
	if o.Uplink != "LAN" && o.Uplink != "WLAN" && o.Uplink != "PLC" && o.Uplink != "unknown" {
		return false
	}
	if o.ParentEvidence != "mesh_master" && o.ParentEvidence != "inferred_unique_shortest_path" && o.ParentEvidence != "ambiguous" && o.ParentEvidence != "unknown" && o.ParentEvidence != "identity_conflict" {
		return false
	}
	return o.ParentID == "" || o.ParentID != self && ids[o.ParentID] && o.Role == "slave" && o.ParentEvidence == "inferred_unique_shortest_path"
}

func pruneObservations(p *managedProfile) {
	known := map[string]bool{}
	for _, d := range p.Devices {
		if d.Last != nil {
			known[d.ID] = true
		}
	}
	for i := range p.Devices {
		o := p.Devices[i].Last
		if o != nil && o.ParentID != "" && !known[o.ParentID] {
			copy := *o
			copy.ParentID, copy.ParentEvidence, copy.Uplink = "", "unknown", "unknown"
			p.Devices[i].Last = &copy
		}
	}
}

// Persist only complete, unambiguous snapshots of the explicitly selected
// inventory; require directly correlated identity and verified Digest reads.
// Never learn identities, addresses, pins or credentials from the graph.
func observeManaged(p managedProfile, r model.Report) (managedProfile, bool) {
	r = report.Sanitize(r)
	if r.RunKind != "discovery" || r.CompletionStatus != "complete" || !r.TargetScope.MeshSnapshotAvailable || len(r.TargetAttempts) != len(p.Devices) || !managedIDValid(r.RunID) || r.EndedAt.IsZero() {
		return p, false
	}
	mapped := map[string]string{}
	index := map[int]bool{}
	byID := map[string]model.Device{}
	for _, d := range r.Devices {
		if _, exists := byID[d.ID]; exists {
			return p, false
		}
		byID[d.ID] = d
	}
	for _, a := range r.TargetAttempts {
		if a.Index < 1 || a.Index > len(p.Devices) || index[a.Index] || a.IdentityEvidence != "direct_model_and_address" || a.DeviceID != a.CandidateID || a.TR064Status != model.VerifiedRead {
			return p, false
		}
		d, exists := byID[a.DeviceID]
		if !exists || d.Reachability != model.VerifiedRead || d.AuthPreflight == nil || d.AuthPreflight.Outcome != "digest_read_verified" || mapped[d.ID] != "" || (a.Index == 1) != (d.Role == "master") {
			return p, false
		}
		index[a.Index], mapped[d.ID] = true, p.Devices[a.Index-1].ID
	}
	next := p
	next.Devices = append([]managedDevice(nil), p.Devices...)
	for _, a := range r.TargetAttempts {
		d := byID[a.DeviceID]
		o := &managedObservation{Model: d.Model, Firmware: d.Firmware, Role: d.Role, Uplink: d.Uplink, ParentEvidence: d.ParentEvidence, ObservedAt: r.EndedAt, RunID: r.RunID}
		if d.Role == "slave" && d.ParentEvidence == "inferred_unique_shortest_path" {
			o.ParentID = mapped[d.ParentID]
		}
		next.Devices[a.Index-1].Last = o
	}
	if !validManaged(next) {
		return p, false
	}
	return next, true
}

func (s *Server) persistObservation(revision string, r model.Report) (*managedView, string) {
	store := s.managedStore()
	p, err := loadManaged(store)
	if err != nil || p.Revision != revision {
		return nil, "not_saved"
	}
	next, ok := observeManaged(p, r)
	if !ok {
		return nil, "not_verified"
	}
	// Observation metadata does not change the edit revision. Edits always
	// reload the profile and preserve current metadata for unchanged targets.
	if saveManaged(store, next) != nil {
		return nil, "not_saved"
	}
	s.cacheInventoryBindingsLocked(revision, next, r)
	v := next.view()
	return &v, "saved"
}
