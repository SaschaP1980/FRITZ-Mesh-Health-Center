//go:build !windows

package webui

import "errors"

type unsupportedProtector struct{}

func nativeCredentialProtector() CredentialProtector { return unsupportedProtector{} }
func (unsupportedProtector) Info() CredentialInfo {
	return CredentialInfo{Provider: "unavailable", Extension: ".protected"}
}
func (unsupportedProtector) Protect([]byte) ([]byte, error) {
	return nil, errors.New("credential_provider_unavailable")
}
func (unsupportedProtector) Unprotect([]byte) ([]byte, error) {
	return nil, errors.New("credential_provider_unavailable")
}
