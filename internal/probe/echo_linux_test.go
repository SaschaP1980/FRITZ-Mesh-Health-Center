package probe

import (
	"context"
	"net/netip"
	"testing"
)

func TestLinuxPingOutcomeContract(t *testing.T) {
	for _, tc := range []struct {
		name string
		text string
		code int
		want Outcome
		rtt  float64
	}{
		{"iputils", "64 bytes: time=0.123 ms\n1 packets transmitted, 1 received, 0% packet loss", 0, Reply, 0.123},
		{"busybox", "64 bytes: time=4.2 ms\n1 packets transmitted, 1 packets received, 0% packet loss", 0, Reply, 4.2},
		{"loss", "1 packets transmitted, 0 received, 100% packet loss", 1, Timeout, 0},
		{"busybox loss", "1 packets transmitted, 0 packets received, 100% packet loss", 1, Timeout, 0},
		{"permission", "ping: socket: Operation not permitted", 2, Unavailable, 0},
		{"bad flag", "ping: invalid option", 1, Unavailable, 0},
		{"unreachable", "Destination Host Unreachable\n1 packets transmitted, 0 received, +1 errors", 1, ProbeError, 0},
		{"not numeric", "time<1 ms\n1 packets transmitted, 1 received", 0, ProbeError, 0},
		{"missing statistics", "time=1 ms", 0, ProbeError, 0},
		{"wrong exit", "1 packets transmitted, 0 received", 2, ProbeError, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rtt, got := classifyLinuxPing(tc.text, tc.code)
			if got != tc.want || rtt != tc.rtt {
				t.Fatalf("outcome %v, RTT %v", got, rtt)
			}
		})
	}
}

func TestLinuxEchoRejectsUnsafeTargets(t *testing.T) {
	for _, raw := range []string{"127.0.0.1", "8.8.8.8", "::1"} {
		if _, result := NativeProvider().Echo(context.Background(), netip.MustParseAddr(raw)); result != Unavailable {
			t.Fatal("unsafe target accepted")
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, result := NativeProvider().Echo(ctx, netip.MustParseAddr("10.123.0.1")); result != Unavailable {
		t.Fatal("cancelled call accepted")
	}
}
