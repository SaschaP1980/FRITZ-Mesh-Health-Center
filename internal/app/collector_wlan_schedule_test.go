package app

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/model"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/tr064"
)

func TestQ6QualifiedMeshHops(t *testing.T) {
	root := model.Device{ID: "m", Role: "master", ParentEvidence: "mesh_master"}
	ap := model.Device{ID: "a", Role: "slave", ParentID: "m", ParentEvidence: "inferred_unique_shortest_path", Uplink: "WLAN"}
	child := model.Device{ID: "c", Role: "slave", ParentID: "a", ParentEvidence: "inferred_unique_shortest_path", Uplink: "WLAN"}
	stable := map[string]bool{"m": true, "a": true, "c": true}
	for _, tc := range []struct {
		name string
		edit func(*model.Device, *model.Device)
		want meshHopEvidence
	}{
		{"two_wlan", func(a, c *model.Device) {}, meshHopEvidence{true, 2, 2}},
		{"mixed", func(a, c *model.Device) { a.Uplink = "LAN" }, meshHopEvidence{true, 2, 1}},
		{"ambiguous", func(a, c *model.Device) { a.ParentEvidence = "ambiguous" }, meshHopEvidence{}},
		{"unknown_medium", func(a, c *model.Device) { a.Uplink = "unknown" }, meshHopEvidence{}},
		{"cycle", func(a, c *model.Device) { a.ParentID = "c" }, meshHopEvidence{}},
		{"missing_parent", func(a, c *model.Device) { c.ParentID = "absent" }, meshHopEvidence{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, c := ap, child
			tc.edit(&a, &c)
			hops := collectorMeshHops(discovery.Mesh{Devices: []model.Device{root, a, c}}, "m", stable)
			if hops["m"] != (meshHopEvidence{true, 0, 0}) || hops["c"] != tc.want {
				t.Fatalf("wrong qualified hops: %+v", hops)
			}
		})
	}
	mesh := discovery.Mesh{Devices: []model.Device{root, ap, child}}
	if collectorMeshHops(mesh, "m", map[string]bool{"m": true, "c": true})["c"].known {
		t.Fatal("unstable intermediate accepted")
	}
	if len(collectorMeshHops(discovery.Mesh{Devices: append(mesh.Devices, child)}, "m", stable)) != 0 {
		t.Fatal("duplicate device accepted")
	}
}

func TestQ6ScheduleFairnessAndReset(t *testing.T) {
	s := NewWLANListSchedule()
	targets := []wlanListTarget{{id: "m"}, {id: "b", missing: true}, {id: "a", missing: true}, {id: "c", missing: true}}
	var got []string
	for i := 0; i < 4; i++ {
		s.order("m", targets)
		id := targets[0].id
		got = append(got, id)
		s.attempt(id)
		if id != "a" {
			s.success(id)
		}
	}
	if !reflect.DeepEqual(got, []string{"a", "b", "c", "m"}) {
		t.Fatalf("positive control starved: %v", got)
	}
	s.order("new-master", targets)
	if s.round != 1 || s.visits["a"].attempt != 0 || targets[0].id != "a" {
		t.Fatal("state crossed master boundary")
	}
	s.order("new-master", targets[:1])
	if len(s.visits) != 1 {
		t.Fatal("schedule not bounded by current queue")
	}
}

type q6TimedMock struct {
	q5CollectorMock
	wait bool
}

func (m *q6TimedMock) ReadWLANDeviceListTimed(ctx context.Context, _ tr064.Service, timing *tr064.WLANListTiming) ([]byte, int, error) {
	m.listCalls++
	*timing = tr064.WLANListTiming{Stage: "download", SOAPElapsedMS: 0, DownloadMS: 0}
	if m.wait {
		<-ctx.Done()
		timing.DownloadMS = 700
		return nil, 2, ctx.Err()
	}
	return nil, 1, tr064.ErrResponse
}

func TestQ6AdaptiveBudgetAndTimeoutSkip(t *testing.T) {
	s := tr064.Service{Type: auditWLANPrefix + "1", ControlURL: "/upnp/control/wlanconfig1"}
	aID, bID := "dev-"+strings.Repeat("a", 24), "dev-"+strings.Repeat("b", 24)
	for _, tc := range []struct {
		name string
		hops meshHopEvidence
		want int64
	}{
		{"direct", meshHopEvidence{true, 1, 1}, 700},
		{"two_hops", meshHopEvidence{true, 2, 2}, 1500},
		{"unknown", meshHopEvidence{}, 700},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := &PeerReadAudit{}
			m := &q6TimedMock{}
			b := &collectorBudget{state: "complete", audit: a, lists: []wlanListTarget{{reader: m, service: s, row: a.addService(aID, s), id: aID, hops: tc.hops}}}
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			b.probeWLANLists(ctx, discovery.NewExtendedReport(), nil)
			p := a.WLANListProbes[0]
			if p.Q6 == nil || p.Q6.ProbeBudgetMS != tc.want || p.Q6.Transport == nil || p.State != "read_error" || p.Operations != 1 || m.listCalls != 1 {
				t.Fatalf("wrong adaptive trace: %+v", p)
			}
		})
	}
	a := &PeerReadAudit{}
	m := &q6TimedMock{wait: true}
	b := &collectorBudget{state: "complete", audit: a, lists: []wlanListTarget{{reader: m, service: s, row: a.addService(aID, s), id: aID}, {reader: m, service: s, row: a.addService(bID, s), id: bID}}}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	b.probeWLANLists(ctx, discovery.NewExtendedReport(), nil)
	if a.WLANListProbes[0].State != "deadline" || a.WLANListProbes[0].Q6.TimeoutStage != "download" || a.WLANListProbes[1].State != "skipped_after_deadline" || b.state != "complete" || b.ops != 2 || m.listCalls != 1 {
		t.Fatal("optional timeout corrupted primary or subsequent status")
	}
}

func TestQ6QualificationNeverPromotesCandidate(t *testing.T) {
	for _, tc := range []struct {
		side discovery.PeerWLANListSide
		want string
	}{
		{discovery.PeerWLANListSide{State: "no_mac_match"}, "no_candidate"},
		{discovery.PeerWLANListSide{State: "channel_candidate", PrimaryCompare: "different"}, "primary_conflict"},
		{discovery.PeerWLANListSide{State: "channel_candidate", MLDAlias: true, PrimaryCompare: "match"}, "mld_link_identity_unproven"},
		{discovery.PeerWLANListSide{State: "channel_candidate", PrimaryCompare: "match"}, "same_side_reference_match"},
		{discovery.PeerWLANListSide{State: "channel_candidate", PrimaryCompare: "not_available"}, "link_scope_unproven"},
	} {
		if got := wlanListQualification(tc.side); got != tc.want {
			t.Fatalf("unexpected qualification %s", got)
		}
	}
}
