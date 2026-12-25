package app

import (
	"context"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/tr064"
	"sync/atomic"
	"testing"
	"time"
)

type parallelFixtureReader struct {
	entered chan struct{}
	release chan struct{}
	active  *atomic.Int32
}

func (r parallelFixtureReader) ReadWLANDeviceList(ctx context.Context, _ tr064.Service) ([]byte, int, error) {
	r.active.Add(1)
	defer r.active.Add(-1)
	r.entered <- struct{}{}
	select {
	case <-r.release:
		return nil, 2, tr064.ErrDenied
	case <-ctx.Done():
		return nil, 1, ctx.Err()
	}
}
func TestParallelListWorkersJoin(t *testing.T) {
	entered := make(chan struct{}, 2)
	release := make(chan struct{})
	var active atomic.Int32
	r := parallelFixtureReader{entered, release, &active}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	result := make(chan listReadResult, 2)
	go func() { result <- readParallelList(ctx, wlanListTarget{reader: r}, time.Second, cancel) }()
	go func() { result <- readParallelList(ctx, wlanListTarget{reader: r}, time.Second, cancel) }()
	for i := 0; i < 2; i++ {
		select {
		case <-entered:
		case <-time.After(time.Second):
			t.Fatal("no overlap")
		}
	}
	if active.Load() != 2 {
		t.Fatal("workers did not overlap")
	}
	close(release)
	<-result
	<-result
	if active.Load() != 0 {
		t.Fatal("worker leak")
	}
}
func TestServiceCacheRevisionAndFirmware(t *testing.T) {
	c := NewCollectorServiceCache()
	c.scope("a")
	k := serviceCacheKey{Master: "m", Device: "d", Firmware: "8.0", UDN: "u", Description: "/test"}
	c.put(k, []tr064.Action{{Name: "GetInfo"}})
	if _, ok := c.get(k); !ok {
		t.Fatal("cache missing")
	}
	k.Firmware = "8.1"
	if _, ok := c.get(k); ok {
		t.Fatal("cross firmware hit")
	}
	k.Firmware = "8.0"
	c.scope("b")
	if _, ok := c.get(k); ok {
		t.Fatal("cross revision hit")
	}
}
