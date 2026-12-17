package webui

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/app"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
)

func TestWatchHistoryPeriods(t *testing.T) {
	id := func(c string) string { return "dev-" + strings.Repeat(c, 24) }
	token := func(c string) string { return strings.Repeat(c, 32) }
	scope := watchHistoryScope{WatchIdentity: discovery.WatchIdentity{MasterID: id("a"), ClientID: id("b")}, TargetID: token("a"), Revision: token("b")}
	b := newWatchHistory()
	at := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	add := func(session, run string, cycle int, at time.Time, band, ap string) {
		t.Helper()
		if err := b.observe(scope, token(session), token(run), cycle, at, time.Minute*3, band, ap); err != nil || !b.valid() {
			t.Fatalf("invalid period: %v", err)
		}
	}
	add("a", "1", 1, at, "requirement_deviation", "match")
	add("a", "2", 2, at.Add(75*time.Second), "requirement_deviation", "match")
	if p := b.Current[0].Periods[2]; p.Samples != 2 || !p.LowerBound || p.Last.Sub(p.First) != 75*time.Second {
		t.Fatal("continuity not retained")
	}
	add("a", "3", 3, at.Add(150*time.Second), "match", "match")
	add("a", "4", 4, at.Add(225*time.Second), "requirement_deviation", "match")
	if p := b.Current[0].Periods[0]; p.Samples != 1 || p.LowerBound || len(b.Closed) != 2 {
		t.Fatal("recovery did not end prior episode")
	}
	add("a", "5", 6, at.Add(300*time.Second), "requirement_deviation", "match")
	if p := b.Current[0].Periods[0]; p.Samples != 1 || !p.LowerBound {
		t.Fatal("missed cycle bridged")
	}
	add("b", "6", 1, at.Add(375*time.Second), "requirement_deviation", "match")
	if p := b.Current[0].Periods[0]; p.Samples != 1 || !p.LowerBound {
		t.Fatal("restart bridged")
	}
	add("b", "7", 2, at.Add(450*time.Second), "unknown", "match")
	add("b", "8", 3, at.Add(525*time.Second), "requirement_deviation", "match")
	if p := b.Current[0].Periods[0]; p.Samples != 1 || !p.LowerBound {
		t.Fatal("unknown bridged")
	}
	b.retain(nil, scope.Revision, at.Add(525*time.Second))
	if len(b.Current) != 0 || len(b.Closed) != 0 {
		t.Fatal("opt-out retained data")
	}
}

func TestWatchHistoryProtectedReloadAndScope(t *testing.T) {
	s, _, _ := monitorFixture(t, func(context.Context, app.Config, func(app.Progress)) app.Result { return app.Result{} })
	id := func(c string) string { return "dev-" + strings.Repeat(c, 24) }
	token := func(c string) string { return strings.Repeat(c, 32) }
	now := time.Now().UTC().Add(-time.Minute)
	scope := watchHistoryScope{WatchIdentity: discovery.WatchIdentity{MasterID: id("a"), ClientID: id("b")}, TargetID: token("a"), Revision: token("b")}
	b := newWatchHistory()
	if err := b.observe(scope, token("c"), token("d"), 1, now, 3*time.Minute, "requirement_deviation", "match"); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.commitWatchHistoryLocked(b)
	if s.watchHistoryState != "ready" {
		t.Fatal("protected commit failed")
	}
	s.watchBook = watchBook{Version: 1, Revision: scope.Revision, Entries: []watchProfile{{WatchIdentity: scope.WatchIdentity, TargetID: scope.TargetID}}}
	s.initWatchHistoryLocked()
	if s.watchHistoryState != "ready" || len(s.watchHistory.Current) != 1 {
		t.Fatal("protected reload failed")
	}
	s.watchBook.Revision = scope.Revision
	s.monitor.status = monitorStatus{Active: true, SessionID: token("c")}
	defer func() { s.monitor.status.Active = false }()
	row := watchRow{Profile: watchProfile{WatchIdentity: scope.WatchIdentity, TargetID: scope.TargetID}, RunID: token("d"), AcquiredAt: &now, BandMatch: "requirement_deviation", APMatch: "match"}
	if d := s.watchDurationsLocked(row); len(d) != 2 || !d["aggregate"].LowerBound {
		t.Fatal("current qualified duration missing")
	}
	row.RunID = token("e")
	if s.watchDurationsLocked(row) != nil {
		t.Fatal("stale run history displayed")
	}
}

func TestQ24RuleRevisionIsolation(t *testing.T) {
	id := func(c string) string { return "dev-" + strings.Repeat(c, 24) }
	token := func(c string) string { return strings.Repeat(c, 32) }
	old, next := token("a"), token("b")
	p := watchProfile{WatchIdentity: discovery.WatchIdentity{MasterID: id("a"), ClientID: id("b")}, TargetID: token("c"), RuleRevision: next}
	q := watchProfile{WatchIdentity: discovery.WatchIdentity{MasterID: id("a"), ClientID: id("c")}, TargetID: token("c"), RuleRevision: old}
	b := newWatchHistory()
	at := time.Now().UTC().Add(-2 * time.Minute)
	for _, profile := range []watchProfile{p, q} {
		scope := watchHistoryScope{WatchIdentity: profile.WatchIdentity, TargetID: profile.TargetID, Revision: old}
		for cycle, run := range []string{"1", "2"} {
			if err := b.observe(scope, token("d"), token(run), cycle+1, at.Add(time.Duration(cycle)*time.Minute), 3*time.Minute, "requirement_deviation", "match"); err != nil {
				t.Fatal(err)
			}
		}
	}
	b.retain([]watchProfile{p, q}, next, at.Add(2*time.Minute))
	if len(b.Current) != 1 || b.Current[0].Scope.WatchIdentity != q.WatchIdentity || b.Current[0].Periods[2].Samples != 2 || len(b.Closed) != 2 {
		t.Fatalf("changed or unrelated periods not isolated: %+v", b)
	}
	for _, profile := range []watchProfile{p, q} {
		scope := watchHistoryScope{WatchIdentity: profile.WatchIdentity, TargetID: profile.TargetID, Revision: profile.RuleRevision}
		if err := b.observe(scope, token("d"), token("3"), 3, at.Add(2*time.Minute), 3*time.Minute, "requirement_deviation", "match"); err != nil {
			t.Fatal(err)
		}
	}
	for _, e := range b.Current {
		want := uint64(1)
		if e.Scope.WatchIdentity == q.WatchIdentity {
			want = 3
		}
		if e.Periods[2].Samples != want {
			t.Fatal("old duration crossed changed rule or unchanged period lost")
		}
	}
	if !b.valid() {
		t.Fatal("invalid history")
	}
}
