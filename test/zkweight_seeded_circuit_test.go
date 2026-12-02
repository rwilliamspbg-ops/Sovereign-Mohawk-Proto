package test

import (
	"math/big"
	"reflect"
	"testing"

	"github.com/consensys/gnark-crypto/ecc"
	"github.com/consensys/gnark-crypto/ecc/bn254/fr"
	"github.com/consensys/gnark/frontend"
	"github.com/consensys/gnark/frontend/cs/r1cs"

	internal "github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal"
)

func seededWeightFixture() (internal.WeightSeededPublicInputs, internal.WeightSeededWitness, *big.Int) {
	in := internal.WeightSeededPublicInputs{
		ModelHashBefore:   big.NewInt(101),
		DatasetCommitment: big.NewInt(202),
		GradNormBound:     big.NewInt(1 << 34),
		DPEpsilon:         big.NewInt(3),
		NoiseNormBound:    big.NewInt(1 << 17),
		RoundNonce:        big.NewInt(303),
	}
	secret := new(big.Int).Lsh(big.NewInt(1), 200)
	var witness internal.WeightSeededWitness
	values := []float64{0.5, -0.25, 1, -1.5, 2, -0.75, 0.125, -0.5}
	for i, value := range values {
		encoded, err := internal.EncodeFixedPoint(value)
		if err != nil {
			panic(err)
		}
		witness.Gradients[i] = encoded
	}
	witness.TrainingSteps = 7
	return in, witness, secret
}

func TestWeightSeededVerifierStatusIsRegistered(t *testing.T) {
	statuses := internal.ZKVerifierStatuses()
	found := false
	for _, status := range statuses {
		if status.Verifier == internal.WeightVerifierName {
			found = status.Circuit == "WeightUpdateCircuitSeeded" && status.SetupProvenance == "single_party_dev"
		}
	}
	if !found {
		t.Fatalf("seeded verifier status missing or incorrect: %+v", statuses)
	}
}

func TestWeightProofSeeded_PrivateSeedRoundTrips(t *testing.T) {
	skipWeightProofInRace(t)
	in, witness, secret := seededWeightFixture()
	proof, statement, err := internal.ProveWeightUpdateSeeded(in, witness, secret)
	if err != nil {
		t.Fatalf("ProveWeightUpdateSeeded: %v", err)
	}
	if statement.SecretCommit == nil || statement.RoundNonce.Cmp(in.RoundNonce) != 0 {
		t.Fatal("seeded public commitment or nonce missing")
	}
	ok, err := internal.VerifyWeightUpdateSeeded(proof, statement)
	if err != nil {
		t.Fatalf("VerifyWeightUpdateSeeded: %v", err)
	}
	if !ok {
		t.Fatal("valid seeded proof did not verify")
	}
}

func TestWeightProofSeeded_SecretCommitAndNonceAreBound(t *testing.T) {
	skipWeightProofInRace(t)
	in, witness, secret := seededWeightFixture()
	proof, statement, err := internal.ProveWeightUpdateSeeded(in, witness, secret)
	if err != nil {
		t.Fatalf("ProveWeightUpdateSeeded: %v", err)
	}
	wrongCommit := statement
	wrongCommit.SecretCommit = new(big.Int).Add(statement.SecretCommit, big.NewInt(1))
	if ok, err := internal.VerifyWeightUpdateSeeded(proof, wrongCommit); err != nil || ok {
		t.Fatalf("proof accepted wrong SecretCommit: ok=%v err=%v", ok, err)
	}
	wrongNonce := statement
	wrongNonce.RoundNonce = new(big.Int).Add(statement.RoundNonce, big.NewInt(1))
	if ok, err := internal.VerifyWeightUpdateSeeded(proof, wrongNonce); err != nil || ok {
		t.Fatalf("proof accepted wrong RoundNonce: ok=%v err=%v", ok, err)
	}
}

