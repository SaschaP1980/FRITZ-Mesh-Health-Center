package webui

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/app"
)

const samplePassword = "Synthetic passphrase 01"
const nextPassword = "x"

func authFixture(t *testing.T) (*Server, string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "lan-v1"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadAuth(dir); err == nil {
		t.Fatal("old state activated")
	}
	if err := ConfigureAuth(dir, samplePassword, false); err != nil {
		t.Fatal(err)
	}
	if err := ConfigureAuth(dir, nextPassword, false); err == nil {
		t.Fatal("initialization overwrote state")
	}
	a, err := LoadAuth(dir)
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewAuthenticated("127.0.0.1:8080", func(context.Context, app.Config, func(app.Progress)) app.Result {
		return app.Result{}
	}, nil, a, false)
	if err != nil {
		t.Fatal(err)
	}
	s.SetDataDirectory(dir)
	return s, dir
}

func authRequest(s *Server, method, path, body string, c *http.Cookie, token string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "http://localhost:8080"+path, strings.NewReader(body))
	r.RemoteAddr = "127.0.0.1:12345"
	r = r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey, &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 8080}))
	if c != nil {
		r.AddCookie(c)
	}
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	r.Header.Set("X-FMHC-Token", token)
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}

func loginFixture(t *testing.T, s *Server, password string) (*http.Cookie, string) {
	t.Helper()
	w := authRequest(s, "POST", "/api/login", `{"password":"`+password+`"}`, nil, "")
	if w.Code != 200 {
		t.Fatalf("login: %d %s", w.Code, w.Body)
	}
	c := w.Result().Cookies()[0]
	if !c.HttpOnly || c.Secure || c.SameSite != http.SameSiteStrictMode || c.MaxAge <= 0 || len(c.Value) != 64 {
		t.Fatal("cookie contract")
	}
	w = authRequest(s, "GET", "/api/session", "", c, "")
	var session struct {
		Token string `json:"token"`
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &session) != nil || len(session.Token) != 64 || c.Value == session.Token {
		t.Fatal("session contract")
	}
	return c, session.Token
}

func TestHTTPSessionLifecycle(t *testing.T) {
	s, dir := authFixture(t)
	if w := authRequest(s, "GET", "/", "", nil, ""); w.Code != 200 || !strings.Contains(w.Body.String(), "login-password") || strings.Contains(w.Body.String(), "managed-dashboard") {
		t.Fatal("anonymous document")
	}
	if w := authRequest(s, "GET", "/api/status", "", nil, ""); w.Code != 401 || w.Header().Get("X-FMHC-Reason") != "AUTH_REQUIRED" {
		t.Fatal("anonymous API")
	}
	one, tokenOne := loginFixture(t, s, samplePassword)
	two, tokenTwo := loginFixture(t, s, samplePassword)
	if one.Value == two.Value || tokenOne == tokenTwo {
		t.Fatal("shared session")
	}
	// Missing optional browser headers must not break authorized writes.
	if w := authRequest(s, "POST", "/api/monitor/stop", "{}", one, tokenOne); w.Code == 401 || w.Code == 403 {
		t.Fatalf("authorized mutation rejected: %d %s", w.Code, w.Body)
	}
	for _, endpoint := range []string{"/api/monitor/start", "/api/managed/edit", "/api/clients/watch", "/api/clients/reconnect", "/api/profile/save"} {
		w := authRequest(s, "POST", endpoint, `{"confirmed":false}`, one, tokenOne)
		if w.Code == 401 || w.Code == 403 {
			t.Fatalf("authorized request %s rejected by authentication: %d", endpoint, w.Code)
		}
	}
	r := httptest.NewRequest("POST", "http://localhost:8080/api/monitor/stop", strings.NewReader("{}"))
	r.RemoteAddr = "127.0.0.1:12345"
	r = r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey, &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 8080}))
	r.AddCookie(one)
	r.Header.Set("X-FMHC-Token", tokenOne)
	r.Header.Set("Origin", "http://evil.test")
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 403 || w.Header().Get("X-FMHC-Reason") != "ORIGIN_NOT_ALLOWED" {
		t.Fatal("foreign origin accepted")
	}
	if w := authRequest(s, "POST", "/api/monitor/stop", "{}", one, tokenTwo); w.Code != 403 || w.Header().Get("X-FMHC-Reason") != "CSRF_TOKEN_INVALID" {
		t.Fatal("cross-session CSRF accepted")
	}
	if w := authRequest(s, "POST", "/api/logout", "", one, tokenOne); w.Code != 200 {
		t.Fatal("logout")
	}
	if w := authRequest(s, "GET", "/api/status", "", one, tokenOne); w.Code != 401 {
		t.Fatal("logged-out session")
	}
	if w := authRequest(s, "GET", "/api/status", "", two, tokenTwo); w.Code != 200 {
		t.Fatal("second session invalidated")
	}
	three, tokenThree := loginFixture(t, s, samplePassword)
	if w := authRequest(s, "POST", "/api/admin/password", `{"current":"`+samplePassword+`","password":"`+nextPassword+`","confirmation":"`+nextPassword+`"}`, two, tokenTwo); w.Code != 200 {
		t.Fatalf("password rotation %d %s", w.Code, w.Body)
	}
	if w := authRequest(s, "GET", "/api/status", "", three, tokenThree); w.Code != 401 {
		t.Fatal("other session survived password rotation")
	}
	if w := authRequest(s, "GET", "/api/status", "", two, tokenTwo); w.Code != 401 {
		t.Fatal("current session survived password rotation")
	}
	four, tokenFour := loginFixture(t, s, nextPassword)
	if w := authRequest(s, "GET", "/api/export/security", "", four, tokenFour); w.Code != 200 || strings.Contains(w.Body.String(), tokenOne) || strings.Contains(w.Body.String(), samplePassword) || !strings.Contains(w.Body.String(), "CSRF_TOKEN_INVALID") {
		t.Fatal("security export contract")
	}
	restart, err := LoadAuth(dir)
	if err != nil {
		t.Fatal(err)
	}
	s.auth = restart
	if w := authRequest(s, "GET", "/api/status", "", four, tokenFour); w.Code != 401 {
		t.Fatal("session survived restart")
	}
	loginFixture(t, s, nextPassword)
	if err := ConfigureAuth(dir, samplePassword, true); err != nil {
		t.Fatal(err)
	}
	s.auth, err = LoadAuth(dir)
	if err != nil {
		t.Fatal(err)
	}
	loginFixture(t, s, samplePassword)
}

