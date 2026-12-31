package webui

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/app"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
)

func TestWatchObservationOverflowRetainsAndDeduplicates(t *testing.T) {
	s, _, _ := monitorFixture(t, func(context.Context, app.Config, func(app.Progress)) app.Result { return app.Result{} })
	id := func(c string) string { return "dev-" + strings.Repeat(c, 24) }
	token := func(c string) string { return strings.Repeat(c, 32) }
	identity := discovery.WatchIdentity{MasterID: id("a"), ClientID: id("b")}
	other := discovery.WatchIdentity{MasterID: id("a"), ClientID: id("c")}
	at := time.Now().UTC().Add(-7 * time.Hour)
	b := watchObservationBook{Version: 1, Rows: []watchObservationPeriod{}}
	for i := 0; i < 350; i++ {
		v := identity
		if i%2 == 1 {
			v = other
		}
		p := watchObservationPeriod{Scope: watchHistoryScope{v, token("a"), token("b")}, Session: fmt.Sprintf("%032x", i+1), Cycle: 1, First: at.Add(time.Duration(i) * time.Minute), Last: at.Add(time.Duration(i) * time.Minute), Samples: 1, Connectivity: "online", AP: id("d"), Band: "5 GHz", BandMatch: "match", APMatch: "match"}
		b.add(p, time.Minute*3)
		s.saveWatchObservationsLocked(b)
		if s.watchObservationState == "blocked" {
			t.Fatalf("save failed at %d", i)
		}
		b = s.watchObservations
	}
	hot := []watchObservationPeriod{}
	for _, p := range b.Rows {
		if p.Scope.WatchIdentity == identity {
			hot = append(hot, p)
		}
	}
	all, complete := s.readObservationSegments(context.Background(), identity, token("a"), at, at.Add(7*time.Hour), hot)
	if !complete || len(all) != 175 {
		t.Fatalf("retention: complete=%v rows=%d", complete, len(all))
	}
	// Simulate a crash after the segment rename but before the hot-book commit.
	if err := s.persistObservationSegment(hot[:1]); err != nil {
		t.Fatal(err)
	}
	all, complete = s.readObservationSegments(context.Background(), identity, token("a"), at, at.Add(7*time.Hour), hot)
	if !complete || len(all) != 175 {
		t.Fatalf("duplicate rows: complete=%v rows=%d", complete, len(all))
	}
}

func TestObservationSegmentRetentionVerifiedAge(t *testing.T) {
	s, _, _ := monitorFixture(t, func(context.Context, app.Config, func(app.Progress)) app.Result { return app.Result{} })
	id := func(c string) string { return "dev-" + strings.Repeat(c, 24) }
	token := func(c string) string { return strings.Repeat(c, 32) }
	identity := discovery.WatchIdentity{MasterID: id("a"), ClientID: id("b")}
	now := time.Now().UTC()
	row := func(at time.Time) watchObservationPeriod {
		return watchObservationPeriod{Scope: watchHistoryScope{identity, token("a"), token("b")}, Session: token("c"), Cycle: 1, First: at, Last: at, Samples: 1, Connectivity: "online", AP: id("d"), Band: "5 GHz", BandMatch: "match", APMatch: "match"}
	}
	old, recent := row(now.Add(-366*24*time.Hour)), row(now.Add(-time.Hour))
	if err := s.persistObservationSegment([]watchObservationPeriod{old}); err != nil {
		t.Fatal(err)
	}
	if err := s.persistObservationSegment([]watchObservationPeriod{recent}); err != nil {
		t.Fatal(err)
	}
	s.pruneExpiredObservationSegments(identity, token("a"), now)
	got, complete := s.readObservationSegments(context.Background(), identity, token("a"), old.First, now, nil)
	if !complete || len(got) != 1 || !got[0].First.Equal(recent.First) {
		t.Fatalf("unexpected retention %#v %v", got, complete)
	}
}
