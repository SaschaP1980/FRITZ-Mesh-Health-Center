//go:build linux

package webui

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

const linuxKeyName = "credential.key"
const linuxProfileExtension = ".aesgcm"
const linuxEnvelope = "FMHC-AES-GCM-v1\x00"

type linuxProtector struct {
	aead            cipher.AEAD
	historyCacheKey []byte
}

// Domain separation: cache authentication never exposes the credential key.
func (p *linuxProtector) HistoryValidationKey() []byte { return bytes.Clone(p.historyCacheKey) }

func (p *linuxProtector) Info() CredentialInfo {
	return CredentialInfo{Provider: "linux_aes256_gcm", Available: true, Extension: linuxProfileExtension}
}

func (p *linuxProtector) Protect(raw []byte) ([]byte, error) { return p.protectFor("", raw) }
func (p *linuxProtector) protectFor(name string, raw []byte) ([]byte, error) {
	if len(raw) < 1 || len(raw) > maxProfileBytes-len(linuxEnvelope)-p.aead.Overhead() {
		return nil, errors.New("profile_size_invalid")
	}
	return p.aead.Seal([]byte(linuxEnvelope), nil, raw, []byte(linuxEnvelope+name)), nil
}
func (p *linuxProtector) Unprotect(sealed []byte) ([]byte, error) { return p.unprotectFor("", sealed) }
func (p *linuxProtector) unprotectFor(name string, sealed []byte) ([]byte, error) {
	if len(sealed) <= len(linuxEnvelope)+p.aead.Overhead() || len(sealed) > maxProfileBytes || !bytes.HasPrefix(sealed, []byte(linuxEnvelope)) {
		return nil, errors.New("profile_invalid")
	}
	raw, err := p.aead.Open(nil, nil, sealed[len(linuxEnvelope):], []byte(linuxEnvelope+name))
	if err != nil {
		return nil, errors.New("profile_decryption_failed")
	}
	return raw, nil
}

// Key and encrypted profile files must be ordinary private files, not links.
// The descriptor is checked after opening; O_NONBLOCK prevents FIFO hangs.
func privateLinuxFile(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0600 || info.Mode()&(os.ModeSetuid|os.ModeSetgid|os.ModeSticky) != 0 || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) || info.Sys().(*syscall.Stat_t).Nlink != 1 {
		f.Close()
		return nil, errors.New("credential_file_permissions_invalid")
	}
	return f, nil
}
func (p *linuxProtector) openProfile(path string) (*os.File, error) { return privateLinuxFile(path) }

func privateLinuxDir(path string) (os.FileInfo, error) {
	canonical, err := filepath.EvalSymlinks(path)
	if err != nil || canonical != path {
		return nil, errors.New("credential_directory_invalid")
	}
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0700 || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
		return nil, errors.New("credential_directory_permissions_invalid")
	}
	return info, nil
}

// Explicit deployment mode only. No implicit key creation on generic Linux,
// and no fallback when the external data mount is absent.
func ValidateOpenWrtDataDir(dataDir string) error {
	if os.Geteuid() != 0 {
		return errors.New("openwrt_credentials_require_root")
	}
	d, err := privateLinuxDir(dataDir)
	if err != nil {
		return err
	}
	parent, err := os.Stat("/etc")
	if err != nil || parent.Sys().(*syscall.Stat_t).Dev == d.Sys().(*syscall.Stat_t).Dev {
		return errors.New("credential_storage_not_separate")
	}
	return nil
}

func NewOpenWrtCredentialProtector(dataDir string) (CredentialProtector, error) {
	if err := ValidateOpenWrtDataDir(dataDir); err != nil {
		return nil, err
	}
	return openLinuxProtector("/etc/fmhc", dataDir, true)
}

func openLinuxProtector(keyDir, dataDir string, separate bool) (CredentialProtector, error) {
	d, err := privateLinuxDir(dataDir)
	if err != nil {
		return nil, err
	}
	return openLinuxProtectorValidated(keyDir, dataDir, d, separate)
}

