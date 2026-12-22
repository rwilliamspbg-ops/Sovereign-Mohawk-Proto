// Copyright 2026 Sovereign-Mohawk Core Team
//
// Licensed under the Apache License, Version 2.0.
//
// WeightUpdateCircuitSeeded is an optional, separate circuit mode. It keeps
// ClientSecret and the derived NoiseSeed private, exposes SecretCommit and
// RoundNonce, and derives bounded centered PRF noise inside the circuit.
// It does not claim Gaussian/Laplace noise or, by itself, differential privacy.
//
// The seeded derivations are domain separated and absorb the private secret
// last (see zkweight_seeded_derivation.go). The previous derivation
// (SecretCommit = MiMC(ClientSecret), NoiseSeed = MiMC(ClientSecret,
// RoundNonce)) was structurally broken: the public SecretCommit was exactly the
// MiMC chaining state of the private seed derivation, so any observer holding
// the public proof envelope could length-extend it and reproduce the private
// NoiseSeed. That derivation is no longer used.
package internal

import (
	"bytes"
	"fmt"
	"math/big"
	"sync"

	"github.com/consensys/gnark-crypto/ecc"
	"github.com/consensys/gnark-crypto/ecc/bn254/fr"
	"github.com/consensys/gnark/backend/groth16"
	"github.com/consensys/gnark/constraint"
	"github.com/consensys/gnark/frontend"
	"github.com/consensys/gnark/frontend/cs/r1cs"
	"github.com/consensys/gnark/std/hash/mimc"

	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/zkprovenance"
)

const (
	// NoiseSeedBits bounds deterministic centered noise to [-2^15, 2^15-1].
	NoiseSeedBits = 16
	// WeightSeededMinSecretBits rejects obviously low-entropy caller secrets.
	// This is only a length floor; callers still must use a CSPRNG.
	WeightSeededMinSecretBits = 128
)

