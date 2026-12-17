package probe

import (
	"context"
	"encoding/binary"
	"net/netip"
	"time"
)

const (
	AD01PayloadBytes = 32
	AD01Timeout      = time.Second
)

type AD01Outcome string

const (
	AD01Reply          AD01Outcome = "echo_reply"
	AD01TimeoutOutcome AD01Outcome = "timeout"
	AD01ICMPError      AD01Outcome = "icmp_error"
	AD01TechnicalError AD01Outcome = "technical_error"
	AD01Unavailable    AD01Outcome = "unavailable"
	AD01Cancelled      AD01Outcome = "cancelled"
)

type AD01Result struct {
	Outcome   AD01Outcome `json:"outcome"`
	RTTMillis *uint32     `json:"rtt_ms,omitempty"`
	Status    uint32      `json:"native_status,omitempty"`
}

type AD01Echo func(context.Context, netip.Addr) AD01Result

// Windows IP_STATUS values from the documented ICMP_ECHO_REPLY header.
// Only a single successful reply from the requested address is an echo.
// An API failure without a reply is not evidence of a remote ICMP packet.
func classifyAD01Reply(ip netip.Addr, count uintptr, apiStatus uint32, header []byte) AD01Result {
	if count == 0 {
		if apiStatus == 11010 {
			return AD01Result{Outcome: AD01TimeoutOutcome, Status: apiStatus}
		}
		return AD01Result{Outcome: AD01TechnicalError, Status: apiStatus}
	}
	if count != 1 || len(header) < 16 || !ip.Is4() {
		return AD01Result{Outcome: AD01TechnicalError}
	}
	status := binary.LittleEndian.Uint32(header[4:8])
	switch status {
	case 0:
		if netip.AddrFrom4([4]byte(header[:4])) != ip || binary.LittleEndian.Uint16(header[12:14]) != AD01PayloadBytes {
			return AD01Result{Outcome: AD01TechnicalError}
		}
		rtt := binary.LittleEndian.Uint32(header[8:12])
		if rtt > uint32(AD01Timeout.Milliseconds()) {
			return AD01Result{Outcome: AD01TechnicalError}
		}
		return AD01Result{Outcome: AD01Reply, RTTMillis: &rtt}
	case 11010:
		return AD01Result{Outcome: AD01TimeoutOutcome, Status: status}
	case 11002, 11003, 11004, 11005, 11009, 11013, 11014, 11015, 11016:
		return AD01Result{Outcome: AD01ICMPError, Status: status}
	default:
		return AD01Result{Outcome: AD01TechnicalError, Status: status}
	}
}
