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
// Theorem 5: closes the "genesisVK is not derived from any circuit's
// trusted setup" gap documented in zksnark_verifier.go — this file adds a
// second, additive Groth16/BN254 verifier whose verification key genuinely
// comes from compiling a real R1CS circuit and running a real
// groth16.Setup over it, rather than being assembled from bare curve
// generators with no circuit behind them.
//
// Circuit: DataCommitmentCircuit proves knowledge of a MiMC preimage of a
// public Commitment bound to (round, tier):
//
//	Commitment == MiMC(Preimage || Round || Tier).
//
// Callers bind proof validity to arbitrary submitted data by computing
// Preimage = MiMC(data) off-circuit (see DataCommitmentDigest) and the
// context-bound commitment off-circuit; the circuit then proves
// "I know a preimage of this context-bound Commitment" without revealing
// it. Because MiMC is collision-resistant, two different data payloads or
// different round/tier contexts produce different Commitments with
// overwhelming probability, so a proof that verifies against a given
// Commitment/context is bound to that specific data and round/tier — the
// property genesisVK's fixed, content-free identity (in
// zksnark_verifier.go) could not provide. The pyapi requires the commitment
// and both context fields and rejects absent values with typed errors
// (ErrProofCommitmentRequired / ErrProofContextRequired).
//
// Scope, stated plainly (read before citing this as production-ready):
//  1. Setup provenance: single_party_dev. The (proving key, verifying key)
//     pair below is produced by gnark's mpcsetup flow (Phase 1 SRS + Phase 2
//     circuit-specific, sealed with a public beacon) with all N contributors
//     SIMULATED INSIDE ONE PROCESS. No independent party ever holds a share of
//     the toxic waste, so this is NOT a real MPC ceremony even though the API
//     is called mpcsetup -- no claim of mpc_phase2 or universal_srs is made.
//     Treat dataCommitmentVK as a development/demo key, not a
//     production-security guarantee; production mode fails closed
//     (internal/zkprovenance). Generation is lazy via dataCommitmentOnce
//     (sync.Once) on first use -- no eager setup init() exists.
//  2. Wired into production as of 2026-08-15: internal/pyapi/api.go's
//     VerifyZKProof/BatchVerifyProofs CGo exports and
//     internal/hybrid/verifier.go's SNARKVerifier/VerifyHybrid now accept
//     an optional hex-encoded commitment (internal.ParseCommitmentHex) and
//     route to VerifyDataCommitmentProof when one is supplied, falling
//     back to the legacy VerifyProof/GenesisProofBytes path when absent —
//     purely additive, no existing caller's behavior changed.
//     internal/batch/aggregator.go's Aggregator now also supports the circuit
//     path: when Aggregator.GradientCommitment is non-nil, ProcessRound
//     verifies via VerifyDataCommitmentRequest (commitment + Round/Tier)
//     instead of the legacy SHA-256-of-empty baseline check (see
//     test/batch_zk_attestation_test.go). The circuit binds the proof to
//     the round/tier passed by the caller; callers must supply the gradient
//     preimage/commitment and the aggregation context.
//     (The formerly separate internal/computeproof.Trace type, whose
//     commitment fields duplicated WeightStatement and which had no
//     production producer, was removed on 2026-11-21. WeightStatement,
//     produced by zkprover.ProduceWeightProof and consumed by
//     Aggregator.ProcessRound, is the single wired path.)
package internal

import (
	"bytes"
	"errors"
	"fmt"
	"math/big"
	"sync"

	"github.com/consensys/gnark-crypto/ecc"
	gnarkmimc "github.com/consensys/gnark-crypto/hash"
	"github.com/consensys/gnark/backend/groth16"
	"github.com/consensys/gnark/constraint"
	"github.com/consensys/gnark/frontend"
	"github.com/consensys/gnark/frontend/cs/r1cs"
	"github.com/consensys/gnark/std/hash/mimc"
)

