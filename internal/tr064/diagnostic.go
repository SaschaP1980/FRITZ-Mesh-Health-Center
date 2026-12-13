package tr064

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
)

var (
	ErrTLSUntrusted   = errors.New("tls_untrusted_root")
	ErrTLSHostname    = errors.New("tls_hostname_mismatch")
	ErrTLSCertificate = errors.New("tls_certificate_invalid")
	ErrTLSHandshake   = errors.New("tls_handshake_error")
	ErrPinInvalid     = errors.New("tls_pin_invalid")
	ErrPinMismatch    = errors.New("tls_pin_mismatch")
	ErrTrustStore     = errors.New("trust_store_failed")
	ErrTimeout        = errors.New("transport_timeout")
	ErrRefused        = errors.New("tcp_connection_refused")
	ErrDNS            = errors.New("dns_resolution_error")
	ErrRedirect       = errors.New("http_redirect_denied")
	ErrHTTPClient     = errors.New("http_client_error")
	ErrHTTPServer     = errors.New("http_server_error")
	ErrHTTPUnexpected = errors.New("http_unexpected_status")
)

// TransportClass returns only fixed diagnostic codes, never URLs, error strings
// or certificates. A generic network failure remains a generic failure.
func TransportClass(err error) error {
	if err == nil {
		return nil
	}
	for _, e := range []error{context.Canceled, ErrTarget, ErrPinInvalid, ErrPinMismatch, ErrTrustStore, ErrTLSCertificate, ErrRedirect} {
		if errors.Is(err, e) {
			return e
		}
	}
	var unknown x509.UnknownAuthorityError
	var hostname x509.HostnameError
	var invalid x509.CertificateInvalidError
	var verification *tls.CertificateVerificationError
	var record tls.RecordHeaderError
	var alert tls.AlertError
	var dns *net.DNSError
	var timeout net.Error
	switch {
	case errors.As(err, &unknown):
		return ErrTLSUntrusted
	case errors.As(err, &hostname):
		return ErrTLSHostname
	case errors.As(err, &invalid), errors.As(err, &verification):
		return ErrTLSCertificate
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &timeout) && timeout.Timeout():
		return ErrTimeout
	case errors.As(err, &dns):
		return ErrDNS
	case connectionRefused(err):
		return ErrRefused
	case errors.As(err, &record), errors.As(err, &alert):
		return ErrTLSHandshake
	default:
		return ErrTransport
	}
}

// AccessError identifies failures before a valid application response.
func AccessError(err error) bool {
	if AuthTerminal(err) && !errors.Is(err, ErrHTTPUnavailable) {
		return true
	}
	for _, e := range []error{ErrTarget, ErrTransport, ErrAuth, ErrTLSUntrusted, ErrTLSHostname, ErrTLSCertificate, ErrTLSHandshake, ErrPinInvalid, ErrPinMismatch, ErrTrustStore, ErrTimeout, ErrRefused, ErrDNS, ErrRedirect} {
		if errors.Is(err, e) {
			return true
		}
	}
	return false
}

// Code returns a safe error vocabulary for sanitized reports.
func Code(err error) string {
	for _, e := range []error{ErrTarget, ErrTransport, ErrResponse, ErrAuth, ErrDenied, ErrLimit, ErrTLSUntrusted, ErrTLSHostname, ErrTLSCertificate, ErrTLSHandshake, ErrPinInvalid, ErrPinMismatch, ErrTrustStore, ErrTimeout, ErrRefused, ErrDNS, ErrRedirect, ErrHTTPClient, ErrHTTPServer, ErrHTTPUnexpected, ErrHTTPUnauthorized, ErrAuthMissing, ErrAuthUnsupported, ErrAuthChallenge, ErrAuthRejected, ErrAuthSuppressed, ErrHTTPForbidden, ErrHTTPUnavailable, ErrSOAPFault, ErrSOAPUnauthorized} {
		if errors.Is(err, e) {
			return e.Error()
		}
	}
	if errors.Is(err, context.Canceled) {
		return "cancelled"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "budget_exceeded"
	}
	return "invalid_response"
}
