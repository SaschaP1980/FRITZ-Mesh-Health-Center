package update

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
)

// InspectPackage reads a bounded ZIP without extracting or executing it.
// The expected manifest identifies every file and the exact source build.
func InspectPackage(path string, m Manifest) (map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return InspectPackageFile(f, m)
}

// InspectPackageFile verifies an already opened descriptor; no path reopen.
func InspectPackageFile(f *os.File, m Manifest) (map[string]string, error) {
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Size() != m.Size || st.Size() > maxPackage {
		return nil, errors.New("update_package_size_invalid")
	}
	h := sha256.New()
	if n, e := io.Copy(h, io.LimitReader(f, maxPackage+1)); e != nil || n != m.Size || hex.EncodeToString(h.Sum(nil)) != m.SHA256 {
		return nil, errors.New("update_package_digest_invalid")
	}
	z, err := zip.NewReader(f, st.Size())
	if err != nil || len(z.File) > 128 {
		return nil, errors.New("update_zip_invalid")
	}
	files := make(map[string]string)
	var total uint64
	var info struct {
		Version      string `json:"version"`
		Checkpoint   int    `json:"checkpoint"`
		SourceCommit string `json:"source_commit"`
		GOOS         string `json:"goos"`
		GOARCH       string `json:"goarch"`
		GOMIPS       string `json:"gomips"`
		CGO          bool   `json:"cgo_enabled"`
	}
	for _, entry := range z.File {
		if !filePattern.MatchString(entry.Name) || !entry.Mode().IsRegular() || entry.UncompressedSize64 > 64<<20 || total+entry.UncompressedSize64 > 64<<20 {
			return nil, errors.New("update_zip_entry_invalid")
		}
		for _, c := range splitPath(entry.Name) {
			if c == ".." || c == "." || c == "" {
				return nil, errors.New("update_zip_path_invalid")
			}
		}
		if _, ok := files[entry.Name]; ok {
			return nil, errors.New("update_zip_duplicate")
		}
		total += entry.UncompressedSize64
		r, e := entry.Open()
		if e != nil {
			return nil, e
		}
		d := sha256.New()
		if entry.Name == "BUILD-INFO.json" {
			raw, x := io.ReadAll(io.LimitReader(r, 64<<10))
			r.Close()
			if x != nil || uint64(len(raw)) != entry.UncompressedSize64 || json.Unmarshal(raw, &info) != nil {
				return nil, errors.New("update_build_info_invalid")
			}
			d.Write(raw)
		} else {
			n, x := io.Copy(d, io.LimitReader(r, int64(entry.UncompressedSize64)+1))
			r.Close()
			if x != nil || uint64(n) != entry.UncompressedSize64 {
				return nil, errors.New("update_zip_content_invalid")
			}
		}
		files[entry.Name] = hex.EncodeToString(d.Sum(nil))
	}
	for _, name := range requiredFiles {
		if _, ok := files[name]; !ok {
			return nil, errors.New("update_zip_required_file_missing")
		}
	}
	if info.Version != m.Version || info.Checkpoint != m.Checkpoint || info.SourceCommit != m.SourceCommit || info.GOOS != "linux" || info.GOARCH != "mips" || info.GOMIPS != "softfloat" || info.CGO {
		return nil, errors.New("update_build_identity_invalid")
	}
	if m.Files != nil {
		if len(files) != len(m.Files) {
			return nil, errors.New("update_zip_file_set_invalid")
		}
		for name, digest := range files {
			if m.Files[name] != digest {
				return nil, errors.New("update_zip_file_digest_invalid")
			}
		}
	}
	return files, nil
}
func splitPath(s string) []string {
	var out []string
	start := 0
	for i, c := range s {
		if c == '/' {
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	return append(out, s[start:])
}
