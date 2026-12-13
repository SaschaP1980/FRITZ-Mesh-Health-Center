package tr064

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestObserveCertificateNeverSendsHTTP(t *testing.T) {
	var requests atomic.Int32
	s := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { requests.Add(1) }))
	defer s.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", strings.TrimPrefix(s.URL, "https://"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	info, err := observeHandshake(ctx, conn, "fixture")
	sum := sha256.Sum256(s.Certificate().Raw)
	if err != nil || info.Trust != "unverified" || info.Fingerprint != hex.EncodeToString(sum[:]) || requests.Load() != 0 {
		t.Fatal("observation trusted, missing or sent HTTP")
	}
	if _, err := ObserveCertificate(ctx, "https://127.0.0.1:49443"); err == nil {
		t.Fatal("non-private target accepted")
	}
}
