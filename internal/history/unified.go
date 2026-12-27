package history

import (
	"context"
	"path/filepath"
)

// Unified is the V3 engine. V2 is the sole canonical source, retaining its
// existing envelope, digest, cold partitions and rollup directory. Inactive
// V1 data is deliberately not opened, compared, imported, renamed or pruned.
// A previously imported valid record is already canonical V2 data.
func BeginUnifiedContext(ctx context.Context, root string, long bool, budget *StorageBudget, key []byte) *Store {
	dir := filepath.Join(root, "history-v2")
	var s *Store
	if long {
		s = BeginOpenLongContext(ctx, dir, true, budget)
	} else {
		s = BeginOpenExtendedContext(ctx, dir)
	}
	s.unified = true
	if len(key) != 0 {
		s.EnableQualifiedStartupCache(key)
	}
	return s
}

func (s *Store) Unified() bool { return s.unified }

func (s *Store) historicalReadyLocked() bool { return s.state == "ready" }
