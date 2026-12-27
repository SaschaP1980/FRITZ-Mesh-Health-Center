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

func TestReconnectArchiveEvictionAndReadback(t *testing.T) {
	s, _, _ := monitorFixture(t, func(context.Context, app.Config, func(app.Progress)) app.Result { return app.Result{} })
	id := func(c string) string { return "dev-" + strings.Repeat(c, 24) }
	identity := discovery.WatchIdentity{MasterID: id("a"), ClientID: id("b")}
	at := time.Now().UTC().Add(-40 * 24 * time.Hour)
	b := reconnectBook{Version: 1, Entries: []reconnectEntry{}}
	for i := 0; i < reconnectAuditLimit; i++ {
		b.Entries = append(b.Entries, reconnectEntry{ID: fmt.Sprintf("%032x", i+1), Identity: identity, Target: strings.Repeat("a", 32), At: at.Add(time.Duration(i) * time.Minute), State: "uncertain"})
	}
	if !s.saveReconnectLocked(b) {
		t.Fatal("initial book")
	}
	old := b.Entries[0]
	b.Entries = append([]reconnectEntry{}, b.Entries[1:]...)
	if !s.saveReconnectLocked(b) {
		t.Fatal("eviction")
	}
	rows, complete := s.readReconnectSegments(context.Background(), identity, at.Add(-time.Hour), time.Now(), b.Entries)
	if !complete || len(rows) != reconnectAuditLimit {
		t.Fatalf("archive rows=%d complete=%v", len(rows), complete)
	}
	rows, complete = s.readReconnectSegments(context.Background(), identity, at.Add(-time.Hour), time.Now(), append(b.Entries, old))
	if !complete || len(rows) != reconnectAuditLimit {
		t.Fatal("duplicate archive row")
	}
	other := identity
	other.ClientID = id("c")
	rows, complete = s.readReconnectSegments(context.Background(), other, at.Add(-time.Hour), time.Now(), nil)
	if !complete || len(rows) != 0 {
		t.Fatal("scope leak")
	}
}
