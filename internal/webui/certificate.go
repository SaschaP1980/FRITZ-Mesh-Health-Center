package webui

import (
	"bytes"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"time"
)

const maxCertificateBytes = 32 << 10

type certificateInfo struct {
	Fingerprint string    `json:"fingerprint"`
	NotBefore   time.Time `json:"not_before"`
	NotAfter    time.Time `json:"not_after"`
}

// inspectCertificate parses one locally selected DER or PEM leaf certificate.
// It does not establish trust, fetch a remote certificate or alter OS trust.
func inspectCertificate(data []byte, now time.Time) (certificateInfo, error) {
	if len(data) == 0 || len(data) > maxCertificateBytes {
		return certificateInfo{}, errors.New("certificate_size_invalid")
	}
	der := data
	trimmed := bytes.TrimSpace(data)
	if bytes.HasPrefix(trimmed, []byte("-----BEGIN ")) {
		block, rest := pem.Decode(trimmed)
		if block == nil || !bytes.HasPrefix(trimmed, []byte("-----BEGIN CERTIFICATE-----")) || block.Type != "CERTIFICATE" || len(block.Headers) != 0 || len(bytes.TrimSpace(rest)) != 0 {
			return certificateInfo{}, errors.New("single_certificate_required")
		}
		der = block.Bytes
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return certificateInfo{}, errors.New("certificate_invalid")
	}
	if now.Before(cert.NotBefore) || now.After(cert.NotAfter) {
		return certificateInfo{}, errors.New("certificate_outside_validity")
	}
	sum := sha256.Sum256(cert.Raw)
	return certificateInfo{Fingerprint: hex.EncodeToString(sum[:]), NotBefore: cert.NotBefore.UTC(), NotAfter: cert.NotAfter.UTC()}, nil
}