// WeightUpdateCircuitSeeded is an opt-in mode and is intentionally distinct
// from WeightUpdateCircuit. ClientSecret and NoiseSeed are private; SecretCommit
// and RoundNonce are public. Noise is derived in-circuit and is not a witness
// input, preventing a prover from selecting it independently of the secret.
type WeightUpdateCircuitSeeded struct {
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

// Define constrains the optional private-seed noise mode.
//
//	SecretCommit = MiMC(COMMIT_TAG, ClientSecret)
//	NoiseSeed    = MiMC(SEED_TAG, RoundNonce, ClientSecret)
//	component_i  = MiMC(COMPONENT_TAG, i, NoiseSeed)
//
// Each derivation uses its own domain tag and absorbs the private value last,
// so no public value is a chaining state of a private derivation and no
// public value can be length-extended into one.
func (c *WeightUpdateCircuitSeeded) Define(api frontend.API) error {
	secretCommitter, err := mimc.NewMiMC(api)
	if err != nil {
		return fmt.Errorf("construct secret commitment hasher: %w", err)
	}
	secretCommitter.Write(seededCommitmentTag(), c.ClientSecret)
	api.AssertIsEqual(secretCommitter.Sum(), c.SecretCommit)

	seedHasher, err := mimc.NewMiMC(api)
	if err != nil {
		return fmt.Errorf("construct noise seed hasher: %w", err)
	}
	seedHasher.Write(seededNoiseSeedTag(), c.RoundNonce, c.ClientSecret)
	api.AssertIsEqual(seedHasher.Sum(), c.NoiseSeed)
	noiseSeed := c.NoiseSeed

	modelHasher, err := mimc.NewMiMC(api)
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

	api.ToBinary(c.GradNormBound, WeightNormBoundBits)
	api.AssertIsLessOrEqual(gradientNormSq, api.Mul(c.GradNormBound, c.GradNormBound))

	api.ToBinary(c.NoiseNormBound, WeightNormBoundBits)
	noiseValues := make([]frontend.Variable, WeightGradientCount)
	var noiseNormSq frontend.Variable = 0
	for i := range noiseValues {
		noiseHasher, err := mimc.NewMiMC(api)
		if err != nil {
			return fmt.Errorf("construct bounded noise hasher %d: %w", i, err)
		}
		noiseHasher.Write(seededNoiseComponentTag(), i, noiseSeed)
		bits := api.ToBinary(noiseHasher.Sum(), fr.Modulus().BitLen())
		noiseValues[i] = api.Sub(api.FromBinary(bits[:NoiseSeedBits]...), 1<<(NoiseSeedBits-1))
		noiseNormSq = api.Add(noiseNormSq, api.Mul(noiseValues[i], noiseValues[i]))
	}
	api.AssertIsLessOrEqual(noiseNormSq, api.Mul(c.NoiseNormBound, c.NoiseNormBound))

	updateHasher, err := mimc.NewMiMC(api)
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

func seededSignedComponentEncoding(v *big.Int) *big.Int {
	return fieldElement(new(big.Int).Add(fieldOrZero(v), weightSignOffset))
}

// WeightSeededPublicInputs defines all public values for the optional mode.
type WeightSeededPublicInputs struct {
	ModelHashBefore   *big.Int
	DatasetCommitment *big.Int
	GradNormBound     *big.Int
	DPEpsilon         *big.Int
	NoiseNormBound    *big.Int
	RoundNonce        *big.Int
}

// WeightSeededWitness deliberately has no Noise field: the optional circuit
// derives every noise component internally from its private seed.
type WeightSeededWitness struct {
	Gradients     [WeightGradientCount]*big.Int
	TrainingSteps uint32
}

// WeightSeededStatement is the public statement verified by the optional mode.
type WeightSeededStatement struct {
	ModelHashBefore   *big.Int
	ModelHashAfter    *big.Int
	DatasetCommitment *big.Int
	GradNormBound     *big.Int
	DPEpsilon         *big.Int
	NoiseNormBound    *big.Int
	UpdateHash        *big.Int
	SecretCommit      *big.Int
	RoundNonce        *big.Int
}

var (
	weightSeededOnce sync.Once
	weightSeededCCS  constraint.ConstraintSystem
	weightSeededPK   groth16.ProvingKey
	weightSeededVK   groth16.VerifyingKey
	weightSeededErr  error
)

func ensureWeightSeededSetup() error {
	if weightSeededLoaded {
		return weightSeededLoadErr
	}
	weightSeededOnce.Do(func() {
		ccs, err := frontend.Compile(ecc.BN254.ScalarField(), r1cs.NewBuilder, &WeightUpdateCircuitSeeded{})
		if err != nil {
			weightSeededErr = fmt.Errorf("compile WeightUpdateCircuitSeeded: %w", err)
			return
		}
		pk, vk, err := mpcSetupBN254(ccs, 3, []byte("sovereign-mohawk seeded weight-update mpc beacon"))
		if err != nil {
			weightSeededErr = fmt.Errorf("setup WeightUpdateCircuitSeeded: %w", err)
			return
		}
		weightSeededCCS, weightSeededPK, weightSeededVK = ccs, pk, vk
	})
	return weightSeededErr
}

// WeightSeededVerifierStatus reports setup provenance for the active seeded
// circuit verifier. The setup remains an in-process development simulation.
func WeightSeededVerifierStatus() zkprovenance.Status {
	return zkprovenance.NewStatus(
		WeightVerifierName, "WeightUpdateCircuitSeeded", WeightSetupProvenance(), false)
}

// WeightSeededCircuitConstraintCount compiles and initializes the optional
// seeded circuit, then returns its R1CS constraint count.
func WeightSeededCircuitConstraintCount() (int, error) {
	if err := ensureWeightSeededSetup(); err != nil {
		return 0, err
	}
	return weightSeededCCS.GetNbConstraints(), nil
}

// MiMCFields is the exported host-side MiMC helper shared by optional-mode
// callers and compatibility tests.
//
// It is a raw MiMC digest over the supplied elements with no domain separation.
// It must not be used to derive the seeded secret commitment or the seeded
// noise seed: use SeededSecretCommit / SeededNoiseSeed instead, which
// domain separate and absorb the secret last.
func MiMCFields(values ...*big.Int) (*big.Int, error) {
	return mimcFields(values...)
}

// DeriveWeightNoiseFromSeed returns the exact centered low-bit mapping used by
// the seeded circuit, where
// seed = MiMC(SEED_TAG, roundNonce, clientSecret) and
// component = MiMC(COMPONENT_TAG, index, seed).
func DeriveWeightNoiseFromSeed(clientSecret, roundNonce *big.Int, index int) (*big.Int, error) {
	if index < 0 || index >= WeightGradientCount {
		return nil, fmt.Errorf("noise index %d out of range", index)
	}
	seed, err := SeededNoiseSeed(clientSecret, roundNonce)
	if err != nil {
		return nil, err
	}
	h, err := SeededNoiseComponent(seed, index)
	if err != nil {
		return nil, err
	}
	mask := new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), NoiseSeedBits), big.NewInt(1))
	value := new(big.Int).And(h, mask)
	value.Sub(value, new(big.Int).Lsh(big.NewInt(1), NoiseSeedBits-1))
	return value, nil
}

