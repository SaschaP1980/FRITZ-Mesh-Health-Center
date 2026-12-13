package webui

import (
	"errors"
	"runtime"
	"syscall"
	"unsafe"
)

type dataBlob struct {
	size uint32
	data *byte
}

var (
	crypt32        = syscall.NewLazyDLL("crypt32.dll")
	cryptProtect   = crypt32.NewProc("CryptProtectData")
	cryptUnprotect = crypt32.NewProc("CryptUnprotectData")
	localFree      = syscall.NewLazyDLL("kernel32.dll").NewProc("LocalFree")
)

type dpapiProtector struct{}

func nativeCredentialProtector() CredentialProtector { return dpapiProtector{} }

func (dpapiProtector) Info() CredentialInfo {
	return CredentialInfo{Provider: "windows_dpapi", Available: true, Extension: ".dpapi"}
}

func (dpapiProtector) Protect(raw []byte) ([]byte, error) {
	return dpapi(cryptProtect, raw)
}

func (dpapiProtector) Unprotect(raw []byte) ([]byte, error) {
	return dpapi(cryptUnprotect, raw)
}

// Current Windows user scope (no LOCAL_MACHINE flag), UI forbidden.
// No plaintext fallback. DPAPI is not protection against same-user malware.
func dpapi(proc *syscall.LazyProc, raw []byte) ([]byte, error) {
	if len(raw) < 1 || len(raw) > maxProfileBytes {
		return nil, errors.New("profile_size_invalid")
	}
	in := dataBlob{size: uint32(len(raw)), data: &raw[0]}
	var out dataBlob
	ok, _, _ := proc.Call(uintptr(unsafe.Pointer(&in)), 0, 0, 0, 0, 1, uintptr(unsafe.Pointer(&out)))
	runtime.KeepAlive(raw)
	if out.data != nil {
		defer localFree.Call(uintptr(unsafe.Pointer(out.data)))
	}
	if ok == 0 || out.data == nil || out.size == 0 || out.size > maxProfileBytes {
		return nil, errors.New("profile_protection_failed")
	}
	b := unsafe.Slice(out.data, int(out.size))
	result := append([]byte(nil), b...)
	clear(b)
	return result, nil
}
