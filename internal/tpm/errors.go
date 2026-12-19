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
	"errors"
	"fmt"
)

// Typed attestation errors. Callers and tests branch on these with
// errors.Is rather than string matching so a missing quote is never
// indistinguishable from an expired one or from a downgrade.
var (
	// ErrQuoteMissing means no quote was supplied (empty or nil payload).
	ErrQuoteMissing = errors.New("attestation quote is missing")

	// ErrQuoteExpired means the quote itself passed its expires_at.
	ErrQuoteExpired = errors.New("attestation quote expired")

	// ErrQuoteReplay means the signature index is not newer than the
	// verifier's high-water mark for that node.
	ErrQuoteReplay = errors.New("attestation quote replay rejected (signature index not advancing)")

	// ErrXMSSKeyExhausted means the node's one-time signature index has
	// reached the configured ceiling for its hash-sig key.
	ErrXMSSKeyExhausted = errors.New("xmss signature key exhausted (signature index at configured maximum)")

	// ErrXMSSKeyExpired means the hash-sig key's validity window has closed.
	ErrXMSSKeyExpired = errors.New("xmss signature key expired")

	// ErrXMSSKeyMetadataMissing means a durable key was expected but no key
	// metadata (creation time, ceiling, validity) could be read.
	ErrXMSSKeyMetadataMissing = errors.New("xmss key metadata missing or unreadable")

	// ErrHardwareTPMUnavailable means hardware-TPM attestation was requested
	// but this build/process has no TPM integration. It is never silently
	// replaced by software attestation.
	ErrHardwareTPMUnavailable = errors.New("hardware TPM attestation unavailable (no TPM device integration in this build)")

	// ErrAttestationBackendInvalid means MOHAWK_ATTESTATION_BACKEND names an
	// unknown backend.
	ErrAttestationBackendInvalid = errors.New("attestation backend is not a known value")

	// ErrRekeyFailed means an epoch rekey did not complete cleanly. The
	// caller must not treat the node as rotated; the previous epoch remains
	// valid within the overlap window.
	ErrRekeyFailed = errors.New("epoch rekey failed")

	// ErrRekeyInProgress means a rekey for the node is already running.
	ErrRekeyInProgress = errors.New("epoch rekey already in progress")
)

// attestationFailureReason maps an error to the stable reason string used in
// structured telemetry and metrics labels.
func attestationFailureReason(err error) string {
	switch {
	case err == nil:
		return "ok"
	case errors.Is(err, ErrQuoteMissing):
		return "quote_missing"
	case errors.Is(err, ErrQuoteExpired):
		return "quote_expired"
	case errors.Is(err, ErrQuoteReplay):
		return "quote_replay"
	case errors.Is(err, ErrXMSSKeyExhausted):
		return "xmss_key_exhausted"
	case errors.Is(err, ErrXMSSKeyExpired):
		return "xmss_key_expired"
	case errors.Is(err, ErrXMSSKeyMetadataMissing):
		return "xmss_key_metadata_missing"
	case errors.Is(err, ErrHardwareTPMUnavailable):
		return "hardware_tpm_unavailable"
	case errors.Is(err, ErrAttestationBackendInvalid):
		return "attestation_backend_invalid"
	case errors.Is(err, ErrRekeyFailed):
		return "rekey_failed"
	case errors.Is(err, ErrRekeyInProgress):
		return "rekey_in_progress"
	default:
		return "verification_failed"
	}
}

// formatFields renders key=value pairs deterministically for log lines.
func formatFields(fields map[string]any) string {
	keys := make([]string, 0, len(fields))
	for k := range fields {
		keys = append(keys, k)
	}
	sortStrings(keys)
	out := ""
	for _, k := range keys {
		if out != "" {
			out += " "
		}
		out += k + "=" + fmt.Sprint(fields[k])
	}
	return out
}

func sortStrings(keys []string) {
	// insertion sort keeps the helper dependency-free for a small fixed set
	for i := 1; i < len(keys); i++ {
		for j := i; j > 0 && keys[j] < keys[j-1]; j-- {
			keys[j], keys[j-1] = keys[j-1], keys[j]
		}
	}
}
