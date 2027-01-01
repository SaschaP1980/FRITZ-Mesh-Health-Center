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
	return DownloadAndInspectProgress(ctx, f, m, now, nil)
}

// DownloadAndInspectProgress reports actual bytes written and verification
// phases. Completion is not installation and still requires the caller's guard.
func DownloadAndInspectProgress(ctx context.Context, f *os.File, m Manifest, now time.Time, progress func(string, int64, int64)) error {
	if err := m.Validate(now); err != nil {
		return err
	}
	client := &http.Client{Timeout: 60 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("update_redirect_blocked") }}
	if progress != nil {
		progress("downloading", 0, m.Size)
	}
	if err := downloadPackageProgress(ctx, client, f, m, func(n int64) {
		if progress != nil {
			progress("downloading", n, m.Size)
		}
	}); err != nil {
		return err
	}
	if progress != nil {
		progress("verifying", m.Size, m.Size)
	}
	_, err := InspectPackageFile(f, m)
	return err
}
func downloadPackage(ctx context.Context, client *http.Client, f *os.File, m Manifest) error {
	return downloadPackageProgress(ctx, client, f, m, nil)
}

type updateProgressWriter struct {
	writer   io.Writer
	size     int64
	written  int64
	reported int64
	progress func(int64)
}

func (w *updateProgressWriter) Write(p []byte) (int, error) {
	n, err := w.writer.Write(p)
	w.written += int64(n)
	if w.progress != nil && w.written <= w.size && (w.written-w.reported >= 128<<10 || w.written == w.size) {
		w.reported = w.written
		w.progress(w.written)
	}
	return n, err
}

func downloadPackageProgress(ctx context.Context, client *http.Client, f *os.File, m Manifest, progress func(int64)) error {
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
	writer := &updateProgressWriter{writer: io.MultiWriter(f, h), size: m.Size, progress: progress}
	n, err := io.Copy(writer, io.LimitReader(resp.Body, m.Size+1))
	if err != nil || n != m.Size || hex.EncodeToString(h.Sum(nil)) != m.SHA256 {
		return errors.New("update_package_digest_invalid")
	}
	if err = f.Sync(); err != nil {
		return errors.New("update_package_storage_error")
	}
	return nil
}

// DownloadRepositoryPackage verifies the pinned archive digest and derives the
// per-file hashes from that exact archive for the existing staging contract.
func DownloadRepositoryPackage(ctx context.Context, f *os.File, m Manifest, progress func(string, int64, int64)) (Manifest, error) {
	client := &http.Client{Timeout: 120 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("update_redirect_blocked") }}
	if !commitPattern.MatchString(m.ArchiveCommit) || !versionPattern.MatchString(m.Version) || !hashPattern.MatchString(m.SHA256) {
		return m, errors.New("update_metadata_invalid")
	}
	progress("downloading", 0, m.Size)
	if e := downloadPackageProgress(ctx, client, f, m, func(n int64) { progress("downloading", n, m.Size) }); e != nil {
		return m, e
	}
	progress("verifying", m.Size, m.Size)
	files, e := InspectPackageFile(f, m)
	if e != nil {
		return m, e
	}
	m.Files = files
	return m, nil
}
