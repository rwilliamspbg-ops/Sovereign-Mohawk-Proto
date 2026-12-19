package tpm

import (
	"errors"
	"testing"
)

// TestHardwareBackendFailsClosedWithoutTPMIntegration pins the invariant that
// a build without a real TPM 2.0 device integration cannot select hardware
// attestation. The has_tpm build tag is reserved, not a capability.
func TestHardwareBackendFailsClosedWithoutTPMIntegration(t *testing.T) {
	if hasHardwareTPMBuild() {
		t.Fatal("hasHardwareTPMBuild() = true without TPM2 device integration")
	}
	t.Setenv(AttestationBackendEnv, AttestationBackendHardware)
	if _, err := ResolveAttestationBackend(); !errors.Is(err, ErrHardwareTPMUnavailable) {
		t.Fatalf("hardware backend = %v, want ErrHardwareTPMUnavailable", err)
	}
	t.Setenv(AttestationBackendEnv, "")
	backend, err := ResolveAttestationBackend()
	if err != nil {
		t.Fatalf("default backend error: %v", err)
	}
	if backend != BackendSoftware {
		t.Fatalf("default backend = %q, want software", backend)
	}
}
