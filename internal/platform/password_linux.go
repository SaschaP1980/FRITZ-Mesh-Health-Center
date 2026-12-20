package platform

import (
	"errors"
	"os"
	"syscall"
	"unsafe"
)

func maskPasswordInput(f *os.File) (func(), error) {
	fd := f.Fd()
	var old syscall.Termios
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, uintptr(syscall.TCGETS), uintptr(unsafe.Pointer(&old)))
	if errno != 0 {
		return nil, errors.New("interactive password requires a terminal")
	}
	next := old
	next.Lflag &^= syscall.ECHO | syscall.ECHONL
	_, _, errno = syscall.Syscall(syscall.SYS_IOCTL, fd, uintptr(syscall.TCSETS), uintptr(unsafe.Pointer(&next)))
	if errno != 0 {
		return nil, errors.New("cannot disable terminal echo")
	}
	return func() {
		syscall.Syscall(syscall.SYS_IOCTL, fd, uintptr(syscall.TCSETS), uintptr(unsafe.Pointer(&old)))
	}, nil
}
