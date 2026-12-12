package tr064

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"net"
	"time"
)

type CertificateObservation struct {
	Fingerprint string    `json:"fingerprint"`
	NotBefore   time.Time `json:"not_before"`
	NotAfter    time.Time `json:"not_after"`
	Trust       string    `json:"trust"`
}

var errObservationComplete = errors.New("certificate_observed_not_trusted")

// ObserveCertificate performs only a bounded TLS handshake to the resolved,
// approved HTTPS endpoint. It deliberately aborts certificate verification;
// no HTTP request, credentials or application bytes are sent. Observation
// is not authentication and must never establish a pin automatically.
func ObserveCertificate(ctx context.Context, endpoint string) (CertificateObservation, error) {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	c, err := New(ctx, endpoint, Credentials{}, "")
	if err != nil {
		return CertificateObservation{}, err
	}
	defer c.Close()
	if c.base.Scheme != "https" {
		return CertificateObservation{}, ErrTarget
	}
	d := &net.Dialer{Timeout: 3 * time.Second}
	conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(c.ip.String(), c.base.Port()))
	if err != nil {
		return CertificateObservation{}, TransportClass(err)
	}
	defer conn.Close()
	return observeHandshake(ctx, conn, c.base.Hostname())
}

func observeHandshake(ctx context.Context, conn net.Conn, name string) (CertificateObservation, error) {
	var observed CertificateObservation
	t := tls.Client(conn, &tls.Config{
		MinVersion: tls.VersionTLS12, ServerName: name,
		InsecureSkipVerify: true, // observation only; callback always rejects
		VerifyConnection: func(cs tls.ConnectionState) error {
			if len(cs.PeerCertificates) == 0 {
				return ErrTLSCertificate
			}
			leaf := cs.PeerCertificates[0]
			sum := sha256.Sum256(leaf.Raw)
			observed = CertificateObservation{Fingerprint: hex.EncodeToString(sum[:]), NotBefore: leaf.NotBefore.UTC(), NotAfter: leaf.NotAfter.UTC(), Trust: "unverified"}
			return errObservationComplete
		},
	})
	err := t.HandshakeContext(ctx)
	if errors.Is(err, errObservationComplete) && observed.Fingerprint != "" {
		return observed, nil
	}
	if err == nil {
		return CertificateObservation{}, ErrTLSCertificate
	}
	return CertificateObservation{}, TransportClass(err)
}
