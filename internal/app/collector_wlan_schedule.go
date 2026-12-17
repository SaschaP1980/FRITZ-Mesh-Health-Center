package app

import (
	"context"
	"sort"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/model"
)

type meshHopEvidence struct {
	known       bool
	total, wlan int
}

// Topological hops are inferred from the unique parent chain; they are not
// a measurement of the actual IP path from the monitoring computer.
func collectorMeshHops(mesh discovery.Mesh, master string, stable map[string]bool) map[string]meshHopEvidence {
	result := map[string]meshHopEvidence{}
	devices := map[string]model.Device{}
	for _, d := range mesh.Devices {
		if _, exists := devices[d.ID]; exists {
			return result
		}
		devices[d.ID] = d
	}
	root, ok := devices[master]
	if !ok || !stable[master] || root.Role != "master" || root.ParentID != "" || root.ParentEvidence != "mesh_master" {
		return result
	}
	for id := range devices {
		v := meshHopEvidence{}
		seen := map[string]bool{}
		for cur := id; ; {
			d, ok := devices[cur]
			if !ok || !stable[cur] || seen[cur] {
				break
			}
			if cur == master {
				v.known = true
				result[id] = v
				break
			}
			if d.Role != "slave" || d.ParentEvidence != "inferred_unique_shortest_path" ||
				(d.Uplink != "WLAN" && d.Uplink != "LAN" && d.Uplink != "PLC") {
				break
			}
			seen[cur] = true
			v.total++
			if d.Uplink == "WLAN" {
				v.wlan++
			}
			cur = d.ParentID
		}
	}
	return result
}

type wlanListScheduleKey struct{}

type wlanListVisit struct {
	attempt, success uint64
}

// WLANListSchedule belongs to a single serialized monitoring session.
// It stores only bounded pseudonymous scheduling counters, no measurements.
// A new session or changed master starts with an empty schedule.
type WLANListSchedule struct {
	master string
	round  uint64
	visits map[string]wlanListVisit
}

func NewWLANListSchedule() *WLANListSchedule {
	return &WLANListSchedule{}
}

func WithWLANListSchedule(ctx context.Context, s *WLANListSchedule) context.Context {
	return context.WithValue(ctx, wlanListScheduleKey{}, s)
}

func wlanListScheduleFrom(ctx context.Context) *WLANListSchedule {
	s, _ := ctx.Value(wlanListScheduleKey{}).(*WLANListSchedule)
	return s
}

func (s *WLANListSchedule) order(master string, targets []wlanListTarget) {
	if s.master != master || s.visits == nil {
		s.master, s.round, s.visits = master, 0, map[string]wlanListVisit{}
	}
	s.round++
	// Prune unavailable targets so the scheduler is bounded by the queue.
	next := map[string]wlanListVisit{}
	for _, t := range targets {
		next[t.id] = s.visits[t.id]
	}
	s.visits = next
	sort.Slice(targets, func(i, j int) bool {
		a, b := targets[i], targets[j]
		x, y := s.visits[a.id], s.visits[b.id]
		// Oldest actual attempt first (including never attempted). Positive
		// controls therefore cannot starve behind repeatedly missing sides.
		if x.attempt != y.attempt {
			return x.attempt < y.attempt
		}
		if x.success != y.success {
			return x.success < y.success
		}
		if a.missing != b.missing {
			return a.missing
		}
		return a.id < b.id
	})
}

func (s *WLANListSchedule) attempt(id string) {
	v := s.visits[id]
	v.attempt = s.round
	s.visits[id] = v
}

func (s *WLANListSchedule) success(id string) {
	v := s.visits[id]
	v.success = s.round
	s.visits[id] = v
}
