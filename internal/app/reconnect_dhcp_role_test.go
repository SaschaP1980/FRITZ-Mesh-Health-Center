package app

import "testing"

func TestReconnectDHCPRoleGate(t *testing.T) {
	for _, tc := range []struct {
		name                              string
		agreement, candidate, master, ap bool
		want                              bool
		masterCalls, apCalls              int
	}{
		{"existing_agreement", true, false, false, false, true, 0, 0},
		{"not_candidate", false, false, true, true, false, 0, 0},
		{"qualified_roles", false, true, true, true, true, 1, 1},
		{"master_failed", false, true, false, true, false, 1, 0},
		{"ap_failed", false, true, true, false, false, 1, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, a := 0, 0
			got := reconnectDHCPRoleGate(tc.agreement, tc.candidate, func() bool {
				m++
				return tc.master
			}, func() bool {
				a++
				return tc.ap
			})
			if got != tc.want || m != tc.masterCalls || a != tc.apCalls {
				t.Fatalf("qualified=%v calls=%d/%d, want %v %d/%d", got, m, a, tc.want, tc.masterCalls, tc.apCalls)
			}
		})
	}
}
