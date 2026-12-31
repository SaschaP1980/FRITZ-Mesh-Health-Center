// Package update verifies the signed OpenWrt update channel. It has no
// permission to install software, alter the service or write device state.
package update

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	Target      = "openwrt-mips-softfloat"
	ChannelURL  = "https://raw.githubusercontent.com/SaschaP1980/FRITZ-Mesh-Health-Center/main/versions/update-channel/openwrt.json"
	rawRoot     = "https://raw.githubusercontent.com/SaschaP1980/FRITZ-Mesh-Health-Center/"
	maxManifest = 64 << 10
	maxPackage  = 32 << 20 // transport safety ceiling, not installed-device storage budget
)

// The owner-provisioned public key is part of the application source. An
// absent key deliberately disables the channel instead of trusting a key
// delivered by the same server as the manifest.
//
//go:embed public-key.txt
var publicKey string

type Manifest struct {
	Schema        int               `json:"schema"`
	Product       string            `json:"product"`
	Channel       string            `json:"channel"`
	Branch        string            `json:"branch,omitempty"`
	Version       string            `json:"version"`
	Checkpoint    int               `json:"checkpoint"`
	SourceCommit  string            `json:"source_commit"`
	ArchiveCommit string            `json:"archive_commit"`
	Target        string            `json:"target"`
	Size          int64             `json:"size"`
	SHA256        string            `json:"sha256"`
	ReleasedAt    time.Time         `json:"released_at"`
	ExpiresAt     time.Time         `json:"expires_at"`
	MinUpdater    string            `json:"min_updater"`
	DataSchema    int               `json:"data_schema"`
	Notes         string            `json:"notes"`
	Files         map[string]string `json:"files"`
}

func validDevelopmentBranch(branch string) bool {
	if branch == "main" || branch == "" || branch == "@" || len(branch) > 1024 || !utf8.ValidString(branch) || strings.Contains(branch, "..") || strings.Contains(branch, "@{") || strings.HasSuffix(branch, ".") || strings.HasPrefix(branch, "-") {
		return false
	}
	for _, c := range branch {
		if c <= 32 || c == 127 || strings.ContainsRune("~^:?*[\\", c) {
			return false
		}
	}
	for _, part := range strings.Split(branch, "/") {
		if part == "" || strings.HasPrefix(part, ".") || strings.HasSuffix(part, ".lock") {
			return false
		}
	}
	return true
}

// CatalogURL is derived from the exact selected branch; user input never
// becomes a URL path segment. Empty selects the stable catalog.
func CatalogURL(branch string) (string, error) {
	if branch == "" {
		return ChannelURL, nil
	}
	if !validDevelopmentBranch(branch) {
		return "", errors.New("update_branch_invalid")
	}
	return fmt.Sprintf("%smain/versions/update-channel/development/%x/openwrt.json", rawRoot, sha256.Sum256([]byte(branch))), nil
}

var versionPattern = regexp.MustCompile(`^(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})$`)
var commitPattern = regexp.MustCompile(`^[a-f0-9]{40}$`)
var hashPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)
var filePattern = regexp.MustCompile(`^(fmhc|BUILD-INFO\.json|CHANGELOG\.md|README-OpenWrt\.txt|fmhc\.init|fmhc-service|install-service\.sh|SHA256SUMS\.txt|LICENSE|THIRD-PARTY-NOTICES\.txt|licenses/[a-zA-Z0-9_.\-/]+)$`)

func compareVersion(a, b string) (int, error) {
	if !versionPattern.MatchString(a) || !versionPattern.MatchString(b) {
		return 0, errors.New("update_version_invalid")
	}
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := range x {
		l, _ := strconv.Atoi(x[i])
		r, _ := strconv.Atoi(y[i])
		if l < r {
			return -1, nil
		}
		if l > r {
			return 1, nil
		}
	}
	return 0, nil
}
func (m Manifest) PackageURL() string {
	return rawRoot + m.ArchiveCommit + "/versions/v" + m.Version + "/fritz-mesh-health-center-v" + m.Version + "-" + Target + ".zip"
}

var requiredFiles = []string{"fmhc", "BUILD-INFO.json", "CHANGELOG.md", "README-OpenWrt.txt", "fmhc.init", "fmhc-service", "install-service.sh", "SHA256SUMS.txt", "LICENSE", "THIRD-PARTY-NOTICES.txt"}

func (m Manifest) Validate(now time.Time) error {
	if m.Schema != 1 || m.Product != "FMHC" || !(m.Channel == "stable" && (m.Branch == "" || m.Branch == "main") || m.Channel == "development" && validDevelopmentBranch(m.Branch)) || m.Target != Target || m.Checkpoint < 1 || m.DataSchema != 1 || !versionPattern.MatchString(m.Version) || !versionPattern.MatchString(m.MinUpdater) || !commitPattern.MatchString(m.SourceCommit) || !commitPattern.MatchString(m.ArchiveCommit) || !hashPattern.MatchString(m.SHA256) || m.Size < 1 || m.Size > maxPackage || len(m.Notes) > 8192 || len(m.Files) == 0 || len(m.Files) > 128 {
		return errors.New("update_manifest_invalid")
	}
	if m.ReleasedAt.IsZero() || m.ExpiresAt.IsZero() || now.Before(m.ReleasedAt) || !now.Before(m.ExpiresAt) || m.ExpiresAt.Sub(m.ReleasedAt) > 30*24*time.Hour {
		return errors.New("update_manifest_time_invalid")
	}
	for _, name := range requiredFiles {
		if _, ok := m.Files[name]; !ok {
			return errors.New("update_manifest_required_file_missing")
		}
	}
	for name, hash := range m.Files {
		if !filePattern.MatchString(name) || !hashPattern.MatchString(hash) {
			return errors.New("update_manifest_file_invalid")
		}
		for _, c := range strings.Split(name, "/") {
			if c == "" || c == "." || c == ".." {
				return errors.New("update_manifest_file_invalid")
			}
		}
	}
	return nil
}

