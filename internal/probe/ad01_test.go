package probe

import (
	"encoding/binary"
	"net/netip"
	"testing"
)

func TestAD01NativeReplyClassification(t *testing.T) {
	ip := netip.MustParseAddr("10.123.0.2")
	header := make([]byte, 16)
	a := ip.As4()
	copy(header[:4], a[:])
	binary.LittleEndian.PutUint16(header[12:14], AD01PayloadBytes)
	for _, tc := range []struct {
		name    string
		count   uintptr
		api     uint32
		status  uint32
		outcome AD01Outcome
	}{
		{"valid zero RTT", 1, 0, 0, AD01Reply},
		{"timeout API", 0, 11010, 0, AD01TimeoutOutcome},
		{"local error no reply", 0, 11003, 0, AD01TechnicalError},
		{"host unreachable", 1, 0, 11003, AD01ICMPError},
		{"TTL expired", 1, 0, 11013, AD01ICMPError},
		{"timeout status", 1, 0, 11010, AD01TimeoutOutcome},
		{"local resource failure", 1, 0, 11006, AD01TechnicalError},
		{"ambiguous replies", 2, 0, 0, AD01TechnicalError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			binary.LittleEndian.PutUint32(header[4:8], tc.status)
			r := classifyAD01Reply(ip, tc.count, tc.api, header)
			if r.Outcome != tc.outcome || (r.RTTMillis != nil) != (tc.outcome == AD01Reply) {
				t.Fatalf("unexpected result: %+v", r)
			}
		})
	}
	binary.LittleEndian.PutUint32(header[4:8], 0)
	header[3]++
	if r := classifyAD01Reply(ip, 1, 0, header); r.Outcome != AD01TechnicalError || r.RTTMillis != nil {
		t.Fatal("foreign source accepted as valid reply")
	}
	header[3]--
	binary.LittleEndian.PutUint16(header[12:14], 16)
	if r := classifyAD01Reply(ip, 1, 0, header); r.Outcome != AD01TechnicalError {
		t.Fatal("unexpected reply payload length accepted")
	}
}