// DeriveWeightSeededStatement derives public hashes and the secret commitment.
func DeriveWeightSeededStatement(in WeightSeededPublicInputs, w WeightSeededWitness, clientSecret *big.Int) (WeightSeededStatement, error) {
	if clientSecret == nil || clientSecret.Sign() < 0 || clientSecret.BitLen() < WeightSeededMinSecretBits {
		return WeightSeededStatement{}, fmt.Errorf("client secret must be a nonnegative field element with at least %d bits; use a cryptographically secure random value", WeightSeededMinSecretBits)
	}
	if clientSecret.Cmp(fr.Modulus()) >= 0 {
		return WeightSeededStatement{}, fmt.Errorf("client secret must be a canonical field element below the scalar modulus")
	}
	if in.RoundNonce == nil || in.RoundNonce.Sign() == 0 {
		return WeightSeededStatement{}, fmt.Errorf("round nonce must be non-zero and unique per update")
	}
	if in.RoundNonce.Sign() < 0 || in.RoundNonce.Cmp(fr.Modulus()) >= 0 {
		return WeightSeededStatement{}, fmt.Errorf("round nonce must be a canonical field element below the scalar modulus")
	}
	st := WeightSeededStatement{
		ModelHashBefore:   fieldElement(in.ModelHashBefore),
		DatasetCommitment: fieldElement(in.DatasetCommitment),
		GradNormBound:     fieldElement(in.GradNormBound),
		DPEpsilon:         fieldElement(in.DPEpsilon),
		NoiseNormBound:    fieldElement(in.NoiseNormBound),
		RoundNonce:        fieldElement(in.RoundNonce),
	}
	secretCommit, err := SeededSecretCommit(clientSecret)
	if err != nil {
		return WeightSeededStatement{}, fmt.Errorf("derive secret commitment: %w", err)
	}
	st.SecretCommit = secretCommit
	steps := big.NewInt(int64(w.TrainingSteps))
	modelValues := []*big.Int{st.ModelHashBefore, steps}
	for i := range w.Gradients {
		modelValues = append(modelValues, fieldOrZero(w.Gradients[i]))
	}
	st.ModelHashAfter, err = mimcFields(modelValues...)
	if err != nil {
		return WeightSeededStatement{}, fmt.Errorf("derive model hash: %w", err)
	}
	if st.DatasetCommitment.Sign() == 0 {
		return WeightSeededStatement{}, fmt.Errorf("dataset commitment must be non-zero")
	}
	updateValues := []*big.Int{st.DPEpsilon, steps}
	for i := range w.Gradients {
		noise, err := DeriveWeightNoiseFromSeed(clientSecret, st.RoundNonce, i)
		if err != nil {
			return WeightSeededStatement{}, fmt.Errorf("derive noise %d: %w", i, err)
		}
		updateValues = append(updateValues, fieldElement(new(big.Int).Add(fieldOrZero(w.Gradients[i]), noise)))
	}
	updateValues = append(updateValues, st.DatasetCommitment)
	st.UpdateHash, err = mimcFields(updateValues...)
	if err != nil {
		return WeightSeededStatement{}, fmt.Errorf("derive update hash: %w", err)
	}
	return st, nil
}

