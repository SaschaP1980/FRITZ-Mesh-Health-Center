//go:build !linux

package history

// Only the explicitly selected OpenWrt runtime enables this reserve.
func CheckStorageReserve(string, int64) error { return nil }
