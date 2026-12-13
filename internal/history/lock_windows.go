package history

import (
	"errors"
	"os"
	"runtime"
	"syscall"
	"unsafe"
)

var lockFileEx = syscall.NewLazyDLL("kernel32.dll").NewProc("LockFileEx")

func acquireLock(path string) (*os.File, error) {
	if info, err := os.Lstat(path); err == nil && !info.Mode().IsRegular() {
		return nil, errors.New("history_lock_invalid")
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	var overlapped syscall.Overlapped
	// Exclusive, fail immediately. The OS releases the lock on handle close
	// or process death; a persistent lock filename is not a stale lease.
	ok, _, _ := lockFileEx.Call(f.Fd(), 3, 0, 1, 0, uintptr(unsafe.Pointer(&overlapped)))
	runtime.KeepAlive(&overlapped)
	runtime.KeepAlive(f)
	if ok == 0 {
		f.Close()
		return nil, errors.New("history_lock_busy")
	}
	return f, nil
}

// Windows has no portable directory fsync. File.Sync before rename is used;
// abrupt power-loss guarantees are explicitly limited by the filesystem.
func syncDirectory(string) error { return nil }
