package update

// The development updater trusts the owner's GitHub repository over HTTPS.
// SHA-256 provides integrity, not an independent publisher signature.
import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

const apiRoot = "https://api.github.com/repos/SaschaP1980/FRITZ-Mesh-Health-Center/"

type branchRef struct {
	Name   string
	Commit struct{ SHA string }
}
type branchClient struct {
	client   *http.Client
	api, raw string
}

func githubBranches() branchClient {
	return branchClient{&http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("update_redirect_blocked") }}, apiRoot, rawRoot}
}
func (c branchClient) read(ctx context.Context, address string, limit int64) ([]byte, error) {
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if e != nil {
		return nil, e
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "FMHC-Updater")
	resp, e := c.client.Do(req)
	if e != nil {
		return nil, errors.New("update_channel_unreachable")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("update_channel_http_%d", resp.StatusCode)
	}
	b, e := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if e != nil || int64(len(b)) > limit {
		return nil, errors.New("update_metadata_too_large_or_incomplete")
	}
	return b, nil
}
func (c branchClient) branches(ctx context.Context) ([]branchRef, error) {
	var all []branchRef
	for page := 1; page <= 100; page++ {
		b, e := c.read(ctx, fmt.Sprintf("%sbranches?per_page=100&page=%d", c.api, page), 512<<10)
		if e != nil {
			return nil, e
		}
		var rows []branchRef
		if json.Unmarshal(b, &rows) != nil || len(rows) > 100 {
			return nil, errors.New("update_branch_list_invalid")
		}
		for _, r := range rows {
			if (r.Name != "main" && !validDevelopmentBranch(r.Name)) || !commitPattern.MatchString(r.Commit.SHA) {
				return nil, errors.New("update_branch_list_invalid")
			}
			all = append(all, r)
		}
		if len(rows) < 100 {
			return all, nil
		}
	}
	return nil, errors.New("update_branch_list_too_large")
}
func ListBranches(ctx context.Context) ([]string, error) {
	rows, e := githubBranches().branches(ctx)
	if e != nil {
		return nil, e
	}
	names := make([]string, 0, len(rows))
	for _, r := range rows {
		names = append(names, r.Name)
	}
	sort.Strings(names)
	return names, nil
}

type archiveMetadata struct {
	Version      string
	Checkpoint   int
	SourceCommit string `json:"source_commit"`
	ReleaseNotes string `json:"release_notes"`
	Products     []struct {
		Target, File, SHA256 string
		Size                 int64
	}
}

func (c branchClient) check(ctx context.Context, installed, branch string) (Manifest, error) {
	if branch != "main" && !validDevelopmentBranch(branch) {
		return Manifest{}, errors.New("update_branch_invalid")
	}
	rows, e := c.branches(ctx)
	if e != nil {
		return Manifest{}, e
	}
	var head string
	for _, r := range rows {
		if r.Name == branch {
			head = r.Commit.SHA
			break
		}
	}
	if head == "" {
		return Manifest{}, errors.New("update_branch_not_found")
	}
	b, e := c.read(ctx, c.api+"contents/versions?ref="+url.QueryEscape(head), 512<<10)
	if e != nil {
		return Manifest{}, e
	}
	var dirs []struct{ Name, Type string }
	if json.Unmarshal(b, &dirs) != nil {
		return Manifest{}, errors.New("update_metadata_invalid")
	}
	latest := ""
	for _, d := range dirs {
		v := strings.TrimPrefix(d.Name, "v")
		if d.Type != "dir" || d.Name != "v"+v || !versionPattern.MatchString(v) {
			continue
		}
		if latest == "" {
			latest = v
		} else if cmp, _ := compareVersion(v, latest); cmp > 0 {
			latest = v
		}
	}
	if latest == "" {
		return Manifest{}, errors.New("update_no_versions")
	}
	cmp, e := compareVersion(latest, installed)
	if e != nil {
		return Manifest{}, e
	}
	if cmp <= 0 {
		return Manifest{Version: latest, Branch: branch}, nil
	}
	base := c.raw + head + "/versions/v" + latest + "/"
	b, e = c.read(ctx, base+"BUILD-MANIFEST.json", maxManifest)
	if e != nil {
		return Manifest{}, e
	}
	var a archiveMetadata
	if json.Unmarshal(b, &a) != nil || a.Version != latest || a.Checkpoint < 1 || !commitPattern.MatchString(a.SourceCommit) {
		return Manifest{}, errors.New("update_metadata_invalid")
	}
	name := "fritz-mesh-health-center-v" + latest + "-" + Target + ".zip"
	m := Manifest{Schema: 1, Product: "FMHC", Channel: "development", Branch: branch, Version: latest, Checkpoint: a.Checkpoint, SourceCommit: a.SourceCommit, ArchiveCommit: head, Target: Target, DataSchema: 1, Notes: a.ReleaseNotes}
	if branch == "main" {
		m.Channel = "stable"
	}
	for _, p := range a.Products {
		if p.Target == Target && p.File == name {
			if m.Size != 0 {
				return Manifest{}, errors.New("update_metadata_invalid")
			}
			m.Size = p.Size
			m.SHA256 = p.SHA256
		}
	}
	if m.Size < 1 || m.Size > maxPackage || !hashPattern.MatchString(m.SHA256) || len(m.Notes) > 8192 {
		return Manifest{}, errors.New("update_metadata_invalid")
	}
	b, e = c.read(ctx, base+"SHA256SUMS.txt", maxManifest)
	if e != nil {
		return Manifest{}, e
	}
	count := 0
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == name {
			if f[0] != m.SHA256 {
				return Manifest{}, errors.New("update_package_digest_invalid")
			}
			count++
		}
	}
	if count != 1 {
		return Manifest{}, errors.New("update_package_digest_invalid")
	}
	return m, nil
}
func CheckRepositoryBranch(ctx context.Context, installed, branch string) (Manifest, error) {
	return githubBranches().check(ctx, installed, branch)
}
func IsNewer(version, installed string) bool {
	c, e := compareVersion(version, installed)
	return e == nil && c > 0
}
