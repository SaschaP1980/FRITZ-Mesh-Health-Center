package history

import (
	"errors"
	"io"
	"os"
)

type rawPolicy struct {
	Version int    `json:"version"`
	Limits  Limits `json:"limits"`
}

// Missing policy preserves existing defaults. Unknown schema, malformed
// policy, or unsafe limits block V2 before any retention work.
func loadRawPolicy(path string) (Limits, error) {
	def := DefaultLimits()
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return def, nil
	}
	bad := errors.New("history_policy_invalid")
	if err != nil || !info.Mode().IsRegular() || info.Size() > 4096 {
		return def, bad
	}
	f, err := os.Open(path)
	if err != nil {
		return def, bad
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, 4097))
	var p rawPolicy
	if err != nil || len(raw) > 4096 || strictDecode(raw, &p) != nil || p.Version != 1 ||
		p.Limits.Days < 1 || p.Limits.Days > def.Days || p.Limits.Records < 1 || p.Limits.Records > def.Records ||
		p.Limits.Bytes < maxCompressed || p.Limits.Bytes > def.Bytes {
		return def, bad
	}
	return p.Limits, nil
}
