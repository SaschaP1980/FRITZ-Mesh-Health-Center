package probe

import (
	"context"
	"net/netip"
	"testing"
	"time"
)

func TestProbeUnavailable(t *testing.T) {
	m := Measure(context.Background(), "dev", netip.MustParseAddr("10.0.0.2"), func(context.Context, netip.Addr) (float64, Outcome) { return 0, Unavailable }, 10, time.Second)
	if m.Status != "inaccessible" || m.Sent != 0 || m.LossPercent != nil {
		t.Fatalf("%+v", m)
	}
}
func TestProbeMissingNotZero(t *testing.T) {
	m := Measure(context.Background(), "dev", netip.MustParseAddr("10.0.0.2"), func(context.Context, netip.Addr) (float64, Outcome) { return 0, Timeout }, 1, time.Second)
	if m.Sent != 1 || m.Received != 0 || m.LossPercent == nil || *m.LossPercent != 100 || m.MeanRTT != nil {
		t.Fatalf("%+v", m)
	}
}
