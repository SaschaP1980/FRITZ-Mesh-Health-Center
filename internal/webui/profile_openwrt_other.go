//go:build !linux

package webui

import "errors"

func ValidateOpenWrtDataDir(string) error { return errors.New("openwrt_credentials_linux_only") }

func NewOpenWrtCredentialProtector(string) (CredentialProtector, error) {
	return nil, errors.New("openwrt_credentials_linux_only")
}
func OpenWrtCredentialSelfTest() (bool, error) { return false, nil }
