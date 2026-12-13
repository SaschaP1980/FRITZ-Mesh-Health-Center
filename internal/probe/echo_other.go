//go:build !windows

package probe

import (
	"context"
	"net/netip"
)

// NativeEcho is intentionally unavailable outside the first target platform.
// Tests use an injected echo; Linux support is not claimed in v0.1.0.
func NativeEcho(context.Context, netip.Addr) (float64, Outcome) { return 0, Unavailable }