func openLinuxProtectorValidated(keyDir, dataDir string, d os.FileInfo, separate bool) (CredentialProtector, error) {
	if separate {
		parent, err := os.Stat(filepath.Dir(keyDir))
		if err != nil || parent.Sys().(*syscall.Stat_t).Dev == d.Sys().(*syscall.Stat_t).Dev {
			return nil, errors.New("credential_storage_not_separate")
		}
	}
	if err := os.Mkdir(keyDir, 0700); err == nil {
		parent, err := os.Open(filepath.Dir(keyDir))
		if err != nil {
			return nil, err
		}
		err = parent.Sync()
		parent.Close()
		if err != nil {
			return nil, err
		}
	} else if !os.IsExist(err) {
		return nil, errors.New("credential_key_directory_unavailable")
	}
	k, err := privateLinuxDir(keyDir)
	if err != nil {
		return nil, err
	}
	if separate && k.Sys().(*syscall.Stat_t).Dev == d.Sys().(*syscall.Stat_t).Dev {
		return nil, errors.New("credential_storage_not_separate")
	}
	entries, err := os.ReadDir(dataDir)
	if err != nil {
		return nil, errors.New("credential_data_directory_unavailable")
	}
	var existing []string
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), linuxProfileExtension) {
			existing = append(existing, entry.Name())
		}
	}
	path := filepath.Join(keyDir, linuxKeyName)
	f, err := privateLinuxFile(path)
	if os.IsNotExist(err) {
		if len(existing) != 0 {
			return nil, errors.New("credential_key_missing_existing_profiles")
		}
		if err := createLinuxKey(keyDir, path); err != nil && !os.IsExist(err) {
			return nil, errors.New("credential_key_creation_failed")
		}
		f, err = privateLinuxFile(path)
	}
	if err != nil {
		return nil, errors.New("credential_key_unavailable_or_unsafe")
	}
	defer f.Close()
	key, err := io.ReadAll(io.LimitReader(f, 33))
	defer clear(key)
	if err != nil || len(key) != 32 {
		return nil, errors.New("credential_key_invalid")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, err
	}
	p := &linuxProtector{aead: aead}
	if separate {
		m := hmac.New(sha256.New, key)
		m.Write([]byte("FMHC/history-validation-cache/v1"))
		p.historyCacheKey = m.Sum(nil)
	}
	// Detect a wrong key, malformed profiles or unsafe permissions before
	// starting the server or permitting replacements.
	for _, name := range existing {
		s := &profileStore{path: filepath.Join(dataDir, name), protector: p}
		cleartext, err := s.readProtected()
		clear(cleartext)
		if err != nil {
			return nil, errors.New("credential_existing_profile_unreadable")
		}
	}
	return p, nil
}

func createLinuxKey(dir, path string) error {
	var key [32]byte
	defer clear(key[:])
	if _, err := rand.Read(key[:]); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".credential-key-*")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	_, err = f.Write(key[:])
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	// Link publishes a fully written file, without replacing an existing key.
	if err = os.Link(name, path); err != nil {
		return err
	}
	if err = os.Remove(name); err != nil {
		return err
	}
	folder, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer folder.Close()
	return folder.Sync()
}

// OpenWrtCredentialSelfTest exercises real encryption and restart semantics
// using synthetic fixtures in a temporary directory, never /etc/fmhc.
func OpenWrtCredentialSelfTest() (bool, error) {
	root, err := os.MkdirTemp("", "fmhc-credential-smoke-")
	if err != nil {
		return false, err
	}
	defer os.RemoveAll(root)
	data := filepath.Join(root, "data")
	if err = os.Mkdir(data, 0700); err != nil {
		return false, err
	}
	key := filepath.Join(root, "key")
	p, err := openLinuxProtector(key, data, false)
	if err != nil {
		return false, err
	}
	raw := []byte("synthetic-credential-smoke")
	s := profileStoreAt(data, 1, p)
	if err = s.writeProtected(raw); err != nil {
		return false, err
	}
	p2, err := openLinuxProtector(key, data, false)
	if err != nil {
		return false, err
	}
	got, err := profileStoreAt(data, 1, p2).readProtected()
	defer clear(got)
	if err != nil || !bytes.Equal(raw, got) {
		return false, errors.New("credential_smoke_roundtrip_failed")
	}
	sealed, err := os.ReadFile(s.path)
	if err != nil {
		return false, err
	}
	sealed[len(sealed)-1] ^= 1
	if _, err = p2.(*linuxProtector).unprotectFor(filepath.Base(s.path), sealed); err == nil {
		return false, errors.New("credential_smoke_tamper_failed")
	}
	return true, nil
}
