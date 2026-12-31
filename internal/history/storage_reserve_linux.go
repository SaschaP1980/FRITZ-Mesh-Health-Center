//go:build linux

package history

import (
	"errors"
	"syscall"
)

// CheckStorageReserve protects the containing filesystem, including data
// written by other processes. Use available (non-reserved) blocks, never
// assume the nominal USB capacity or subtract unsigned values blindly.
func CheckStorageReserve(path string, incoming int64) error {
	var st syscall.Statfs_t
	if incoming < 0 || syscall.Statfs(path, &st) != nil || st.Bsize <= 0 || st.Blocks == 0 {
		return errors.New("history_storage_reserve_unavailable")
	}
	total, available := uint64(st.Blocks), uint64(st.Bavail)
	block := uint64(st.Bsize)
	needed := (uint64(incoming) + block - 1) / block
	reserve := total / 10
	if total%10 != 0 {
		reserve++
	}
	if available < reserve || available-reserve < needed {
		return errors.New("history_storage_reserve")
	}
	return nil
}
