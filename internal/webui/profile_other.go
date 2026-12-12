//go:build !windows

package webui

import "errors"

func protectProfile([]byte) ([]byte, error) { return nil, errors.New("windows_dpapi_required") }
func openProfile([]byte) ([]byte, error)    { return nil, errors.New("windows_dpapi_required") }
