//go:build !linux

package history

import "os"

func openRecordFile(path string) (*os.File, error) { return os.Open(path) }
