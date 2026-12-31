package webui

import (
	"context"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/app"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
	"strings"
	"testing"
	"time"
)

func TestWatchObservationsPersistentBoundaries(t *testing.T) {
	s, _, _ := monitorFixture(t, func(context.Context, app.Config, func(app.Progress)) app.Result { return app.Result{} })
	id := func(c string) string { return "dev-" + strings.Repeat(c, 24) }
	token := func(c string) string { return strings.Repeat(c, 32) }
	when := time.Now().UTC().Add(-time.Hour)
	scope := watchHistoryScope{discovery.WatchIdentity{MasterID: id("a"), ClientID: id("b")}, token("a"), token("b")}
	b := watchObservationBook{Version: 1, Rows: []watchObservationPeriod{}}
	p := watchObservationPeriod{Scope: scope, Session: token("c"), Cycle: 1, First: when, Last: when, Samples: 1, Connectivity: "online", AP: id("c"), Band: "5 GHz", BandMatch: "match", APMatch: "match", SignalSamples: 1, SignalMin: -84, SignalMax: -84}
	b.add(p, time.Minute*3)
	p.First, p.Last, p.Cycle, p.SignalMin, p.SignalMax = when.Add(time.Minute), when.Add(time.Minute), 2, -62, -62
	b.add(p, time.Minute*3)
	if len(b.Rows) != 1 || b.Rows[0].Samples != 2 || b.Rows[0].SignalMin != -84 || b.Rows[0].SignalMax != -62 {
		t.Fatal("observations not combined")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.saveWatchObservationsLocked(b)
	if s.watchObservationState == "blocked" {
		t.Fatal("protected save failed")
	}
	s.watchObservationState = "ready"
	s.interruptWatchObservationsLocked(scope.WatchIdentity, scope.TargetID)
	read, err := readWatchObservations(s.watchObservationStore())
	if err != nil || len(read.Rows) != 1 {
		t.Fatal("reload", err)
	}
	if !read.Rows[0].Boundary {
		t.Fatal("boundary not persisted")
	}
	p.First, p.Last, p.Cycle = when.Add(2*time.Minute), when.Add(2*time.Minute), 3
	read.add(p, time.Minute*3)
	if len(read.Rows) != 2 {
		t.Fatal("action boundary bridged")
	}
	p.Session = token("d")
	p.Cycle = 1
	p.First, p.Last = when.Add(3*time.Minute), when.Add(3*time.Minute)
	read.add(p, time.Minute*3)
	if len(read.Rows) != 3 {
		t.Fatal("restart bridged")
	}
	p.Connectivity, p.AP, p.Band, p.SignalSamples, p.SignalMin, p.SignalMax = "offline", "", "", 0, 0, 0
	p.First, p.Last, p.Cycle = when.Add(4*time.Minute), when.Add(4*time.Minute), 2
	read.add(p, time.Minute*3)
	if len(read.Rows) != 4 || !read.valid() {
		t.Fatal("offline state missing")
	}
	read.retain(nil, time.Now().UTC())
	if len(read.Rows) != 0 {
		t.Fatal("opt-out retained data")
	}
}
