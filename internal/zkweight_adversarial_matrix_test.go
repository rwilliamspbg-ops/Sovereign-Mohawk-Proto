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

// This file implements the gnark/Groth16 ZK adversarial matrix for the seeded
// weight-update circuit (WeightUpdateCircuitSeeded) in package internal. It is
// deliberately NOT behind the zkadversarial build tag: the review requires the
// matrix to run under the ordinary `go test ./internal` invocation.
//
// Each case records {case, expected, actual, verdict, passed, notes} and the
// suite writes results/go-live/evidence/adversarial-2026-12-26/zk_matrix_adversarial.json
// (walking up from os.Getwd() to go.mod). Where a case cannot be expressed
// because the verifier API does not expose the concept, the residual is labelled
// honestly as a gap instead of inventing an API.
package internal

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/consensys/gnark-crypto/ecc"
	"github.com/consensys/gnark-crypto/ecc/bn254/fr"
	"github.com/consensys/gnark/backend/groth16"
	"github.com/consensys/gnark/frontend"
	"github.com/consensys/gnark/frontend/cs/r1cs"

	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/zkprovenance"
)

// advMatrixDateStamp is the review's evidence date. It names the artifact
// directory only; it is not a claim about when the tests ran.
const advMatrixDateStamp = "adversarial-2026-12-26"

// advMatrixAltCircuit mirrors the public-variable layout of
// WeightUpdateCircuitSeeded (same nine public fields, same order) but constrains
// a different relation. It stands in for a tampered constraint system: a proof
// that is valid under the real circuit must NOT verify against a VK derived from
// these different constraints, because the Groth16 VK is bound to the exact
// constraint system (the circuit digest). Using the same public arity keeps the
// rejection a genuine pairing failure rather than a witness-size mismatch.
type advMatrixAltCircuit struct {
	ModelHashBefore   frontend.Variable `gnark:",public"`
	ModelHashAfter    frontend.Variable `gnark:",public"`
	DatasetCommitment frontend.Variable `gnark:",public"`
	GradNormBound     frontend.Variable `gnark:",public"`
	DPEpsilon         frontend.Variable `gnark:",public"`
	NoiseNormBound    frontend.Variable `gnark:",public"`
	UpdateHash        frontend.Variable `gnark:",public"`
	SecretCommit      frontend.Variable `gnark:",public"`
	RoundNonce        frontend.Variable `gnark:",public"`

	Witness frontend.Variable
}

func (c *advMatrixAltCircuit) Define(api frontend.API) error {
	api.AssertIsEqual(c.Witness, c.ModelHashBefore)
	return nil
}

// --- fixtures ---------------------------------------------------------------

func advMatrixSecret() *big.Int { return new(big.Int).Lsh(big.NewInt(1), 200) }

func advMatrixWitness(t *testing.T) WeightSeededWitness {
	t.Helper()
	var w WeightSeededWitness
	values := []float64{0.5, -0.25, 1, -1.5, 2, -0.75, 0.125, -0.5}
	for i, value := range values {
		encoded, err := EncodeFixedPoint(value)
		if err != nil {
			t.Fatalf("encode gradient %d: %v", i, err)
		}
		w.Gradients[i] = encoded
	}
	w.TrainingSteps = 7
	return w
}

func advMatrixPublicInputs() WeightSeededPublicInputs {
	return WeightSeededPublicInputs{
		ModelHashBefore:   big.NewInt(101),
		DatasetCommitment: big.NewInt(202),
		// Large enough that the honest witness satisfies the gradient-norm
		// inequality (so the proof is genuinely provable), unlike the mutant
		// fixture in the zkadversarial-tagged file.
		GradNormBound:  big.NewInt(1 << 34),
		DPEpsilon:      big.NewInt(3),
		NoiseNormBound: big.NewInt(1 << 17),
		RoundNonce:     big.NewInt(303),
	}
}

// advMatrixValidProof returns a genuine seeded Groth16 proof for the fixture.
func advMatrixValidProof(t *testing.T) ([]byte, WeightSeededStatement) {
	t.Helper()
	raw, st, err := ProveWeightUpdateSeeded(advMatrixPublicInputs(), advMatrixWitness(t), advMatrixSecret())
	if err != nil {
		t.Fatalf("prove valid seeded proof: %v", err)
	}
	return raw, st
}

