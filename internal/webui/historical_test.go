package webui

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/app"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/history"
)

func TestHistoricalReconnectTimeRangeAndIdentity(t *testing.T) {
	s, _, _ := monitorFixture(t, func(context.Context, app.Config, func(app.Progress)) app.Result { return app.Result{} })
	id := func(c string) string { return "dev-" + strings.Repeat(c, 24) }
	token := func(c string) string { return strings.Repeat(c, 32) }
	identity := discovery.WatchIdentity{MasterID: id("a"), ClientID: id("b")}
	other := discovery.WatchIdentity{MasterID: id("a"), ClientID: id("c")}
	now := time.Now().UTC()
	s.mu.Lock()
	s.reconnectBook = reconnectBook{Version: 1, Entries: []reconnectEntry{
		{ID: token("a"), Identity: identity, At: now.Add(-48 * time.Hour), State: "verified", BeforeBand: "2.4 GHz", BeforeAP: id("d"), Result: app.ReconnectResult{Attempted: true, AfterBand: "5 GHz", AfterAP: id("e")}},
		{ID: token("b"), Identity: other, At: now.Add(-time.Hour), State: "verified"},
	}}
	s.reconnectBlocked = false
	s.mu.Unlock()
	query := func(age time.Duration) struct {
		Rows     []historicalReconnectRow `json:"rows"`
		Count    int                      `json:"retained_count"`
		First    *time.Time               `json:"retained_first"`
		Complete bool                     `json:"complete"`
	} {
		t.Helper()
		raw, _ := json.Marshal(map[string]any{"identity": identity, "from": now.Add(-age), "to": now})
		w := monitorPost(s, "/api/history/reconnect", string(raw))
		var out struct {
			Rows     []historicalReconnectRow `json:"rows"`
			Count    int                      `json:"retained_count"`
			First    *time.Time               `json:"retained_first"`
			Complete bool                     `json:"complete"`
		}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil {
			t.Fatalf("%d: %s", w.Code, w.Body.String())
		}
		return out
	}
	if got := query(24 * time.Hour); len(got.Rows) != 0 || got.Count != 1 || got.First == nil || got.Complete {
		t.Fatalf("misleading empty range: %+v", got)
	}
	if got := query(7 * 24 * time.Hour); len(got.Rows) != 1 || got.Rows[0].BeforeBand != "2.4 GHz" || got.Rows[0].AfterBand != "5 GHz" || got.Rows[0].BeforeAP != id("d") || got.Rows[0].AfterAP != id("e") || got.Rows[0].Detail.OperationID != token("a") || got.Rows[0].Detail.Result == nil || !got.Rows[0].Detail.Result.Attempted {
		t.Fatalf("older action not returned: %+v", got)
	}
	// Exactly on the from boundary, with an explicit local UTC offset.
	raw, _ := json.Marshal(map[string]any{"identity": identity, "from": now.Add(-48 * time.Hour).In(time.FixedZone("CET", 3600)), "to": now})
	w := monitorPost(s, "/api/history/reconnect", string(raw))
	var boundary struct {
		Rows []historicalReconnectRow `json:"rows"`
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &boundary) != nil || len(boundary.Rows) != 1 || boundary.Rows[0].ID != token("a") {
		t.Fatalf("inclusive UTC boundary: %d %s", w.Code, w.Body.String())
	}
}

func TestHistoricalObservationDuringValidationAndReload(t *testing.T) {
	s, _, _ := monitorFixture(t, func(context.Context, app.Config, func(app.Progress)) app.Result { return app.Result{} })
	h := history.BeginOpenContext(context.Background(), t.TempDir())
	defer h.Close()
	id := func(c string) string { return "dev-" + strings.Repeat(c, 24) }
	token := func(c string) string { return strings.Repeat(c, 32) }
	identity := discovery.WatchIdentity{MasterID: id("a"), ClientID: id("b")}
	now := time.Now().UTC().Add(-time.Minute)
	profile := watchProfile{WatchIdentity: identity, TargetID: token("a"), Name: "Test client", Bands: []string{"5 GHz"}, BandPolicy: "required", APPolicy: "required", RuleRevision: token("b")}
	s.mu.Lock()
	s.history = h
	s.watchState = "ready"
	s.watchBook = watchBook{Version: 1, Revision: token("b"), Entries: []watchProfile{profile}}
	s.initWatchHistoryLocked()
	if s.watchHistoryState == "ready" || s.watchObservationState != "ready" {
		s.mu.Unlock()
		t.Fatal("independent capture not initialized during validation")
	}
	s.watchLatest = &discovery.WatchSnapshot{MasterID: identity.MasterID, AcquiredAt: now, Rows: []discovery.WatchObservation{{ClientID: identity.ClientID, State: "observed", Connectivity: "online", APID: id("c"), Medium: "WLAN", Band: "2.4 GHz"}}}
	s.watchTargetID = profile.TargetID
	s.watchLatestRunID = token("d")
	s.recordWatchHistoryLocked(monitorStatus{SessionID: token("e"), LastRunID: token("d"), Cycles: 1, IntervalSeconds: 60})
	s.initWatchObservationsLocked()
	if len(s.watchObservations.Rows) != 1 || s.watchObservations.Rows[0].Band != "2.4 GHz" || s.watchObservations.Rows[0].BandMatch != "requirement_deviation" {
		s.mu.Unlock()
		t.Fatal("historical sample lost during validation/reload")
	}
	s.mu.Unlock()
	raw, _ := json.Marshal(map[string]any{"identity": identity, "from": now.Add(-time.Hour), "to": now.Add(time.Minute)})
	w := monitorPost(s, "/api/history/watch", string(raw))
	var out struct {
		Rows          []historicalWatchPeriod  `json:"rows"`
		Observations  []watchObservationPeriod `json:"observations"`
		ObservedFirst *time.Time               `json:"observed_first"`
		Complete      bool                     `json:"complete"`
		Raw           bool                     `json:"raw_client_history_available"`
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil || out.Complete || out.Raw || len(out.Rows) != 0 || len(out.Observations) != 1 || out.ObservedFirst == nil || !out.ObservedFirst.Equal(now) {
		t.Fatalf("partial source unavailable/misrepresented: %d %s", w.Code, w.Body.String())
	}
}
