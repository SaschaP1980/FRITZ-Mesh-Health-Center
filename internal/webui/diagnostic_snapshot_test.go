package webui

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/app"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
)

func TestDiagnosticSnapshotAuthAndRejectedClient(t *testing.T) {
	s, _, _ := monitorFixture(t, func(context.Context, app.Config, func(app.Progress)) app.Result {
		t.Fatal("export must not run a device operation")
		return app.Result{}
	})
	id := "dev-0123456789abcdef01234567"
	s.mu.Lock()
	s.networkLatest = &discovery.ClientSnapshot{State: "ready", MasterID: "dev-1123456789abcdef01234567", AcquiredAt: time.Now().UTC(), Rows: []discovery.ClientRow{
		{ID: id, Name: "Hisense TV", State: "association_missing", DiagnosticNodeUID: "tv", AssociationChecks: []discovery.ClientCheck{{Check: "connected_link", State: "fail", Reason: "association_missing"}}},
	}, Diagnostic: &discovery.ClientInventoryDiagnostic{Nodes: []discovery.DiagnosticNode{{UID: "tv", MAC: "02:00:00:00:00:02", FriendlyName: "Hisense TV", Addresses: []discovery.DiagnosticIP{{Address: "192.168.178.42", State: "reported"}}}}}}
	s.state.ManagedView = &managedView{CommonUsername: "NEVER_EXPORT_USERNAME", Devices: []managedDeviceView{{Name: "AP", Endpoint: "https://192.168.178.1:49443/ignored?token=NEVER_EXPORT_QUERY", Fingerprint: "NEVER_EXPORT_PIN"}}}
	s.mu.Unlock()
	path := "/api/export/diagnostics"
	if w := monitorRequestFixture(s, "GET", path, "", "", "", ""); w.Code != http.StatusForbidden {
		t.Fatalf("unprotected export: %d", w.Code)
	}
	w := monitorRequestFixture(s, "GET", path, "", s.token, "", "")
	if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("export failed: %d %s", w.Code, w.Body)
	}
	body := w.Body.String()
	for _, wanted := range []string{"Hisense TV", "192.168.178.42", "02:00:00:00:00:02", "association_missing", "enrollment_identity_not_qualified", "monitor_inactive", "192.168.178.1:49443"} {
		if !strings.Contains(body, wanted) {
			t.Errorf("missing %q", wanted)
		}
	}
	for _, secret := range []string{s.token, "NEVER_EXPORT_USERNAME", "NEVER_EXPORT_PIN", "NEVER_EXPORT_QUERY"} {
		if strings.Contains(body, secret) {
			t.Errorf("secret leaked")
		}
	}
	var v struct {
		Network    networkView         `json:"network"`
		Enrollment map[string][]string `json:"enrollment_reasons"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil || len(v.Network.Rows) != 1 || v.Network.Rows[0].CanEnroll || len(v.Network.Rows[0].ObservedIPv4) != 1 || v.Network.Rows[0].IPv4 != "" || len(v.Enrollment[id]) == 0 {
		t.Fatal("enrollment evidence inconsistent")
	}
}

func TestDiagnosticLastObservationNeverQualifiesMissingAssociation(t *testing.T) {
	s := &Server{networkRunID: "first", networkTarget: "target", networkRevision: "revision", networkLatest: &discovery.ClientSnapshot{MasterID: "master", AcquiredAt: time.Now(), Rows: []discovery.ClientRow{
		{ID: "client", Name: "TV", APID: "ap", State: "observed", Medium: "WLAN", Band: "5 GHz", DiagnosticWatchChecks: []discovery.ClientCheck{{Check: "unique_node_mac", State: "pass"}}},
	}}}
	s.rememberNetworkAssociationsLocked()
	s.networkRunID = "second"
	s.networkLatest.Rows = []discovery.ClientRow{{ID: "client", State: "association_missing"}}
	s.rememberNetworkAssociationsLocked()
	if old := s.lastNetworkAssociations.Rows["client"]; old.APID != "ap" || old.RunID != "first" || s.networkLatest.Rows[0].APID != "" {
		t.Fatalf("historical observation lost or promoted: %+v", old)
	}
	s.networkRevision = "new"
	s.rememberNetworkAssociationsLocked()
	if len(s.lastNetworkAssociations.Rows) != 0 {
		t.Fatal("previous configuration association carried into new scope")
	}
}
