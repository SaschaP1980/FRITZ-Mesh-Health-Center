package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"time"
)

// DownloadAndInspect verifies a signed manifest's immutable package on an
// already opened private external-storage descriptor. It never extracts,
// executes or installs files. The caller owns cleanup and the mount guard.
func DownloadAndInspect(ctx context.Context, f *os.File, m Manifest, now time.Time) error {
	if err := m.Validate(now); err != nil {
		return err
	}
	client := &http.Client{Timeout: 60 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("update_redirect_blocked") }}
	if err := downloadPackage(ctx, client, f, m); err != nil {
		return err
	}
	_, err := InspectPackageFile(f, m)
	return err
}
func downloadPackage(ctx context.Context, client *http.Client, f *os.File, m Manifest) error {
	if m.Size < 1 || m.Size > maxPackage {
		return errors.New("update_package_size_invalid")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, m.PackageURL(), nil)
	if err != nil {
		return errors.New("update_package_url_invalid")
	}
	req.Header.Set("Accept", "application/octet-stream")
	req.Header.Set("Accept-Encoding", "identity")
	resp, err := client.Do(req)
	if err != nil {
		return errors.New("update_package_unreachable")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.Uncompressed || resp.Header.Get("Content-Encoding") != "" && resp.Header.Get("Content-Encoding") != "identity" || resp.ContentLength >= 0 && resp.ContentLength != m.Size {
		return errors.New("update_package_response_invalid")
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(resp.Body, m.Size+1))
	if err != nil || n != m.Size || hex.EncodeToString(h.Sum(nil)) != m.SHA256 {
		return errors.New("update_package_digest_invalid")
	}
	if err = f.Sync(); err != nil {
		return errors.New("update_package_storage_error")
	}
	return nil
}
