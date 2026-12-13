package tr064

import (
	"encoding/xml"
	"errors"
	"strconv"
	"strings"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/model"
)

var (
	ErrHTTPUnauthorized = errors.New("http_unauthorized")
	ErrAuthMissing      = errors.New("auth_credentials_missing")
	ErrAuthUnsupported  = errors.New("auth_challenge_unsupported")
	ErrAuthChallenge    = errors.New("auth_challenge_invalid")
	ErrAuthRejected     = errors.New("auth_digest_rejected")
	ErrAuthSuppressed   = errors.New("auth_retry_suppressed")
	ErrHTTPForbidden    = errors.New("http_forbidden")
	ErrHTTPUnavailable  = errors.New("http_service_unavailable")
	ErrSOAPFault        = errors.New("soap_fault")
	ErrSOAPUnauthorized = errors.New("soap_not_authorized")
)

// AuthTerminal is a policy decision to stop additional protected reads,
// not a finding that a username or password is wrong.
func AuthTerminal(err error) bool {
	for _, e := range []error{ErrAuth, ErrHTTPUnauthorized, ErrAuthMissing, ErrAuthUnsupported, ErrAuthChallenge, ErrAuthRejected, ErrAuthSuppressed, ErrHTTPForbidden, ErrHTTPUnavailable, ErrSOAPUnauthorized} {
		if errors.Is(err, e) {
			return true
		}
	}
	return false
}

// LastAuthentication is a snapshot of the last SOAP attempt. The caller
// serializes all requests; no raw server header or credential is retained here.
func (c *Client) LastAuthentication() *model.AuthDiagnostic {
	if c.lastAuth == nil {
		return nil
	}
	d := *c.lastAuth
	return &d
}

// chooseDigest accepts exactly one standalone Digest challenge. Other standalone
// schemes are never used. Combined/ambiguous challenges fail closed.
func chooseDigest(headers []string, d *model.AuthDiagnostic) (string, error) {
	var challenge string
	d.Scheme = "none"
	for _, h := range headers {
		h = strings.TrimSpace(h)
		if h == "" {
			continue
		}
		if len(h) >= 7 && strings.EqualFold(h[:7], "Digest ") {
			if challenge != "" {
				d.Scheme = "digest"
				return "", ErrAuthChallenge
			}
			challenge = h
			d.Scheme = "digest"
		} else if challenge == "" {
			d.Scheme = "other"
		}
	}
	if challenge == "" {
		if d.Scheme == "none" {
			return "", ErrAuthChallenge
		}
		return "", ErrAuthUnsupported
	}
	p, err := digestFields(challenge)
	if err != nil || p["realm"] == "" || p["nonce"] == "" {
		return "", ErrAuthChallenge
	}
	alg := strings.ToUpper(p["algorithm"])
	switch alg {
	case "", "MD5":
		d.Algorithm = "MD5"
	case "SHA-256":
		d.Algorithm = alg
	default:
		d.Algorithm = "unsupported"
	}
	d.QOP = "none"
	if p["qop"] != "" {
		d.QOP = "unsupported"
		for _, q := range strings.Split(p["qop"], ",") {
			if strings.TrimSpace(q) == "auth" {
				d.QOP = "auth"
			}
		}
	}
	if d.Algorithm == "unsupported" || d.QOP == "unsupported" || strings.EqualFold(p["userhash"], "true") {
		return "", ErrAuthUnsupported
	}
	return challenge, nil
}

// SOAP fault codes are separate from HTTP statuses. Keep only a fixed set
// of standardized UPnP error numbers; no fault string or arbitrary number.
func soapFault(data []byte) (int, bool) {
	var root struct {
		XMLName xml.Name `xml:"http://schemas.xmlsoap.org/soap/envelope/ Envelope"`
		Fault   *struct {
			Code string `xml:"detail>UPnPError>errorCode"`
		} `xml:"Body>Fault"`
	}
	if len(data) > maxBody || xml.Unmarshal(data, &root) != nil || root.Fault == nil {
		return 0, false
	}
	n, _ := strconv.Atoi(strings.TrimSpace(root.Fault.Code))
	switch n {
	case 401, 402, 501, 600, 601, 602, 603, 604, 605, 606, 607, 608, 609, 610, 611, 612:
		return n, true
	default:
		return 0, true
	}
}

func (c *Client) classifySOAPFault(data []byte) error {
	n, ok := soapFault(data)
	if !ok {
		return nil
	}
	if c.lastAuth != nil {
		c.lastAuth.SOAPFaultCode = n
	}
	err := ErrSOAPFault
	if n == 606 {
		err = ErrSOAPUnauthorized
		c.authBlocked = true
	}
	if c.lastAuth != nil {
		c.lastAuth.Outcome = Code(err)
	}
	return err
}
