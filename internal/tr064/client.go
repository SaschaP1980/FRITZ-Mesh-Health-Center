// Package tr064 implements a bounded read-only client for one explicitly approved LAN target.
package tr064

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/model"
)

const maxBody = 4 << 20

var (
	ErrTarget    = errors.New("target_not_approved")
	ErrTransport = errors.New("transport_error")
	ErrResponse  = errors.New("invalid_response")
	ErrAuth      = errors.New("authentication_required_or_rejected")
	ErrDenied    = errors.New("action_not_allowlisted")
	ErrLimit     = errors.New("response_limit")
)

type Credentials struct {
	Username string
	Password string
}

type Client struct {
	base        *url.URL
	http        *http.Client
	ip          netip.Addr
	credentials Credentials
	lastRequest time.Time
	trustMode   string
	fingerprint string
	lastAuth    *model.AuthDiagnostic
	authBlocked bool
}

func localAddress(ip netip.Addr) bool {
	return ip.IsValid() && !ip.IsLoopback() && ip.IsPrivate() && !ip.IsMulticast() && !ip.IsUnspecified() && ip.Zone() == ""
}

// ValidateEndpoint checks syntax and the credential/pin transport policy without IO.
func ValidateEndpoint(endpoint string, credentials Credentials, fingerprint string) error {
	_, err := validateEndpoint(endpoint, credentials, fingerprint)
	return err
}

func validateEndpoint(endpoint string, credentials Credentials, fingerprint string) (*url.URL, error) {
	u, err := url.Parse(endpoint)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") || u.Opaque != "" {
		return nil, ErrTarget
	}
	if credentials.Password != "" && u.Scheme != "https" {
		return nil, ErrAuth
	}
	if !(u.Scheme == "http" && u.Port() == "49000" || u.Scheme == "https" && u.Port() == "49443") {
		return nil, ErrTarget
	}
	if credentials.Username != "" && u.Scheme != "https" {
		return nil, ErrAuth
	}
	if fingerprint != "" && u.Scheme != "https" {
		return nil, ErrTarget
	}
	if fingerprint != "" {
		pin, err := hex.DecodeString(strings.ReplaceAll(strings.TrimSpace(fingerprint), ":", ""))
		if err != nil || len(pin) != sha256.Size {
			return nil, ErrPinInvalid
		}
	}
	return u, nil
}

// New pins the connection to exactly one private address resolved at creation.
// No proxy, redirects, automatic credential forwarding or TLS downgrade.
// An optional fingerprint is a user-confirmed SHA-256 DER leaf pin, not TOFU.
func New(ctx context.Context, endpoint string, credentials Credentials, fingerprint string) (*Client, error) {
	u, err := validateEndpoint(endpoint, credentials, fingerprint)
	if err != nil {
		return nil, err
	}
	addrs, err := net.DefaultResolver.LookupNetIP(ctx, "ip4", u.Hostname())
	if err != nil {
		return nil, TransportClass(err)
	}
	if len(addrs) != 1 || !localAddress(addrs[0].Unmap()) {
		return nil, ErrTarget
	}
	return newClientAt(u, addrs[0].Unmap(), credentials, fingerprint)
}

// newClientAt shares the existing TLS and address-pinning machinery with the
// dedicated Web session transport. Callers must validate the approved origin.
func newClientAt(u *url.URL, ip netip.Addr, credentials Credentials, fingerprint string) (*Client, error) {
	if u == nil || !localAddress(ip) {
		return nil, ErrTarget
	}
	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12, ServerName: u.Hostname()}
	mode := "https_pki"
	if u.Scheme == "http" {
		mode = "http_unauthenticated"
	}
	if fingerprint != "" {
		mode = "https_pinned"
		pin, err := hex.DecodeString(strings.ReplaceAll(strings.TrimSpace(fingerprint), ":", ""))
		if err != nil || len(pin) != sha256.Size {
			return nil, ErrPinInvalid
		}
		// Explicit out-of-band pin verification replaces PKI validation for this single target.
		tlsConfig.InsecureSkipVerify = true
		tlsConfig.VerifyConnection = func(cs tls.ConnectionState) error {
			if len(cs.PeerCertificates) == 0 {
				return ErrTLSCertificate
			}
			leaf := cs.PeerCertificates[0]
			sum := sha256.Sum256(leaf.Raw)
			if subtle.ConstantTimeCompare(pin, sum[:]) != 1 {
				return ErrPinMismatch
			}
			if time.Now().Before(leaf.NotBefore) || time.Now().After(leaf.NotAfter) {
				return ErrTLSCertificate
			}
			return nil
		}
	}
	dialer := &net.Dialer{Timeout: 3 * time.Second}
	tr := &http.Transport{
		Proxy: nil, TLSClientConfig: tlsConfig, TLSHandshakeTimeout: 4 * time.Second,
		ResponseHeaderTimeout: 5 * time.Second, MaxResponseHeaderBytes: 64 << 10,
		DisableCompression: true, MaxConnsPerHost: 1,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			if addr != u.Host {
				return nil, ErrTarget
			}
			return dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), u.Port()))
		},
	}
	return &Client{base: u, ip: ip, credentials: credentials, trustMode: mode, fingerprint: fingerprint, http: &http.Client{
		Transport: tr, Timeout: 8 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return ErrRedirect },
	}}, nil
}

