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

func TestObservationWindowBounds(t *testing.T) {
	from := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	to := from.Add(24 * time.Hour)
	rows := []watchObservationPeriod{
		{First: from.Add(-time.Hour), Last: from.Add(time.Hour), Samples: 839, SignalSamples: 839},
		{First: from.Add(2 * time.Hour), Last: from.Add(3 * time.Hour), Samples: 142, SignalSamples: 142},
		{First: from.Add(-time.Hour), Last: to.Add(time.Hour), Samples: 2},
	}
	got := summarizeObservationWindow(rows, from, to)
	if got.ExactSamples != 142 || got.BoundaryPeriods != 2 || got.MinSamples != 143 || got.MaxSamples != 980 {
		t.Fatalf("boundary evidence: %+v", got)
	}
	got = summarizeObservationWindow([]watchObservationPeriod{{First: from, Last: to, Samples: 2}}, from, to)
	if got.MinSamples != 2 || got.MaxSamples != 2 || got.BoundaryPeriods != 0 {
		t.Fatalf("inclusive boundary: %+v", got)
	}
}

func TestNewObservationPeriodsBoundedWithoutLegacyRewrite(t *testing.T) {
	start := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	b := watchObservationBook{Version: 1}
	p := watchObservationPeriod{Session: strings.Repeat("a", 32), Connectivity: "online", BandMatch: "match", APMatch: "match", Samples: 1}
	for i := 0; i < 1440; i++ {
		p.Cycle = i + 1
		p.First = start.Add(time.Duration(i) * time.Minute)
		p.Last = p.First
		b.add(p, 3*time.Minute)
	}
	var samples uint64
	for _, row := range b.Rows {
		if row.Last.Sub(row.First) > watchObservationMergeSpan {
			t.Fatal("unbounded new aggregate")
		}
		samples += row.Samples
	}
	if samples != 1440 || len(b.Rows) != 240 {
		t.Fatalf("compaction lost samples: %d / %d", samples, len(b.Rows))
	}
}