// advMatrixDecodeProof splits an envelope into the raw Groth16 proof and the
// embedded public statement.
func advMatrixDecodeProof(t *testing.T, raw []byte) (groth16.Proof, WeightSeededStatement) {
	t.Helper()
	proofBytes, st, err := DecodeWeightSeededProof(raw)
	if err != nil {
		t.Fatalf("decode seeded envelope: %v", err)
	}
	proof := groth16.NewProof(ecc.BN254)
	if _, err := proof.ReadFrom(bytes.NewReader(proofBytes)); err != nil {
		t.Fatalf("deserialize seeded proof: %v", err)
	}
	return proof, st
}

// advMatrixVerifyAgainstVK verifies a decoded proof against an arbitrary VK and
// the given statement's public witness.
func advMatrixVerifyAgainstVK(t *testing.T, proof groth16.Proof, vk groth16.VerifyingKey, st WeightSeededStatement) error {
	t.Helper()
	pub := WeightUpdateCircuitSeeded{
		ModelHashBefore: st.ModelHashBefore, ModelHashAfter: st.ModelHashAfter,
		DatasetCommitment: st.DatasetCommitment, GradNormBound: st.GradNormBound,
		DPEpsilon: st.DPEpsilon, NoiseNormBound: st.NoiseNormBound,
		UpdateHash: st.UpdateHash, SecretCommit: st.SecretCommit, RoundNonce: st.RoundNonce,
	}
	w, err := frontend.NewWitness(&pub, ecc.BN254.ScalarField(), frontend.PublicOnly())
	if err != nil {
		t.Fatalf("build public witness: %v", err)
	}
	return groth16.Verify(proof, vk, w)
}

// advMatrixRegeneratedVK runs a second, independent in-process setup of the SAME
// seeded circuit. The setup draws fresh toxic waste each call, so the resulting
// VK differs from the pinned weightSeededVK even though the circuit is identical.
// A single contributor is used because the point is only that the VK is a
// different, valid key for the same circuit, not that it matches the pinned
// contributor count.
func advMatrixRegeneratedVK(t *testing.T) groth16.VerifyingKey {
	t.Helper()
	if err := ensureWeightSeededSetup(); err != nil {
		t.Fatalf("ensure seeded setup: %v", err)
	}
	_, vk, err := mpcSetupBN254(weightSeededCCS, 1, []byte("adv-matrix regenerated setup beacon 2026-12-26"))
	if err != nil {
		t.Fatalf("regenerated seeded setup: %v", err)
	}
	return vk
}

// advMatrixAltConstraintVK compiles the alternate constraint system and runs a
// setup for it, returning the VK a "tampered circuit digest" would pin.
func advMatrixAltConstraintVK(t *testing.T) groth16.VerifyingKey {
	t.Helper()
	ccs, err := frontend.Compile(ecc.BN254.ScalarField(), r1cs.NewBuilder, &advMatrixAltCircuit{})
	if err != nil {
		t.Fatalf("compile alt constraint circuit: %v", err)
	}
	_, vk, err := mpcSetupBN254(ccs, 3, []byte("adv-matrix alt-constraint beacon 2026-12-26"))
	if err != nil {
		t.Fatalf("alt-constraint setup: %v", err)
	}
	return vk
}

// advMatrixConstraintDigest is a sha256 over the serialized real constraint
// system. It is recorded for provenance only; the verifier never consumes it
// (the seeded envelope carries no constraint-digest field).
func advMatrixConstraintDigest(t *testing.T) string {
	t.Helper()
	if err := ensureWeightSeededSetup(); err != nil {
		t.Fatalf("ensure seeded setup: %v", err)
	}
	var buf bytes.Buffer
	if _, err := weightSeededCCS.WriteTo(&buf); err != nil {
		t.Fatalf("serialize constraint system: %v", err)
	}
	sum := sha256.Sum256(buf.Bytes())
	return hex.EncodeToString(sum[:])
}

// advMatrixSeededV1Envelope builds a syntactically valid seeded envelope whose
// version byte is the rejected legacy version 1.
func advMatrixSeededV1Envelope() []byte {
	out := make([]byte, 0, weightSeededProofHeader+8)
	out = append(out, weightSeededProofMagic[:]...)
	out = append(out, weightSeededProofVersionLegacy)
	var arity [2]byte
	binary.BigEndian.PutUint16(arity[:], WeightGradientCount)
	out = append(out, arity[:]...)
	for i := 0; i < 9; i++ {
		var field [fr.Bytes]byte
		big.NewInt(int64(i + 1)).FillBytes(field[:])
		out = append(out, field[:]...)
	}
	return append(out, make([]byte, 8)...)
}