// ProveWeightUpdateSeeded produces a Groth16 proof for the opt-in seeded mode.
func ProveWeightUpdateSeeded(in WeightSeededPublicInputs, w WeightSeededWitness, clientSecret *big.Int) ([]byte, WeightSeededStatement, error) {
	st, err := DeriveWeightSeededStatement(in, w, clientSecret)
	if err != nil {
		return nil, WeightSeededStatement{}, err
	}
	if err := ensureWeightSeededSetup(); err != nil {
		return nil, WeightSeededStatement{}, err
	}
	var gradients [WeightGradientCount]frontend.Variable
	for i := range gradients {
		gradients[i] = seededSignedComponentEncoding(w.Gradients[i])
	}
	noiseSeed, err := SeededNoiseSeed(clientSecret, st.RoundNonce)
	if err != nil {
		return nil, WeightSeededStatement{}, fmt.Errorf("derive private noise seed: %w", err)
	}
	assignment := WeightUpdateCircuitSeeded{
		ModelHashBefore: st.ModelHashBefore, ModelHashAfter: st.ModelHashAfter,
		DatasetCommitment: st.DatasetCommitment, GradNormBound: st.GradNormBound,
		DPEpsilon: st.DPEpsilon, NoiseNormBound: st.NoiseNormBound,
		UpdateHash: st.UpdateHash, SecretCommit: st.SecretCommit,
		RoundNonce: st.RoundNonce, Gradients: gradients,
		TrainingSteps: w.TrainingSteps, ClientSecret: fieldElement(clientSecret),
		NoiseSeed: fieldElement(noiseSeed),
	}
	witness, err := frontend.NewWitness(&assignment, ecc.BN254.ScalarField())
	if err != nil {
		return nil, WeightSeededStatement{}, fmt.Errorf("build seeded witness: %w", err)
	}
	proof, err := groth16.Prove(weightSeededCCS, weightSeededPK, witness)
	if err != nil {
		return nil, WeightSeededStatement{}, fmt.Errorf("groth16 seeded prove: %w", err)
	}
	var buf bytes.Buffer
	if _, err := proof.WriteTo(&buf); err != nil {
		return nil, WeightSeededStatement{}, fmt.Errorf("serialize seeded proof: %w", err)
	}
	encoded, err := EncodeWeightSeededProof(buf.Bytes(), st)
	if err != nil {
		return nil, WeightSeededStatement{}, err
	}
	return encoded, st, nil
}

// VerifyWeightUpdateSeeded verifies a raw proof against the complete public
// statement, including SecretCommit and RoundNonce.
func VerifyWeightUpdateSeeded(proofBytes []byte, st WeightSeededStatement) (bool, error) {
	if len(proofBytes) >= weightSeededProofHeader && bytes.Equal(proofBytes[:4], weightSeededProofMagic[:]) {
		decoded, embedded, err := DecodeWeightSeededProof(proofBytes)
		if err != nil {
			return false, err
		}
		if !equalWeightSeededStatements(embedded, st) {
			return false, nil
		}
		proofBytes = decoded
	}
	if err := ensureWeightSeededSetup(); err != nil {
		return false, err
	}
	proof := groth16.NewProof(ecc.BN254)
	proofReader := bytes.NewReader(proofBytes)
	if _, err := proof.ReadFrom(proofReader); err != nil {
		return false, fmt.Errorf("deserialize seeded proof: %w", err)
	}
	if proofReader.Len() != 0 {
		return false, fmt.Errorf("seeded proof has %d trailing bytes", proofReader.Len())
	}
	assignment := WeightUpdateCircuitSeeded{
		ModelHashBefore: st.ModelHashBefore, ModelHashAfter: st.ModelHashAfter,
		DatasetCommitment: st.DatasetCommitment, GradNormBound: st.GradNormBound,
		DPEpsilon: st.DPEpsilon, NoiseNormBound: st.NoiseNormBound,
		UpdateHash: st.UpdateHash, SecretCommit: st.SecretCommit,
		RoundNonce: st.RoundNonce,
	}
	witness, err := frontend.NewWitness(&assignment, ecc.BN254.ScalarField(), frontend.PublicOnly())
	if err != nil {
		return false, fmt.Errorf("build seeded public witness: %w", err)
	}
	if err := groth16.Verify(proof, weightSeededVK, witness); err != nil {
		return false, nil
	}
	return true, nil
}
