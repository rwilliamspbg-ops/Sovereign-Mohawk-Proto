//go:build linux && has_tpm
// +build linux,has_tpm

package tpm

// hasHardwareTPMBuild reports whether this build contains a real TPM 2.0
// device integration. It is intentionally false for the linux has_tpm build
// tag: no TPM2 client, device open, or quote code exists in this tree. The tag
// is reserved for future integration and must not make hardware attestation
// selectable; hardware mode therefore fails closed via
// ResolveAttestationBackend (ErrHardwareTPMUnavailable) until a real
// implementation lands.
func hasHardwareTPMBuild() bool {
	return false
}