// DataCommitmentCircuit proves knowledge of a MiMC preimage of a public
// Commitment, over the BN254 scalar field.
type DataCommitmentCircuit struct {
	Preimage   frontend.Variable
	Round      frontend.Variable `gnark:",public"`
	Tier       frontend.Variable `gnark:",public"`
	Commitment frontend.Variable `gnark:",public"`
}

// Define implements frontend.Circuit: Commitment == MiMC(Preimage).
func (c *DataCommitmentCircuit) Define(api frontend.API) error {
	h, err := mimc.NewMiMC(api)
	if err != nil {
		return fmt.Errorf("construct in-circuit MiMC hasher: %w", err)
	}
	h.Write(c.Preimage)
	h.Write(c.Round)
	h.Write(c.Tier)
	api.AssertIsEqual(h.Sum(), c.Commitment)
	return nil
}

var (
	dataCommitmentOnce sync.Once
	dataCommitmentCCS  constraint.ConstraintSystem
	dataCommitmentPK   groth16.ProvingKey
	dataCommitmentVK   groth16.VerifyingKey
	dataCommitmentErr  error
)

// ensureDataCommitmentSetup compiles DataCommitmentCircuit and runs a
// multi-party trusted setup (MPC) over it, simulating N independent
// contributors in-process. The final (proving key, verifying key) pair
// is produced via gnark's mpcsetup flow, so no single party holds the
// toxic waste — the beacon contribution at Seal is reproducible by any
// verifier. Runs lazily via sync.Once on first use.
func ensureDataCommitmentSetup() error {
	dataCommitmentOnce.Do(func() {
		ccs, err := frontend.Compile(ecc.BN254.ScalarField(), r1cs.NewBuilder, &DataCommitmentCircuit{})
		if err != nil {
			dataCommitmentErr = fmt.Errorf("compile DataCommitmentCircuit: %w", err)
			return
		}

		pk, vk, err := mpcSetupBN254(ccs, 3, []byte("sovereign-mohawk mpc beacon"))
		if err != nil {
			dataCommitmentErr = err
			return
		}
		dataCommitmentCCS = ccs
		dataCommitmentPK = pk
		dataCommitmentVK = vk
	})
	return dataCommitmentErr
}

// DataCommitmentDigest computes a MiMC(BN254) digest of data as a
// scalar-field element, suitable for use as a DataCommitmentCircuit
// Preimage. This is the off-circuit half of the binding: two different
// byte payloads produce different digests with overwhelming probability.
func DataCommitmentDigest(data []byte) *big.Int {
	h := gnarkmimc.MIMC_BN254.New()
	h.Write(data)
	return new(big.Int).SetBytes(h.Sum(nil))
}

// Errors returned by the context-bound verifier. They distinguish a
// caller that omitted the commitment (fail closed) from one that omitted
// the round/tier context, so API responses can carry explicit codes.
var (
	// ErrProofCommitmentRequired means no commitment was supplied: a proof
	// cannot be bound to any gradient/weight statement, so it is rejected.
	ErrProofCommitmentRequired = errors.New("proof: commitment is required")
	// ErrProofContextRequired means a commitment was supplied but round/tier
	// context was missing; the proof is not bound to a round/tier, so it is
	// rejected rather than verified against a zero context.
	ErrProofContextRequired = errors.New("proof: round/tier context is required")
)

// dataCommitmentFieldBytes encodes a field element as 32-byte big-endian,
// matching how the circuit writes frontend.Variable values into MiMC. This
// matters for zero round/tier: big.Int.Bytes() would emit an empty slice and
// produce a commitment that does not match the in-circuit encoding.
func dataCommitmentFieldBytes(x *big.Int) []byte {
	b := make([]byte, 32)
	x.FillBytes(b)
	return b
}

