package history

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
)

type rawPolicy struct {
	Version int    `json:"version"`
	Limits  Limits `json:"limits"`
}

// Missing policy preserves existing defaults. Unknown schema, malformed
// policy, or unsafe limits block V2 before any retention work.
func loadRawPolicy(path string) (Limits, error) {
	limits, _, err := readPolicyRevision(path)
	return limits, err
}

func validRawLimits(limits Limits) bool {
	def := DefaultLimits()
	return limits.Days >= 1 && limits.Days <= def.Days && limits.Records >= 1 && limits.Records <= def.Records &&
		limits.Bytes >= maxCompressed && limits.Bytes <= def.Bytes
}

func readPolicyRevision(path string) (Limits, string, error) {
	def := DefaultLimits()
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return def, "default", nil
	}
	bad := errors.New("history_policy_invalid")
	if err != nil || !info.Mode().IsRegular() || info.Size() > 4096 {
		return def, "", bad
	}
	f, err := os.Open(path)
	if err != nil {
		return def, "", bad
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, 4097))
	var p rawPolicy
	if err != nil || len(raw) > 4096 || strictDecode(raw, &p) != nil || p.Version != 1 ||
		!validRawLimits(p.Limits) {
		return def, "", bad
	}
	return p.Limits, hash(raw), nil
}

type PolicyView struct {
	Active          Limits `json:"active"`
	Next            Limits `json:"next"`
	Revision        string `json:"revision"`
	RestartRequired bool   `json:"restart_required"`
}

// Policy reads the startup policy only for the locally locked extended store.
func (s *Store) Policy() (PolicyView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.policyLocked()
}

func (s *Store) policyLocked() (PolicyView, error) {
	if s.schema != ExtendedSchemaVersion || !s.historicalReadyLocked() || s.lock == nil || s.archive == nil || s.archive.state != "ready" {
		return PolicyView{}, errors.New("history_policy_unavailable")
	}
	next, revision, err := readPolicyRevision(filepath.Join(filepath.Dir(s.dir), policyName))
	if err != nil {
		return PolicyView{}, err
	}
	return PolicyView{Active: s.limits, Next: next, Revision: revision, RestartRequired: next != s.limits}, nil
}

// StagePolicy writes only the next-start policy. Current in-memory limits,
// raw records and archive are unchanged. Invalid/stale policy is never repaired
// or overwritten implicitly. The source store must still own its lock.
func (s *Store) StagePolicy(revision string, limits Limits) (PolicyView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !validRawLimits(limits) {
		return PolicyView{}, errors.New("history_policy_limits_invalid")
	}
	before, err := s.policyLocked()
	if err != nil {
		return PolicyView{}, err
	}
	if revision == "" || revision != before.Revision {
		return PolicyView{}, errors.New("history_policy_stale")
	}
	if limits == before.Next {
		return before, nil
	}
	dir := filepath.Dir(s.dir)
	path := filepath.Join(dir, policyName)
	raw, err := json.Marshal(rawPolicy{Version: 1, Limits: limits})
	if err != nil {
		return PolicyView{}, errors.New("history_policy_write_failed")
	}
	done, err := ReserveFileWrite(path, int64(len(raw)))
	if err != nil {
		return PolicyView{}, err
	}
	committed := false
	defer func() { done(committed) }()
	f, err := os.CreateTemp(dir, ".history-policy-")
	if err != nil {
		return PolicyView{}, errors.New("history_policy_write_failed")
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	n, err := f.Write(raw)
	if err == nil && n != len(raw) {
		err = io.ErrShortWrite
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil || closeErr != nil {
		return PolicyView{}, errors.New("history_policy_write_failed")
	}
	verified, digest, err := readPolicyRevision(tmp)
	if err != nil || verified != limits || digest != hash(raw) {
		return PolicyView{}, errors.New("history_policy_write_failed")
	}
	current, err := s.policyLocked()
	if err != nil || current.Revision != revision {
		return PolicyView{}, errors.New("history_policy_stale")
	}
	if err := os.Rename(tmp, path); err != nil {
		return PolicyView{}, errors.New("history_policy_write_failed")
	}
	committed = true
	if err := syncDirectory(dir); err != nil {
		return PolicyView{}, errors.New("history_policy_commit_uncertain")
	}
	after, err := s.policyLocked()
	if err != nil || after.Revision != digest || after.Next != limits || after.Active != before.Active {
		return PolicyView{}, errors.New("history_policy_commit_uncertain")
	}
	return after, nil
}
