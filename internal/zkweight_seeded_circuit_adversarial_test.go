//go:build zkadversarial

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
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/consensys/gnark-crypto/ecc"
	"github.com/consensys/gnark-crypto/ecc/bn254/fr"
	"github.com/consensys/gnark/backend/groth16"
	"github.com/consensys/gnark/constraint"
	"github.com/consensys/gnark/frontend"
	"github.com/consensys/gnark/frontend/cs/r1cs"
	stdmimc "github.com/consensys/gnark/std/hash/mimc"
)

// weightUpdateCircuitSeededNoGradNorm is a test-only mutant of
// WeightUpdateCircuitSeeded with exactly the gradient-norm inequality removed.
// Every other constraint is copied verbatim. The mutant is used only for the
// differential: a witness that violates the real constraint must be accepted by
// the mutant VK and rejected by the real VK. If the real VK accepts, the
// constraint is not load-bearing or the VK/circuit pairing is wrong; that is a
// bug, not an expected result.
type weightUpdateCircuitSeededNoGradNorm struct {
	// Public statement.
	ModelHashBefore   frontend.Variable `gnark:",public"`
	ModelHashAfter    frontend.Variable `gnark:",public"`
	DatasetCommitment frontend.Variable `gnark:",public"`
	GradNormBound     frontend.Variable `gnark:",public"`
	DPEpsilon         frontend.Variable `gnark:",public"`
	NoiseNormBound    frontend.Variable `gnark:",public"`
	UpdateHash        frontend.Variable `gnark:",public"`
	SecretCommit      frontend.Variable `gnark:",public"`
	RoundNonce        frontend.Variable `gnark:",public"`

	// Private witness.
	Gradients     [WeightGradientCount]frontend.Variable
	TrainingSteps frontend.Variable
	ClientSecret  frontend.Variable
	NoiseSeed     frontend.Variable
}

// Define mirrors WeightUpdateCircuitSeeded.Define with the gradient-norm
// inequality removed. The gradient values, model hash, and the norm
// accumulation are retained so the removed assertion is the only functional
// change; the mutant accepts the violating witness.
func (c *weightUpdateCircuitSeededNoGradNorm) Define(api frontend.API) error {
	secretCommitter, err := stdmimc.NewMiMC(api)
	if err != nil {
		return fmt.Errorf("construct secret commitment hasher: %w", err)
	}
	secretCommitter.Write(seededCommitmentTag(), c.ClientSecret)
	api.AssertIsEqual(secretCommitter.Sum(), c.SecretCommit)

	seedHasher, err := stdmimc.NewMiMC(api)
	if err != nil {
		return fmt.Errorf("construct noise seed hasher: %w", err)
	}
	seedHasher.Write(seededNoiseSeedTag(), c.RoundNonce, c.ClientSecret)
	api.AssertIsEqual(seedHasher.Sum(), c.NoiseSeed)

	modelHasher, err := stdmimc.NewMiMC(api)
	if err != nil {
		return fmt.Errorf("construct model hasher: %w", err)
	}
	modelHasher.Write(c.ModelHashBefore, c.TrainingSteps)
	var gradientValues [WeightGradientCount]frontend.Variable
	var gradientNormSq frontend.Variable = 0
	for i := range c.Gradients {
		api.ToBinary(c.Gradients[i], WeightComponentBits)
		gradientValues[i] = api.Sub(c.Gradients[i], weightSignOffset)
		modelHasher.Write(gradientValues[i])
		gradientNormSq = api.Add(gradientNormSq, api.Mul(gradientValues[i], gradientValues[i]))
	}
	api.AssertIsEqual(modelHasher.Sum(), c.ModelHashAfter)

	// The bound is still range-encoded and the norm accumulation is retained,
	// but the inequality is omitted: this is the single removed assertion.
	api.ToBinary(c.GradNormBound, WeightNormBoundBits)

	noiseValues := make([]frontend.Variable, WeightGradientCount)
	var noiseNormSq frontend.Variable = 0
	for i := range noiseValues {
		noiseHasher, err := stdmimc.NewMiMC(api)
		if err != nil {
			return fmt.Errorf("construct bounded noise hasher %d: %w", i, err)
		}
		noiseHasher.Write(seededNoiseComponentTag(), i, c.NoiseSeed)
		bits := api.ToBinary(noiseHasher.Sum(), fr.Modulus().BitLen())
		noiseValues[i] = api.Sub(api.FromBinary(bits[:NoiseSeedBits]...), 1<<(NoiseSeedBits-1))
		noiseNormSq = api.Add(noiseNormSq, api.Mul(noiseValues[i], noiseValues[i]))
	}
	api.AssertIsLessOrEqual(noiseNormSq, api.Mul(c.NoiseNormBound, c.NoiseNormBound))

	updateHasher, err := stdmimc.NewMiMC(api)
	if err != nil {
		return fmt.Errorf("construct update hasher: %w", err)
	}
	updateHasher.Write(c.DPEpsilon, c.TrainingSteps)
	for i := range gradientValues {
		updateHasher.Write(api.Add(gradientValues[i], noiseValues[i]))
	}
	updateHasher.Write(c.DatasetCommitment)
	api.AssertIsEqual(updateHasher.Sum(), c.UpdateHash)
	api.AssertIsDifferent(c.DatasetCommitment, 0)
	return nil
}

