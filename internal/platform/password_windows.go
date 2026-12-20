package platform

import (
	"errors"
	"os"
	"syscall"
)

func maskPasswordInput(f *os.File) (func(), error) {
	h := syscall.Handle(f.Fd())
	var old uint32
	if syscall.GetConsoleMode(h, &old) != nil {
		return nil, errors.New("interactive password requires a console")
	}
	setMode := syscall.NewLazyDLL("kernel32.dll").NewProc("SetConsoleMode")
	ok, _, _ := setMode.Call(uintptr(h), uintptr(old &^ 4))
	if ok == 0 {
		return nil, errors.New("cannot disable console echo")
	}
	return func() { setMode.Call(uintptr(h), uintptr(old)) }, nil
}
