package probe

import (
	"context"
	"encoding/binary"
	"net/netip"
	"syscall"
	"time"
	"unsafe"
)

// NativeAD01Echo is a separate, bounded native echo operation. The legacy
// provider's payload, timeout and aggregate outcomes remain untouched.
func NativeAD01Echo(ctx context.Context, ip netip.Addr) AD01Result {
	if ctx.Err() != nil {
		return AD01Result{Outcome: AD01Cancelled}
	}
	if !ip.Is4() || !ip.IsPrivate() || create.Find() != nil || send.Find() != nil || closeICMP.Find() != nil {
		return AD01Result{Outcome: AD01Unavailable}
	}
	h, _, _ := create.Call()
	if h == 0 || h == ^uintptr(0) {
		return AD01Result{Outcome: AD01Unavailable}
	}
	defer closeICMP.Call(h)
	timeout := AD01Timeout
	if deadline, ok := ctx.Deadline(); ok && time.Until(deadline) < timeout {
		timeout = time.Until(deadline)
	}
	if ctx.Err() != nil || timeout < time.Millisecond {
		return AD01Result{Outcome: AD01Cancelled}
	}
	a := ip.As4()
	payload := [AD01PayloadBytes]byte{}
	var reply [1024]byte
	n, _, err := send.Call(h, uintptr(binary.LittleEndian.Uint32(a[:])), uintptr(unsafe.Pointer(&payload[0])), uintptr(len(payload)), 0, uintptr(unsafe.Pointer(&reply[0])), uintptr(len(reply)), uintptr(timeout.Milliseconds()))
	if ctx.Err() != nil {
		return AD01Result{Outcome: AD01Cancelled}
	}
	var status uint32
	if errno, ok := err.(syscall.Errno); ok && n == 0 {
		status = uint32(errno)
	}
	return classifyAD01Reply(ip, n, status, reply[:])
}