func TestWeightUpdateCircuitSeeded_SecretAndSeedArePrivate(t *testing.T) {
	skipWeightProofInRace(t)
	typeInfo := reflect.TypeOf(internal.WeightUpdateCircuitSeeded{})
	for _, name := range []string{"ClientSecret", "NoiseSeed"} {
		field, ok := typeInfo.FieldByName(name)
		if !ok {
			t.Fatalf("missing witness field %s", name)
		}
		if field.Tag.Get("gnark") == ",public" {
			t.Fatalf("%s unexpectedly marked public", name)
		}
	}
	for _, name := range []string{"SecretCommit", "RoundNonce"} {
		field, ok := typeInfo.FieldByName(name)
		if !ok || field.Tag.Get("gnark") != ",public" {
			t.Fatalf("%s must be a public circuit input", name)
		}
	}

	_, witness, secret := seededWeightFixture()
	in, _, _ := seededWeightFixture()
	statement, err := internal.DeriveWeightSeededStatement(in, witness, secret)
	if err != nil {
		t.Fatalf("derive statement: %v", err)
	}
	seed, err := internal.MiMCFields(secret, in.RoundNonce)
	if err != nil {
		t.Fatal(err)
	}
	var encodedGradients [internal.WeightGradientCount]frontend.Variable
	for i := range witness.Gradients {
		encodedGradients[i] = new(big.Int).Add(witness.Gradients[i], new(big.Int).Lsh(big.NewInt(1), 63))
	}
	assignment := internal.WeightUpdateCircuitSeeded{
		ModelHashBefore: statement.ModelHashBefore, ModelHashAfter: statement.ModelHashAfter,
		DatasetCommitment: statement.DatasetCommitment, GradNormBound: statement.GradNormBound,
		DPEpsilon: statement.DPEpsilon, NoiseNormBound: statement.NoiseNormBound,
		UpdateHash: statement.UpdateHash, SecretCommit: statement.SecretCommit,
		RoundNonce: statement.RoundNonce, Gradients: encodedGradients,
		TrainingSteps: witness.TrainingSteps, ClientSecret: secret, NoiseSeed: seed,
	}
	compiled, err := frontend.Compile(ecc.BN254.ScalarField(), r1cs.NewBuilder, &internal.WeightUpdateCircuitSeeded{})
	if err != nil {
		t.Fatalf("compile seeded circuit: %v", err)
	}
	full, err := frontend.NewWitness(&assignment, ecc.BN254.ScalarField())
	if err != nil {
		t.Fatalf("build full witness: %v", err)
	}
	public, err := frontend.NewWitness(&assignment, ecc.BN254.ScalarField(), frontend.PublicOnly())
	if err != nil {
		t.Fatalf("build public-only witness: %v", err)
	}
	fullCount := full.Vector().(interface{ Len() int }).Len()
	publicCount := public.Vector().(interface{ Len() int }).Len()
	if fullCount <= publicCount || compiled.GetNbPublicVariables() != 10 {
		t.Fatalf("seed/secret privacy or public arity mismatch: full=%d public=%d circuit-public-with-constant=%d", fullCount, publicCount, compiled.GetNbPublicVariables())
	}
}

func TestWeightSeededProof_DecodeRejectsNonCanonicalPublicField(t *testing.T) {
	skipWeightProofInRace(t)
	in, witness, secret := seededWeightFixture()
	proof, _, err := internal.ProveWeightUpdateSeeded(in, witness, secret)
	if err != nil {
		t.Fatalf("prove: %v", err)
	}
	// The first public scalar starts after the seven-byte envelope prefix.
	var modulus [fr.Bytes]byte
	fr.Modulus().FillBytes(modulus[:])
	copy(proof[7:7+len(modulus)], modulus[:])
	if _, _, err := internal.DecodeWeightSeededProof(proof); err == nil {
		t.Fatal("expected non-canonical field encoding to be rejected")
	}
}

func TestWeightProofSeeded_RejectsNonCanonicalSecretAndNonce(t *testing.T) {
	in, witness, secret := seededWeightFixture()
	modulus := new(big.Int).Lsh(big.NewInt(1), 254)
	if _, _, err := internal.ProveWeightUpdateSeeded(in, witness, modulus); err == nil {
		t.Fatal("expected non-canonical client secret to be rejected")
	}
	in.RoundNonce = new(big.Int).Set(modulus)
	if _, _, err := internal.ProveWeightUpdateSeeded(in, witness, secret); err == nil {
		t.Fatal("expected non-canonical round nonce to be rejected")
	}
}

func TestWeightProofSeeded_RejectsWeakSecretAndZeroNonce(t *testing.T) {
	in, witness, secret := seededWeightFixture()
	if _, _, err := internal.ProveWeightUpdateSeeded(in, witness, big.NewInt(404)); err == nil {
		t.Fatal("expected weak client secret to be rejected")
	}
	in.RoundNonce = big.NewInt(0)
	if _, _, err := internal.ProveWeightUpdateSeeded(in, witness, secret); err == nil {
		t.Fatal("expected zero round nonce to be rejected")
	}
}

func TestDeriveWeightNoiseFromSeed_CenteredBitRange(t *testing.T) {
	secret := new(big.Int).Lsh(big.NewInt(1), 200)
	nonce := big.NewInt(303)
	lower := big.NewInt(-(1 << (internal.NoiseSeedBits - 1)))
	upper := big.NewInt((1 << (internal.NoiseSeedBits - 1)) - 1)
	for i := 0; i < internal.WeightGradientCount; i++ {
		value, err := internal.DeriveWeightNoiseFromSeed(secret, nonce, i)
		if err != nil {
			t.Fatal(err)
		}
		if value.Cmp(lower) < 0 || value.Cmp(upper) > 0 {
			t.Fatalf("noise[%d]=%s outside centered %d-bit interval [%s,%s]", i, value, internal.NoiseSeedBits, lower, upper)
		}
	}
}
