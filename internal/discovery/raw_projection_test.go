package discovery

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestRawProjectionMatchesLegacy(t *testing.T) {
	for _, raw := range []string{
		`{"uid":"n1","type":"WLAN","current_channel":36,"node_links":[]}`,
		`{"UID":"first","uid":"last","current_channel":null}`,
		`{"uid":"invalid","uid":"last","opmode":"two words","node_links":[{"uid":"a","cur_data_rate_rx":1234}]}`,
		`{"uid":"x","is_upstream":"true"}`,
		`{"uid":"x","ignored<key":"<>&"}`,
		`null`,
	} {
		var m rawObject
		if err := json.Unmarshal([]byte(raw), &m); err != nil {
			t.Fatal(err)
		}
		var want, got meshInterface
		a := decodeRawProjectionLegacy(m, &want)
		b := decodeRawProjection(m, &got)
		if (a == nil) != (b == nil) || !reflect.DeepEqual(got, want) {
			t.Fatalf("projection differs for %s: %+v %+v", raw, got, want)
		}
	}
}

func BenchmarkRawProjection(b *testing.B) {
	var m rawObject
	if err := json.Unmarshal([]byte(`{"uid":"n1","type":"WLAN","current_channel":36,"node_links":[{"uid":"x","cur_data_rate_rx":12345}],"radio_id":[1]}`), &m); err != nil {
		b.Fatal(err)
	}
	for name, fn := range map[string]func(rawObject, any) error{"legacy": decodeRawProjectionLegacy, "candidate": decodeRawProjection} {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				var v meshInterface
				_ = fn(m, &v)
			}
		})
	}
}
