//go:build !linux

package webui

import (
	"errors"
	"os"
)

func ValidateOpenWrtDataDir(string) error { return errors.New("openwrt_credentials_linux_only") }

func NewOpenWrtCredentialProtector(string) (CredentialProtector, error) {
	return nil, errors.New("openwrt_credentials_linux_only")
}
func OpenWrtCredentialSelfTest() (bool, error) { return false, nil }

// ServiceData is unavailable on non-Linux hosts.
type ServiceData struct{}

func OpenServiceData(string, string, string) (*ServiceData, error) {
	return nil, errors.New("openwrt_service_linux_only")
}
func (*ServiceData) Path() string { return "" }
func (*ServiceData) Close() error { return nil }
func (*ServiceData) Check() error { return errors.New("openwrt_service_linux_only") }
func (*ServiceData) Protector() (CredentialProtector, error) {
	return nil, errors.New("openwrt_service_linux_only")
}

func (*ServiceData) OpenReleaseConfig(string) (*os.File, error) {
	return nil, errors.New("openwrt_service_linux_only")
}
func (*ServiceData) OpenUpdateScratch(int64) (*os.File, error) {
	return nil, errors.New("openwrt_service_linux_only")
}