// advMatrixLegacyEnvelopeFrame builds a syntactically framed envelope carrying
// the LEGACY WeightUpdateCircuit scheme magic ("SMWP"). It is a frame only: the
// seeded verifier must refuse it on the scheme/magic check before any proof
// work, so no legacy setup or proving is required to exercise the mismatch.
func advMatrixLegacyEnvelopeFrame() []byte {
	out := make([]byte, 0, weightProofHeader+8)
	out = append(out, weightProofMagic[:]...)
	out = append(out, weightProofVersion)
	var arity [2]byte
	binary.BigEndian.PutUint16(arity[:], WeightGradientCount)
	out = append(out, arity[:]...)
	for i := 0; i < 7; i++ {
		var field [fr.Bytes]byte
		big.NewInt(int64(i + 1)).FillBytes(field[:])
		out = append(out, field[:]...)
	}
	return append(out, make([]byte, 8)...)
}

func advMatrixCloneStatement(st WeightSeededStatement) WeightSeededStatement {
	clone := func(v *big.Int) *big.Int {
		if v == nil {
			return nil
		}
		return new(big.Int).Set(v)
	}
	return WeightSeededStatement{
		ModelHashBefore: clone(st.ModelHashBefore), ModelHashAfter: clone(st.ModelHashAfter),
		DatasetCommitment: clone(st.DatasetCommitment), GradNormBound: clone(st.GradNormBound),
		DPEpsilon: clone(st.DPEpsilon), NoiseNormBound: clone(st.NoiseNormBound),
		UpdateHash: clone(st.UpdateHash), SecretCommit: clone(st.SecretCommit), RoundNonce: clone(st.RoundNonce),
	}
}

func advMatrixRepoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("os.Getwd: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("go.mod not found above %s", dir)
		}
		dir = parent
	}
}

// --- artifact ---------------------------------------------------------------

type advMatrixCase struct {
	Case        string `json:"case"`
	Expected    string `json:"expected"`
	Actual      string `json:"actual"`
	Verdict     string `json:"verdict"`
	Passed      bool   `json:"passed"`
	ResidualGap string `json:"residual_gap,omitempty"`
	Notes       string `json:"notes"`
}

type advMatrixArtifact struct {
	GeneratedAt      string          `json:"generated_at"`
	Suite            string          `json:"suite"`
	Circuit          string          `json:"circuit"`
	Verifier         string          `json:"verifier"`
	SetupProvenance  string          `json:"setup_provenance"`
	ConstraintCount  int             `json:"constraint_count"`
	ConstraintDigest string          `json:"constraint_digest"`
	ValidProofHash   string          `json:"valid_proof_hash"`
	Cases            []advMatrixCase `json:"cases"`
	ResidualGaps     []string        `json:"residual_gaps"`
	Total            int             `json:"total"`
	Passed           int             `json:"passed"`
	Failed           int             `json:"failed"`
	AllPassed        bool            `json:"all_passed"`
}

// advMatrixClassify renders a concise, stable "actual" string. It never leaks a
// full gnark pairing error into the artifact.
func advMatrixClassify(ok bool, err error) string {
	switch {
	case ok:
		return "accepted"
	case err == nil:
		return "rejected:false_nil"
	case errors.Is(err, ErrWeightMalformedProof):
		return "rejected:malformed_envelope"
	case errors.Is(err, ErrWeightStatementMismatch):
		return "rejected:statement_mismatch"
	case errors.Is(err, ErrWeightProofRejected):
		return "rejected:proof_rejected"
	case errors.Is(err, ErrGenesisPlaceholderRejected):
		return "rejected:genesis_placeholder"
	default:
		return "rejected:error"
	}
}

func advMatrixVerifyError(t *testing.T, err error) string {
	t.Helper()
	if err == nil {
		return "accepted"
	}
	return "rejected:pairing_error"
}

