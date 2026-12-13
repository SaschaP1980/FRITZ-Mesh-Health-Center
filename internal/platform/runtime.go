// Package platform contains the application-host adapters, not mesh logic.
package platform

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
)

// DataDirectory keeps the existing per-user FMHC default. An explicit path
// names the complete data directory; it is never used as a migration request.
func DataDirectory(override string) (string, error) {
	if override != "" {
		if !filepath.IsAbs(override) {
			return "", errors.New("data_directory_must_be_absolute")
		}
		return filepath.Clean(override), nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", errors.New("local user config unavailable")
	}
	return filepath.Join(dir, "FMHC"), nil
}

func Lifecycle(parent context.Context) (context.Context, context.CancelFunc) {
	return signal.NotifyContext(parent, shutdownSignals()...)
}

// OpenBrowser is optional; a headless host uses --no-browser.
func OpenBrowser(address string) error {
	var c *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		c = exec.Command("rundll32", "url.dll,FileProtocolHandler", address)
	case "darwin":
		c = exec.Command("open", address)
	default:
		c = exec.Command("xdg-open", address)
	}
	if err := c.Start(); err != nil {
		return err
	}
	go c.Wait()
	return nil
}
