package app

// Existing consistent evidence needs no additional role reads. Only the
// exact asymmetric candidate may qualify through both independent reads.
func reconnectDHCPRoleGate(agreement, candidate bool, master, ap func() bool) bool {
	return agreement || candidate && master != nil && ap != nil && master() && ap()
}
