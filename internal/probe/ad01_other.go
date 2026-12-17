//go:build !windows

package probe

import (
	"context"
	"net/netip"
)

// No shell fallback: an unqualified platform cannot provide AD01 evidence.
func NativeAD01Echo(context.Context, netip.Addr) AD01Result {
	return AD01Result{Outcome: AD01Unavailable}
}
