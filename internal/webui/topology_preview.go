package webui

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"sort"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/telemetry"
)

// Presentation only. Never assign this projection to the live dashboard.
type topologyPreview struct {
	Version  int                   `json:"version"`
	Revision string                `json:"profile_revision"`
	MasterID string                `json:"master_id"`
	RunID    string                `json:"run_id"`
	At       time.Time             `json:"at"`
	Nodes    []topologyPreviewNode `json:"nodes"`
}
type topologyPreviewNode struct {
	ID     string `json:"id"`
	Parent string `json:"parent_id,omitempty"`
	Name   string `json:"name"`
	Uplink string `json:"uplink,omitempty"`
}

func validTopologyPreview(v topologyPreview) bool {
	if v.Version != 1 || !managedIDValid(v.Revision) || !managedIDValid(v.RunID) || v.At.IsZero() || len(v.Nodes) == 0 || len(v.Nodes) > 64 || !aliasID.MatchString(v.MasterID) {
		return false
	}
	byID := map[string]topologyPreviewNode{}
	for _, n := range v.Nodes {
		if !aliasID.MatchString(n.ID) || len(n.Name) == 0 || len(n.Name) > 256 || byID[n.ID].ID != "" {
			return false
		}
		byID[n.ID] = n
	}
	if byID[v.MasterID].ID == "" || byID[v.MasterID].Parent != "" {
		return false
	}
	for _, n := range v.Nodes {
		for i := 0; n.ID != v.MasterID; i++ {
			if i >= len(v.Nodes) || n.Parent == "" {
				return false
			}
			n = byID[n.Parent]
			if n.ID == "" {
				return false
			}
		}
	}
	return true
}
func (s *Server) topologyPreviewStore() *profileStore {
	if s.profile == nil || !s.profile.available() {
		return nil
	}
	return &profileStore{path: filepath.Join(filepath.Dir(s.profile.path), "topology-snapshot-v1"+s.profile.protector.Info().Extension), protector: s.profile.protector}
}
func (s *Server) initTopologyPreviewLocked() {
	store := s.topologyPreviewStore()
	if store == nil {
		return
	}
	raw, err := store.readProtected()
	if err != nil || len(raw) > 32768 {
		return
	}
	defer clear(raw)
	var v topologyPreview
	p, err := loadManaged(s.managedStore())
	if err == nil && json.Unmarshal(raw, &v) == nil && validTopologyPreview(v) && p.Revision == v.Revision {
		s.topologyPreview = &v
	}
}
func (s *Server) rememberTopologyPreviewLocked(revision string, snap telemetry.Snapshot) {
	if snap.Status != "available" || snap.AcquiredAt == nil {
		return
	}
	store := s.topologyPreviewStore()
	if store == nil {
		return
	}
	v := topologyPreview{Version: 1, Revision: revision, MasterID: snap.MasterID, RunID: snap.RunID, At: *snap.AcquiredAt}
	for _, d := range snap.Devices {
		if d.Role != "master" && d.Role != "slave" {
			continue
		}
		if d.ID != snap.MasterID && d.ParentEvidence != "inferred_unique_shortest_path" {
			return
		}
		name := d.Model
		if c := s.aliasCache.Devices[d.ID]; s.aliasCache.MasterID == snap.MasterID && s.aliasCache.ProfileRevision == revision && !c.Invalid && c.Name != "" {
			name = c.Name
		}
		if name == "" {
			name = d.Role
		}
		v.Nodes = append(v.Nodes, topologyPreviewNode{ID: d.ID, Parent: d.ParentID, Name: name, Uplink: d.Uplink})
	}
	sort.Slice(v.Nodes, func(i, j int) bool { return v.Nodes[i].ID < v.Nodes[j].ID })
	if !validTopologyPreview(v) {
		return
	}
	if old := s.topologyPreview; old != nil && old.Revision == v.Revision && old.MasterID == v.MasterID && reflect.DeepEqual(old.Nodes, v.Nodes) {
		return
	}
	raw, err := json.Marshal(v)
	if err == nil && len(raw) <= 32768 && store.writeProtected(raw) == nil {
		s.topologyPreview = &v
	}
}
