package tr064

import (
	"context"
	"crypto/pbkdf2"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// WebSession is a separate HTTPS session on the Web API of an already
// approved device. It is not a generic HTTP writer and cannot mutate WLAN
// settings. No credentials, SID, URI or raw response are exported by errors.
type WebSession struct {
	client        *Client
	sid           string
	reconnectUsed bool
}

const webSessionPath = "/login_sid.lua"
const webWLANList = "/api/v0/generic/wlan/wlanlist"
const webLANList = "/api/v0/generic/landevice"

var (
	errWebLoginBlocked = errors.New("web_login_blocked")
	errWebChallenge    = errors.New("web_challenge_invalid")
	errWebLogout       = errors.New("web_logout_unverified")
)

func webClient(approved *Client) (*Client, error) {
	if approved == nil || approved.base == nil || approved.base.Scheme != "https" || approved.base.Port() != "49443" ||
		!approved.ip.Is4() || !localAddress(approved.ip) || approved.authBlocked ||
		(approved.trustMode != "https_pinned" && approved.trustMode != "https_pki") ||
		approved.trustMode == "https_pinned" && approved.fingerprint == "" {
		return nil, ErrTarget
	}
	u := &url.URL{Scheme: "https", Host: net.JoinHostPort(approved.base.Hostname(), "443")}
	// Never resolve the host again or take a Web URL from a browser request.
	// An approved pin is reused only when the Web endpoint presents that
	// same leaf. A different leaf cannot overwrite the TR-064 trust record.
	c, err := newClientAt(u, approved.ip, approved.credentials, approved.fingerprint)
	if err != nil {
		return nil, err
	}
	c.http.Transport.(*http.Transport).DisableKeepAlives = true
	return c, nil
}

type webLoginInfo struct {
	XMLName   xml.Name `xml:"SessionInfo"`
	SIDs      []string `xml:"SID"`
	Challenge []string `xml:"Challenge"`
	BlockTime []string `xml:"BlockTime"`
}

func parseWebLogin(raw []byte) (webLoginInfo, error) {
	var v webLoginInfo
	if xml.Unmarshal(raw, &v) != nil || len(v.SIDs) != 1 || len(v.Challenge) > 1 || len(v.BlockTime) > 1 {
		return webLoginInfo{}, ErrResponse
	}
	return v, nil
}

func validWebSID(s string) bool {
	b, err := hex.DecodeString(s)
	return err == nil && len(b) == 8 && s != "0000000000000000"
}

func webChallengeResponse(ctx context.Context, challenge, password string) (string, error) {
	p := strings.Split(challenge, "$")
	if len(p) != 5 || p[0] != "2" || len(challenge) > 512 || password == "" {
		return "", errWebChallenge
	}
	iterations := func(s string) (int, error) {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > 2000000 || strconv.Itoa(n) != s {
			return 0, errWebChallenge
		}
		return n, nil
	}
	salt := func(s string) ([]byte, error) {
		b, err := hex.DecodeString(s)
		if err != nil || len(b) == 0 || len(b) > 64 {
			return nil, errWebChallenge
		}
		return b, nil
	}
	i1, e1 := iterations(p[1])
	s1, e2 := salt(p[2])
	i2, e3 := iterations(p[3])
	s2, e4 := salt(p[4])
	if e1 != nil || e2 != nil || e3 != nil || e4 != nil || ctx.Err() != nil {
		return "", errWebChallenge
	}
	h1, err := pbkdf2.Key(sha256.New, password, s1, i1, 32)
	if err != nil {
		return "", errWebChallenge
	}
	defer clear(h1)
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	h2, err := pbkdf2.Key(sha256.New, string(h1), s2, i2, 32)
	if err != nil {
		return "", errWebChallenge
	}
	defer clear(h2)
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	return p[4] + "$" + hex.EncodeToString(h2), nil
}

// OpenWebSession inherits the approved device's address and TLS trust, and
// performs the fixed FRITZ!OS v2 challenge exchange. There is no HTTP fallback,
// legacy login, second authentication attempt or automatic trust enrollment.
func OpenWebSession(ctx context.Context, approved *Client) (*WebSession, error) {
	c, err := webClient(approved)
	TraceReconnect(ctx, "web_origin", err)
	if err != nil {
		return nil, err
	}
	return openWebSession(ctx, c)
}

func openWebSession(ctx context.Context, c *Client) (session *WebSession, failure error) {
	defer func() { TraceReconnect(ctx, "web_session", failure) }()
	success := false
	defer func() {
		if !success {
			c.Close()
		}
	}()
	if c.credentials.Username == "" || c.credentials.Password == "" {
		return nil, ErrAuthMissing
	}
	s := &WebSession{client: c}
	raw, err := s.request(ctx, "challenge", nil)
	if err != nil {
		return nil, err
	}
	v, err := parseWebLogin(raw)
	clear(raw)
	if err != nil || len(v.Challenge) != 1 || len(v.BlockTime) != 1 || v.SIDs[0] != "0000000000000000" {
		return nil, errWebChallenge
	}
	TraceReconnect(ctx, "challenge_parse", nil)
	if v.BlockTime[0] != "0" {
		return nil, errWebLoginBlocked
	}
	answer, err := webChallengeResponse(ctx, v.Challenge[0], c.credentials.Password)
	if err != nil {
		return nil, err
	}
	TraceReconnect(ctx, "challenge_response", nil)
	form := url.Values{"username": {c.credentials.Username}, "response": {answer}}
	raw, err = s.request(ctx, "login", form)
	c.credentials = Credentials{}
	if err != nil {
		return nil, err
	}
	v, err = parseWebLogin(raw)
	clear(raw)
	if err != nil || !validWebSID(v.SIDs[0]) {
		return nil, ErrAuthRejected
	}
	s.sid = v.SIDs[0]
	success = true
	return s, nil
}

// ReadWLANStations and ReadLANDevices are bounded fixed-path reads. The
// result is private adapter evidence, not a public report or durable data.
func (s *WebSession) ReadWLANStations(ctx context.Context) ([]byte, error) {
	return s.request(ctx, "wlan", nil)
}

func (s *WebSession) ReadLANDevices(ctx context.Context) ([]byte, error) {
	return s.request(ctx, "lan", nil)
}

// Close invalidates the local SID even if the bounded remote logout fails.
func (s *WebSession) Close(ctx context.Context) error {
	if s == nil || s.client == nil {
		return nil
	}
	defer s.client.Close()
	if s.sid == "" {
		return nil
	}
	defer func() { s.sid = "" }()
	raw, err := s.request(ctx, "logout", url.Values{"logout": {"1"}, "sid": {s.sid}})
	if err != nil {
		return errWebLogout
	}
	v, err := parseWebLogin(raw)
	clear(raw)
	if err != nil || v.SIDs[0] != "0000000000000000" {
		return errWebLogout
	}
	return nil
}

func (s *WebSession) request(ctx context.Context, action string, form url.Values) (data []byte, failure error) {
	status := 0
	started := time.Now()
	defer func() { traceReconnectHTTP(ctx, "http_"+action, failure, status, started) }()
	if s == nil || s.client == nil || ctx.Err() != nil {
		return nil, ErrTarget
	}
	method, path, authorized := http.MethodGet, "", false
	switch action {
	case "challenge":
		path = webSessionPath + "?version=2"
	case "login":
		method, path = http.MethodPost, webSessionPath+"?version=2"
	case "logout":
		method, path, authorized = http.MethodPost, webSessionPath, true
	case "wlan":
		path, authorized = webWLANList, true
	case "lan":
		path, authorized = webLANList, true
	default:
		return nil, ErrDenied
	}
	if authorized && !validWebSID(s.sid) {
		return nil, ErrAuth
	}
	u, err := s.client.resolve(path)
	if err != nil || u.Scheme != "https" || u.Port() != "443" {
		return nil, ErrTarget
	}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), strings.NewReader(form.Encode()))
	if err != nil {
		return nil, ErrTarget
	}
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if authorized && action != "logout" {
		req.Header.Set("Authorization", "AVM-SID "+s.sid)
	}
	res, err := s.client.do(req)
	if err != nil {
		return nil, TransportClass(err)
	}
	defer res.Body.Close()
	status = res.StatusCode
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized:
		return nil, ErrHTTPUnauthorized
	case http.StatusForbidden:
		return nil, ErrHTTPForbidden
	default:
		return nil, ErrResponse
	}
	limit := int64(maxBody)
	if action == "challenge" || action == "login" || action == "logout" {
		limit = 64 << 10
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		return nil, TransportClass(err)
	}
	if int64(len(b)) > limit {
		clear(b)
		return nil, ErrLimit
	}
	return b, nil
}
