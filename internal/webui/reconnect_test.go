package webui

import (
	"testing"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
)

func TestReconnectGateAndUncertainAudit(t *testing.T) {
	id := "dev-0123456789abcdef01234567"
	master := "dev-1123456789abcdef01234567"
	ap := "dev-2123456789abcdef01234567"
	now := time.Now().UTC()
	s := &Server{}
	s.monitor.status = monitorStatus{Active: true, Phase: "waiting", IntervalSeconds: 60, LastRunID: "run"}
	row := watchRow{Profile: watchProfile{WatchIdentity: discovery.WatchIdentity{MasterID: master, ClientID: id}}, RunID: "run", AcquiredAt: &now,
		Observation: &discovery.WatchObservation{ClientID: id, State: "observed", APID: ap, Medium: "WLAN", Band: "5 GHz", AssociationID: "dev-3123456789abcdef01234567"}}
	if v := s.reconnectRowLocked(row); v.Allowed || v.Reason != "audit_unavailable" {
		t.Fatalf("unavailable audit allowed: %+v", v)
	}
	s.monitor.status.Phase = "collecting"
	if v := s.reconnectRowLocked(row); v.Allowed || v.Reason != "busy" {
		t.Fatalf("parallel action allowed: %+v", v)
	}
	s.monitor.status.Phase = "waiting"
	row.RunID = "stale"
	if v := s.reconnectRowLocked(row); v.Allowed || v.Reason != "snapshot_stale" {
		t.Fatalf("stale action allowed: %+v", v)
	}
}
