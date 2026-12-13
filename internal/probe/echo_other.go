//go:build !windows && !linux

package probe

import (
	"context"
	"net/netip"
)

// NativeEcho is intentionally unavailable on unsupported platforms.
func NativeEcho(context.Context, netip.Addr) (float64, Outcome) { return 0, Unavailable }
