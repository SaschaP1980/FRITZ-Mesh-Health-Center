package report

import (
	"strings"
	"testing"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/model"
)

func TestThroughputReportVocabulary(t *testing.T) {
	secret := "secret-password 10.1.2.3"
	n := 42.0
	delta := uint64(99)
	r := model.Report{RunKind: "throughput_test", Throughput: &model.ThroughputResult{Outcome: secret, ReceiverEvidence: secret, BytesWritten: 1 << 30, SenderKbitS: &n, ReceiverDeltaBytes: &delta, ReceiverAggregateKbitS: &n}}
	j, err := JSON(r)
	if err != nil || strings.Contains(string(j), secret) || strings.Contains(string(Markdown(r)), secret) {
		t.Fatal("arbitrary throughput string leaked")
	}
	x := Sanitize(r).Throughput
	if x == nil || x.BytesWritten != 0 || x.SenderKbitS != nil || x.ReceiverDeltaBytes != nil || x.ReceiverAggregateKbitS != nil {
		t.Fatal("invalid throughput values accepted")
	}
	r.CompletionStatus = "complete"
	if Sanitize(r).CompletionStatus != "partial" {
		t.Fatal("invalid throughput evidence reported complete")
	}
	r.RunKind = "discovery"
	if Sanitize(r).Throughput != nil {
		t.Fatal("throughput evidence leaked into discovery")
	}
}