func TestExponentialAuthBackoffAndDiagnostics(t *testing.T) {
	s, _ := authFixture(t)
	a := s.auth
	for i, seconds := range []int{1, 2, 4, 8, 16, 32, 64, 128, 256, 300, 300} {
		w := authRequest(s, "POST", "/api/login", `{"password":"wrong"}`, nil, "")
		if w.Code != 401 || retryDelay(i+1) != time.Duration(seconds)*time.Second {
			t.Fatalf("attempt %d, status %d", i, w.Code)
		}
		old := a.attempts["127.0.0.1"]
		if remaining := a.retryRemaining("127.0.0.1", time.Now()); remaining != seconds {
			t.Fatalf("backoff got %d want %d", remaining, seconds)
		}
		w = authRequest(s, "POST", "/api/login", `{"password":"wrong"}`, nil, "")
		if w.Code != 429 || a.attempts["127.0.0.1"] != old {
			t.Fatal("lock was not enforced or extended")
		}
		old.until = time.Now().Add(-time.Second)
		a.attempts["127.0.0.1"] = old
	}
	loginFixture(t, s, samplePassword)
	if len(a.attempts) != 0 {
		t.Fatal("successful login did not clear counter")
	}
	for i := 0; i < securityCapacity+5; i++ {
		authRequest(s, "GET", "/api/synthetic-secret?password=synthetic-secret", "", nil, "")
	}
	got := s.security.snapshot()
	raw, _ := json.Marshal(got)
	if len(got) != securityCapacity || strings.Contains(string(raw), "synthetic-secret") {
		t.Fatal("ring bounds or secret redaction")
	}
}

func TestPasswordValidation(t *testing.T) {
	for _, p := range []string{"", string([]byte{0xff})} {
		if ValidPassword(p) {
			t.Fatal("invalid password accepted")
		}
	}
	for _, p := range []string{"x", " ", "zwölfzeichen", strings.Repeat("x", 1500), "long password\n", "\x00"} {
		if !ValidPassword(p) {
			t.Fatal("nonempty UTF-8 password rejected")
		}
	}
}

