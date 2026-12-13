package webui

import (
	"strings"
	"testing"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/model"
)

func observationFixture(p managedProfile) model.Report {
	r := model.Report{RunKind: "discovery", RunID: strings.Repeat("a", 32), CompletionStatus: "complete", EndedAt: time.Now().UTC(), TargetScope: model.TargetScope{MeshSnapshotAvailable: true}}
	for i := range p.Devices {
		id := "dev-" + strings.Repeat(string(rune('a'+i)), 24)
		d := model.Device{ID: id, Model: "FRITZ!Repeater 6000", Firmware: "8.51", Role: "slave", ParentID: "dev-" + strings.Repeat("a", 24), Uplink: "WLAN", ParentEvidence: "inferred_unique_shortest_path", Reachability: model.VerifiedRead, AuthPreflight: &model.AuthDiagnostic{Outcome: "digest_read_verified"}}
		if i == 0 {
			d.Model, d.Role, d.ParentID, d.Uplink, d.ParentEvidence = "FRITZ!Box 5690 Pro", "master", "", "unknown", "mesh_master"
		}
		r.Devices = append(r.Devices, d)
		r.TargetAttempts = append(r.TargetAttempts, model.TargetAttempt{Index: i + 1, DeviceID: id, CandidateID: id, IdentityEvidence: "direct_model_and_address", TR064Status: model.VerifiedRead})
	}
	return r
}

func TestManagedHistoricalTopology(t *testing.T) {
	p, err := adoptLegacy(legacyFixture())
	if err != nil {
		t.Fatal(err)
	}
	r := observationFixture(p)
	next, ok := observeManaged(p, r)
	if !ok || next.Revision != p.Revision || next.Devices[1].Last == nil || next.Devices[1].Last.ParentID != p.Devices[0].ID || next.Devices[1].Last.RunID != r.RunID || p.Devices[1].Last != nil {
		t.Fatal("historical topology not correctly correlated")
	}
	for _, change := range []func(*model.Report){
		func(r *model.Report) { r.CompletionStatus = "partial" },
		func(r *model.Report) { r.Devices[1].AuthPreflight.Outcome = "read_without_challenge" },
		func(r *model.Report) { r.TargetAttempts[1].IdentityEvidence = "snapshot_address_only" },
		func(r *model.Report) { r.TargetAttempts[1].Index = 1 },
		func(r *model.Report) { r.TargetAttempts = r.TargetAttempts[:1] },
	} {
		bad := observationFixture(p)
		change(&bad)
		if _, ok := observeManaged(next, bad); ok {
			t.Fatal("unverified topology accepted")
		}
	}
	edit := editFixture(next)
	edit.Devices[0].Fingerprint, edit.Devices[0].Trust = strings.Repeat("c", 64), true
	changed, err := applyManagedEdit(next, edit)
	if err != nil || changed.Devices[0].Last != nil || changed.Devices[1].Last == nil || changed.Devices[1].Last.ParentID != "" || changed.Devices[1].Last.ParentEvidence != "unknown" || next.Devices[1].Last.ParentID == "" {
		t.Fatal("historical trust invalidation not isolated")
	}
	s := testProfile(t)
	if err := saveManaged(s, next); err != nil {
		t.Fatal(err)
	}
	got, err := loadManaged(s)
	if err != nil || got.Devices[1].Last == nil || got.Devices[1].Last.ParentID != next.Devices[1].Last.ParentID || got.Devices[1].Last.RunID != r.RunID {
		t.Fatal("historical topology did not survive reload")
	}
}
