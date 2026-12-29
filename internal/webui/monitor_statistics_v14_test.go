package webui

import (
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/app"
	"testing"
	"time"
)

func TestRegularDurationAndFailedProbeBound(t *testing.T) {
	s := durationSummary([]int64{30, 10, 20}, 20)
	if s.Count != 3 || s.Min != 10 || s.Max != 30 || s.Mean != 20 || s.P95 != 30 {
		t.Fatalf("%+v", s)
	}
	if durationSummary(nil, 0) != nil {
		t.Fatal("missing samples reported")
	}
	var ring []failedWLANProbe
	for i := 0; i < 20; i++ {
		ring = appendFailedWLANProbes(ring, "run", time.Time{}, &app.PeerReadAudit{WLANListProbes: []app.WLANListProbe{{State: "complete"}, {State: "failed", DeviceID: "device"}}})
	}
	if len(ring) != 10 || ring[0].State != "failed" {
		t.Fatalf("%+v", ring)
	}
}
