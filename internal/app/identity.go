package app

import (
	"crypto/rand"
	"errors"
	"io"
	"os"
	"path/filepath"
)

// LoadIdentityKey retains a local installation key. It is not part of any export.
func LoadIdentityKey(dir string) ([]byte, error) {
	if e := os.MkdirAll(dir, 0700); e != nil {
		return nil, errors.New("identity_directory_unavailable")
	}
	p := filepath.Join(dir, "identity.key")
	if info, e := os.Lstat(p); e == nil {
		if !info.Mode().IsRegular() || info.Size() != 32 {
			return nil, errors.New("identity_key_invalid")
		}
		b, e := os.ReadFile(p)
		if e != nil || len(b) != 32 {
			return nil, errors.New("identity_key_invalid")
		}
		return b, nil
	} else if !os.IsNotExist(e) {
		return nil, errors.New("identity_key_unavailable")
	}
	b := make([]byte, 32)
	if _, e := io.ReadFull(rand.Reader, b); e != nil {
		return nil, errors.New("identity_random_unavailable")
	}
	f, e := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return nil, errors.New("identity_key_create_failed")
	}
	_, e = f.Write(b)
	ce := f.Close()
	if e != nil || ce != nil {
		return nil, errors.New("identity_key_write_failed")
	}
	return b, nil
}
