package discovery

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestPrivateInventoryRetainsRejectedAssociation(t *testing.T) {
	raw := strings.Replace(clientFixture, `"state":"CONNECTED"`, `"state":"DISCONNECTED"`, 1)
	s := parseClientFixture(t, raw)
	if len(s.Rows) != 1 || s.Rows[0].State != "association_missing" || s.Rows[0].WatchEligible || s.Rows[0].ReconnectEligible || s.Rows[0].DiagnosticAddress.IsValid() {
		t.Fatalf("diagnostic evidence must not qualify a rejected device: %+v", s.Rows)
	}
	if len(s.Rows[0].DiagnosticWatchChecks) == 0 || len(s.Rows[0].DiagnosticReconnectChecks) == 0 {
		t.Fatal("missing action predicates")
	}
	d := s.Diagnostic
	if d == nil || d.Limited || len(d.Nodes) != 2 || len(d.Links) != 1 || d.Links[0].Reason != "not_connected" || s.Rows[0].DiagnosticNodeUID != "c" {
		t.Fatalf("missing source evidence: %+v", d)
	}
	b, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	for _, wanted := range []string{"Fixture TV", "02:00:00:00:00:02", "10.123.0.2", "02:00:00:00:00:11", "not_connected"} {
		if !strings.Contains(string(b), wanted) {
			t.Errorf("missing %s", wanted)
		}
	}
	if strings.Contains(string(b), "PRIVATE_INVALID_VALUE") {
		t.Fatal("arbitrary raw value leaked")
	}
	old, _ := json.Marshal(s)
	if strings.Contains(string(old), "10.123.0.2") || strings.Contains(string(old), "02:00:00:00:00:02") {
		t.Fatal("existing report boundary changed")
	}
}
