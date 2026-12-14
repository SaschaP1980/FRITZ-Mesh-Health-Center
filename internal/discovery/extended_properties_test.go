package discovery

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestExtendedStreamTableDiagnostics(t *testing.T) {
	for _, tc := range []struct {
		raw, shape string
		expected   int
	}{
		{"", "missing", 0},
		{"null", "null", 0},
		{"[]", "empty_table", 0},
		{`[["80 MHz",4],["160 MHz",0]]`, "table_contains_zero_count", 2},
		{`[["80 MHz",4],["80 MHz",2]]`, "duplicate_width", 0},
		{`[["80 MHz",4],["invalid",2]]`, "invalid_width", 0},
		{`[["80 MHz","4"]]`, "invalid_count", 0},
		{`[["80 MHz",4,1]]`, "invalid_pair", 0},
		{`[["80 MHz",4]]`, "valid_table", 1},
	} {
		r := NewExtendedReport()
		r.captureStreamProfile(ExtendedField{DeviceID: "test", Scope: "interface", ScopeID: "iface", Source: "mesh_json"}, "tx", json.RawMessage(tc.raw))
		if len(r.Fields) != tc.expected+1 {
			t.Fatalf("%s: wrong field count %d", tc.shape, len(r.Fields))
		}
		f := r.Fields[len(r.Fields)-1]
		if f.Field != "supported_streams_shape" || f.Value != tc.shape || f.Source != "mesh_json_shape" {
			t.Fatalf("shape mismatch: %+v", f)
		}
		for _, f := range r.Fields[:len(r.Fields)-1] {
			if f.Field == "supported_streams_at_160_MHz" && (f.State != "unknown" || f.Value != "") {
				t.Fatal("zero count incorrectly reported")
			}
			if f.Field == "supported_streams_at_80_MHz" && (f.Value != "4" || f.Limit != "supported_not_active") {
				t.Fatal("positive capability lost")
			}
		}
	}
}

func TestExtendedCandidateShapesNeverExposeValues(t *testing.T) {
	raw := strings.Replace(extendedFixture, `"supported_streams_tx":[["80 MHz",2]]`, `"supported_streams_tx":[["80 MHz",2]],"active_streams_tx":4,"stbc":"PRIVATEVALUE","private_key":"PRIVATEKEY","tx_retries":{"token":"PRIVATETOKEN"},"11k_friendly":false,"client_position":"too_far"`, 1)
	raw = strings.Replace(raw, `"rx_rcpi":255`, `"rx_rcpi":255,"retransmissions":12,"cur_availability_rx":255,"cur_availability_tx":98`, 1)
	r := captureExtendedFixture(t, raw, "10.123.0.1")
	find := func(name string) ExtendedField {
		for _, f := range r.Fields {
			if f.Field == name {
				return f
			}
		}
		t.Fatalf("missing field %s", name)
		return ExtendedField{}
	}
	for name, limit := range map[string]string{
		"interface.active_streams_tx": "present_number_semantics_unverified",
		"interface.stbc":              "present_string_semantics_unverified",
		"interface.tx_retries":        "present_object_semantics_unverified",
		"link.retransmissions":        "present_number_semantics_unverified",
	} {
		f := find(name)
		if f.State != "not_tested" || f.Value != "" || f.Limit != limit {
			t.Fatalf("candidate promoted: %+v", f)
		}
	}
	if find("11k_friendly").Value != "false" || find("client_position").Value != "too_far" || find("cur_availability_rx").State != "unknown" || find("cur_availability_tx").Value != "98" {
		t.Fatal("documented context missing or sentinel exposed")
	}
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"PRIVATEVALUE", "PRIVATEKEY", "PRIVATETOKEN", "private_key"} {
		if strings.Contains(string(b), secret) {
			t.Fatal("arbitrary key or value exposed")
		}
	}
}

func TestExtendedPeerPropertiesAuthenticatedAndBounded(t *testing.T) {
	at := time.Now().UTC()
	p := ExtendedPeer{DeviceID: "test", PeerID: "peer", LinkID: "link", Band: "5 GHz"}
	for _, tc := range []struct{ auth, speed, signal, width, wantSpeed, wantSignal, wantWidth string }{
		{"1", "432", "75", "80", "432", "75", "80"},
		{"true", "65536", "256", "0", "", "", ""},
		{"0", "432", "75", "80", "", "", ""},
		{"1", "0", "0", "80", "", "", "80"},
		{"1", "PRIVATE", "-74", "80", "", "", "80"},
	} {
		r := NewExtendedReport()
		r.ObservePeerProperties(p, map[string]string{
			"NewAssociatedDeviceAuthState": tc.auth,
			"NewX_AVM-DE_Speed":            tc.speed,
			"NewX_AVM-DE_SignalStrength":   tc.signal,
			"NewX_AVM-DE_ChannelWidth":     tc.width,
			"NewAssociatedDeviceIPAddress": "PRIVATE_IP",
		}, at, 12*time.Millisecond)
		if len(r.Fields) != 3 {
			t.Fatal("unexpected peer fields")
		}
		want := map[string]string{"peer_speed_raw": tc.wantSpeed, "peer_signal_strength_raw": tc.wantSignal, "peer_channel_width": tc.wantWidth}
		for _, f := range r.Fields {
			if f.Value != want[f.Field] || f.Scope != "peer" || f.PeerID != p.PeerID || f.DurationMS != 12 || (f.Field != "peer_channel_width" && f.Unit != "") {
				t.Fatalf("bad scoped peer result: %+v", f)
			}
			if f.Value == "" && f.State != "unknown" {
				t.Fatal("empty result promoted")
			}
		}
		b, _ := json.Marshal(r)
		if strings.Contains(string(b), "PRIVATE") {
			t.Fatal("private raw response leaked")
		}
	}
}

func TestExtendedWLANServicePropertiesAreNotPeerProperties(t *testing.T) {
	r := NewExtendedReport()
	r.ObserveWLANService("test", "service", map[string]string{
		"NewStandard":               "ax",
		"NewX_AVM-DE_FrequencyBand": "5000",
		"NewStatus":                 "Up",
		"NewBeaconType":             "PRIVATE",
		"NewSSID":                   "PRIVATE_SSID",
	}, time.Now().UTC(), time.Millisecond)
	if len(r.Fields) != 4 {
		t.Fatal("service fields missing")
	}
	for _, f := range r.Fields {
		if f.Scope != "service" || f.PeerID != "" || f.DurationMS != 1 || (f.Field == "ap_beacon_type" && (f.State != "unknown" || f.Value != "")) {
			t.Fatalf("wrong scope or unsafe value: %+v", f)
		}
	}
	b, _ := json.Marshal(r)
	if strings.Contains(string(b), "PRIVATE") {
		t.Fatal("raw service response leaked")
	}
}
