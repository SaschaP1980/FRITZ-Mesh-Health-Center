//go:build linux

package update

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
)

// StagePackage extracts into a new private job directory on an already pinned
// and verified USB parent, never overwriting an existing slot. maxExtract is
// the caller's separately qualified extraction budget. The extracted binary
// is not executable until independently validated by the native helper.
func StagePackage(f *os.File, m Manifest, parent, job string, maxExtract uint64, guard func() error) error {
	if guard == nil || !jobIDPattern.MatchString(job) || len(m.Files) == 0 || maxExtract == 0 || maxExtract > 64<<20 {
		return errors.New("update_stage_invalid")
	}
	if e := guard(); e != nil {
		return e
	}
	if _, e := InspectPackageFile(f, m); e != nil {
		return e
	}
	z, e := zip.NewReader(f, m.Size)
	if e != nil {
		return e
	}
	var total uint64
	for _, entry := range z.File {
		if entry.UncompressedSize64 > maxExtract-total {
			return errors.New("update_stage_budget_exceeded")
		}
		total += entry.UncompressedSize64
	}
	d, e := os.OpenFile(parent, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_DIRECTORY, 0)
	if e != nil {
		return e
	}
	defer d.Close()
	st, e := d.Stat()
	if e != nil || st.Mode().Perm() != 0700 || st.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
		return errors.New("update_stage_parent_untrusted")
	}
	var fs syscall.Statfs_t
	if e = syscall.Fstatfs(int(d.Fd()), &fs); e != nil || fs.Bsize <= 0 || uint64(fs.Bavail) < (total+(16<<20)+uint64(fs.Bsize)-1)/uint64(fs.Bsize) || uint64(fs.Ffree) < uint64(len(z.File)+4) {
		return errors.New("update_stage_capacity_insufficient")
	}
	anchored := fmt.Sprintf("/proc/self/fd/%d", d.Fd())
	slot := filepath.Join(anchored, "stage-"+job)
	if e = guard(); e != nil {
		return e
	}
	if e = os.Mkdir(slot, 0700); e != nil {
		return e
	}
	success := false
	defer func() {
		if !success && guard() == nil {
			_ = os.RemoveAll(slot)
			_ = d.Sync()
		}
	}()
	root, e := os.OpenRoot(slot)
	if e != nil {
		return e
	}
	defer root.Close()
	dirs := map[string]bool{".": true}
	for _, entry := range z.File {
		if e = guard(); e != nil {
			return e
		}
		name := entry.Name
		dir := filepath.Dir(name)
		if e = root.MkdirAll(dir, 0700); e != nil {
			return e
		}
		for p := dir; p != "."; p = filepath.Dir(p) {
			dirs[p] = true
		}
		if e = stageEntry(root, entry, m.Files[name]); e != nil {
			return e
		}
	}
	for dir := range dirs {
		if e = guard(); e != nil {
			return e
		}
		x, e := root.Open(dir)
		if e != nil {
			return e
		}
		e = x.Sync()
		x.Close()
		if e != nil {
			return e
		}
	}
	if e = d.Sync(); e != nil {
		return e
	}
	if e = guard(); e != nil {
		return e
	}
	success = true
	return nil
}
func stageEntry(root *os.Root, entry *zip.File, want string) error {
	src, e := entry.Open()
	if e != nil {
		return e
	}
	defer src.Close()
	dst, e := root.OpenFile(entry.Name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	defer dst.Close()
	h := sha256.New()
	n, e := io.Copy(io.MultiWriter(dst, h), io.LimitReader(src, int64(entry.UncompressedSize64)+1))
	if e != nil || uint64(n) != entry.UncompressedSize64 || hex.EncodeToString(h.Sum(nil)) != want {
		return errors.New("update_stage_digest_invalid")
	}
	return dst.Sync()
}
