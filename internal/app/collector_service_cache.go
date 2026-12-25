package app

import (
	"context"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/tr064"
)

type serviceCacheKey struct{ Master, Device, Firmware, Model, UDN, Address, Trust, Type, Control, Description string }
type serviceCacheEntry struct {
	Actions []tr064.Action
	At      time.Time
}
type CollectorServiceCache struct {
	revision string
	entries  map[serviceCacheKey]serviceCacheEntry
}

func NewCollectorServiceCache() *CollectorServiceCache { return &CollectorServiceCache{} }
func (c *CollectorServiceCache) scope(revision string) {
	if c == nil {
		return
	}
	if c.revision != revision {
		c.revision = revision
		c.entries = make(map[serviceCacheKey]serviceCacheEntry)
	}
}
func (c *CollectorServiceCache) age(k serviceCacheKey) time.Duration {
	if c == nil {
		return 0
	}
	return time.Since(c.entries[k].At)
}
func (c *CollectorServiceCache) get(k serviceCacheKey) ([]tr064.Action, bool) {
	if c == nil || c.revision == "" || k.Firmware == "" || k.Firmware == "unknown" || k.UDN == "" || k.Description == "" {
		return nil, false
	}
	e, ok := c.entries[k]
	if !ok || time.Since(e.At) < 0 || time.Since(e.At) > 10*time.Minute {
		return nil, false
	}
	return cloneActions(e.Actions), true
}
func (c *CollectorServiceCache) put(k serviceCacheKey, a []tr064.Action) {
	if c == nil || c.revision == "" || k.Firmware == "" || k.Firmware == "unknown" || k.UDN == "" || k.Description == "" || len(a) > 128 {
		return
	}
	// Bounded session memory. No credential, pin, reading or measurement cached.
	size, args := 0, 0
	for _, action := range a {
		size += len(action.Name)
		args += len(action.Arguments)
		if args > 256 {
			return
		}
		for _, arg := range action.Arguments {
			size += len(arg.Name) + len(arg.Direction)
		}
	}
	if size > 8192 {
		return
	}
	if len(c.entries) >= 32 {
		clear(c.entries)
	}
	c.entries[k] = serviceCacheEntry{Actions: cloneActions(a), At: time.Now()}
}
func (c *CollectorServiceCache) reset() {
	if c != nil {
		clear(c.entries)
	}
}
func serviceCacheFrom(ctx context.Context) *CollectorServiceCache {
	o := collectorOptions(ctx)
	o.Cache.scope(o.Revision)
	return o.Cache
}

func cloneActions(a []tr064.Action) []tr064.Action {
	out := append([]tr064.Action(nil), a...)
	for i := range out {
		out[i].Arguments = append(out[i].Arguments[:0:0], a[i].Arguments...)
	}
	return out
}
