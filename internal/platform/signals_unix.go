//go:build linux || darwin || freebsd || openbsd || netbsd || dragonfly

package platform

import (
	"os"
	"syscall"
)

func shutdownSignals() []os.Signal { return []os.Signal{os.Interrupt, syscall.SIGTERM} }
