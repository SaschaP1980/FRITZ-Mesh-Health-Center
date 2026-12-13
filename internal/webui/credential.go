package webui

// CredentialProtector is the security boundary of profile persistence.
// Implementations must authenticate protected data and fail closed. No
// plaintext fallback is permitted. Profile schema and storage remain separate.
type CredentialProtector interface {
	Protect([]byte) ([]byte, error)
	Unprotect([]byte) ([]byte, error)
	Info() CredentialInfo
}

type CredentialInfo struct {
	Provider  string `json:"provider"`
	Available bool   `json:"available"`
	Extension string `json:"-"`
}
