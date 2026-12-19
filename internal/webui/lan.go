package webui

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"sync"
	"time"
)

const lanDirectory = "lan-v1"
const lanCAFile = "fmhc-ca.crt"
const lanStateFile = "admin-state.json"

// LANAccess is initialized offline, before any wildcard listener exists.
// The password is random (192 bits), stored only as a SHA-256 verifier.
// Windows protects the CA private key with current-user DPAPI; on Unix
// the independent TLS key is restricted to the service account (0700/0600).
type LANAccess struct {
	ca          *x509.Certificate
	key         *ecdsa.PrivateKey
	mu          sync.Mutex
	leaves      map[string]cachedLeaf
	authMu      sync.Mutex
	statePath   string
	state       lanState
	stateBytes  []byte
	cacheKey    [32]byte
	cachedProof [32]byte
	cached      bool
	nextAttempt time.Time
}

type cachedLeaf struct {
	cert    *tls.Certificate
	expires time.Time
}

type lanState struct {
	Version    int    `json:"version"`
	Verifier   []byte `json:"verifier"`
	Cert       []byte `json:"certificate"`
	Key        []byte `json:"key"`
	Salt       []byte `json:"salt,omitempty"`
	Iterations int    `json:"iterations,omitempty"`
}

func serialNumber() (*big.Int, error) {
	return rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
}

// InitLAN creates one dedicated CA and a separate high-entropy administrator
// password. It never replaces existing material; the caller explicitly
// displays the password once, not as part of normal server diagnostics.
func InitLAN(dir string) (password, certPath string, err error) {
	root := filepath.Join(dir, lanDirectory)
	if err = os.MkdirAll(dir, 0700); err != nil {
		return "", "", err
	}
	if err = os.Mkdir(root, 0700); err != nil {
		return "", "", fmt.Errorf("LAN initialization: directory already exists or is inaccessible: %w", err)
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return "", "", err
	}
	serial, err := serialNumber()
	if err != nil {
		return "", "", err
	}
	now := time.Now()
	template := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: "FMHC local CA"},
		NotBefore:             now.Add(-5 * time.Minute),
		NotAfter:              now.AddDate(5, 0, 0),
		IsCA:                  true,
		BasicConstraintsValid: true,
		MaxPathLenZero:        true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return "", "", err
	}
	private, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return "", "", err
	}
	if runtime.GOOS == "windows" {
		private, err = nativeCredentialProtector().Protect(private)
		if err != nil {
			return "", "", errors.New("LAN initialization: DPAPI protection failed")
		}
	}
	random := make([]byte, 24)
	if _, err = rand.Read(random); err != nil {
		return "", "", err
	}
	password = hex.EncodeToString(random)
	hash := sha256.Sum256([]byte(password))
	state, err := json.Marshal(lanState{Version: 1, Verifier: hash[:], Cert: der, Key: private})
	if err != nil {
		return "", "", err
	}
	certPath = filepath.Join(root, lanCAFile)
	if err = os.WriteFile(certPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0600); err != nil {
		return "", "", err
	}
	if err = os.WriteFile(filepath.Join(root, lanStateFile), state, 0600); err != nil {
		return "", "", err
	}
	if _, err = LoadLAN(dir); err != nil {
		return "", "", err
	}
	return password, certPath, nil
}

func LoadLAN(dir string) (*LANAccess, error) {
	root := filepath.Join(dir, lanDirectory)
	info, err := os.Lstat(root)
	if err != nil || !info.IsDir() || (runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0) {
		return nil, errors.New("LAN security not initialized or directory permissions invalid; run --init-lan locally")
	}
	statePath := filepath.Join(root, lanStateFile)
	info, err = os.Lstat(statePath)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 64<<10 || (runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0) {
		return nil, errors.New("LAN security state missing or permissions invalid")
	}
	data, err := os.ReadFile(statePath)
	if err != nil {
		return nil, errors.New("LAN security state unreadable")
	}
	var state lanState
	if json.Unmarshal(data, &state) != nil || !validLANVerifier(state) {
		return nil, errors.New("LAN security state invalid")
	}
	ca, err := x509.ParseCertificate(state.Cert)
	now := time.Now()
	if err != nil || !ca.IsCA || !ca.BasicConstraintsValid || !ca.MaxPathLenZero ||
		now.Before(ca.NotBefore) || !now.Before(ca.NotAfter) || ca.CheckSignatureFrom(ca) != nil {
		return nil, errors.New("LAN CA invalid or expired")
	}
	public, err := os.ReadFile(filepath.Join(root, lanCAFile))
	if err != nil || !bytes.Equal(public, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: ca.Raw})) {
		return nil, errors.New("LAN CA public file missing or inconsistent")
	}
	private := state.Key
	if runtime.GOOS == "windows" {
		private, err = nativeCredentialProtector().Unprotect(private)
		if err != nil {
			return nil, errors.New("LAN key DPAPI unprotect failed")
		}
	}
	parsed, err := x509.ParsePKCS8PrivateKey(private)
	if err != nil {
		return nil, errors.New("LAN CA key invalid")
	}
	key, ok := parsed.(*ecdsa.PrivateKey)
	if !ok || !key.PublicKey.Equal(ca.PublicKey) {
		return nil, errors.New("LAN CA key mismatch")
	}
	access := &LANAccess{ca: ca, key: key, leaves: make(map[string]cachedLeaf), statePath: statePath, state: state, stateBytes: data}
	if _, err = rand.Read(access.cacheKey[:]); err != nil {
		return nil, errors.New("LAN authentication cache initialization failed")
	}
	return access, nil
}

