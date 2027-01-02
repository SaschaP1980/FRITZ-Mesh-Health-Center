package webui

import (
	"bytes"
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"html"
	"io"
	"mime"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const passwordIterations = 20000
const legacyPasswordIterations = 600000
const sessionCookie = "fmhc_session"
const maxSessions = 128
const maxAttemptIPs = 1024

type passwordState struct {
	Version    int    `json:"version"`
	Salt       []byte `json:"salt"`
	Iterations int    `json:"iterations"`
	Verifier   []byte `json:"verifier"`
}

type attemptState struct {
	failures int
	until    time.Time
}

// AuthAccess has a single expensive operation slot. Reads of existing sessions
// do not wait for PBKDF2; sessions, retries and diagnostics never touch disk.
type AuthAccess struct {
	path      string
	raw       []byte
	state     passwordState
	kdf       sync.Mutex
	mu        sync.Mutex
	sessions  map[string]string
	attempts  map[string]attemptState
	attemptMu sync.Mutex
}

func ValidPassword(password string) bool {
	return password != "" && utf8.ValidString(password)
}

// ValidNewPassword applies only to newly configured passwords. Legacy login
// must continue to accept previously valid passwords.
func ValidNewPassword(password string) bool {
	return ValidPassword(password)
}

func makePasswordState(password string) (passwordState, error) {
	if !ValidNewPassword(password) {
		return passwordState{}, errors.New("password_invalid")
	}
	s := passwordState{Version: 2, Iterations: passwordIterations, Salt: make([]byte, 32)}
	if _, err := rand.Read(s.Salt); err != nil {
		return s, err
	}
	var err error
	s.Verifier, err = pbkdf2.Key(sha256.New, password, s.Salt, s.Iterations, 32)
	return s, err
}

func (s passwordState) matches(password string) bool {
	if !ValidPassword(password) {
		return false
	}
	key, err := pbkdf2.Key(sha256.New, password, s.Salt, s.Iterations, 32)
	defer clear(key)
	return err == nil && subtle.ConstantTimeCompare(key, s.Verifier) == 1
}

func authPath(dir string) string { return filepath.Join(dir, "http-auth-v1", "admin.json") }

func secureAuthFile(path string, directory bool) bool {
	info, err := os.Lstat(path)
	if err != nil || (runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0) {
		return false
	}
	if directory {
		return info.IsDir()
	}
	return info.Mode().IsRegular() && info.Size() <= 4096
}

func LoadAuth(dir string) (*AuthAccess, error) {
	path := authPath(dir)
	if !secureAuthFile(filepath.Dir(path), true) || !secureAuthFile(path, false) {
		return nil, errors.New("SETUP_REQUIRED: run --init-lan offline (or check auth state permissions)")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, errors.New("auth_state_unreadable")
	}
	var state passwordState
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&state) != nil || d.Decode(new(any)) != io.EOF || !((state.Version == 1 && state.Iterations == legacyPasswordIterations) || (state.Version == 2 && state.Iterations == passwordIterations)) || len(state.Salt) != 32 || len(state.Verifier) != 32 {
		return nil, errors.New("auth_state_invalid")
	}
	return &AuthAccess{path: path, raw: raw, state: state, sessions: make(map[string]string), attempts: make(map[string]attemptState)}, nil
}

// ConfigureAuth is called only under the process-wide data-directory lock.
func ConfigureAuth(dir, password string, reset bool) error {
	path := authPath(dir)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	if !secureAuthFile(filepath.Dir(path), true) {
		return errors.New("auth_directory_invalid")
	}
	var old []byte
	if reset {
		a, err := LoadAuth(dir)
		if err != nil {
			return err
		}
		old = a.raw
	} else if _, err := os.Lstat(path); !os.IsNotExist(err) {
		return errors.New("auth_already_initialized_or_inaccessible")
	}
	state, err := makePasswordState(password)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(state)
	if err != nil {
		return err
	}
	return persistAuth(path, old, raw)
}