func (c *Client) Close()              { c.http.CloseIdleConnections() }
func (c *Client) Address() netip.Addr { return c.ip }
func (c *Client) TrustMode() string   { return c.trustMode }

func (c *Client) resolve(path string) (*url.URL, error) {
	u, err := url.Parse(path)
	if err != nil || u.User != nil || u.Fragment != "" || u.Opaque != "" || u.RawPath != "" || strings.ContainsAny(u.Path, "%\\") {
		return nil, ErrTarget
	}
	v := c.base.ResolveReference(u)
	if v.Scheme != c.base.Scheme || v.Host != c.base.Host || !strings.HasPrefix(v.Path, "/") {
		return nil, ErrTarget
	}
	return v, nil
}

// do spaces sequential request starts, including digest retries, to limit device load.
func (c *Client) do(req *http.Request) (*http.Response, error) {
	if wait := time.Until(c.lastRequest.Add(100 * time.Millisecond)); wait > 0 {
		timer := time.NewTimer(wait)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-req.Context().Done():
			return nil, req.Context().Err()
		}
	}
	c.lastRequest = time.Now()
	return c.http.Do(req)
}

func (c *Client) request(ctx context.Context, method, path, soapAction string, payload []byte, auth bool) (_ []byte, resultErr error) {
	var diagnostic *model.AuthDiagnostic
	if auth {
		diagnostic = &model.AuthDiagnostic{Outcome: "not_tested"}
		c.lastAuth = diagnostic
		defer func() {
			if resultErr != nil {
				diagnostic.Outcome = Code(resultErr)
				if AuthTerminal(resultErr) {
					c.authBlocked = true
				}
			} else if diagnostic.RetryAttempted {
				diagnostic.Outcome = "digest_http_200"
			} else {
				diagnostic.Outcome = "http_200_without_challenge"
			}
		}()
	}
	u, err := c.resolve(path)
	if err != nil {
		return nil, err
	}
	makeRequest := func() (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, method, u.String(), bytes.NewReader(payload))
		if err != nil {
			return nil, ErrTarget
		}
		if soapAction != "" {
			req.Header.Set("SOAPAction", soapAction)
			req.Header.Set("Content-Type", "text/xml; charset=utf-8")
		}
		return req, nil
	}
	req, err := makeRequest()
	if err != nil {
		return nil, err
	}
	res, err := c.do(req)
	if err != nil {
		return nil, TransportClass(err)
	}
	if diagnostic != nil {
		diagnostic.InitialHTTPStatus = res.StatusCode
		diagnostic.FinalHTTPStatus = res.StatusCode
		diagnostic.Scheme = "none"
	}
	if res.StatusCode == http.StatusUnauthorized && auth {
		challenge, challengeErr := chooseDigest(res.Header.Values("WWW-Authenticate"), diagnostic)
		res.Body.Close()
		if c.authBlocked {
			return nil, ErrAuthSuppressed
		}
		if c.credentials.Username == "" || c.credentials.Password == "" {
			return nil, ErrAuthMissing
		}
		if c.base.Scheme != "https" {
			return nil, ErrAuth
		}
		if challengeErr != nil {
			return nil, challengeErr
		}
		req, err = makeRequest()
		if err != nil {
			return nil, err
		}
		header, err := digestHeader(challenge, method, u.RequestURI(), c.credentials)
		if err != nil {
			return nil, ErrAuthChallenge
		}
		req.Header.Set("Authorization", header)
		diagnostic.RetryAttempted = true
		diagnostic.FinalHTTPStatus = 0
		res, err = c.do(req)
		if err != nil {
			return nil, TransportClass(err)
		}
		diagnostic.FinalHTTPStatus = res.StatusCode
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusUnauthorized:
		if diagnostic != nil && diagnostic.RetryAttempted {
			return nil, ErrAuthRejected
		}
		return nil, ErrHTTPUnauthorized
	case http.StatusForbidden:
		return nil, ErrHTTPForbidden
	case http.StatusServiceUnavailable:
		return nil, ErrHTTPUnavailable
	}
	if auth && res.StatusCode == http.StatusInternalServerError {
		body, readErr := io.ReadAll(io.LimitReader(res.Body, maxBody+1))
		if readErr != nil {
			return nil, TransportClass(readErr)
		}
		if len(body) > maxBody {
			return nil, ErrLimit
		}
		if fault := c.classifySOAPFault(body); fault != nil {
			return nil, fault
		}
		return nil, ErrHTTPServer
	}
	if res.StatusCode != 200 {
		switch {
		case res.StatusCode >= 300 && res.StatusCode < 400:
			return nil, ErrRedirect
		case res.StatusCode >= 400 && res.StatusCode < 500:
			return nil, ErrHTTPClient
		case res.StatusCode >= 500 && res.StatusCode < 600:
			return nil, ErrHTTPServer
		default:
			return nil, ErrHTTPUnexpected
		}
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxBody+1))
	if err != nil {
		return nil, TransportClass(err)
	}
	if len(body) > maxBody {
		return nil, ErrLimit
	}
	return body, nil
}