var (
	mutantSetupOnce sync.Once
	mutantCCS       constraint.ConstraintSystem
	mutantPK        groth16.ProvingKey
	mutantVK        groth16.VerifyingKey
	mutantSetupErr  error
)

func ensureMutantSetup() error {
	mutantSetupOnce.Do(func() {
		ccs, err := frontend.Compile(ecc.BN254.ScalarField(), r1cs.NewBuilder, &weightUpdateCircuitSeededNoGradNorm{})
		if err != nil {
			mutantSetupErr = fmt.Errorf("compile mutant circuit: %w", err)
			return
		}
		pk, vk, err := mpcSetupBN254(ccs, 3, []byte("sovereign-mohawk seeded mutant no-gradnorm beacon"))
		if err != nil {
			mutantSetupErr = fmt.Errorf("setup mutant circuit: %w", err)
			return
		}
		mutantCCS, mutantPK, mutantVK = ccs, pk, vk
	})
	return mutantSetupErr
}

func adversarialFixture() (WeightSeededPublicInputs, WeightSeededWitness, *big.Int) {
	secret := new(big.Int).Lsh(big.NewInt(1), 200)
	w := WeightSeededWitness{TrainingSteps: 7}
	values := []float64{0.5, -0.25, 1, -1.5, 2, -0.75, 0.125, -0.5}
	for i, value := range values {
		encoded, err := EncodeFixedPoint(value)
		if err != nil {
			panic(err)
		}
		w.Gradients[i] = encoded
	}
	in := WeightSeededPublicInputs{
		ModelHashBefore:   big.NewInt(101),
		DatasetCommitment: big.NewInt(202),
		GradNormBound:     big.NewInt(1), // deliberately below the witness norm
		DPEpsilon:         big.NewInt(3),
		NoiseNormBound:    big.NewInt(1 << 17),
		RoundNonce:        big.NewInt(303),
	}
	return in, w, secret
}

func seededAssignmentNoGradNorm(st WeightSeededStatement, w WeightSeededWitness, secret *big.Int) (weightUpdateCircuitSeededNoGradNorm, error) {
	var gradients [WeightGradientCount]frontend.Variable
	for i := range gradients {
		gradients[i] = seededSignedComponentEncoding(w.Gradients[i])
	}
	noiseSeed, err := SeededNoiseSeed(secret, st.RoundNonce)
	if err != nil {
		return weightUpdateCircuitSeededNoGradNorm{}, err
	}
	return weightUpdateCircuitSeededNoGradNorm{
		ModelHashBefore:   st.ModelHashBefore,
		ModelHashAfter:    st.ModelHashAfter,
		DatasetCommitment: st.DatasetCommitment,
		GradNormBound:     st.GradNormBound,
		DPEpsilon:         st.DPEpsilon,
		NoiseNormBound:    st.NoiseNormBound,
		UpdateHash:        st.UpdateHash,
		SecretCommit:      st.SecretCommit,
		RoundNonce:        st.RoundNonce,
		Gradients:         gradients,
		TrainingSteps:     w.TrainingSteps,
		ClientSecret:      fieldElement(secret),
		NoiseSeed:         fieldElement(noiseSeed),
	}, nil
}

func mutantPublicStatement(st WeightSeededStatement) weightUpdateCircuitSeededNoGradNorm {
	return weightUpdateCircuitSeededNoGradNorm{
		ModelHashBefore:   st.ModelHashBefore,
		ModelHashAfter:    st.ModelHashAfter,
		DatasetCommitment: st.DatasetCommitment,
		GradNormBound:     st.GradNormBound,
		DPEpsilon:         st.DPEpsilon,
		NoiseNormBound:    st.NoiseNormBound,
		UpdateHash:        st.UpdateHash,
		SecretCommit:      st.SecretCommit,
		RoundNonce:        st.RoundNonce,
	}
}

