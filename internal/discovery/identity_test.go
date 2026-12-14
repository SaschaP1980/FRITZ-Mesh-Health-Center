package discovery

import (
	"strings"
	"testing"
	"time"
)

func TestIdentityEvidenceStableAcrossAddressNameAndOrder(t *testing.T) {
	key := make([]byte, 32)
	first := `{"schema_version":"9.5","nodes":[{"uid":"m","mesh_role":"master","device_model":"FRITZ!Box 5690 Pro","device_mac_address":"02:00:00:00:00:01"},{"uid":"a","mesh_role":"slave","device_model":"FRITZ!Repeater 6000","device_mac_address":"02:00:00:00:00:02","device_friendly_name":"Fixture A","device_name":"technical-a","ip_addresses":[{"value":"10.123.0.2"}]},{"uid":"b","mesh_role":"slave","device_model":"FRITZ!Repeater 6000","device_mac_address":"02:00:00:00:00:03","device_name":"Fixture B"}]}`
	second := `{"schema_version":"9.5","nodes":[{"uid":"b","mesh_role":"slave","device_model":"FRITZ!Repeater 6000","device_mac_address":"02:00:00:00:00:03","device_name":"Fixture B"},{"uid":"new-uid","mesh_role":"slave","device_model":"FRITZ!Repeater 6000","device_mac_address":"02:00:00:00:00:02","device_friendly_name":"Fixture Renamed","ip_addresses":[{"value":"10.123.0.9"}]},{"uid":"m","mesh_role":"master","device_model":"FRITZ!Box 5690 Pro","device_mac_address":"02:00:00:00:00:01"}]}`
	for i, raw := range []string{first, second} {
		m, err := ParseMesh([]byte(raw), key, time.Now())
		if err != nil || len(m.Identities) != 3 {
			t.Fatalf("iteration %d: missing identity evidence: %v", i, err)
		}
		byID := map[string]DeviceIdentity{}
		for _, d := range m.Identities {
			byID[d.ID] = d
		}
		a := byID[Pseudonym(key, "mac", "02:00:00:00:00:02")]
		b := byID[Pseudonym(key, "mac", "02:00:00:00:00:03")]
		want := []string{"Fixture A", "Fixture Renamed"}[i]
		if a.ID == "" || b.ID == "" || a.ID == b.ID || a.Name != want || a.NameSource != "device_friendly_name" || b.Name != "Fixture B" || b.NameSource != "device_name" {
			t.Fatalf("incorrect identity or source: %+v %+v", a, b)
		}
		if strings.Contains(string(m.LocalEvidence), "Fixture") || strings.Contains(string(m.LocalEvidence), "technical-a") {
			t.Fatal("name leaked into existing private projection")
		}
	}
}

func TestIdentityEvidenceRejectsAmbiguousOrUnstableMAC(t *testing.T) {
	raw := `{"schema_version":"9.5","nodes":[{"uid":"m","mesh_role":"master","device_model":"FRITZ!Box 5690 Pro","device_mac_address":"02:00:00:00:00:01","device_name":123},{"uid":"a","mesh_role":"slave","device_model":"FRITZ!Repeater 6000","device_name":"UID only"},{"uid":"b","mesh_role":"slave","device_model":"FRITZ!Repeater 6000","device_mac_address":"00:00:00:00:00:00"},{"uid":"c","mesh_role":"slave","device_model":"FRITZ!Repeater 6000","device_mac_address":"02:00:00:00:00:03"},{"uid":"other","device_mac_address":"02:00:00:00:00:03","device_name":"unrelated client"}]}`
	m, err := ParseMesh([]byte(raw), make([]byte, 32), time.Now())
	if err != nil || len(m.Devices) != 4 || len(m.Identities) != 1 || m.Identities[0].Name != "" {
		t.Fatalf("unsafe alias evidence accepted or telemetry changed: %v %+v", err, m.Identities)
	}
	for _, s := range []string{"", " leading", "line\nbreak", "a\u200bb", strings.Repeat("x", 101), "\ufffd"} {
		if ValidAliasName(s) {
			t.Fatalf("invalid display name accepted: %q", s)
		}
	}
	if !ValidAliasName("Fixture Büro") {
		t.Fatal("valid Unicode name rejected")
	}
}
