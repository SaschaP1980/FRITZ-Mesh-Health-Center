package tr064

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestReconnectDeviceInfoIndependentOfModelAndFirmware(t *testing.T) {
	const service = "urn:dslforum-org:service:DeviceInfo:1"
	for _, tc := range []struct {
		name      string
		described string
		reported  string
		firmware  string
		wantErr   bool
	}{
		{"previous firmware", "FRITZ!Box 5690 Pro", "FRITZ!Box 5690 Pro", "279.08.51", false},
		{"updated master", "FRITZ!Box 5690 Pro", "FRITZ!Box 5690 Pro", "279.08.55", false},
		{"updated repeater", "FRITZ!Repeater 6000", "FRITZ!Repeater 6000", "253.08.55", false},
		{"garage", "FRITZ!Repeater 1200 AX", "FRITZ!Repeater 1200 AX", "268.08.55", false},
		{"keller", "FRITZ!Box 7590", "FRITZ!Box 7590", "154.08.51", false},
		{"future model", "FRITZ!Repeater 9999", "FRITZ!Repeater 9999", "299.09.99", false},
		{"future naming scheme", "FRITZ!Repeater Future", "FRITZ!Repeater Future", "299.09.99", false},
		{"unrecognized firmware text", "FRITZ!Repeater 9999", "FRITZ!Repeater 9999", "future", false},
		{"missing firmware", "FRITZ!Box 7590", "FRITZ!Box 7590", "", false},
		{"presentation variant", "AVM FRITZ!Box 7590 (UI)", "FRITZ!Box 7590", "154.08.51", false},
		{"identity mismatch", "FRITZ!Repeater 1200 AX", "FRITZ!Box 7590", "154.08.51", true},
		{"missing model", "FRITZ!Box 7590", "", "154.08.51", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/deviceinfo.xml":
					if r.Method != "GET" {
						t.Error("description must be read only")
					}
					w.Write([]byte("<scpd><actionList><action><name>GetInfo</name></action></actionList></scpd>"))
				case "/upnp/control/deviceinfo":
					if r.Method != "POST" || r.Header.Get("SOAPAction") != "\""+service+"#GetInfo\"" {
						t.Error("unexpected SOAP action")
					}
					w.Write([]byte(`<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><u:GetInfoResponse xmlns:u="` + service + `"><NewModelName>` + tc.reported + `</NewModelName><NewSoftwareVersion>` + tc.firmware + `</NewSoftwareVersion></u:GetInfoResponse></s:Body></s:Envelope>`))
				default:
					t.Error("unexpected request")
					w.WriteHeader(http.StatusBadRequest)
				}
			}))
			defer srv.Close()
			u, _ := url.Parse(srv.URL)
			c := &Client{base: u, http: srv.Client()}
			d := DeviceDescription{Model: tc.described, UDN: "fixture-udn", Services: []Service{{Type: service, ControlURL: "/upnp/control/deviceinfo", DescriptionURL: "/deviceinfo.xml"}}}
			model, firmware, err := c.ReconnectDeviceInfo(context.Background(), d)
			if tc.wantErr {
				if !errors.Is(err, ErrResponse) {
					t.Fatalf("identity mismatch accepted: %v", err)
				}
				return
			}
			if err != nil || model != tc.reported || firmware != tc.firmware {
				t.Fatalf("DeviceInfo: got %q/%q/%v", model, firmware, err)
			}
		})
	}
}

func TestReconnectDeviceInfoRequiresUniqueServiceAndIdentity(t *testing.T) {
	service := Service{Type: "urn:dslforum-org:service:DeviceInfo:1"}
	c := &Client{}
	for _, d := range []DeviceDescription{
		{Model: "FRITZ!Box 7590", UDN: "fixture-udn"},
		{Model: "FRITZ!Box 7590", Services: []Service{service}},
		{UDN: "fixture-udn", Services: []Service{service}},
		{Model: "FRITZ!Box 7590", UDN: "fixture-udn", Services: []Service{service, service}},
	} {
		if _, _, err := c.ReconnectDeviceInfo(context.Background(), d); !errors.Is(err, ErrResponse) {
			t.Fatalf("missing or ambiguous evidence accepted: %v", err)
		}
	}
}