// TLSConfig issues short-lived, IP-specific leaf certificates signed by the
// dedicated CA. DHCP changes need no configuration or CA replacement.
func (a *LANAccess) TLSConfig() *tls.Config {
	return &tls.Config{MinVersion: tls.VersionTLS12, GetCertificate: a.certificate}
}

func (a *LANAccess) certificate(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
	host, _, err := net.SplitHostPort(hello.Conn.LocalAddr().String())
	ip := net.ParseIP(host)
	if err != nil || ip.To4() == nil || (!ip.IsPrivate() && !ip.Equal(net.IPv4(127, 0, 0, 1))) {
		return nil, errors.New("LAN certificate: non-private IPv4 destination")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	if entry, ok := a.leaves[host]; ok && now.Add(time.Minute).Before(entry.expires) {
		return entry.cert, nil
	}
	if !now.Before(a.ca.NotAfter) {
		return nil, errors.New("LAN CA expired")
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	serial, err := serialNumber()
	if err != nil {
		return nil, err
	}
	expires := now.Add(24 * time.Hour)
	if a.ca.NotAfter.Before(expires) {
		expires = a.ca.NotAfter
	}
	template := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: "FMHC"},
		NotBefore:             now.Add(-5 * time.Minute),
		NotAfter:              expires,
		IPAddresses:           []net.IP{ip},
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, a.ca, &key.PublicKey, a.key)
	if err != nil {
		return nil, err
	}
	cert := &tls.Certificate{Certificate: [][]byte{der, a.ca.Raw}, PrivateKey: key}
	if len(a.leaves) >= 16 {
		a.leaves = make(map[string]cachedLeaf)
	}
	a.leaves[host] = cachedLeaf{cert: cert, expires: expires}
	return cert, nil
}

// lanRequestHost verifies the literal socket destination, rather than a
// client-controlled hostname or forwarded header. Both endpoints must be
// loopback or on the same directly connected private IPv4 subnet.
func lanRequestHost(r *http.Request, port string) bool {
	if r.TLS == nil {
		return false
	}
	local, ok := r.Context().Value(http.LocalAddrContextKey).(net.Addr)
	if !ok || local == nil {
		return false
	}
	destination, localPort, err := net.SplitHostPort(local.String())
	remote, _, remoteErr := net.SplitHostPort(r.RemoteAddr)
	if err != nil || remoteErr != nil || port != localPort || (r.Host != net.JoinHostPort(destination, port) && !(port == "443" && r.Host == destination)) {
		return false
	}
	dst, src := net.ParseIP(destination), net.ParseIP(remote)
	if dst.To4() == nil || src.To4() == nil {
		return false
	}
	if dst.Equal(net.IPv4(127, 0, 0, 1)) {
		return src.Equal(net.IPv4(127, 0, 0, 1))
	}
	if !dst.IsPrivate() || !src.IsPrivate() {
		return false
	}
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return false
	}
	for _, addr := range addrs {
		n, ok := addr.(*net.IPNet)
		if ok && n.IP.Equal(dst) && n.Contains(src) {
			return true
		}
	}
	return false
}

func NewLAN(port int, run RunFunc, exit func(), access *LANAccess) (*Server, error) {
	if port < 1 || port > 65535 || access == nil || access.ca == nil || access.key == nil {
		return nil, errors.New("LAN security configuration required")
	}
	s, err := New(net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), run, exit)
	if err != nil {
		return nil, err
	}
	s.lan = access
	s.lanPort = strconv.Itoa(port)
	return s, nil
}

func requestOrigin(scheme, host string) string {
	name, port, err := net.SplitHostPort(host)
	if err == nil && ((scheme == "http" && port == "80") || (scheme == "https" && port == "443")) {
		host = name
	}
	return scheme + "://" + host
}

// LANURLs returns current private IPv4 addresses for display, not authorization.
func LANURLs(port string) []string {
	urls := []string{}
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return urls
	}
	for _, addr := range addrs {
		if n, ok := addr.(*net.IPNet); ok && n.IP.To4() != nil && n.IP.IsPrivate() {
			urls = append(urls, "https://"+net.JoinHostPort(n.IP.String(), port)+"/")
		}
	}
	sort.Strings(urls)
	return urls
}
