package app

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/tr064"
)

func TestPeerAuditBudgetStop(t *testing.T) {
	for _, want := range []string{"operation_limit", "context_cancelled", "context_deadline", "query_limit"} {
		t.Run(want, func(t *testing.T) {
			a := &PeerReadAudit{BudgetStop: "none"}
			b := &collectorBudget{state: "complete", audit: a}
			switch want {
			case "operation_limit":
				b.ops = collectorMaxOps
				b.take(context.Background())
			case "context_cancelled":
				ctx, cancel := context.WithCancel(context.Background())
				cancel()
				b.take(ctx)
			case "context_deadline":
				ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
				defer cancel()
				b.take(ctx)
			case "query_limit":
				b.exhaust("query_limit")
			}
			b.exhaust("context_deadline")
			if b.state != "budget_exhausted" || a.BudgetStop != want || b.take(context.Background()) {
				t.Fatalf("wrong first stop: %+v", b)
			}
		})
	}
}

func TestPeerAuditBoundedAndRedacted(t *testing.T) {
	a := &PeerReadAudit{}
	id := "dev-" + strings.Repeat("a", 24)
	link := "dev-" + strings.Repeat("b", 24)
	i := a.addService(id, tr064.Service{Type: auditWLANPrefix + "4", ControlURL: "/upnp/control/wlanconfig7"})
	a.mark(i, "unsupported_type")
	j := a.addService(id, tr064.Service{Type: auditWLANPrefix + "PRIVATE", ControlURL: "/PRIVATE"})
	a.match(j, link)
	a.match(j, link)
	if i != 0 || j != 1 || a.Services[i].ServiceVersion != 4 || a.Services[i].ControlInstance != 7 || a.Services[j].ServiceVersion != 0 || a.Services[j].ControlInstance != 0 || len(a.Services[j].MatchedLinks) != 1 {
		t.Fatalf("wrong service evidence: %+v", a)
	}
	for len(a.Services) < 256 {
		a.addService(id, tr064.Service{Type: auditWLANPrefix + "1"})
	}
	if a.addService(id, tr064.Service{Type: auditWLANPrefix + "1"}) != -1 || !a.Truncated {
		t.Fatal("audit cap bypass")
	}
	raw, err := json.Marshal(a)
	if err != nil || strings.Contains(string(raw), "PRIVATE") || strings.Contains(string(raw), "/upnp/") {
		t.Fatal("raw service evidence leaked")
	}
}
