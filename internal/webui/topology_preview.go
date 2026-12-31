package webui

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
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

// Include only infrastructure whose entire observed path is rooted at the master.
func topologyPreviewNodes(snap telemetry.Snapshot, nameFor func(telemetry.Device) string) []topologyPreviewNode {
	nodes := map[string]topologyPreviewNode{}
	interfaces := map[string]telemetry.Interface{}
	for _, i := range snap.Interfaces {
		interfaces[i.ID] = i
	}
	for _, d := range snap.Devices {
		if d.Role != "master" && d.Role != "slave" {
			continue
		}
		if d.ID == snap.MasterID && d.Role == "master" {
			nodes[d.ID] = topologyPreviewNode{ID: d.ID, Name: nameFor(d)}
			continue
		}
		if d.ParentEvidence != "inferred_unique_shortest_path" || d.ParentID == "" {
			continue
		}
		bands := map[string]bool{}
		observed := false
		for _, l := range snap.Links {
			a, b := l.Endpoints[0], l.Endpoints[1]
			if !((a.DeviceID == d.ID && b.DeviceID == d.ParentID) || (b.DeviceID == d.ID && a.DeviceID == d.ParentID)) {
				continue
			}
			observed = true
			if l.Medium == "WLAN" {
				ai, bi := interfaces[a.InterfaceID], interfaces[b.InterfaceID]
				if ai.DeviceID == a.DeviceID && bi.DeviceID == b.DeviceID && ai.ChannelContext == "valid" && bi.ChannelContext == "valid" && ai.Band == bi.Band {
					switch ai.Band {
					case "2.4 GHz", "5 GHz", "6 GHz":
						bands[ai.Band] = true
					}
				}
			}
		}
		if !observed {
			continue
		}
		uplink := d.Uplink
		var known []string
		for _, b := range []string{"2.4 GHz", "5 GHz", "6 GHz"} {
			if bands[b] {
				known = append(known, strings.TrimSuffix(b, " GHz"))
			}
		}
		if uplink == "WLAN" && len(known) > 0 {
			uplink = "WLAN " + strings.Join(known, " / ") + " GHz"
		}
		nodes[d.ID] = topologyPreviewNode{ID: d.ID, Parent: d.ParentID, Name: nameFor(d), Uplink: uplink}
	}
	var rooted []topologyPreviewNode
	for _, n := range nodes {
		cur := n
		for i := 0; i < len(nodes); i++ {
			if cur.ID == "" {
				break
			}
			if cur.ID == snap.MasterID && cur.Parent == "" {
				rooted = append(rooted, n)
				break
			}
			cur = nodes[cur.Parent]
		}
	}
	sort.Slice(rooted, func(i, j int) bool { return rooted[i].ID < rooted[j].ID })
	return rooted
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
	v.Nodes = topologyPreviewNodes(snap, func(d telemetry.Device) string {
		name := d.Model
		if c := s.aliasCache.Devices[d.ID]; s.aliasCache.MasterID == snap.MasterID && s.aliasCache.ProfileRevision == revision && !c.Invalid && c.Name != "" {
			name = c.Name
		}
		if name == "" {
			name = d.Role
		}
		return name
	})
	// Do not replace a usable infrastructure tree with an isolated master.
	if len(v.Nodes) == 1 && s.topologyPreview != nil && s.topologyPreview.Revision == revision && s.topologyPreview.MasterID == snap.MasterID && len(s.topologyPreview.Nodes) > 1 {
		return
	}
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
