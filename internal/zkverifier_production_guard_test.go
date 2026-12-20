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
	"errors"
	"strings"
	"testing"

	"github.com/rwilliamspbg-ops/sovereign-mohawk-proto/internal/zkprovenance"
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

// TestVerifyProofRejectsGenesisPlaceholderByDefault is the security regression
// for the retired content-free identity: with no development hatch set, the
// one proof that genesisVK accepts (GenesisProofBytes) must be refused, even
// outside production mode. Before this change the default accepted it, which
// meant every deployment that did not set MOHAWK_PRODUCTION_MODE -- including
// containers that only set NODE_ENV=production -- could be talked into
// attesting to nothing.
func TestVerifyProofRejectsGenesisPlaceholderByDefault(t *testing.T) {
	t.Setenv(zkprovenance.EnvProductionMode, "")
	t.Setenv(EnvAllowGenesisPlaceholder, "")
	skipIfProductionBuild(t)

	ok, err := VerifyProof(GenesisProofBytes(), nil)
	if ok {
		t.Fatal("accepted a genesisVK proof by default; the content-free path must be default-deny")
	}
	if !errors.Is(err, ErrGenesisPlaceholderRejected) {
		t.Fatalf("expected ErrGenesisPlaceholderRejected, got %v", err)
	}
}

// TestVerifyProofGenesisPlaceholderRequiresExplicitDevHatch pins the default
// off hatch: the retired identity still works when a developer explicitly opts
// in, and production mode overrides the hatch and refuses even then.
func TestVerifyProofGenesisPlaceholderRequiresExplicitDevHatch(t *testing.T) {
	t.Setenv(zkprovenance.EnvProductionMode, "")
	t.Setenv(EnvAllowGenesisPlaceholder, "1")
	skipIfProductionBuild(t)

	ok, err := VerifyProof(GenesisProofBytes(), nil)
	if err != nil {
		t.Fatalf("development hatch rejected a valid genesis proof: %v", err)
	}
	if !ok {
		t.Fatal("development hatch did not accept the valid genesis proof")
	}

	// Production mode must win over the hatch: a set hatch is not a bypass.
	t.Setenv(zkprovenance.EnvProductionMode, "1")
	ok, err = VerifyProof(GenesisProofBytes(), nil)
	if ok {
		t.Fatal("production mode accepted a genesis proof despite the development hatch")
	}
	if errors.Is(err, ErrGenesisPlaceholderRejected) {
		t.Fatalf("production guard should take precedence over the default-deny sentinel, got %v", err)
	}
	if err == nil || !strings.Contains(err.Error(), "FAIL CLOSED") {
		t.Fatalf("expected the production FAIL CLOSED error to take precedence, got %v", err)
	}
}

// TestVerifyProofRejectsTamperedGenesisProofEvenWithHatch is the negative
// control: the development hatch must not turn the retired identity into a
// general verifier. Flipping a bit in the proof must still fail.
func TestVerifyProofRejectsTamperedGenesisProofEvenWithHatch(t *testing.T) {
	t.Setenv(zkprovenance.EnvProductionMode, "")
	t.Setenv(EnvAllowGenesisPlaceholder, "1")
	skipIfProductionBuild(t)

	tampered := GenesisProofBytes()
	tampered[0] ^= 0x01
	ok, err := VerifyProof(tampered, nil)
	if ok {
		t.Fatal("tampered genesis proof accepted")
	}
	if err == nil {
		t.Fatal("expected an error (invalid point or failed pairing) for a tampered proof")
	}
}

// TestVerifyProofDefaultDenyPrecedesParseErrors pins that the policy gate is
// not skippable by feeding malformed bytes: a 2-byte proof is refused with the
// typed placeholder rejection (not a parse error, and never ok) when the hatch
// is unset, and with the ordinary size error when the hatch is explicitly on.
func TestVerifyProofDefaultDenyPrecedesParseErrors(t *testing.T) {
	t.Setenv(zkprovenance.EnvProductionMode, "")
	t.Setenv(EnvAllowGenesisPlaceholder, "")
	skipIfProductionBuild(t)

	ok, err := VerifyProof([]byte{0x12, 0x34}, nil)
	if ok {
		t.Fatal("a 2-byte proof was accepted by default")
	}
	if !errors.Is(err, ErrGenesisPlaceholderRejected) {
		t.Fatalf("expected the default-deny sentinel to precede parsing, got %v", err)
	}

	t.Setenv(EnvAllowGenesisPlaceholder, "1")
	ok, err = VerifyProof([]byte{0x12, 0x34}, nil)
	if ok {
		t.Fatal("a 2-byte proof was accepted with the development hatch")
	}
	if err == nil || !strings.Contains(err.Error(), "invalid proof size") {
		t.Fatalf("with the hatch, expected the ordinary size error, got %v", err)
	}
}
