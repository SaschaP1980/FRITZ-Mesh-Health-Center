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

func q4ActionXML(name, input string, outputs ...string) string {
	arg := func(name, direction string) string {
		return "<argument><name>" + name + "</name><direction>" + direction + "</direction></argument>"
	}
	s := "<action><name>" + name + "</name><argumentList>"
	if input != "" {
		s += arg(input, "in")
	}
	for _, output := range outputs {
		s += arg(output, "out")
	}
	return s + "</argumentList></action>"
}

func q4ParseActions(t *testing.T, inner string) []tr064.Action {
	t.Helper()
	a, err := tr064.ParseActions([]byte("<scpd><actionList>" + inner + "</actionList></scpd>"))
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestQ4AlternativeActionShape(t *testing.T) {
	const name = "X_AVM-DE_GetSpecificAssociatedDeviceInfoByIp"
	const in = "NewAssociatedDeviceIPAddress"
	const mac = "NewAssociatedDeviceMACAddress"
	const auth = "NewAssociatedDeviceAuthState"
	const width = "NewX_AVM-DE_ChannelWidth"
	valid := q4ActionXML(name, in, mac, auth, width)
	for _, tc := range []struct{ name, xml, want string }{
		{"valid", valid, "contract_candidate"},
		{"missing", q4ActionXML("GetInfo", ""), "not_advertised"},
		{"wrong_input", q4ActionXML(name, "PRIVATE_Q4", mac, auth, width), "contract_rejected"},
		{"missing_input", q4ActionXML(name, "", mac, auth, width), "contract_rejected"},
		{"input_as_output", q4ActionXML(name, "", in, mac, auth, width), "contract_rejected"},
		{"duplicate_output", q4ActionXML(name, in, mac, auth, width, width), "contract_rejected"},
		{"missing_width", q4ActionXML(name, in, mac, auth), "contract_rejected"},
		{"wrong_direction", strings.Replace(valid, "<direction>out</direction>", "<direction>PRIVATE_Q4</direction>", 1), "contract_rejected"},
		{"duplicate_action", valid + valid, "contract_rejected"},
		{"additional_output", q4ActionXML(name, in, mac, auth, width, "PRIVATE_Q4"), "contract_candidate"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := alternativeActionShape(q4ParseActions(t, tc.xml), name, in, mac, auth, width); got != tc.want {
				t.Fatalf("got %s; want %s", got, tc.want)
			}
		})
	}
}

func TestQ4AlternativeActionAuditRedacted(t *testing.T) {
	a := &PeerReadAudit{}
	i := a.addService("dev-"+strings.Repeat("a", 24), tr064.Service{Type: auditWLANPrefix + "1", ControlURL: "/upnp/control/wlanconfig1"})
	caller := []string{"NewAssociatedDeviceMACAddress", "NewBSSID", "NewChannel", "NewX_AVM-DE_ChannelWidth", "NewX_AVM-DE_FrequencyBand"}
	xml := q4ActionXML("X_AVM-DE_GetWLANConnectionInfo", "", append(caller, "NewX_AVM-DE_MLDMACAddress", "NewX_AVM-DE_APMLDMACAddress", "NewX_AVM-DE_MLOModes", "NewX_AVM-DE_MLOList", "PRIVATE_Q4")...)
	a.observeAlternativeActions(i, q4ParseActions(t, xml))
	got := a.Services[i].AlternativeActions
	if got == nil || got.CallerConnection != "contract_candidate" || got.CallerMLOList != "contract_candidate" || got.ByIP != "not_advertised" {
		t.Fatal("missing caller-only capability context")
	}
	raw, err := json.Marshal(a)
	if err != nil || strings.Contains(string(raw), "PRIVATE_Q4") {
		t.Fatal("raw argument leaked")
	}
	a.observeAlternativeActions(i, q4ParseActions(t, q4ActionXML("X_AVM-DE_GetWLANConnectionInfo", "", caller...)))
	if got = a.Services[i].AlternativeActions; got.CallerConnection != "contract_candidate" || got.CallerMLOList != "contract_rejected" {
		t.Fatal("missing MLO contract treated as present")
	}
}
