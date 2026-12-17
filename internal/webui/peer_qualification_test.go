package webui

import "testing"

func TestManagedPeerQualificationIsExplicitAndSeparate(t *testing.T) {
	p, err := adoptLegacy(legacyFixture())
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := managedConfig(p, managedRun{Confirmed: true, Revision: p.Revision, Kind: "peer_qualification"})
	if err != nil || !cfg.PeerQualification || !cfg.MeshOnly || cfg.CollectPeers || cfg.CollectClients || cfg.Probe || len(cfg.Targets) != 1 {
		t.Fatalf("unexpected qualification config: %v", err)
	}
	for _, req := range []managedRun{
		{Revision: p.Revision, Kind: "peer_qualification"},
		{Confirmed: true, Revision: "stale", Kind: "peer_qualification"},
		{Confirmed: true, Revision: p.Revision, Kind: "peer_qualification", DeviceID: p.Devices[0].ID},
		{Confirmed: true, Revision: p.Revision, Kind: "peer_qualification", ThroughputConfirmed: true},
	} {
		if _, err := managedConfig(p, req); err == nil {
			t.Fatal("unsafe qualification request accepted")
		}
	}
}
