package tr064

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWebChallengeV2(t *testing.T) {
	got, err := webChallengeResponse(context.Background(), "2$2$01020304$3$05060708", "fixture-password")
	if err != nil || got != "05060708$880d694ae4343160355bf721bef7652f6c8c964464bfdbe2574d981d4438910a" {
		t.Fatalf("v2 challenge vector mismatch: %v", err)
	}
	for _, challenge := range []string{"legacy", "2$0$01$1$02", "2$1$zz$1$02", "2$2000001$01$1$02", "2$1$01$1$"} {
		if _, err := webChallengeResponse(context.Background(), challenge, "fixture"); err == nil {
			t.Fatal("invalid challenge accepted")
		}
	}
}

func TestWebSessionSharesPinnedTransport(t *testing.T) {
	const sid = "0123456789abcdef"
	var challenge, login, lists, logout, unexpected int
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == webSessionPath && r.Method == http.MethodGet:
			challenge++
			w.Write([]byte("<SessionInfo><SID>0000000000000000</SID><Challenge>2$2$01020304$3$05060708</Challenge><BlockTime>0</BlockTime></SessionInfo>"))
		case r.URL.Path == webSessionPath && r.Method == http.MethodPost:
			if r.ParseForm() != nil {
				t.Error("invalid form")
			}
			if r.Form.Get("logout") == "1" {
				logout++
				if r.Form.Get("sid") != sid {
					t.Error("wrong logout SID")
				}
				w.Write([]byte("<SessionInfo><SID>0000000000000000</SID></SessionInfo>"))
				return
			}
			login++
			if r.Form.Get("username") != "fixture-user" || !strings.HasPrefix(r.Form.Get("response"), "05060708$") {
				t.Error("wrong v2 login")
			}
			w.Write([]byte("<SessionInfo><SID>" + sid + "</SID></SessionInfo>"))
		case (r.URL.Path == "/api/v0/generic/wlan/wlanlist" || r.URL.Path == "/api/v0/generic/landevice") && r.Method == http.MethodGet:
			lists++
			if r.Header.Get("Authorization") != "AVM-SID "+sid {
				t.Error("missing session")
			}
			w.Write([]byte("{}"))
		default:
			unexpected++
			w.WriteHeader(400)
		}
	}))
	defer srv.Close()
	sum := sha256.Sum256(srv.Certificate().Raw)
	ctx := context.Background()
	fixture := func(pin string) *Client {
		t.Helper()
		approved, err := New(ctx, "https://10.123.0.1:49443", Credentials{"fixture-user", "fixture-password"}, pin)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(approved.Close)
		c, err := webClient(approved)
		if err != nil {
			t.Fatal(err)
		}
		if c.Address() != approved.Address() || c.base.Port() != "443" || c.fingerprint != pin || c.http.Transport == approved.http.Transport {
			t.Fatal("Web origin or trust not scoped")
		}
		c.http.Transport.(*http.Transport).DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, srv.Listener.Addr().String())
		}
		return c
	}
	if _, err := openWebSession(ctx, fixture(strings.Repeat("0", 64))); !errors.Is(err, ErrPinMismatch) {
		t.Fatalf("different leaf did not fail closed: %v", err)
	}
	if challenge != 0 || login != 0 {
		t.Fatal("HTTP reached untrusted peer")
	}
	s, err := openWebSession(ctx, fixture(hex.EncodeToString(sum[:])))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ReadWLANStations(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ReadLANDevices(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := s.request(ctx, "delete", nil); !errors.Is(err, ErrDenied) {
		t.Fatal("generic write was available")
	}
	if err := s.Close(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ReadWLANStations(ctx); err == nil {
		t.Fatal("closed SID reused")
	}
	if challenge != 1 || login != 1 || lists != 2 || logout != 1 || unexpected != 0 {
		t.Fatal("unexpected Web request count")
	}
}