// TestAdversarialSeededZKMatrix runs the ten-case adversarial matrix for the
// seeded Groth16 circuit and writes the evidence artifact.
func TestAdversarialSeededZKMatrix(t *testing.T) {
	if err := ensureWeightSeededSetup(); err != nil {
		t.Fatalf("ensure seeded setup: %v", err)
	}

	// Control: the honest proof must verify against the pinned VK.
	startProve := time.Now()
	validRaw, validSt := advMatrixValidProof(t)
	t.Logf("valid seeded prove: %s", time.Since(startProve))
	if ok, err := VerifyWeightSeededProof(validRaw); !ok || err != nil {
		t.Fatalf("control failed: honest seeded proof did not verify (ok=%v err=%v)", ok, err)
	}
	validHash := sha256.Sum256(validRaw)

	var cases []advMatrixCase
	record := func(c advMatrixCase) {
		cases = append(cases, c)
		if !c.Passed {
			t.Errorf("adversarial case %q FAILED: expected=%s actual=%s notes=%s", c.Case, c.Expected, c.Actual, c.Notes)
		}
	}

	// The alternate constraint system's VK is computed once and reused for both
	// the tampered-constraint-digest and the circuit-identifier-mismatch cases.
	startAlt := time.Now()
	altVK := advMatrixAltConstraintVK(t)
	t.Logf("alt-constraint setup: %s", time.Since(startAlt))

	// 1. forged_proof: valid public inputs, tampered proof bytes.
	{
		tampered := append([]byte(nil), validRaw...)
		tampered[len(tampered)-1] ^= 0xFF
		ok, err := VerifyWeightSeededProof(tampered)
		actual := advMatrixClassify(ok, err)
		record(advMatrixCase{
			Case:     "forged_proof",
			Expected: "rejected",
			Actual:   actual,
			Verdict:  "rejected",
			Passed:   !ok,
			Notes:    "flipped the last proof byte after the public-input header; embedded statement intact, so this isolates proof forgery",
		})
	}

	// 2. tampered_statement_digest: tamper an embedded public input.
	{
		tampered := append([]byte(nil), validRaw...)
		// LSB of the UpdateHash public input keeps the value canonical while
		// changing it, so the proof no longer matches its own statement.
		off := 7 + 6*fr.Bytes + (fr.Bytes - 1)
		tampered[off] ^= 0x01
		ok, err := VerifyWeightSeededProof(tampered)
		actual := advMatrixClassify(ok, err)
		record(advMatrixCase{
			Case:     "tampered_statement_digest",
			Expected: "rejected",
			Actual:   actual,
			Verdict:  "rejected",
			Passed:   !ok,
			Notes:    "flipped the LSB of the embedded UpdateHash public input; the pairing no longer matches the mutated statement",
		})
	}

	// 3. tampered_constraint_digest: verify a real proof against a VK derived
	// from a different constraint system (same public arity).
	{
		proof, st := advMatrixDecodeProof(t, validRaw)
		err := advMatrixVerifyAgainstVK(t, proof, altVK, st)
		actual := advMatrixVerifyError(t, err)
		record(advMatrixCase{
			Case:     "tampered_constraint_digest",
			Expected: "rejected",
			Actual:   actual,
			Verdict:  "rejected",
			Passed:   err != nil,
			Notes:    "the seeded envelope carries no explicit constraint/circuit digest field; the binding is the pinned VK. A VK from a different constraint system (same 9 public inputs) rejects the real proof.",
		})
	}

	// 4. wrong_pinned_vk: verify a valid proof against a freshly regenerated VK
	// of the SAME circuit.
	{
		proof, st := advMatrixDecodeProof(t, validRaw)
		startRegen := time.Now()
		vk2 := advMatrixRegeneratedVK(t)
		t.Logf("regenerated same-circuit setup: %s", time.Since(startRegen))
		if err := advMatrixVerifyAgainstVK(t, proof, weightSeededVK, st); err != nil {
			t.Fatalf("control failed: valid proof rejected by its own pinned VK: %v", err)
		}
		err := advMatrixVerifyAgainstVK(t, proof, vk2, st)
		actual := advMatrixVerifyError(t, err)
		record(advMatrixCase{
			Case:     "wrong_pinned_vk",
			Expected: "rejected",
			Actual:   actual,
			Verdict:  "rejected",
			Passed:   err != nil,
			Notes:    "a second independent setup of the same circuit yields a different VK (fresh toxic waste); the valid proof is rejected under it, confirming the proof is bound to the exact pinned VK",
		})
	}

	// 5. embedded_or_prover_vk: no verifier API accepts a VK from the proof or
	// envelope. Demonstrate that appended bytes (a would-be embedded VK) are
	// rejected, and label the structural residual.
	{
		smuggled := append(append([]byte(nil), validRaw...), []byte("EMBEDDED-VK-ATTEMPT")...)
		ok, err := VerifyWeightSeededProof(smuggled)
		actual := advMatrixClassify(ok, err)
		record(advMatrixCase{
			Case:        "embedded_or_prover_vk",
			Expected:    "rejected or gap",
			Actual:      actual,
			Verdict:     "rejected",
			Passed:      !ok,
			ResidualGap: "gap_no_embedded_vk_api",
			Notes:       "the verifier API takes no VK argument and the seeded envelope carries no VK field; appending a would-be embedded VK is rejected as trailing bytes. No API path accepts a prover/embedded VK, so the attack surface does not exist.",
		})
	}

	// 6. wrong_commitment_or_public_input: valid proof against a mismatched
	// commitment (SecretCommit) and a mismatched dataset public input.
	{
		badCommit := advMatrixCloneStatement(validSt)
		badCommit.SecretCommit = new(big.Int).Add(validSt.SecretCommit, big.NewInt(1))
		okA, errA := VerifyWeightSeededProofAgainst(validRaw, weightStatementFromSeeded(badCommit))

		badData := advMatrixCloneStatement(validSt)
		badData.DatasetCommitment = new(big.Int).Add(validSt.DatasetCommitment, big.NewInt(1))
		okB, errB := VerifyWeightSeededProofAgainst(validRaw, weightStatementFromSeeded(badData))

		passed := !okA && !okB && errors.Is(errA, ErrWeightStatementMismatch) && errors.Is(errB, ErrWeightStatementMismatch)
		actual := fmt.Sprintf("commitment:%s dataset:%s", advMatrixClassify(okA, errA), advMatrixClassify(okB, errB))
		record(advMatrixCase{
			Case:     "wrong_commitment_or_public_input",
			Expected: "rejected",
			Actual:   actual,
			Verdict:  "rejected",
			Passed:   passed,
			Notes:    "a mismatched SecretCommit and a mismatched DatasetCommitment each produce ErrWeightStatementMismatch",
		})
	}

	// 7. replay_across_context: same valid proof replayed under a different
	// round/commitment is rejected; the identical replay residual is labelled.
	{
		otherRound := advMatrixCloneStatement(validSt)
		otherRound.RoundNonce = new(big.Int).Add(validSt.RoundNonce, big.NewInt(1))
		okA, errA := VerifyWeightSeededProofAgainst(validRaw, weightStatementFromSeeded(otherRound))

		otherCommit := advMatrixCloneStatement(validSt)
		otherCommit.SecretCommit = new(big.Int).Add(validSt.SecretCommit, big.NewInt(7))
		okB, errB := VerifyWeightSeededProofAgainst(validRaw, weightStatementFromSeeded(otherCommit))

		// Residual: the verifier is stateless, so replaying the identical
		// (proof, statement) pair is accepted. This is the documented gap.
		okSame, errSame := VerifyWeightSeededProof(validRaw)

		passed := !okA && !okB && okSame && errSame == nil &&
			errors.Is(errA, ErrWeightStatementMismatch) && errors.Is(errB, ErrWeightStatementMismatch)
		actual := fmt.Sprintf("other_round:%s other_commitment:%s identical_replay:%s",
			advMatrixClassify(okA, errA), advMatrixClassify(okB, errB), advMatrixClassify(okSame, errSame))
		record(advMatrixCase{
			Case:        "replay_across_context",
			Expected:    "rejected across context; identical replay residual labelled",
			Actual:      actual,
			Verdict:     "rejected",
			Passed:      passed,
			ResidualGap: "gap_stateless_replay",
			Notes:       "the proof is bound to its public statement (round/commitment), so cross-context replay is rejected. The Groth16 verifier is stateless: there is no nonce/nullifier, so replaying the byte-identical (proof, statement) is accepted. That is the residual gap_stateless_replay, mitigated only by out-of-band round tracking.",
		})
	}

	// 8. batch_mixed_valid_invalid: one valid and several invalid proofs.
	{
		forged := append([]byte(nil), validRaw...)
		forged[len(forged)-1] ^= 0xFF
		tamperedStmt := append([]byte(nil), validRaw...)
		tamperedStmt[7+6*fr.Bytes+(fr.Bytes-1)] ^= 0x01
		garbage := make([]byte, weightSeededProofHeader+16)
		copy(garbage, weightSeededProofMagic[:])
		garbage[4] = weightSeededProofVersion
		binary.BigEndian.PutUint16(garbage[5:7], WeightGradientCount)

		batch := []struct {
			name string
			raw  []byte
			want bool
		}{
			{"valid", validRaw, true},
			{"forged_proof", forged, false},
			{"tampered_statement", tamperedStmt, false},
			{"garbage_proof", garbage, false},
		}
		allOK := true
		summary := ""
		for _, item := range batch {
			ok, err := VerifyWeightSeededProof(item.raw)
			if ok != item.want {
				allOK = false
			}
			summary += fmt.Sprintf("%s:%s;", item.name, advMatrixClassify(ok, err))
		}
		record(advMatrixCase{
			Case:     "batch_mixed_valid_invalid",
			Expected: "one valid accepted, every invalid rejected",
			Actual:   summary,
			Verdict:  "rejected",
			Passed:   allOK,
			Notes:    "batch of 4: 1 valid + 3 invalid (forged, tampered statement, garbage). The valid one verifies and every invalid one is rejected.",
		})
	}

	// 9. scheme_or_circuit_mismatch: a proof/envelope from a different
	// scheme/circuit is not accepted by the seeded verifier.
	{
		// (a) scheme mismatch: the legacy WeightUpdateCircuit envelope scheme
		// (magic SMWP) is refused by the seeded decoder before any proof work.
		legacyFrame := advMatrixLegacyEnvelopeFrame()
		okA, errA := VerifyWeightSeededProofStrict(legacyFrame, WeightStatement{})

		// (b) circuit-identifier mismatch: a seeded proof does not verify under
		// a VK from a different circuit (the alternate constraint system).
		proof, st := advMatrixDecodeProof(t, validRaw)
		errB := advMatrixVerifyAgainstVK(t, proof, altVK, st)

		passed := !okA && errors.Is(errA, ErrWeightMalformedProof) && errB != nil
		actual := fmt.Sprintf("legacy_scheme_envelope_via_seeded:%s seeded_proof_vs_other_circuit_vk:%s",
			advMatrixClassify(okA, errA), advMatrixVerifyError(t, errB))
		record(advMatrixCase{
			Case:     "scheme_or_circuit_mismatch",
			Expected: "rejected",
			Actual:   actual,
			Verdict:  "rejected",
			Passed:   passed,
			Notes:    "a legacy WeightUpdateCircuit envelope (scheme magic SMWP vs the seeded SMSD) is rejected by the seeded decoder as malformed, and a seeded proof does not verify under a different circuit's VK: scheme and circuit identifiers are both bound.",
		})
	}

	// 10. legacy_or_embedded_vk_format: legacy formats are rejected fail-closed.
	{
		// (a) seeded version-1 (pre-domain-separation) legacy envelope.
		v1 := advMatrixSeededV1Envelope()
		okA, errA := VerifyWeightSeededProof(v1)

		// (b) legacy genesis path: default-deny outside production mode.
		origMode := os.Getenv(zkprovenance.EnvProductionMode)
		origHatch := os.Getenv(EnvAllowGenesisPlaceholder)
		defer func() {
			_ = os.Setenv(zkprovenance.EnvProductionMode, origMode)
			_ = os.Setenv(EnvAllowGenesisPlaceholder, origHatch)
		}()
		_ = os.Setenv(zkprovenance.EnvProductionMode, "")
		_ = os.Setenv(EnvAllowGenesisPlaceholder, "")
		okB, errB := VerifyProof(GenesisProofBytes(), nil)

		// (c) legacy genesis path in production mode: FAIL CLOSED.
		_ = os.Setenv(zkprovenance.EnvProductionMode, "1")
		okC, errC := VerifyProof(GenesisProofBytes(), nil)

		passed := !okA && errA != nil &&
			!okB && errors.Is(errB, ErrGenesisPlaceholderRejected) &&
			!okC && errC != nil
		actual := fmt.Sprintf("seeded_v1:%s genesis_default_deny:%s genesis_production:%s",
			advMatrixClassify(okA, errA), advMatrixClassify(okB, errB), advMatrixClassify(okC, errC))
		record(advMatrixCase{
			Case:        "legacy_or_embedded_vk_format",
			Expected:    "rejected fail-closed",
			Actual:      actual,
			Verdict:     "rejected",
			Passed:      passed,
			ResidualGap: "gap_no_embedded_vk_format",
			Notes:       "the seeded version-1 legacy envelope is rejected fail-closed; the legacy genesis path is default-deny and FAIL CLOSED in production mode. No legacy envelope format embeds a VK (the 128-byte genesis proof has no VK field and genesisVK is a fixed in-code constant), so there is no embedded-VK legacy format to accept.",
		})
	}

	// --- artifact -----------------------------------------------------------
	var residualGaps []string
	passedCount := 0
	for _, c := range cases {
		if c.Passed {
			passedCount++
		}
		if c.ResidualGap != "" {
			residualGaps = append(residualGaps, c.ResidualGap)
		}
	}

	artifact := advMatrixArtifact{
		GeneratedAt:      time.Now().UTC().Format(time.RFC3339),
		Suite:            "zkweight adversarial matrix (gnark/Groth16 seeded circuit)",
		Circuit:          "WeightUpdateCircuitSeeded",
		Verifier:         WeightVerifierName,
		SetupProvenance:  string(WeightSetupProvenance()),
		ConstraintCount:  mustConstraintCount(t),
		ConstraintDigest: advMatrixConstraintDigest(t),
		ValidProofHash:   hex.EncodeToString(validHash[:]),
		Cases:            cases,
		ResidualGaps:     residualGaps,
		Total:            len(cases),
		Passed:           passedCount,
		Failed:           len(cases) - passedCount,
		AllPassed:        passedCount == len(cases),
	}

	dir := filepath.Join(advMatrixRepoRoot(t), "results", "go-live", "evidence", advMatrixDateStamp)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir artifact dir %s: %v", dir, err)
	}
	data, err := json.MarshalIndent(artifact, "", "  ")
	if err != nil {
		t.Fatalf("marshal artifact: %v", err)
	}
	path := filepath.Join(dir, "zk_matrix_adversarial.json")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write artifact %s: %v", path, err)
	}
	t.Logf("adversarial ZK matrix: %d/%d cases passed, residual gaps %v, artifact=%s",
		artifact.Passed, artifact.Total, artifact.ResidualGaps, path)
}

