package update

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestDownloadPackageTransport(t *testing.T) {
	for _, tc := range []struct {
		name, response string
		code           int
		ok             bool
	}{
		{"exact", "package", 200, true}, {"truncated", "pack", 200, false}, {"oversize", "package!", 200, false}, {"tampered", "paccage", 200, false}, {"redirect", "package", 302, false}, {"missing", "package", 404, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sum := sha256.Sum256([]byte("package"))
			m := Manifest{Version: "0.10.2", ArchiveCommit: strings.Repeat("a", 40), Size: 7, SHA256: hex.EncodeToString(sum[:])}
			file, err := os.CreateTemp(t.TempDir(), "package")
			if err != nil {
				t.Fatal(err)
			}
			defer file.Close()
			client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				if r.URL.String() != m.PackageURL() || r.Header.Get("Accept-Encoding") != "identity" {
					t.Fatal("unbound source")
				}
				return &http.Response{StatusCode: tc.code, Body: io.NopCloser(bytes.NewBufferString(tc.response)), Header: make(http.Header), ContentLength: -1}, nil
			})}
			var reported []int64
			err = downloadPackageProgress(context.Background(), client, file, m, func(n int64) {
				if n < 0 || n > m.Size || len(reported) > 0 && n < reported[len(reported)-1] {
					t.Fatalf("invalid reported byte count: %d", n)
				}
				reported = append(reported, n)
			})
			if tc.ok && (len(reported) == 0 || reported[len(reported)-1] != m.Size) {
				t.Fatal("successful transfer must report exact final byte count")
			}
			if (err == nil) != tc.ok {
				t.Fatalf("download: %v", err)
			}
		})
	}
}
