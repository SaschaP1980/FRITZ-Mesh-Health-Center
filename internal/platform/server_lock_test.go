package platform

import "testing"

func TestServerAuthExclusiveLock(t *testing.T) {
	dir := t.TempDir()
	first, err := LockServer(dir)
	if err != nil {
		t.Fatal(err)
	}
	if second, err := LockServer(dir); err == nil {
		second.Close()
		first.Close()
		t.Fatal("second server or offline operation obtained the lock")
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	second, err := LockServer(dir)
	if err != nil {
		t.Fatal(err)
	}
	second.Close()
}