func TestBrowserOriginCompatibility(t *testing.T) {
	s, _ := authFixture(t)
	if w := authRequest(s, "GET", "/", "", nil, ""); w.Header().Get("Referrer-Policy") != "same-origin" {
		t.Fatal("same-origin browser POST origin must not be suppressed")
	}
	c, token := loginFixture(t, s, samplePassword)
	for _, tc := range []struct {
		name, path, origin, site, marker, csrf string
		want                                   int
	}{
		{"null-login", "/api/login", "null", "", "1", "", 200},
		{"null-login-same-origin", "/api/login", "null", "same-origin", "1", "", 200},
		{"null-login-no-marker", "/api/login", "null", "", "", "", 403},
		{"foreign-origin", "/api/login", "http://synthetic-secret.test", "", "1", "", 403},
		{"cross-site", "/api/login", "null", "cross-site", "1", "", 403},
		{"same-site-cross-port", "/api/login", "null", "same-site", "1", "", 403},
		{"unknown-site", "/api/login", "null", "synthetic-secret", "1", "", 403},
		{"null-mutation", "/api/monitor/stop", "null", "", "", token, 200},
		{"null-mutation-wrong-token", "/api/monitor/stop", "null", "", "", "bad", 403},
		{"null-mutation-no-token", "/api/monitor/stop", "null", "", "", "", 403},
		{"foreign-mutation", "/api/monitor/stop", "http://synthetic-secret.test", "", "", token, 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := "{}"
			if tc.path == "/api/login" {
				body = `{"password":"` + samplePassword + `"}`
			}
			r := httptest.NewRequest("POST", "http://localhost:8080"+tc.path, strings.NewReader(body))
			r.RemoteAddr = "127.0.0.1:12345"
			r = r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey, &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 8080}))
			if tc.path != "/api/login" {
				r.AddCookie(c)
			}
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Origin", tc.origin)
			r.Header.Set("Sec-Fetch-Site", tc.site)
			r.Header.Set("X-FMHC-Login", tc.marker)
			r.Header.Set("X-FMHC-Token", tc.csrf)
			w := httptest.NewRecorder()
			s.ServeHTTP(w, r)
			if tc.name == "null-mutation" {
				if w.Code == 401 || w.Code == 403 {
					t.Fatalf("authorized mutation rejected: %d", w.Code)
				}
			} else if w.Code != tc.want {
				t.Fatalf("status %d want %d", w.Code, tc.want)
			}
			if w.Header().Get("Access-Control-Allow-Origin") != "" {
				t.Fatal("unexpected CORS permission")
			}
		})
	}
	raw, _ := json.Marshal(s.security.snapshot())
	if strings.Contains(string(raw), "synthetic-secret") || !strings.Contains(string(raw), `"origin_category":"null"`) || !strings.Contains(string(raw), `"fetch_site_category":"cross-site"`) {
		t.Fatal("header diagnosis category/redaction")
	}
}

func TestNativeLoginForm(t *testing.T) {
	s, _ := authFixture(t)
	page := authRequest(s, "GET", "/", "", nil, "")
	if page.Code != 200 || !strings.Contains(page.Header().Get("Content-Security-Policy"), "form-action 'self'") || !strings.Contains(page.Body.String(), "method=\"post\" action=\"/login\"") {
		t.Fatal("native form or CSP missing")
	}
	cookies := page.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != loginCSRFCookie || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteStrictMode {
		t.Fatal("pre-login cookie contract")
	}
	c := cookies[0]
	token := s.loginCSRF(c.Value)
	if !strings.Contains(page.Body.String(), "value=\""+token+"\"") || strings.Contains(page.Body.String(), s.token) {
		t.Fatal("form token missing or server secret exposed")
	}
	post := func(password, csrf, origin, site string, cookie *http.Cookie) *httptest.ResponseRecorder {
		form := url.Values{"username": {"fmhc"}, "password": {password}, "csrf": {csrf}}
		r := httptest.NewRequest("POST", "http://localhost:8080/login", strings.NewReader(form.Encode()))
		r.RemoteAddr = "127.0.0.1:12345"
		r = r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey, &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 8080}))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("Origin", origin)
		r.Header.Set("Sec-Fetch-Site", site)
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}
	for _, tc := range []struct {
		token, origin, site string
		cookie              *http.Cookie
	}{
		{"wrong", "http://localhost:8080", "same-origin", c},
		{token, "http://foreign.test", "cross-site", c},
		{token, "http://localhost:8080", "same-site", c},
		{token, "null", "", c},
		{token, "http://localhost:8080", "same-origin", nil},
	} {
		if w := post(samplePassword, tc.token, tc.origin, tc.site, tc.cookie); w.Code != 403 {
			t.Fatalf("invalid form accepted: %d", w.Code)
		}
	}
	w := post("wrong", token, "http://localhost:8080", "same-origin", c)
	if w.Code != 401 || w.Header().Get("Retry-After") != "1" || !strings.Contains(w.Body.String(), "Passwort ungültig") {
		t.Fatal("native login failure contract")
	}
	if w := post(samplePassword, token, "http://localhost:8080", "same-origin", c); w.Code != 429 {
		t.Fatal("native rate limit bypassed")
	}
	if w := authRequest(s, "POST", "/api/login", `{"password":"`+samplePassword+`"}`, nil, ""); w.Code != 429 {
		t.Fatal("JSON route bypasses native rate limit")
	}
	a := s.auth.attempts["127.0.0.1"]
	a.until = time.Now().Add(-time.Second)
	s.auth.attempts["127.0.0.1"] = a
	w = post(samplePassword, token, "http://localhost:8080", "same-origin", c)
	if w.Code != 303 || w.Header().Get("Location") != "/" || strings.Contains(w.Body.String(), samplePassword) {
		t.Fatal("native redirect contract")
	}
	var session *http.Cookie
	for _, cookie := range w.Result().Cookies() {
		if cookie.Name == sessionCookie {
			session = cookie
		}
	}
	if session == nil || !session.HttpOnly || session.SameSite != http.SameSiteStrictMode {
		t.Fatal("native session cookie missing")
	}
	dash := authRequest(s, "GET", "/", "", session, "")
	if dash.Code != 200 || !strings.Contains(dash.Header().Get("Content-Security-Policy"), "form-action 'none'") {
		t.Fatal("native session or dashboard CSP")
	}
}
