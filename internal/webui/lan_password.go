package webui

import (
	"bytes"
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"time"
	"unicode/utf8"
)

const lanPasswordIterations = 600000
const lanPasswordMaxBytes = 256

var errLANPasswordInvalid = errors.New("lan_password_invalid")
var errLANPasswordCurrent = errors.New("lan_password_current")
var errLANPasswordSave = errors.New("lan_password_save")

func validLANVerifier(state lanState) bool {
	if len(state.Verifier) != sha256.Size {
		return false
	}
	switch state.Version {
	case 1:
		return len(state.Salt) == 0 && state.Iterations == 0
	case 2:
		return len(state.Salt) == 32 && state.Iterations == lanPasswordIterations
	default:
		return false
	}
}

func validLANPassword(password string) bool {
	if !utf8.ValidString(password) || len(password) > lanPasswordMaxBytes || utf8.RuneCountInString(password) < 12 {
		return false
	}
	for _, c := range password {
		if c < 32 || c == 127 {
			return false
		}
	}
	return true
}

func (a *LANAccess) initialPassword() bool {
	a.authMu.Lock()
	defer a.authMu.Unlock()
	return a.state.Version == 1
}

// Cache only a keyed proof of the successful credential in memory. An invalid
// password never becomes a fast offline password verifier on disk.
func (a *LANAccess) passwordProof(password string) [32]byte {
	h := hmac.New(sha256.New, a.cacheKey[:])
	h.Write([]byte(password))
	var result [32]byte
	copy(result[:], h.Sum(nil))
	return result
}

// Caller holds authMu. Failed expensive verification is globally throttled,
// while already verified credentials bypass the KDF for polling and assets.
func (a *LANAccess) verifyPasswordLocked(password string) bool {
	if len(password) == 0 || len(password) > lanPasswordMaxBytes {
		return false
	}
	proof := a.passwordProof(password)
	if a.cached && subtle.ConstantTimeCompare(proof[:], a.cachedProof[:]) == 1 {
		return true
	}
	var candidate []byte
	if a.state.Version == 1 {
		initial := sha256.Sum256([]byte(password))
		candidate = initial[:]
	} else {
		if time.Now().Before(a.nextAttempt) {
			return false
		}
		var err error
		candidate, err = pbkdf2.Key(sha256.New, password, a.state.Salt, a.state.Iterations, sha256.Size)
		if err != nil {
			return false
		}
	}
	defer clear(candidate)
	if subtle.ConstantTimeCompare(candidate, a.state.Verifier) != 1 {
		if a.state.Version == 2 {
			a.nextAttempt = time.Now().Add(time.Second)
		}
		return false
	}
	a.cachedProof = proof
	a.cached = true
	return true
}

func (a *LANAccess) authorized(r *http.Request) bool {
	user, password, ok := r.BasicAuth()
	if !ok || user != "admin" {
		return false
	}
	a.authMu.Lock()
	defer a.authMu.Unlock()
	return a.verifyPasswordLocked(password)
}

// changePassword reauthenticates under the same lock as verification, so
// concurrent changes using the previous password cannot both succeed.
func (a *LANAccess) changePassword(authPassword, current, next, confirmation string) error {
	if !validLANPassword(next) || next != confirmation || next == current || len(current) > lanPasswordMaxBytes {
		return errLANPasswordInvalid
	}
	a.authMu.Lock()
	defer a.authMu.Unlock()
	if subtle.ConstantTimeCompare([]byte(authPassword), []byte(current)) != 1 || !a.verifyPasswordLocked(current) {
		return errLANPasswordCurrent
	}
	salt := make([]byte, 32)
	if _, err := rand.Read(salt); err != nil {
		return errLANPasswordSave
	}
	verifier, err := pbkdf2.Key(sha256.New, next, salt, lanPasswordIterations, sha256.Size)
	if err != nil {
		return errLANPasswordSave
	}
	state := a.state
	state.Version = 2
	state.Salt = salt
	state.Iterations = lanPasswordIterations
	state.Verifier = verifier
	raw, err := json.Marshal(state)
	if err != nil || a.persistPasswordState(raw) != nil {
		clear(verifier)
		return errLANPasswordSave
	}
	// The successful replacement is the commit point. Do not retain the old
	// password proof or require a restart. The CA and leaf cache are unchanged.
	clear(a.state.Verifier)
	a.state = state
	a.stateBytes = raw
	a.cachedProof = a.passwordProof(next)
	a.cached = true
	a.nextAttempt = time.Time{}
	return nil
}

func (a *LANAccess) persistPasswordState(raw []byte) error {
	info, err := os.Lstat(a.statePath)
	if err != nil || !info.Mode().IsRegular() || (runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0) {
		return errLANPasswordSave
	}
	f, err := os.Open(a.statePath)
	if err != nil {
		return err
	}
	old, err := io.ReadAll(io.LimitReader(f, 64<<10+1))
	closeErr := f.Close()
	if err != nil || closeErr != nil || !bytes.Equal(old, a.stateBytes) {
		return errLANPasswordSave
	}
	tmp, err := os.CreateTemp(filepath.Dir(a.statePath), ".admin-state-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(raw)
	if err == nil {
		err = tmp.Sync()
	}
	closeErr = tmp.Close()
	if err != nil || closeErr != nil {
		return errLANPasswordSave
	}
	check, err := os.ReadFile(tmp.Name())
	if err != nil || !bytes.Equal(check, raw) {
		return errLANPasswordSave
	}
	return os.Rename(tmp.Name(), a.statePath)
}

func (s *Server) adminPasswordRequest(w http.ResponseWriter, r *http.Request) {
	if s.lan == nil {
		http.Error(w, "lan_admin_unavailable", http.StatusForbidden)
		return
	}
	var req struct {
		Current      string `json:"current"`
		Password     string `json:"password"`
		Confirmation string `json:"confirmation"`
	}
	if decode(w, r, &req) != nil {
		http.Error(w, "lan_password_invalid", http.StatusBadRequest)
		return
	}
	_, authPassword, _ := r.BasicAuth()
	switch s.lan.changePassword(authPassword, req.Current, req.Password, req.Confirmation) {
	case nil:
		writeJSON(w, map[string]bool{"changed": true})
	case errLANPasswordInvalid:
		http.Error(w, "lan_password_invalid", http.StatusBadRequest)
	case errLANPasswordCurrent:
		// 403 deliberately avoids a browser Basic Auth challenge for invalid form data.
		http.Error(w, "lan_password_current", http.StatusForbidden)
	default:
		http.Error(w, "lan_password_save", http.StatusInternalServerError)
	}
}
