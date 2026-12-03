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

package internal

import (
	"strings"
	"testing"

	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/zkprovenance"
)

// skipIfProductionBuild skips a test that requires NON-production mode when
// the binary was built with the `production` build tag. Under that tag
// zkprovenance.IsProductionMode() is unconditionally true and the
// environment variable cannot turn it off, so the dev-mode half of the
// contract is not observable in such a build.
func skipIfProductionBuild(t *testing.T) {
	t.Helper()
	// IsProductionMode consults the build tag first; with the env var
	// cleared, a true result means the `production` build tag is active.
	if zkprovenance.IsProductionMode() {
		t.Skip("built with the `production` build tag: production mode is unconditional")
	}
}

// TestVerifyProofFailsClosedInProductionMode asserts the fail-closed
// production guard on the legacy genesisVK verification path.
//
// genesisVK is a fixed, content-free placeholder key with no circuit behind
// it, and its setup provenance is single_party_dev. In production mode the
// legacy verifier must REFUSE such a proof instead of accepting it.
//
// Production mode is forced through the same switch the rest of the codebase
// uses: the MOHAWK_PRODUCTION_MODE environment variable (zkprovenance.
// EnvProductionMode), which zkprovenance.IsProductionMode reads on every
// call. t.Setenv scopes the override to this test and restores it on
// cleanup, so no other test in this package observes production mode (none
// of them call t.Parallel, so the process-wide env var is not racy here).
func TestVerifyProofFailsClosedInProductionMode(t *testing.T) {
	t.Setenv(zkprovenance.EnvProductionMode, "1")

	// The canonical genesis proof: the one proof the legacy path accepts
	// outside production mode. It must be refused in production mode.
	ok, err := VerifyProof(GenesisProofBytes(), nil)
	if ok {
		t.Fatal("production mode accepted a genesisVK proof; expected fail closed")
	}
	if err == nil {
		t.Fatal("production mode accepted a genesisVK proof without an error; expected fail closed")
	}
	msg := err.Error()
	if !strings.Contains(msg, "FAIL CLOSED") {
		t.Fatalf("error should mirror the zkprovenance FAIL CLOSED wording, got: %v", err)
	}
	if !strings.Contains(msg, GenesisVKVerifierName) {
		t.Fatalf("error should name the offending verifier %q, got: %v", GenesisVKVerifierName, err)
	}
	if !strings.Contains(msg, string(zkprovenance.SinglePartyDev)) {
		t.Fatalf("error should report setup_provenance %q, got: %v", zkprovenance.SinglePartyDev, err)
	}

	// The guard must not depend on the proof bytes being well-formed: a
	// too-short proof is refused with the SAME fail-closed error (the guard
	// runs before any parsing), never with a "success" verdict.
	ok, err = VerifyProof([]byte{0x12, 0x34}, nil)
	if ok {
		t.Fatal("production mode accepted a 2-byte proof; expected fail closed")
	}
	if err == nil || !strings.Contains(err.Error(), "FAIL CLOSED") {
		t.Fatalf("expected the fail-closed error for a short proof, got: %v", err)
	}
}

// TestVerifyProofAcceptsGenesisProofOutsideProductionMode is the
// backward-compatibility half of the guard: outside production mode the
// legacy genesisVK path must keep working exactly as before, so dev flows
// and existing tests are unaffected.
func TestVerifyProofAcceptsGenesisProofOutsideProductionMode(t *testing.T) {
	t.Setenv(zkprovenance.EnvProductionMode, "")
	skipIfProductionBuild(t)

	ok, err := VerifyProof(GenesisProofBytes(), nil)
	if err != nil {
		t.Fatalf("non-production mode rejected a valid genesisVK proof: %v", err)
	}
	if !ok {
		t.Fatal("non-production mode did not accept a valid genesisVK proof")
	}
}

// TestVerifyProofGuardIsNoOpForValidProofOutsideProduction pins the "no-op
// outside production mode" contract on the error path too: a malformed proof
// must still produce its own ordinary error (not a provenance error) when
// the process is not in production mode.
func TestVerifyProofGuardIsNoOpForValidProofOutsideProduction(t *testing.T) {
	t.Setenv(zkprovenance.EnvProductionMode, "")
	skipIfProductionBuild(t)

	ok, err := VerifyProof([]byte{0x12, 0x34}, nil)
	if ok {
		t.Fatal("a 2-byte proof was accepted; the size check must still reject it")
	}
	if err == nil {
		t.Fatal("expected a size error for a 2-byte proof")
	}
	if strings.Contains(err.Error(), "FAIL CLOSED") {
		t.Fatalf("non-production mode must not fail closed on proof content, got: %v", err)
	}
	if !strings.Contains(err.Error(), "invalid proof size") {
		t.Fatalf("expected the ordinary size error, got: %v", err)
	}
}
