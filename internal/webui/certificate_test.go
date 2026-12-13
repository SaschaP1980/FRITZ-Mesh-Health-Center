package webui

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCertificateImportDERAndPEM(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer srv.Close()
	cert := srv.Certificate()
	now := cert.NotBefore.Add(cert.NotAfter.Sub(cert.NotBefore) / 2)
	der := cert.Raw
	encoded := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	sum := sha256.Sum256(der)
	for _, data := range [][]byte{der, encoded} {
		info, err := inspectCertificate(data, now)
		if err != nil || info.Fingerprint != hex.EncodeToString(sum[:]) {
			t.Fatalf("certificate hash: %v", err)
		}
	}
	for _, data := range [][]byte{nil, bytes.Repeat([]byte{1}, maxCertificateBytes+1), append(append([]byte{}, encoded...), encoded...), append(append([]byte{}, der...), 0), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})} {
		if _, err := inspectCertificate(data, now); err == nil {
			t.Fatal("invalid or ambiguous certificate accepted")
		}
	}
	if _, err := inspectCertificate(der, cert.NotAfter.AddDate(0, 0, 1)); err == nil {
		t.Fatal("expired certificate accepted")
	}
}
