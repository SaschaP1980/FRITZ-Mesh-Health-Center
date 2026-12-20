package webui

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHTTPNetworkBoundary(t *testing.T) {
	tests := []struct {
		name, destination, source, host string
		localOnly                       bool
		want                            string
	}{
		{"loopback", "127.0.0.1:8080", "127.0.0.1:1234", "127.0.0.1:8080", true, ""},
		{"localhost", "127.0.0.1:8080", "127.0.0.1:1234", "localhost:8080", true, ""},
		{"foreign-host", "127.0.0.1:8080", "127.0.0.1:1234", "example.test:8080", false, "HOST_NOT_ALLOWED"},
		{"public-source", "127.0.0.1:8080", "203.0.113.1:1234", "127.0.0.1:8080", false, "NETWORK_NOT_ALLOWED"},
		{"public-destination", "203.0.113.2:8080", "192.168.10.1:1234", "203.0.113.2:8080", false, "NETWORK_NOT_ALLOWED"},
		{"localhost-only", "192.168.10.2:8080", "192.168.10.1:1234", "192.168.10.2:8080", true, "NETWORK_NOT_ALLOWED"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "http://"+tc.host+"/", nil)
			r.RemoteAddr = tc.source
			addr, err := net.ResolveTCPAddr("tcp4", tc.destination)
			if err != nil {
				t.Fatal(err)
			}
			r = r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey, addr))
			if got := requestBoundary(r, "8080", tc.localOnly); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestHTTPPrivateInterface(t *testing.T) {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		t.Fatal(err)
	}
	for _, addr := range addrs {
		n, ok := addr.(*net.IPNet)
		if !ok || n.IP.To4() == nil || !n.IP.IsPrivate() {
			continue
		}
		r := httptest.NewRequest("GET", "http://"+net.JoinHostPort(n.IP.String(), "8080")+"/", nil)
		r.RemoteAddr = net.JoinHostPort(n.IP.String(), "1234")
		r = r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey, &net.TCPAddr{IP: n.IP, Port: 8080}))
		if got := requestBoundary(r, "8080", false); got != "" {
			t.Fatal(got)
		}
		return
	}
	t.Skip("no private IPv4 interface")
}
