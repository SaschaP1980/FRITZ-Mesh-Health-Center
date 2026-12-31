//go:build linux

package webui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

// ServiceData holds a directory descriptor for the whole server lifetime.
// Even a lazy unmount cannot redirect subsequent writes to the flash path.
type ServiceData struct {
	file                    *os.File
	original, mount, device string
	info, mountInfo         os.FileInfo
}

func (g *ServiceData) Path() string { return fmt.Sprintf("/proc/self/fd/%d", g.file.Fd()) }
func (g *ServiceData) Close() error { return g.file.Close() }
func (g *ServiceData) Protector() (CredentialProtector, error) {
	if err := g.Check(); err != nil {
		return nil, err
	}
	return openLinuxProtectorValidated("/etc/fmhc", g.Path(), g.info, true)
}

func deviceNumber(info os.FileInfo) uint64 { return uint64(info.Sys().(*syscall.Stat_t).Dev) }

func OpenServiceData(data, mount, device string) (*ServiceData, error) {
	if os.Geteuid() != 0 || !filepath.IsAbs(mount) || mount == "/" || filepath.Dir(data) != mount {
		return nil, errors.New("service_requires_root_and_direct_external_data_directory")
	}
	if err := ValidateOpenWrtDataDir(data); err != nil {
		return nil, err
	}
	canonical, err := filepath.EvalSymlinks(mount)
	if err != nil || canonical != mount {
		return nil, errors.New("service_mount_invalid")
	}
	m, err := os.Stat(mount)
	if err != nil || !m.IsDir() {
		return nil, errors.New("service_mount_missing")
	}
	parent, err := os.Stat(filepath.Dir(mount))
	if err != nil || deviceNumber(parent) == deviceNumber(m) {
		return nil, errors.New("service_mount_not_separate")
	}
	f, err := os.OpenFile(data, os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	g := &ServiceData{file: f, original: data, mount: mount, device: device, info: info, mountInfo: m}
	if err = g.Check(); err != nil {
		g.Close()
		return nil, err
	}
	return g, nil
}

// OpenReleaseConfig verifies the actual running executable (not merely its pathname),
// its direct release directory and the opened INI before any product state is touched.
func (g *ServiceData) OpenReleaseConfig(executable string) (*os.File, error) {
	if err := g.Check(); err != nil {
		return nil, err
	}
	if !filepath.IsAbs(executable) || filepath.Dir(filepath.Dir(executable)) != g.mount || filepath.Base(executable) != "fmhc" {
		return nil, errors.New("service_release_path_invalid")
	}
	canonical, err := filepath.EvalSymlinks(executable)
	if err != nil || canonical != executable {
		return nil, errors.New("service_release_path_invalid")
	}
	release, err := os.OpenFile(filepath.Dir(executable), os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, err
	}
	defer release.Close()
	ri, err := release.Stat()
	if err != nil || deviceNumber(ri) != deviceNumber(g.mountInfo) {
		return nil, errors.New("service_release_filesystem_mismatch")
	}
	// Use the open directory as parent, not the original path.
	anchored := fmt.Sprintf("/proc/self/fd/%d", release.Fd())
	binary, err := os.Lstat(filepath.Join(anchored, "fmhc"))
	if err != nil || !binary.Mode().IsRegular() || deviceNumber(binary) != deviceNumber(ri) {
		return nil, errors.New("service_executable_filesystem_mismatch")
	}
	actual, err := os.Stat("/proc/self/exe")
	if err != nil || !os.SameFile(binary, actual) {
		return nil, errors.New("service_executable_identity_mismatch")
	}
	f, err := openServiceRegular(filepath.Join(anchored, "fmhc.ini"), deviceNumber(ri))
	if err != nil {
		return nil, err
	}
	if err = g.Check(); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

func openServiceRegular(path string, device uint64) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || deviceNumber(info) != device {
		f.Close()
		return nil, errors.New("service_config_filesystem_mismatch")
	}
	return f, nil
}

func (g *ServiceData) Check() error {
	m, err := os.Stat(g.mount)
	if err != nil || !os.SameFile(m, g.mountInfo) {
		return errors.New("service_mount_changed")
	}
	d, err := privateLinuxDir(g.original)
	if err != nil || !os.SameFile(d, g.info) || deviceNumber(m) != deviceNumber(d) {
		return errors.New("service_data_changed")
	}
	dev, err := os.Stat(g.device)
	if err != nil || dev.Mode()&os.ModeDevice == 0 || dev.Mode()&os.ModeCharDevice != 0 || uint64(dev.Sys().(*syscall.Stat_t).Rdev) != deviceNumber(d) {
		return errors.New("service_block_device_changed")
	}
	var fs syscall.Statfs_t
	if err := syscall.Fstatfs(int(g.file.Fd()), &fs); err != nil || fs.Flags&1 != 0 || fs.Type != 0xef53 {
		return errors.New("service_storage_unavailable_or_read_only")
	}
	return nil
}

// OpenUpdateScratch creates a private, immediately unlinked file on the
// pinned USB data directory, never in RAM or on the fallback flash path.
// Keep 16 MiB free for existing operations; this is verification only,
// not an installation or rollback capacity declaration.
func (g *ServiceData) OpenUpdateScratch(size int64) (*os.File, error) {
	if size < 1 || size > 32<<20 {
		return nil, errors.New("update_package_size_invalid")
	}
	if err := g.Check(); err != nil {
		return nil, err
	}
	var fs syscall.Statfs_t
	if err := syscall.Fstatfs(int(g.file.Fd()), &fs); err != nil || fs.Bsize <= 0 || uint64(fs.Bavail) < (uint64(size)+(16<<20)+uint64(fs.Bsize)-1)/uint64(fs.Bsize) {
		return nil, errors.New("update_storage_insufficient")
	}
	f, err := os.CreateTemp(g.Path(), ".update-check-*")
	if err != nil {
		return nil, errors.New("update_storage_unavailable")
	}
	if err = os.Remove(f.Name()); err != nil {
		f.Close()
		return nil, errors.New("update_storage_cleanup_failed")
	}
	if err = g.Check(); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}
