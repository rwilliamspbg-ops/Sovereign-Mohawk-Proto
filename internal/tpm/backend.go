// Copyright 2026 Sovereign-Mohawk Core Team
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package tpm

import (
	"fmt"
	"log"
	"os"
	"strings"
)

const (
	// AttestationBackendEnv selects the attestation backend. The default is
	// explicitly "software": the default build has hasHardwareTPMBuild()==false
	// and no TPM device integration, so hardware cannot be a hard default.
	AttestationBackendEnv = "MOHAWK_ATTESTATION_BACKEND"

	// AttestationBackendHardware is the only value that may be used when a
	// deployment claims TPM-backed attestation.
	AttestationBackendHardware = "hardware"

	// AttestationBackendSoftware is the explicit, operator-visible software
	// backend (software CA + software hash-sig key, quotes still signed and
	// verified, but not TPM-bound).
	AttestationBackendSoftware = "software"

	// allowSoftwareInProductionEnv is the explicit escape hatch for
	// production builds that cannot yet run hardware attestation. It is
	// non-default and logs loudly when used.
	allowSoftwareInProductionEnv = "MOHAWK_ALLOW_SOFTWARE_ATTESTATION_IN_PRODUCTION"
)

// AttestationBackend names the trust anchor used to issue quotes.
type AttestationBackend string

const (
	BackendSoftware AttestationBackend = "software"
	BackendHardware AttestationBackend = "hardware"
)

// ResolveAttestationBackend reads MOHAWK_ATTESTATION_BACKEND and returns the
// configured backend, defaulting to software. It never silently substitutes:
// asking for hardware in a build without TPM integration is an error.
func ResolveAttestationBackend() (AttestationBackend, error) {
	raw := strings.ToLower(strings.TrimSpace(os.Getenv(AttestationBackendEnv)))
	if raw == "" {
		// Default is explicit and documented, not implicit.
		log.Printf("attestation backend not set; defaulting to software (MOHAWK_ATTESTATION_BACKEND=software). "+
			"Hardware TPM attestation requires MOHAWK_ATTESTATION_BACKEND=hardware and TPM device integration; "+
			"hasHardwareTPMBuild()=%v in this build.", hasHardwareTPMBuild())
		return BackendSoftware, nil
	}
	switch AttestationBackend(raw) {
	case BackendSoftware:
		return BackendSoftware, nil
	case BackendHardware:
		if !hasHardwareTPMBuild() {
			return "", fmt.Errorf("%w: MOHAWK_ATTESTATION_BACKEND=hardware but hasHardwareTPMBuild()=false "+
				"(this build has no TPM device integration); refusing to substitute software attestation", ErrHardwareTPMUnavailable)
		}
		return BackendHardware, nil
	default:
		return "", fmt.Errorf("%w: %q (want %q or %q)", ErrAttestationBackendInvalid, raw, AttestationBackendSoftware, AttestationBackendHardware)
	}
}

// activeBackend caches the resolved backend per process and reports it.
var activeBackend AttestationBackend

// CurrentAttestationBackend returns the resolved backend, resolving and
// caching it on first use. It returns an error when the configuration is
// invalid so callers fail closed instead of guessing.
func CurrentAttestationBackend() (AttestationBackend, error) {
	if activeBackend != "" {
		return activeBackend, nil
	}
	backend, err := ResolveAttestationBackend()
	if err != nil {
		return "", err
	}
	activeBackend = backend
	return backend, nil
}

// requireHardwareTPMForQuote gates quote issuance in production builds.
// In a production build, software attestation is refused unless the operator
// sets the explicit, loud override below. The default build is not affected.
func requireHardwareTPMForQuote(backend AttestationBackend) error {
	if !requireHardwareTPMProduction() {
		return nil
	}
	if backend == BackendHardware {
		return nil
	}
	override := strings.EqualFold(strings.TrimSpace(os.Getenv(allowSoftwareInProductionEnv)), "true")
	if !override {
		return fmt.Errorf("production build requires hardware TPM attestation; software attestation is refused "+
			"unless %s=true (explicit, non-default override)", allowSoftwareInProductionEnv)
	}
	log.Printf("ATTENTION: production build using software attestation via explicit override %s=true; "+
		"quotes are not TPM-bound and this must be resolved before production use", allowSoftwareInProductionEnv)
	return nil
}

// LogBackendEffectivity logs the effective backend and the reasons a
// deployment might not have hardware attestation, so the substitution is never
// silent at startup or on first quote issuance.
func LogBackendEffectivity(backend AttestationBackend) {
	log.Printf("attestation backend=%s hardware_tpm_build=%v hardware_tpm_integration=%v "+
		"identity_sig_mode=%s provisioning_enabled=%v durable_identity_store=%v",
		backend,
		hasHardwareTPMBuild(),
		hasHardwareTPMBuild() && backend == BackendHardware,
		ActiveAttestationSignatureMode(),
		ProvisioningEnabled(),
		strings.TrimSpace(os.Getenv("MOHAWK_TPM_IDENTITY_STATE_DIR")) != "",
	)
	if backend == BackendSoftware {
		log.Printf("attestation backend=software: quotes are signed by a software CA and " +
			"hash-sig key, not a TPM. Remote verifiers must provision enrollment records; " +
			"set MOHAWK_ATTESTATION_BACKEND=hardware only with TPM integration available.")
	}
}