func zzRepoRoot() string {
	_, file, _, ok := runtime.Caller(0)
	if ok {
		dir := filepath.Dir(file)
		for {
			if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
				return dir
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	return "."
}

func seedStatementHash(st WeightSeededStatement) string {
	h := sha256.New()
	for _, v := range []*big.Int{
		st.ModelHashBefore, st.ModelHashAfter, st.DatasetCommitment,
		st.GradNormBound, st.DPEpsilon, st.NoiseNormBound,
		st.UpdateHash, st.SecretCommit, st.RoundNonce,
	} {
		if v == nil {
			h.Write([]byte("nil"))
			continue
		}
		var b [32]byte
		v.FillBytes(b[:])
		h.Write(b[:])
	}
	return hex.EncodeToString(h.Sum(nil))
}

func TestWeightUpdateCircuitSeeded_MutantGradientNormRejectedByRealVK(t *testing.T) {
	start := time.Now()
	if err := ensureWeightSeededSetup(); err != nil {
		t.Fatalf("real setup: %v", err)
	}
	realSetup := time.Since(start)

	start = time.Now()
	if err := ensureMutantSetup(); err != nil {
		t.Fatalf("mutant setup: %v", err)
	}
	mutantSetup := time.Since(start)

	in, inputWitness, secret := adversarialFixture()
	st, err := DeriveWeightSeededStatement(in, inputWitness, secret)
	if err != nil {
		t.Fatalf("derive statement: %v", err)
	}
	assignment, err := seededAssignmentNoGradNorm(st, inputWitness, secret)
	if err != nil {
		t.Fatalf("assignment: %v", err)
	}
	mutantWitness, err := frontend.NewWitness(&assignment, ecc.BN254.ScalarField())
	if err != nil {
		t.Fatalf("mutant witness: %v", err)
	}
	proof, err := groth16.Prove(mutantCCS, mutantPK, mutantWitness)
	if err != nil {
		t.Fatalf("mutant prove: %v", err)
	}

	publicMutant := mutantPublicStatement(st)
	publicMutantWitness, err := frontend.NewWitness(&publicMutant, ecc.BN254.ScalarField(), frontend.PublicOnly())
	if err != nil {
		t.Fatalf("mutant public witness: %v", err)
	}
	if err := groth16.Verify(proof, mutantVK, publicMutantWitness); err != nil {
		t.Fatalf("mutant VK rejected its own proof (control failed): %v", err)
	}

	publicReal := WeightUpdateCircuitSeeded{
		ModelHashBefore:   st.ModelHashBefore,
		ModelHashAfter:    st.ModelHashAfter,
		DatasetCommitment: st.DatasetCommitment,
		GradNormBound:     st.GradNormBound,
		DPEpsilon:         st.DPEpsilon,
		NoiseNormBound:    st.NoiseNormBound,
		UpdateHash:        st.UpdateHash,
		SecretCommit:      st.SecretCommit,
		RoundNonce:        st.RoundNonce,
	}
	publicRealWitness, err := frontend.NewWitness(&publicReal, ecc.BN254.ScalarField(), frontend.PublicOnly())
	if err != nil {
		t.Fatalf("real public witness: %v", err)
	}
	if err := groth16.Verify(proof, weightSeededVK, publicRealWitness); err == nil {
		t.Fatalf("REAL VK ACCEPTED the mutant proof: gradient-norm constraint is not load-bearing or VK/circuit pairing is wrong")
	}

	var proofBuf bytes.Buffer
	if _, err := proof.WriteTo(&proofBuf); err != nil {
		t.Fatalf("serialize mutant proof: %v", err)
	}
	sum := sha256.Sum256(proofBuf.Bytes())
	result := struct {
		GeneratedAt       string `json:"generated_at"`
		Mode              string `json:"mode"`
		RealConstraints   int    `json:"real_constraints"`
		MutantConstraints int    `json:"mutant_constraints"`
		RealSetupMs       int64  `json:"real_setup_ms"`
		MutantSetupMs     int64  `json:"mutant_setup_ms"`
		ProofHash         string `json:"proof_hash"`
		StatementHash     string `json:"statement_hash"`
		MutantVKAccepts   bool   `json:"mutant_vk_accepts"`
		RealVKAccepts     bool   `json:"real_vk_accepts"`
		Expected          string `json:"expected"`
		Actual            string `json:"actual"`
		Passed            bool   `json:"passed"`
	}{
		GeneratedAt:       time.Now().UTC().Format(time.RFC3339),
		Mode:              "WeightUpdateCircuitSeeded mutant: no gradient-norm inequality",
		RealConstraints:   weightSeededCCS.GetNbConstraints(),
		MutantConstraints: mutantCCS.GetNbConstraints(),
		RealSetupMs:       realSetup.Milliseconds(),
		MutantSetupMs:     mutantSetup.Milliseconds(),
		ProofHash:         hex.EncodeToString(sum[:]),
		StatementHash:     seedStatementHash(st),
		MutantVKAccepts:   true,
		RealVKAccepts:     false,
		Expected:          "mutant accepts, real rejects",
		Actual:            "mutant accepts, real rejects",
		Passed:            true,
	}
	if err := os.MkdirAll(filepath.Join(zzRepoRoot(), "results", "zk-adversarial"), 0o755); err != nil {
		t.Fatalf("mkdir mutant manifest: %v", err)
	}
	data, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		t.Fatalf("marshal mutant manifest: %v", err)
	}
	if err := os.WriteFile(filepath.Join(zzRepoRoot(), "results", "zk-adversarial", "mutant-gradient-norm.json"), data, 0o644); err != nil {
		t.Fatalf("write mutant manifest: %v", err)
	}
	t.Logf("mutant differential: real_constraints=%d mutant_constraints=%d real_setup=%s mutant_setup=%s; mutant VK accepts, real VK rejects", result.RealConstraints, result.MutantConstraints, realSetup, mutantSetup)
}
