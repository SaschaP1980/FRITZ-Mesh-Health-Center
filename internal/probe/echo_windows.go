package probe

import (
	"context"
	"encoding/binary"
	"net/netip"
	"syscall"
	"unsafe"
)

var iphlp = syscall.NewLazyDLL("iphlpapi.dll")
var create = iphlp.NewProc("IcmpCreateFile")
var send = iphlp.NewProc("IcmpSendEcho")
var closeICMP = iphlp.NewProc("IcmpCloseHandle")

// NativeEcho performs one small IPv4 ICMP echo; no shell, no elevation request.
func NativeEcho(ctx context.Context, ip netip.Addr) (float64, Outcome) {
	if ctx.Err() != nil || !ip.Is4() || !ip.IsPrivate() {
		return 0, Unavailable
	}
	if create.Find() != nil || send.Find() != nil || closeICMP.Find() != nil {
		return 0, Unavailable
	}
	h, _, _ := create.Call()
	if h == 0 || h == ^uintptr(0) {
		return 0, Unavailable
	}
	defer closeICMP.Call(h)
	a := ip.As4()
	addr := binary.LittleEndian.Uint32(a[:])
	payload := [PayloadBytes]byte{}
	var reply [1024]byte
	n, _, err := send.Call(h, uintptr(addr), uintptr(unsafe.Pointer(&payload[0])), uintptr(len(payload)), 0, uintptr(unsafe.Pointer(&reply[0])), uintptr(len(reply)), TimeoutMilliseconds)
	if n == 0 {
		if err == syscall.Errno(11010) {
			return 0, Timeout
		}
		return 0, ProbeError
	}
	status := binary.LittleEndian.Uint32(reply[4:8])
	switch status {
	case 0:
		return float64(binary.LittleEndian.Uint32(reply[8:12])), Reply
	case 11010:
		return 0, Timeout
	default:
		return 0, ProbeError
	}
}
