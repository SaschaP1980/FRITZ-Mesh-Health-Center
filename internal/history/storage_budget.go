package history

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
)

// StorageBudget is shared by the explicitly selected USB service. Logical
// bytes are charged conservatively, including existing duplicate hardlinks.
// A single bounded-memory inventory initializes accounting; no per-cycle scan.
type StorageBudget struct {
	mu          sync.Mutex
	root        string
	used, limit int64
	ready       bool
}

var budgets sync.Map

func NewStorageBudget(ctx context.Context, root string) *StorageBudget {
	root = filepath.Clean(root)
	b := &StorageBudget{root: root, limit: historyTotalBytes}
	n, err := storageBytes(ctx, root, 0)
	if err == nil {
		b.used = n
		b.ready = true
	}
	budgets.Store(root, b)
	return b
}
func storageBytes(ctx context.Context, path string, depth int) (int64, error) {
	if depth > 8 || ctx.Err() != nil {
		return 0, errors.New("history_storage_budget_scan")
	}
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	var n int64
	for {
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}
		files, e := f.ReadDir(128)
		for _, file := range files {
			if file.IsDir() {
				v, err := storageBytes(ctx, filepath.Join(path, file.Name()), depth+1)
				if err != nil {
					return 0, err
				}
				n += v
			} else {
				st, err := file.Info()
				if err != nil || !st.Mode().IsRegular() {
					return 0, errors.New("history_storage_budget_scan")
				}
				n += st.Size()
			}
		}
		if e == io.EOF {
			return n, nil
		}
		if e != nil {
			return 0, e
		}
	}
}
func budgetFor(path string) *StorageBudget {
	p := filepath.Clean(path)
	for {
		if x, ok := budgets.Load(p); ok {
			return x.(*StorageBudget)
		}
		parent := filepath.Dir(p)
		if parent == p {
			return nil
		}
		p = parent
	}
}

// ReserveFileWrite charges temporary + previous file bytes until the atomic
// replacement commits. Call completion exactly once, with true after rename.
func ReserveFileWrite(path string, n int64) (func(bool), error) {
	b := budgetFor(path)
	if b == nil {
		return func(bool) {}, nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	var old int64
	if st, err := os.Lstat(path); err == nil {
		if !st.Mode().IsRegular() {
			return nil, errors.New("history_storage_budget_file")
		}
		old = st.Size()
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	if !b.ready || n < 0 || b.used > b.limit-n {
		return nil, errors.New("history_storage_budget_limit")
	}
	if err := CheckStorageReserve(b.root, n); err != nil {
		return nil, err
	}
	b.used += n
	return func(committed bool) {
		if committed {
			b.release(old)
		} else {
			b.release(n)
		}
	}, nil
}
func (b *StorageBudget) release(n int64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if n >= 0 && n <= b.used {
		b.used -= n
	}
}
func ReleaseFileBytes(path string, n int64) {
	if b := budgetFor(path); b != nil {
		b.release(n)
	}
}
