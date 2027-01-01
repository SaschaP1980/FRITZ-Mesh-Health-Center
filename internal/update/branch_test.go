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
	missing := false
	noVersions := false
	inaccessible := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/branches":
			fmt.Fprintf(w, `[{"name":"main","commit":{"sha":"%s"}},{"name":"work/FMHC-99","commit":{"sha":"%s"}}]`, head, head)
		case "/contents":
			if inaccessible {
				w.WriteHeader(404)
				return
			}
			fmt.Fprint(w, `[{"name":"README.md","type":"file"}]`)
		case "/contents/versions":
			if noVersions {
				w.WriteHeader(404)
				return
			}
			if r.URL.Query().Get("ref") != head {
				t.Error("not pinned")
			}
			fmt.Fprint(w, `[{"name":"v0.9.99","type":"dir"},{"name":"v0.10.8","type":"dir"},{"name":"v0.10.7","type":"dir"},{"name":"v9.0.0","type":"file"}]`)
		case "/contents/versions/v0.10.8":
			if r.URL.Query().Get("ref") != head {
				t.Error("not pinned")
			}
			if missing {
				fmt.Fprint(w, `[]`)
				return
			}
			fmt.Fprintf(w, `[{"name":"BUILD-MANIFEST.json","type":"file"},{"name":"SHA256SUMS.txt","type":"file"},{"name":"%s","type":"file","size":20}]`, name)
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
	if e != nil || m.Checkpoint != 1 || IsNewer(m.Version, "0.10.8") {
		t.Fatal(m, e)
	}
	if _, e = c.check(context.Background(), "0.10.7", "missing"); e == nil {
		t.Fatal("missing branch accepted")
	}
	m, e = c.check(context.Background(), "0.10.9", "main")
	if e != nil || m.Checkpoint != 1 {
		t.Fatal(m, e)
	}
	missing = true
	m, e = c.check(context.Background(), "0.10.7", "main")
	if e == nil || m.Version != "0.10.8" {
		t.Fatal("missing ZIP not detected", m, e)
	}
	missing = false
	noVersions = true
	_, e = c.check(context.Background(), "0.10.7", "main")
	if e == nil || e.Error() != "update_no_versions" {
		t.Fatal(e)
	}
	inaccessible = true
	_, e = c.check(context.Background(), "0.10.7", "main")
	if e == nil || e.Error() == "update_no_versions" {
		t.Fatal(e)
	}
	noVersions = false
	inaccessible = false
	badHash = true
	if _, e = c.check(context.Background(), "0.10.7", "main"); e == nil {
		t.Fatal("hash mismatch accepted")
	}
}

func TestRepositoryCheckStates(t *testing.T) {
	for _, tc := range []struct{ version, installed, reason, want string }{
		{"0.10.8", "0.10.8", "", "current"},
		{"0.10.7", "0.10.8", "", "older"},
		{"0.10.8", "0.10.7", "", "available"},
		{"", "0.10.7", "update_no_versions", "no_packages"},
		{"0.10.8", "0.10.7", "update_package_incomplete", "incomplete"},
		{"0.10.8", "0.10.7", "update_package_digest_invalid", "incomplete"},
		{"", "0.10.7", "update_channel_http_404", "unavailable"},
		{"0.10.8", "0.10.7", "update_channel_unreachable", "unavailable"},
	} {
		var e error
		if tc.reason != "" {
			e = fmt.Errorf("%s", tc.reason)
		}
		if got := RepositoryCheckState(Manifest{Version: tc.version}, tc.installed, e); got != tc.want {
			t.Errorf("%+v => %s", tc, got)
		}
	}
}
