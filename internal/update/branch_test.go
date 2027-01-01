package update

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRepositoryBranchCheck(t *testing.T) {
	head := strings.Repeat("a", 40)
	src := strings.Repeat("b", 40)
	hash := strings.Repeat("c", 64)
	name := "fritz-mesh-health-center-v0.10.8-" + Target + ".zip"
	badHash := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/branches":
			fmt.Fprintf(w, `[{"name":"main","commit":{"sha":"%s"}},{"name":"work/FMHC-99","commit":{"sha":"%s"}}]`, head, head)
		case "/contents/versions":
			if r.URL.Query().Get("ref") != head {
				t.Error("not pinned")
			}
			fmt.Fprint(w, `[{"name":"v0.9.99","type":"dir"},{"name":"v0.10.8","type":"dir"},{"name":"v0.10.7","type":"dir"},{"name":"v9.0.0","type":"file"}]`)
		case "/" + head + "/versions/v0.10.8/BUILD-MANIFEST.json":
			fmt.Fprintf(w, `{"version":"0.10.8","checkpoint":1,"source_commit":"%s","products":[{"target":"%s","file":"%s","sha256":"%s","size":20}]}`, src, Target, name, hash)
		case "/" + head + "/versions/v0.10.8/SHA256SUMS.txt":
			h := hash
			if badHash {
				h = strings.Repeat("d", 64)
			}
			fmt.Fprintf(w, "%s  %s\n", h, name)
		default:
			t.Errorf("unexpected request %s", r.URL)
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	c := branchClient{server.Client(), server.URL + "/", server.URL + "/"}
	m, e := c.check(context.Background(), "0.10.7", "work/FMHC-99")
	if e != nil || m.Version != "0.10.8" || m.ArchiveCommit != head || m.SHA256 != hash || m.Branch != "work/FMHC-99" {
		t.Fatalf("%+v %v", m, e)
	}
	m, e = c.check(context.Background(), "0.10.8", "main")
	if e != nil || IsNewer(m.Version, "0.10.8") {
		t.Fatal(m, e)
	}
	if _, e = c.check(context.Background(), "0.10.7", "missing"); e == nil {
		t.Fatal("missing branch accepted")
	}
	badHash = true
	if _, e = c.check(context.Background(), "0.10.7", "main"); e == nil {
		t.Fatal("hash mismatch accepted")
	}
}
