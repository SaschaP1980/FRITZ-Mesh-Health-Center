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
	if err := syscall.Fstatfs(int(g.file.Fd()), &fs); err != nil || fs.Flags&1 != 0 {
		return errors.New("service_storage_unavailable_or_read_only")
	}
	return nil
}
