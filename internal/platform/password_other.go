//go:build !linux && !windows

package platform

import (
	"errors"
	"os"
)

func maskPasswordInput(*os.File) (func(), error) {
	return nil, errors.New("interactive password unsupported on this platform")
}