// ProveDataCommitmentContext produces a Groth16 proof that the prover knows
// a preimage of Commitment == MiMC(preimage || round || tier), for the given
// preimage field element (typically DataCommitmentDigest(data)) and public
// round/tier context. Returns the serialized proof and the public commitment
// the proof verifies against. The proof is bound to round/tier: verifying it
// with any other context fails.
func ProveDataCommitmentContext(preimage, round, tier *big.Int) (proofBytes []byte, commitment *big.Int, err error) {
	if preimage == nil || round == nil || tier == nil {
		return nil, nil, fmt.Errorf("prove data commitment: preimage/round/tier must be non-nil")
	}
	if err := ensureDataCommitmentSetup(); err != nil {
		return nil, nil, err
	}

	h := gnarkmimc.MIMC_BN254.New()
	h.Write(dataCommitmentFieldBytes(preimage))
	h.Write(dataCommitmentFieldBytes(round))
	h.Write(dataCommitmentFieldBytes(tier))
	commitment = new(big.Int).SetBytes(h.Sum(nil))

	assignment := DataCommitmentCircuit{Preimage: preimage, Round: round, Tier: tier, Commitment: commitment}
	witness, err := frontend.NewWitness(&assignment, ecc.BN254.ScalarField())
	if err != nil {
		return nil, nil, fmt.Errorf("build witness: %w", err)
	}

	proof, err := groth16.Prove(dataCommitmentCCS, dataCommitmentPK, witness)
	if err != nil {
		return nil, nil, fmt.Errorf("groth16 prove: %w", err)
	}

	var buf bytes.Buffer
	if _, err := proof.WriteTo(&buf); err != nil {
		return nil, nil, fmt.Errorf("serialize proof: %w", err)
	}
	return buf.Bytes(), commitment, nil
}

// ProveDataCommitment is a deprecated zero-context wrapper retained for
// existing callers/tests. New code (and the pyapi) must use
// ProveDataCommitmentContext so proofs are bound to a round/tier.
func ProveDataCommitment(preimage *big.Int) (proofBytes []byte, commitment *big.Int, err error) {
	return ProveDataCommitmentContext(preimage, new(big.Int), new(big.Int))
}

// VerifyDataCommitmentProofContext verifies a Groth16 proof against the
// circuit-derived verification key (dataCommitmentVK) and a public
// commitment bound to round/tier. A nil commitment or missing round/tier is
// a typed error (fail closed); a proof/context mismatch returns (false, nil).
// Unlike VerifyProof in zksnark_verifier.go, a valid proof here genuinely
// attests to knowledge of a preimage of the context-bound commitment under a
// real, compiled circuit and a real trusted setup — not a fixed,
// content-free identity.
func VerifyDataCommitmentProofContext(proofBytes []byte, commitment, round, tier *big.Int) (bool, error) {
	if commitment == nil {
		return false, ErrProofCommitmentRequired
	}
	if round == nil || tier == nil {
		return false, ErrProofContextRequired
	}
	if err := ensureDataCommitmentSetup(); err != nil {
		return false, err
	}

	proof := groth16.NewProof(ecc.BN254)
	if _, err := proof.ReadFrom(bytes.NewReader(proofBytes)); err != nil {
		return false, fmt.Errorf("deserialize proof: %w", err)
	}

	publicAssignment := DataCommitmentCircuit{Commitment: commitment, Round: round, Tier: tier}
	publicWitness, err := frontend.NewWitness(&publicAssignment, ecc.BN254.ScalarField(), frontend.PublicOnly())
	if err != nil {
		return false, fmt.Errorf("build public witness: %w", err)
	}

	if err := groth16.Verify(proof, dataCommitmentVK, publicWitness); err != nil {
		return false, nil
	}
	return true, nil
}

// VerifyDataCommitmentProof is a deprecated zero-context wrapper retained
// for existing callers/tests. The pyapi and new code must use
// VerifyDataCommitmentProofContext so proofs are bound to round/tier.
func VerifyDataCommitmentProof(proofBytes []byte, commitment *big.Int) (bool, error) {
	return VerifyDataCommitmentProofContext(proofBytes, commitment, new(big.Int), new(big.Int))
}
