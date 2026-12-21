//go:build linux

package webui

import (
	"os"
	"path/filepath"
	"testing"
)

func TestServiceDataPinnedDirectory(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "data")
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	g := &ServiceData{file: f}
	moved := filepath.Join(root, "old")
	if err := os.Rename(path, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(g.Path(), "sample"), []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(moved, "sample")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(path, "sample")); !os.IsNotExist(err) {
		t.Fatal("write redirected to replacement")
	}
}
func TestServiceDataRejectsUnqualifiedMount(t *testing.T) {
	root := t.TempDir()
	data := filepath.Join(root, "data")
	if err := os.Mkdir(data, 0700); err != nil {
		t.Fatal(err)
	}
	if g, err := OpenServiceData(data, root, "/dev/null"); err == nil {
		g.Close()
		t.Fatal("non-mount/character device accepted")
	}
	if g, err := OpenServiceData(data, filepath.Join(root, "missing"), "/dev/null"); err == nil {
		g.Close()
		t.Fatal("absent mount accepted")
	}
}

func TestServiceConfigRejectsSymlinkAndWrongDevice(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fmhc.ini")
	if err := os.WriteFile(path, []byte("[Server]\n"), 0600); err != nil {
		t.Fatal(err)
	}
	i, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if f, err := openServiceRegular(path, deviceNumber(i)); err != nil {
		t.Fatal(err)
	} else {
		f.Close()
	}
	if f, err := openServiceRegular(path, deviceNumber(i)^1); err == nil {
		f.Close()
		t.Fatal("wrong filesystem accepted")
	}
	link := path + ".link"
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	if f, err := openServiceRegular(link, deviceNumber(i)); err == nil {
		f.Close()
		t.Fatal("symlink accepted")
	}
	if f, err := openServiceRegular(filepath.Dir(path), deviceNumber(i)); err == nil {
		f.Close()
		t.Fatal("directory accepted")
	}
}
