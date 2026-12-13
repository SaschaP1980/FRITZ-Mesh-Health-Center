//go:build !windows && !linux && !darwin && !freebsd && !openbsd && !netbsd && !dragonfly

package platform

import "os"

func shutdownSignals() []os.Signal { return []os.Signal{os.Interrupt} }
