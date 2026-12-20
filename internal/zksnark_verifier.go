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

// Reference: /proofs/cryptography.md
// Theorem 5 reference: the ABSTRACT constant-operation verifier model.
// PLACEHOLDER VERIFIER: this file's genesisVK is a fixed, content-free pairing
// identity with no circuit and no trusted setup behind it. It is NOT the
// circuit-bound verifier the model describes; use VerifyWeightProof
// (zkweight_circuit.go) or VerifyDataCommitmentProof
// (zksnark_circuit_verifier.go) for statements bound to data.
//
// Measured cost of the real circuit is recorded in
// results/zk/weight-proof-latest.json (verify 0.675 ms, prove 38 ms, 9569
// constraints). An earlier revision of this comment advertised "10ms" as a
// measured constant-time verification latency; that figure came from a
// time.sleep in sdk/python/tests/test_benchmarks.py and has been retracted.
//
// Implementation: Groth16 pairing-based zk-SNARK verifier on BN254 (alt_bn128).
// Wire format (128 bytes, compressed):
//
//	[0:32]  — A: G1 point (compressed, 32 bytes)
//	[32:96] — B: G2 point (compressed, 64 bytes)
//	[96:128]— C: G1 point (compressed, 32 bytes)
//
// Verification equation:  e(-A, B) · e(α, β) · e(IC₀, γ) · e(C, δ) = 1
// PLACEHOLDER genesis VK uses canonical BN254 generator points
// (α=G1, β=G2, γ=G2, δ=G2, IC₀=G1); it is not circuit-derived.
// A valid genesis proof satisfying this VK with no public inputs: A=G1, B=G2, C=−G1.
//
// Scope (read before citing this as "verifies model weights weren't
// tampered with" — it does not, yet): PLACEHOLDER VERIFIER. genesisVK is not derived from any
// circuit's trusted setup. It encodes one fixed, content-free pairing
// identity with no public-input binding (IC has length 1, i.e. zero public
// inputs), so the only proofs that verify are GenesisProofBytes() and its
// algebraic variants. There is no circuit here relating a proof to gradient
// or model-weight content, so this verifier cannot yet attest to "regional
// nodes haven't tampered with model weights" — it attests only that the
// caller supplied a proof satisfying this fixed genesis identity. The
// pairing arithmetic itself (via gnark-crypto) is real and correctly
// implemented; what's missing is a real statement-specific circuit and
// trusted setup to make the proof mean something about submitted data.
//
// Real circuit-and-trusted-setup verifiers now exist alongside this one:
// see zksnark_circuit_verifier.go's DataCommitmentCircuit (a single-scalar
// MiMC preimage statement) and zkweight_circuit.go's WeightUpdateCircuit
// (the full per-update statement: model hashes, dataset commitment, norm
// bound, DP epsilon, update hash, gradient/noise witness). Both keys come
// from a real groth16 setup over a compiled R1CS circuit, and both are
// wired into production call sites (internal/pyapi, internal/hybrid,
// internal/batch, internal/zkprover). VerifyProof here is retained only for
// backward compatibility with callers that still pass a bare 128-byte
// genesis proof, and it is DEFAULT-DENY: the retired identity cannot attest
// to any data, so it is refused unless the documented development hatch
// MOHAWK_ALLOW_GENESIS_PLACEHOLDER=1 is set, and always in production mode.
// Use VerifyWeightProof/VerifyWeightProofStrict (zkweight_circuit.go) or
// VerifyDataCommitmentProof (zksnark_circuit_verifier.go) for statements
// bound to data.
package internal

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/consensys/gnark-crypto/ecc/bn254"
	"github.com/rwilliamspbg-ops/sovereign-mohawk-proto/internal/zkprovenance"
)

