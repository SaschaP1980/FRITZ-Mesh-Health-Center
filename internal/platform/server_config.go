package platform

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"
)

const ServerConfigFilename = "fmhc.ini"
const maxServerConfigBytes = 4096

// ServerConfig defines the platform-independent IPv4 binding contract.
// A parsed configuration does not authorize network access.
type ServerConfig struct {
	LocalhostOnly bool
	Port          int
}

// ListenAddress maps the two supported modes to an exact IPv4 socket address.
// The caller must enforce the security prerequisites before listening.
func (c ServerConfig) ListenAddress() (string, error) {
	if c.Port < 1 || c.Port > 65535 {
		return "", errors.New("server config: Port must be between 1 and 65535")
	}
	host := "127.0.0.1"
	if !c.LocalhostOnly {
		host = "0.0.0.0"
	}
	return net.JoinHostPort(host, strconv.Itoa(c.Port)), nil
}

// ServerConfigPath resolves the configuration next to the actual executable,
// not the working directory. Symlinked launchers use the executable target.
func ServerConfigPath(executable string) (string, error) {
	if !filepath.IsAbs(executable) {
		return "", errors.New("server config: executable path must be absolute")
	}
	resolved, err := filepath.EvalSymlinks(executable)
	if err != nil {
		return "", fmt.Errorf("server config: resolve executable: %w", err)
	}
	return filepath.Join(filepath.Dir(resolved), ServerConfigFilename), nil
}

// LoadServerConfig reads the shared config without creating or changing files.
// The startup policy for a missing file is the caller's responsibility.
func LoadServerConfig(executable string) (ServerConfig, error) {
	path, err := ServerConfigPath(executable)
	if err != nil {
		return ServerConfig{}, err
	}
	f, err := os.Open(path)
	if err != nil {
		return ServerConfig{}, fmt.Errorf("server config: open %s: %w", path, err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return ServerConfig{}, fmt.Errorf("server config: stat: %w", err)
	}
	if !info.Mode().IsRegular() {
		return ServerConfig{}, errors.New("server config: expected a regular file")
	}
	return ParseServerConfig(f)
}

// LoadOrCreateServerConfig creates the safe default only on first start.
// Existing, invalid or unreadable files are never replaced.
func LoadOrCreateServerConfig(executable string) (ServerConfig, error) {
	cfg, err := LoadServerConfig(executable)
	if err == nil || !errors.Is(err, os.ErrNotExist) {
		return cfg, err
	}
	path, err := ServerConfigPath(executable)
	if err != nil {
		return ServerConfig{}, err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if errors.Is(err, os.ErrExist) {
		return LoadServerConfig(executable)
	}
	if err != nil {
		return ServerConfig{}, fmt.Errorf("server config: create: %w", err)
	}
	_, writeErr := io.WriteString(f, "[Server]\nLocalhostOnly=true\nPort=8080\n")
	closeErr := f.Close()
	if writeErr != nil || closeErr != nil {
		return ServerConfig{}, errors.New("server config: default creation incomplete; correct fmhc.ini manually")
	}
	return LoadServerConfig(executable)
}

// ParseServerConfig accepts precisely one [Server] section and both required
// keys. Unknown or repeated keys/sections are errors, never implicit defaults.
func ParseServerConfig(r io.Reader) (ServerConfig, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxServerConfigBytes+1))
	if err != nil {
		return ServerConfig{}, fmt.Errorf("server config: read: %w", err)
	}
	if len(data) > maxServerConfigBytes {
		return ServerConfig{}, errors.New("server config: file too large")
	}
	if !utf8.Valid(data) || strings.ContainsRune(string(data), 0) {
		return ServerConfig{}, errors.New("server config: expected UTF-8 text")
	}
	s := bufio.NewScanner(strings.NewReader(strings.TrimPrefix(string(data), "\uFEFF")))
	var cfg ServerConfig
	var section, seenLocal, seenPort bool
	lineNumber := 0
	for s.Scan() {
		lineNumber++
		line := strings.TrimSpace(s.Text())
		if line == "" || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "#") {
			continue
		}
		fail := func(reason string) (ServerConfig, error) {
			return ServerConfig{}, fmt.Errorf("server config: line %d: %s", lineNumber, reason)
		}
		if line == "[Server]" && !section {
			section = true
			continue
		}
		if !section {
			return fail("expected [Server] section")
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			return fail("expected a key=value entry")
		}
		switch strings.TrimSpace(key) {
		case "LocalhostOnly":
			if seenLocal {
				return fail("duplicate LocalhostOnly")
			}
			seenLocal = true
			switch strings.TrimSpace(value) {
			case "true":
				cfg.LocalhostOnly = true
			case "false":
				cfg.LocalhostOnly = false
			default:
				return fail("LocalhostOnly must be true or false")
			}
		case "Port":
			if seenPort {
				return fail("duplicate Port")
			}
			seenPort = true
			value = strings.TrimSpace(value)
			if value == "" || strings.IndexFunc(value, func(r rune) bool { return r < '0' || r > '9' }) >= 0 {
				return fail("Port must be a decimal integer")
			}
			port, err := strconv.Atoi(value)
			if err != nil || port < 1 || port > 65535 {
				return fail("Port must be between 1 and 65535")
			}
			cfg.Port = port
		default:
			return fail("unknown server setting")
		}
	}
	if err := s.Err(); err != nil {
		return ServerConfig{}, fmt.Errorf("server config: scan: %w", err)
	}
	if !section || !seenLocal || !seenPort {
		return ServerConfig{}, errors.New("server config: [Server], LocalhostOnly and Port are required")
	}
	return cfg, nil
}
