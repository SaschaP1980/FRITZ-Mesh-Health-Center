package app

import (
	"os"
	"strings"
	"testing"
)

func TestReconnectNoCrossComponentDHCPGate(t *testing.T) {
	raw, err := os.ReadFile("reconnect.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"roleAgreement()", "MatchesDHCP(", "ReconnectDHCPRole(", "DHCPRoleCandidate("} {
		if strings.Contains(string(raw), forbidden) {
			t.Errorf("reconnect still depends on cross-component DHCP gate: %s", forbidden)
		}
	}
}

func TestReconnectDoesNotRequireSOAPAssociationCoverage(t *testing.T) {
	raw, err := os.ReadFile("reconnect.go")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), ".ReconnectAssociationCoverage(") {
		t.Fatal("reconnect still depends on redundant SOAP association lists")
	}
}