// ErrGenesisPlaceholderRejected is returned when a proof is offered to the
// retired content-free genesis-VK path and the caller has not explicitly opted
// into the documented development hatch (MOHAWK_ALLOW_GENESIS_PLACEHOLDER).
// The path cannot attest to any data: genesisVK is a fixed pairing identity
// with zero public inputs and no circuit behind it. Use VerifyWeightProof /
// VerifyWeightProofAgainst (internal/zkweight_circuit.go) or
// VerifyDataCommitmentProof (internal/zksnark_circuit_verifier.go) for
// statements bound to data.
var ErrGenesisPlaceholderRejected = errors.New(
	"internal/zksnark_verifier: genesis placeholder verification path is retired; " +
		"it cannot attest to any data and is rejected by default (use a statement-bound proof)")

// EnvAllowGenesisPlaceholder is the documented, default-OFF development hatch
// for the retired identity. It must never be set in production: production
// mode is checked first and always wins, regardless of this variable.
const EnvAllowGenesisPlaceholder = "MOHAWK_ALLOW_GENESIS_PLACEHOLDER"

// genesisPlaceholderAllowed reports whether the process has explicitly opted
// into the retired development hatch. The default is denial. Production mode
// (MOHAWK_PRODUCTION_MODE=1 or the `production` build tag) never permits it.
func genesisPlaceholderAllowed() bool {
	if zkprovenance.IsProductionMode() {
		return false
	}
	raw := strings.ToLower(strings.TrimSpace(os.Getenv(EnvAllowGenesisPlaceholder)))
	if raw == "" {
		return false
	}
	allowed, err := strconv.ParseBool(raw)
	return err == nil && allowed
}

// ProofBytes is the wire size of a compressed BN254 Groth16 proof.
const ProofBytes = bn254.SizeOfG1AffineCompressed + bn254.SizeOfG2AffineCompressed + bn254.SizeOfG1AffineCompressed

// genesisVK is a PLACEHOLDER verification key: fixed canonical BN254
// generators, not derived from any circuit or trusted setup. setup_provenance
// is recorded conservatively as single_party_dev (it is certainly not a real
// ceremony), and GenesisVKVerifierStatus marks Placeholder=true. This init()
// only assigns generator constants; it does NOT run a zk setup -- all real
// circuit setup stays lazy behind sync.Once in the other verifier files.
var genesisVK struct {
	Alpha bn254.G1Affine
	Beta  bn254.G2Affine
	Gamma bn254.G2Affine
	Delta bn254.G2Affine
	IC0   bn254.G1Affine // constant IC term for zero-public-input statements
}

func init() {
	_, _, g1, g2 := bn254.Generators()
	genesisVK.Alpha = g1
	genesisVK.Beta = g2
	genesisVK.Gamma = g2
	genesisVK.Delta = g2
	genesisVK.IC0 = g1
}

// GenesisProofBytes returns a deterministic BN254 Groth16 proof valid under the
// genesis verification key with no public inputs.
// Proof: A=G1gen, B=G2gen, C=−G1gen satisfies e(−A,B)·e(α,β)·e(IC₀,γ)·e(C,δ)=1.
func GenesisProofBytes() []byte {
	_, _, g1, g2 := bn254.Generators()
	var negG1 bn254.G1Affine
	negG1.Neg(&g1)

	aB := g1.Bytes()
	bB := g2.Bytes()
	cB := negG1.Bytes()

	proof := make([]byte, ProofBytes)
	copy(proof[0:32], aB[:])
	copy(proof[32:96], bB[:])
	copy(proof[96:128], cB[:])
	return proof
}