func mustConstraintCount(t *testing.T) int {
	t.Helper()
	n, err := WeightSeededCircuitConstraintCount()
	if err != nil {
		t.Fatalf("seeded constraint count: %v", err)
	}
	return n
}

// --- AG-03 VK-free envelope ------------------------------------------------

// vkFreeEnvelopeCase is one row of the AG-03 evidence artifact.
type vkFreeEnvelopeCase struct {
	Case     string `json:"case"`
	Expected string `json:"expected"`
	Actual   string `json:"actual"`
	Verdict  string `json:"verdict"`
	Passed   bool   `json:"passed"`
	Notes    string `json:"notes"`
}

type vkFreeEnvelopeArtifact struct {
	GeneratedAt string               `json:"generated_at"`
	Suite       string               `json:"suite"`
	Parser      string               `json:"parser"`
	Magic       string               `json:"magic"`
	Cases       []vkFreeEnvelopeCase `json:"cases"`
	Total       int                  `json:"total"`
	Passed      int                  `json:"passed"`
	Failed      int                  `json:"failed"`
	AllPassed   bool                 `json:"all_passed"`
}

// TestAdversarialVKFreeEnvelope covers AG-03: ParseSeededEnvelope accepts a
// valid VK-free "SWMP-SEEDED-V1" envelope and rejects, fail-closed, an unknown
// magic or any blob carrying an embedded verifying-key field. It does not touch
// the existing "SMSD" seeded proof-frame verify path.
func TestAdversarialVKFreeEnvelope(t *testing.T) {
	var cases []vkFreeEnvelopeCase
	record := func(c vkFreeEnvelopeCase) {
		cases = append(cases, c)
		if !c.Passed {
			t.Errorf("vk-free envelope case %q FAILED: expected=%s actual=%s notes=%s", c.Case, c.Expected, c.Actual, c.Notes)
		}
	}

	statement := []byte("public-statement-bytes")
	proof := []byte("proof-bytes")
	validEnvelope := EncodeSeededEnvelope(statement, proof)

	// 1. A valid VK-free envelope is accepted and round-trips.
	{
		env, err := ParseSeededEnvelope(validEnvelope)
		ok := err == nil && bytes.Equal(env.Statement, statement) && bytes.Equal(env.Proof, proof)
		actual := "accepted (statement/proof round-trip OK)"
		switch {
		case err != nil:
			actual = "rejected: " + err.Error()
		case !ok:
			actual = "accepted but fields did not round-trip"
		}
		record(vkFreeEnvelopeCase{
			Case:     "valid_vkfree_envelope_accepted",
			Expected: "accepted; statement and proof round-trip",
			Actual:   actual,
			Verdict:  "accepted",
			Passed:   ok,
			Notes:    "EncodeSeededEnvelope/ParseSeededEnvelope round-trip the magic \"SWMP-SEEDED-V1\" envelope, which carries no verifying-key field.",
		})
	}

	// 2. A blob with the valid magic but an embedded VK field is rejected.
	{
		crafted := append([]byte(weightSeededEnvelopeMagic), seededEnvelopeFieldVK)
		var l [4]byte
		binary.BigEndian.PutUint32(l[:], 4)
		crafted = append(crafted, l[:]...)
		crafted = append(crafted, []byte("VKEY")...)
		_, err := ParseSeededEnvelope(crafted)
		passed := err != nil && strings.Contains(err.Error(), "verifying-key")
		actual := "rejected: " + errStrLocal(err)
		if err == nil {
			actual = "accepted (BUG)"
		}
		record(vkFreeEnvelopeCase{
			Case:     "embedded_vk_blob_rejected",
			Expected: "rejected fail-closed with a verifying-key error",
			Actual:   actual,
			Verdict:  "rejected",
			Passed:   passed,
			Notes:    "A blob with the correct magic but a VK-tagged field is refused before any field is trusted, so no VK can be smuggled past the parser.",
		})
	}

	// 3. An unknown (legacy "SMSD") magic is rejected.
	{
		legacy := append([]byte("SMSD"), validEnvelope...)
		_, err := ParseSeededEnvelope(legacy)
		passed := err != nil && strings.Contains(err.Error(), "unknown magic")
		actual := "rejected: " + errStrLocal(err)
		if err == nil {
			actual = "accepted (BUG)"
		}
		record(vkFreeEnvelopeCase{
			Case:     "unknown_magic_rejected",
			Expected: "rejected fail-closed as unknown magic",
			Actual:   actual,
			Verdict:  "rejected",
			Passed:   passed,
			Notes:    "The legacy SMSD frame is not silently reinterpreted as a VK-free envelope.",
		})
	}

	// 4. A legacy blob with an appended would-be embedded VK is rejected.
	{
		blob := append([]byte("SMSD"), []byte("EMBEDDED-VK-ATTEMPT")...)
		_, err := ParseSeededEnvelope(blob)
		passed := err != nil
		actual := "rejected: " + errStrLocal(err)
		if err == nil {
			actual = "accepted (BUG)"
		}
		record(vkFreeEnvelopeCase{
			Case:     "legacy_blob_with_embedded_vk_rejected",
			Expected: "rejected fail-closed",
			Actual:   actual,
			Verdict:  "rejected",
			Passed:   passed,
			Notes:    "A legacy frame with appended VK-looking bytes never reaches field parsing: the magic gate refuses it first.",
		})
	}

	passedCount := 0
	for _, c := range cases {
		if c.Passed {
			passedCount++
		}
	}
	artifact := vkFreeEnvelopeArtifact{
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		Suite:       "AG-03 VK-free seeded envelope adversarial",
		Parser:      "ParseSeededEnvelope",
		Magic:       weightSeededEnvelopeMagic,
		Cases:       cases,
		Total:       len(cases),
		Passed:      passedCount,
		Failed:      len(cases) - passedCount,
		AllPassed:   passedCount == len(cases),
	}
	dir := filepath.Join(advMatrixRepoRoot(t), "results", "go-live", "evidence", advMatrixDateStamp)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir artifact dir %s: %v", dir, err)
	}
	data, err := json.MarshalIndent(artifact, "", "  ")
	if err != nil {
		t.Fatalf("marshal artifact: %v", err)
	}
	path := filepath.Join(dir, "zk_vkfree_envelope_adversarial.json")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write artifact %s: %v", path, err)
	}
	t.Logf("AG-03 VK-free envelope: %d/%d cases passed, artifact=%s", artifact.Passed, artifact.Total, path)
}

func errStrLocal(err error) string {
	if err == nil {
		return "<nil>"
	}
	return err.Error()
}