func persistAuth(path string, old, raw []byte) error {
	if old != nil {
		if !secureAuthFile(path, false) {
			return errors.New("auth_state_invalid")
		}
		current, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(current, old) {
			return errors.New("auth_state_changed")
		}
	} else if _, err := os.Lstat(path); !os.IsNotExist(err) {
		return errors.New("auth_state_exists")
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".admin-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(raw)
	if err == nil {
		err = tmp.Sync()
	}
	closeErr := tmp.Close()
	if err != nil || closeErr != nil {
		return errors.New("auth_state_write_failed")
	}
	check, err := os.ReadFile(tmp.Name())
	if err != nil || !bytes.Equal(check, raw) {
		return errors.New("auth_state_readback_failed")
	}
	return os.Rename(tmp.Name(), path)
}

func randomToken() (string, error) {
	var b [32]byte
	_, err := rand.Read(b[:])
	return hex.EncodeToString(b[:]), err
}

func retryDelay(failures int) time.Duration {
	if failures >= 10 {
		return 300 * time.Second
	}
	return time.Second << (failures - 1)
}

func (a *AuthAccess) retryRemaining(ip string, now time.Time) int {
	a.attemptMu.Lock()
	defer a.attemptMu.Unlock()
	v := a.attempts[ip]
	if now.Before(v.until) {
		return int((v.until.Sub(now) + time.Second - 1) / time.Second)
	}
	return 0
}

// Under capacity pressure, retire only an expired entry. Active IP locks
// cannot be bypassed by filling the table; all entries are otherwise retained
// until successful authentication or restart.
func (a *AuthAccess) reserveAttempt(ip string, now time.Time) bool {
	a.attemptMu.Lock()
	defer a.attemptMu.Unlock()
	if _, ok := a.attempts[ip]; ok || len(a.attempts) < maxAttemptIPs {
		return true
	}
	var oldest string
	var at time.Time
	for k, v := range a.attempts {
		if !now.Before(v.until) && (oldest == "" || v.until.Before(at)) {
			oldest, at = k, v.until
		}
	}
	if oldest == "" {
		return false
	}
	delete(a.attempts, oldest)
	return true
}

func (a *AuthAccess) clearAttempts(ip string) {
	a.attemptMu.Lock()
	defer a.attemptMu.Unlock()
	delete(a.attempts, ip)
}

func (a *AuthAccess) failed(ip string) int {
	a.attemptMu.Lock()
	defer a.attemptMu.Unlock()
	v := a.attempts[ip]
	if v.failures < 10 {
		v.failures++
	}
	wait := retryDelay(v.failures)
	v.until = time.Now().Add(wait)
	a.attempts[ip] = v
	return int(wait / time.Second)
}

func sourceIP(r *http.Request) string {
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		if ip := net.ParseIP(h); ip != nil {
			return ip.String()
		}
	}
	return "unknown"
}

func (a *AuthAccess) session(r *http.Request) (string, string, string) {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return "", "", "AUTH_REQUIRED"
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	csrf, ok := a.sessions[c.Value]
	if !ok {
		return "", "", "SESSION_INVALID"
	}
	return c.Value, csrf, ""
}

func setSessionCookie(w http.ResponseWriter, id string) {
	age := 400 * 24 * 60 * 60 // Browser lifetime limit, not a server timeout.
	if id == "" {
		age = -1
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: id, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: age})
}

func (s *Server) rateLimited(w http.ResponseWriter, r *http.Request, seconds int) {
	w.Header().Set("Retry-After", strconv.Itoa(seconds))
	s.securityDeny(w, r, 429, "AUTH_RATE_LIMITED")
}

func (s *Server) loginRequest(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Password string `json:"password"`
	}
	if decode(w, r, &req) != nil {
		http.Error(w, "invalid_login_request", 400)
		return
	}
	s.authenticate(w, r, req.Password, false)
}

const loginCSRFCookie = "fmhc_login_csrf"

// A signed double-submit token binds the form to a browser cookie without
// sharing the authenticated API token or keeping unbounded pre-login state.
func (s *Server) loginCSRF(nonce string) string {
	m := hmac.New(sha256.New, []byte(s.token))
	m.Write([]byte("login-form-v1:" + nonce))
	return hex.EncodeToString(m.Sum(nil))
}

func (s *Server) loginPage(w http.ResponseWriter, r *http.Request, status int, message string, retry int) {
	nonce := ""
	if c, err := r.Cookie(loginCSRFCookie); err == nil && len(c.Value) == 64 {
		if _, err := hex.DecodeString(c.Value); err == nil {
			nonce = c.Value
		}
	}
	if nonce == "" {
		var err error
		nonce, err = randomToken()
		if err != nil {
			http.Error(w, "login_random_unavailable", 500)
			return
		}
	}
	b, err := assets.ReadFile("assets/login.html")
	if err != nil {
		http.Error(w, "Asset fehlt", 500)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: loginCSRFCookie, Value: nonce, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: 1800})
	w.Header().Set("Content-Security-Policy", strings.Replace(w.Header().Get("Content-Security-Policy"), "form-action 'none'", "form-action 'self'", 1))
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	replacer := strings.NewReplacer("{{version}}", html.EscapeString(s.buildVersion), "{{csrf}}", s.loginCSRF(nonce), "{{retry}}", strconv.Itoa(retry), "{{message}}", html.EscapeString(message))
	w.Write([]byte(replacer.Replace(string(b))))
}

func (s *Server) loginFormRequest(w http.ResponseWriter, r *http.Request) {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	r.Body = http.MaxBytesReader(w, r.Body, 192<<10)
	if err != nil || media != "application/x-www-form-urlencoded" || r.ParseForm() != nil || len(r.PostForm) != 3 || len(r.PostForm["csrf"]) != 1 || len(r.PostForm["username"]) != 1 || len(r.PostForm["password"]) != 1 || r.PostForm.Get("username") != "fmhc" || len(r.PostForm.Get("password")) > 64<<10 {
		http.Error(w, "invalid_login_request", 400)
		return
	}
	c, err := r.Cookie(loginCSRFCookie)
	if err != nil || len(c.Value) != 64 || subtle.ConstantTimeCompare([]byte(r.PostForm.Get("csrf")), []byte(s.loginCSRF(c.Value))) != 1 {
		s.securityDeny(w, r, 403, "CSRF_TOKEN_INVALID")
		return
	}
	s.authenticate(w, r, r.PostForm.Get("password"), true)
}