// VerifyProof performs BN254 Groth16 pairing verification against the genesis VK.
// Proof layout (128 bytes, compressed): A [0:32] | B [32:96] | C [96:128].
// The inputs parameter is reserved for public statement scalars; currently unused
// in zero-public-input mode (IC length = 1).
//
// Defensive timeout guard: verification must complete within 15 ms. This is
// a latency CEILING on a pairing check, not a measured latency or a "10 ms
// verifier" claim, and it says nothing about aggregation scale -- this
// PLACEHOLDER verifier has zero public inputs and no circuit behind it.
// Deprecated: genesisVK is a fixed, content-free identity with no circuit
// behind it; it cannot attest to data integrity. Production callers should
// use VerifyWeightProof (zkweight_circuit.go) or, for the older single-scalar
// statement, VerifyDataCommitmentProof (zksnark_circuit_verifier.go).
//
// Removal target: 2027-01-15. Until then this function is retained only so
// existing callers (pyapi CGo exports, internal/hybrid, internal/batch) keep
// working; migration is tracked in docs/ZK_FINALIZATION_PLAN.md.
//
// Production mode fails closed: genesisVK has setup_provenance
// single_party_dev and no circuit behind it, so VerifyProof refuses to
// accept any proof in production mode (MOHAWK_PRODUCTION_MODE=1 or the
// `production` build tag).
//
// Default-deny outside production mode as well: the retired identity accepts
// only the fixed genesis proof and its algebraic variants, so allowing it by
// default would let any caller who can reach this API present a proof that
// attests to nothing. Callers that genuinely need the development behaviour
// must set MOHAWK_ALLOW_GENESIS_PLACEHOLDER=1, which is a development hatch
// (never production) and is recorded in the error message path.
func VerifyProof(proof []byte, inputs []byte) (bool, error) {
	start := time.Now()

	// Production fail-closed guard. This path verifies against genesisVK, a
	// fixed, content-free placeholder with no circuit and no trusted setup
	// behind it, so a proof accepted here attests to nothing about the
	// submitted data. Mirror the pattern in internal/hybrid/verifier.go:
	// consult the shared provenance status and refuse outright in production
	// mode instead of accepting a dev-only verifier. The guard lives INSIDE
	// VerifyProof (not at a call site) so every externally reachable caller
	// inherits it -- notably internal/pyapi/api.go's verifyProofPayload
	// (VerifyZKProof / BatchVerifyProofs CGo exports, reachable from the
	// Python SDK), which had no provenance check of its own.
	if err := GenesisVKVerifierStatus().ValidateProduction(); err != nil {
		return false, err
	}

	// Default denial outside production mode. Without this, every process that
	// did not set MOHAWK_PRODUCTION_MODE (and every deployment that relied on
	// the default) would accept the content-free genesis identity, which is
	// exactly the fail-open the placeholder comment warns about.
	if !genesisPlaceholderAllowed() {
		return false, fmt.Errorf("%w (development hatch %s is unset and must not be set in production)",
			ErrGenesisPlaceholderRejected, EnvAllowGenesisPlaceholder)
	}

	if len(proof) < ProofBytes {
		return false, fmt.Errorf(
			"invalid proof size: got %d bytes, need %d (BN254 compressed: G1[32]+G2[64]+G1[32])",
			len(proof), ProofBytes)
	}

	var pA bn254.G1Affine
	var pB bn254.G2Affine
	var pC bn254.G1Affine

	if _, err := pA.SetBytes(proof[0:32]); err != nil {
		return false, fmt.Errorf("invalid proof A (G1): %w", err)
	}
	if _, err := pB.SetBytes(proof[32:96]); err != nil {
		return false, fmt.Errorf("invalid proof B (G2): %w", err)
	}
	if _, err := pC.SetBytes(proof[96:128]); err != nil {
		return false, fmt.Errorf("invalid proof C (G1): %w", err)
	}

	// Reject proofs with any degenerate infinity point.
	if pA.IsInfinity() || pB.IsInfinity() || pC.IsInfinity() {
		return false, errors.New("degenerate proof: one or more points are at infinity")
	}

	// Groth16 multi-pairing check:  e(−A, B) · e(α, β) · e(IC₀, γ) · e(C, δ) = 1
	var negA bn254.G1Affine
	negA.Neg(&pA)

	ok, err := bn254.PairingCheck(
		[]bn254.G1Affine{negA, genesisVK.Alpha, genesisVK.IC0, pC},
		[]bn254.G2Affine{pB, genesisVK.Beta, genesisVK.Gamma, genesisVK.Delta},
	)
	if err != nil {
		return false, fmt.Errorf("pairing computation failed: %w", err)
	}

	// Defensive latency ceiling (not a performance or O(1)-scale claim).
	if elapsed := time.Since(start); elapsed > 15*time.Millisecond {
		return false, fmt.Errorf("verification latency %v exceeded theoretical O(1) bound", elapsed)
	}

	return ok, nil
}