// Verify authenticates the exact bytes before interpreting any metadata.
func Verify(raw, signature []byte, key ed25519.PublicKey, installed string, now time.Time) (Manifest, error) {
	var m Manifest
	if len(raw) == 0 || len(raw) > maxManifest || len(key) != ed25519.PublicKeySize || len(signature) != ed25519.SignatureSize || !ed25519.Verify(key, raw, signature) {
		return m, errors.New("update_signature_invalid")
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&m); err != nil || d.Decode(new(any)) != io.EOF {
		return Manifest{}, errors.New("update_manifest_invalid")
	}
	if err := m.Validate(now); err != nil {
		return Manifest{}, err
	}
	c, err := compareVersion(m.Version, installed)
	if err != nil || c < 0 {
		return Manifest{}, errors.New("update_downgrade_blocked")
	}
	c, err = compareVersion(installed, m.MinUpdater)
	if err != nil || c < 0 {
		return Manifest{}, errors.New("update_updater_incompatible")
	}
	return m, nil
}
func HasTrustAnchor() bool {
	k, err := base64.StdEncoding.DecodeString(strings.TrimSpace(publicKey))
	return err == nil && len(k) == ed25519.PublicKeySize
}

// Check is a bounded, manual, read-only request. Redirects are rejected;
// a normal TLS trust store and a correct clock are required.
func Check(ctx context.Context, installed string, now time.Time) (Manifest, error) {
	return CheckBranch(ctx, installed, "", now)
}

// CheckBranch additionally binds the verified catalog to its selected channel.
func CheckBranch(ctx context.Context, installed, branch string, now time.Time) (Manifest, error) {
	url, err := CatalogURL(branch)
	if err != nil {
		return Manifest{}, err
	}
	if !HasTrustAnchor() {
		return Manifest{}, errors.New("update_trust_anchor_missing")
	}
	key, _ := base64.StdEncoding.DecodeString(strings.TrimSpace(publicKey))
	client := &http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("update_redirect_blocked") }}
	read := func(url string, limit int64) ([]byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", "application/octet-stream")
		req.Header.Set("Accept-Encoding", "identity")
		resp, err := client.Do(req)
		if err != nil {
			return nil, errors.New("update_channel_unreachable")
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("update_channel_http_%d", resp.StatusCode)
		}
		raw, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
		if err != nil || int64(len(raw)) > limit {
			return nil, errors.New("update_metadata_too_large_or_incomplete")
		}
		return raw, nil
	}
	raw, err := read(url, maxManifest)
	if err != nil {
		return Manifest{}, err
	}
	encoded, err := read(url+".sig", 256)
	if err != nil {
		return Manifest{}, err
	}
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(encoded)))
	if err != nil {
		return Manifest{}, errors.New("update_signature_invalid")
	}
	return VerifyChannel(raw, sig, key, installed, branch, now)
}

func VerifyChannel(raw, sig []byte, key ed25519.PublicKey, installed, branch string, now time.Time) (Manifest, error) {
	m, err := Verify(raw, sig, key, installed, now)
	if err != nil {
		return Manifest{}, err
	}
	if (branch == "" && m.Channel != "stable") || (branch != "" && (m.Channel != "development" || m.Branch != branch)) {
		return Manifest{}, errors.New("update_channel_mismatch")
	}
	return m, nil
}

// MatchesTrustAnchor prevents signing a manifest with a different key from
// the one embedded in the qualified application.
func MatchesTrustAnchor(key ed25519.PublicKey) bool {
	configured, err := base64.StdEncoding.DecodeString(strings.TrimSpace(publicKey))
	return err == nil && bytes.Equal(configured, key)
}

// AssessBuild compares verified metadata with the installed build identity.
// Different commits at the same version/checkpoint are never ordered.
func AssessBuild(m Manifest, installed string, checkpoint int, commit string) (string, error) {
	cmp, err := compareVersion(m.Version, installed)
	if err != nil || cmp < 0 {
		return "", errors.New("update_downgrade_blocked")
	}
	if cmp > 0 {
		return "available", nil
	}
	if checkpoint < 1 {
		return "", errors.New("update_installed_checkpoint_unknown")
	}
	if m.Checkpoint < checkpoint {
		return "", errors.New("update_downgrade_blocked")
	}
	if m.Checkpoint > checkpoint {
		return "available", nil
	}
	if m.SourceCommit != commit {
		return "", errors.New("update_checkpoint_conflict")
	}
	return "current", nil
}
