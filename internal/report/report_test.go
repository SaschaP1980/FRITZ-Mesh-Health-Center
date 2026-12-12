package report

import (
	"bytes"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/model"
	"testing"
)

func TestShareableReportRejectsArbitraryStrings(t *testing.T) {
	secret := "password-test 10.1.2.3 AA:BB:CC:DD:EE:FF sid=secret"
	r := model.Report{RunID: secret, ToolVersion: secret, SourceCommit: secret, CompletionStatus: secret, Limitations: []string{secret}, TargetScope: model.TargetScope{Authorization: secret}, Devices: []model.Device{{ID: secret, Model: secret, Firmware: secret, ParentID: secret, Uplink: secret, Role: secret, ParentEvidence: secret, Capabilities: []model.Capability{{Service: secret, Action: secret, Field: secret, Source: secret, Text: &secret, ErrorClass: secret, Instance: secret, EvidenceRef: secret, Limits: secret, Unit: secret, Direction: secret, PeerID: secret, LinkMedium: secret, Interface: &model.InterfaceContext{ID: "dev-0123456789abcdef01234567", RadioIDs: []string{secret}, Mode: secret, Band: secret, ChannelContext: secret}, Status: model.VerifiedRead}}}}}
	for _, b := range [][]byte{Markdown(r), mustJSON(t, r)} {
		for _, needle := range []string{"password-test", "10.1.2.3", "AA:BB:CC", "sid=secret"} {
			if bytes.Contains(b, []byte(needle)) {
				t.Fatal("secret leaked")
			}
		}
	}
}
func mustJSON(t *testing.T, r model.Report) []byte {
	t.Helper()
	b, e := JSON(r)
	if e != nil {
		t.Fatal(e)
	}
	return b
}