func (s *Server) loginFailure(w http.ResponseWriter, r *http.Request, native bool, status int, reason string, retry int) {
	w.Header().Set("Retry-After", strconv.Itoa(retry))
	if !native {
		s.securityDeny(w, r, status, reason)
		return
	}
	s.securityDenialHeaders(w, r, status, reason)
	message := "Anmeldung vorübergehend gesperrt."
	if status == 401 {
		message = "Passwort ungültig."
	}
	s.loginPage(w, r, status, message+" Erneuter Versuch in "+strconv.Itoa(retry)+" s.", retry)
}

func (s *Server) authenticate(w http.ResponseWriter, r *http.Request, password string, native bool) {
	a := s.auth
	ip := sourceIP(r)
	if !a.kdf.TryLock() {
		s.loginFailure(w, r, native, 429, "AUTH_RATE_LIMITED", max(1, a.retryRemaining(ip, time.Now())))
		return
	}
	defer a.kdf.Unlock()
	// Slow MIPS hosts may need more than the ordinary HTTP write deadline.
	http.NewResponseController(w).SetWriteDeadline(time.Now().Add(60 * time.Second))
	if wait := a.retryRemaining(ip, time.Now()); wait > 0 {
		s.loginFailure(w, r, native, 429, "AUTH_RATE_LIMITED", wait)
		return
	}
	if !a.reserveAttempt(ip, time.Now()) {
		s.loginFailure(w, r, native, 429, "AUTH_RATE_LIMITED", 300)
		return
	}
	if !a.state.matches(password) {
		s.loginFailure(w, r, native, 401, "INVALID_CREDENTIALS", a.failed(ip))
		return
	}
	a.clearAttempts(ip)
	id, err := randomToken()
	csrf, err2 := randomToken()
	if err != nil || err2 != nil {
		http.Error(w, "session_random_unavailable", 500)
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if old, err := r.Cookie(sessionCookie); err == nil {
		delete(a.sessions, old.Value)
	}
	if len(a.sessions) >= maxSessions {
		http.Error(w, "session_capacity", 503)
		return
	}
	a.sessions[id] = csrf
	setSessionCookie(w, id)
	if native {
		http.SetCookie(w, &http.Cookie{Name: loginCSRFCookie, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: -1})
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	writeJSON(w, map[string]bool{"authenticated": true})
}

func (s *Server) adminPasswordRequest(w http.ResponseWriter, r *http.Request) {
	if s.auth == nil {
		http.Error(w, "SETUP_REQUIRED", 403)
		return
	}
	var req struct {
		Current      string `json:"current"`
		Password     string `json:"password"`
		Confirmation string `json:"confirmation"`
	}
	if decode(w, r, &req) != nil || !ValidNewPassword(req.Password) || req.Password != req.Confirmation || req.Password == req.Current {
		http.Error(w, "password_invalid", 400)
		return
	}
	a := s.auth
	if !a.kdf.TryLock() {
		s.rateLimited(w, r, max(1, a.retryRemaining(sourceIP(r), time.Now())))
		return
	}
	defer a.kdf.Unlock()
	// Slow MIPS hosts may need more than the ordinary HTTP write deadline.
	http.NewResponseController(w).SetWriteDeadline(time.Now().Add(60 * time.Second))
	if _, _, reason := a.session(r); reason != "" {
		s.securityDeny(w, r, 401, reason)
		return
	}
	ip := sourceIP(r)
	if wait := a.retryRemaining(ip, time.Now()); wait > 0 {
		s.rateLimited(w, r, wait)
		return
	}
	if !a.reserveAttempt(ip, time.Now()) {
		s.rateLimited(w, r, 300)
		return
	}
	if !a.state.matches(req.Current) {
		w.Header().Set("Retry-After", strconv.Itoa(a.failed(ip)))
		s.securityDeny(w, r, 401, "INVALID_CREDENTIALS")
		return
	}
	state, err := makePasswordState(req.Password)
	if err != nil {
		http.Error(w, "password_save_failed", 500)
		return
	}
	raw, err := json.Marshal(state)
	if err != nil || persistAuth(a.path, a.raw, raw) != nil {
		http.Error(w, "password_save_failed", 500)
		return
	}
	clear(a.state.Verifier)
	a.state, a.raw = state, raw
	a.clearAttempts(ip)
	a.mu.Lock()
	clear(a.sessions)
	a.mu.Unlock()
	setSessionCookie(w, "")
	writeJSON(w, map[string]bool{"changed": true})
}
