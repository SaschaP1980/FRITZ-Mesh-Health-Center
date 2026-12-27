package webui

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/app"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/history"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/platform"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/tr064"
)

const maxProfileBytes = 128 << 10

type localProfile struct {
	Version int        `json:"version"`
	Config  app.Config `json:"config"`
}

type profileStore struct {
	path      string
	protector CredentialProtector
}

func defaultProfileStore() *profileStore {
	dir, err := platform.DataDirectory("")
	if err != nil {
		return nil
	}
	return profileStoreAt(dir, 1, nativeCredentialProtector())
}

func profileStoreAt(dir string, version int, protector CredentialProtector) *profileStore {
	if protector == nil {
		return nil
	}
	return &profileStore{path: filepath.Join(dir, "setup-v"+strconv.Itoa(version)+protector.Info().Extension), protector: protector}
}

func (s *profileStore) available() bool {
	return s != nil && s.protector != nil && s.protector.Info().Available
}

func validateProfile(cfg app.Config) error {
	if cfg.ExtendedOnly {
		return errors.New("extended_discovery_not_a_profile")
	}
	if cfg.MeshOnly {
		return errors.New("mesh_telemetry_not_a_profile")
	}
	if cfg.LatencyOnly {
		return errors.New("latency_test_not_a_profile")
	}
	if cfg.AuthOnly {
		return errors.New("auth_test_not_a_profile")
	}
	if cfg.ThroughputOnly || cfg.ThroughputConfirmed {
		return errors.New("throughput_test_not_a_profile")
	}
	cfg.Confirmed = true // validate shape only; loading never authorizes IO
	if err := app.ValidateConfig(cfg); err != nil {
		return err
	}
	for _, t := range cfg.Targets {
		if err := tr064.ValidateEndpoint(t.Endpoint, tr064.Credentials{Username: t.Username, Password: t.Password}, t.Fingerprint); err != nil {
			return err
		}
	}
	return nil
}

func (s *profileStore) save(cfg app.Config, keepCredentials bool) error {
	if s == nil {
		return errors.New("profile_unavailable")
	}
	if err := validateProfile(cfg); err != nil {
		return err
	}
	cfg.Confirmed = false
	cfg.Vantage.Provenance = ""
	cfg.Targets = append([]app.Target(nil), cfg.Targets...)
	if !keepCredentials {
		for i := range cfg.Targets {
			cfg.Targets[i].Username = ""
			cfg.Targets[i].Password = ""
		}
	}
	raw, err := json.Marshal(localProfile{Version: 1, Config: cfg})
	if err != nil {
		return err
	}
	defer clear(raw)
	return s.writeProtected(raw)
}

func (s *profileStore) writeProtected(raw []byte) error {
	if !s.available() || len(raw) < 1 || len(raw) > maxProfileBytes {
		return errors.New("profile_unavailable")
	}
	protect := s.protector.Protect
	if p, ok := s.protector.(interface {
		protectFor(string, []byte) ([]byte, error)
	}); ok {
		protect = func(b []byte) ([]byte, error) { return p.protectFor(filepath.Base(s.path), b) }
	}
	sealed, err := protect(raw)
	if err != nil || len(sealed) < 1 || len(sealed) > maxProfileBytes {
		return errors.New("profile_protection_failed")
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0700); err != nil {
		return err
	}
	done, err := history.ReserveFileWrite(s.path, int64(len(sealed)))
	if err != nil {
		return err
	}
	committed := false
	defer func() { done(committed) }()
	file, err := os.CreateTemp(filepath.Dir(s.path), ".setup-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = file.Write(sealed)
	if err == nil {
		err = file.Sync()
	}
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	err = os.Rename(file.Name(), s.path)
	committed = err == nil
	return err
}

func (s *profileStore) readProtected() ([]byte, error) {
	if !s.available() {
		return nil, errors.New("profile_unavailable")
	}
	open := os.Open
	if provider, ok := s.protector.(interface {
		openProfile(string) (*os.File, error)
	}); ok {
		open = provider.openProfile
	}
	f, err := open(s.path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	sealed, err := io.ReadAll(io.LimitReader(f, maxProfileBytes+1))
	if err != nil || len(sealed) < 1 || len(sealed) > maxProfileBytes {
		return nil, errors.New("profile_invalid")
	}
	unprotect := s.protector.Unprotect
	if p, ok := s.protector.(interface {
		unprotectFor(string, []byte) ([]byte, error)
	}); ok {
		unprotect = func(b []byte) ([]byte, error) { return p.unprotectFor(filepath.Base(s.path), b) }
	}
	raw, err := unprotect(sealed)
	if err != nil || len(raw) < 1 || len(raw) > maxProfileBytes {
		clear(raw)
		return nil, errors.New("profile_decryption_failed")
	}
	return raw, nil
}

func (s *profileStore) load() (app.Config, error) {
	raw, err := s.readProtected()
	if err != nil {
		return app.Config{}, err
	}
	defer clear(raw)
	var p localProfile
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&p) != nil || d.Decode(new(any)) != io.EOF || p.Version != 1 || validateProfile(p.Config) != nil {
		return app.Config{}, errors.New("profile_invalid")
	}
	p.Config.Confirmed = false
	p.Config.Vantage.Provenance = ""
	return p.Config, nil
}

func (s *profileStore) remove() error {
	if !s.available() {
		return errors.New("profile_unavailable")
	}
	err := os.Remove(s.path)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}
