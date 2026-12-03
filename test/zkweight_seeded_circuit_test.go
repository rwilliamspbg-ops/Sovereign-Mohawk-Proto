package test

import (
	"context"
	"fmt"
	"math/big"
	"reflect"
	"strings"
	"testing"

	"github.com/consensys/gnark-crypto/ecc"
	"github.com/consensys/gnark-crypto/ecc/bn254/fr"
	"github.com/consensys/gnark/frontend"
	"github.com/consensys/gnark/frontend/cs/r1cs"

	internal "github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal"
	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/zkprover"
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

// seededProverFixture builds a well-formed input pair for the production
// seeded prover (zkprover.GnarkProver). The client secret is 201 bits, so it
// clears internal.WeightSeededMinSecretBits, and it is canonical (strictly
// below the BN254 scalar modulus). The public statement matches that secret,
// so a rejection can only come from the field under test.
//
// Nothing here proves: every case exercised against this fixture is rejected
// before the circuit is set up or evaluated.
func seededProverFixture(t *testing.T) (zkprover.PublicInputs, zkprover.PrivateInputs, *big.Int) {
	t.Helper()
	secret := new(big.Int).Lsh(big.NewInt(1), 200)
	commit, err := internal.SeededSecretCommit(secret)
	if err != nil {
		t.Fatalf("derive SecretCommit: %v", err)
	}
	pub := zkprover.PublicInputs{
		ModelHashBefore:   "0x65", // 101
		DatasetCommitment: "0xca", // 202
		GradNormBound:     4.0,
		DPEpsilon:         3.0,
		NoiseNormBound:    0.001,
		SecretCommit:      "0x" + commit.Text(16),
		RoundNonce:        "0x12f", // 303
	}
	priv := zkprover.PrivateInputs{
		Gradients:     []float64{0.5, -0.25, 1, -1.5, 2, -0.75, 0.125, -0.5},
		ClientSecret:  "0x" + secret.Text(16),
		TrainingSteps: 7,
	}
	return pub, priv, secret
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
	seed, err := internal.SeededNoiseSeed(secret, in.RoundNonce)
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

// TestWeightProofSeeded_DPBoundaryBoundStructure pins the boundary statement
// in docs/ZK_CLARITY_DP_BOUNDARY.md.
//
// THIS TEST MAKES NO DIFFERENTIAL-PRIVACY CLAIM, AND ITS ASSERTIONS ARE
// DELIBERATELY ABOUT THE ABSENCE OF ONE. The seeded circuit proves a
// deterministic relation only. It does NOT prove Gaussian or Laplace noise, it
// does NOT prove a sensitivity bound, it does NOT prove a calibrated noise
// scale, and it does NOT prove any (epsilon, delta) differential-privacy
// guarantee. The public "DPEpsilon" input is metadata that is hashed into
// UpdateHash; it does not scale, sample, or calibrate the perturbation. Any
// downstream (epsilon, delta)-DP claim about the sealed weight update must
// rest on a separate DP mechanism and accountant layer, never on this
// circuit.
//
// What the circuit actually constrains (internal/zkweight_seeded_circuit.go):
//
//	raw_i     = MiMC(COMPONENT_TAG, i, NoiseSeed)
//	noise_i   = low16(raw_i) - 2^15          in [-2^15, 2^15-1]
//	NoiseSeed = MiMC(SEED_TAG, RoundNonce, ClientSecret)
//	sum(noise_i^2) <= NoiseNormBound^2       (integer inequality, 63-bit cap)
//
// NoiseNormBound is a magnitude ceiling on the squared L2 norm of that
// derived vector, expressed in the same integer units as the noise
// components themselves (the real-valued perturbation a component stands for
// is noise_i / 2^32 against a Q32.32 gradient). It is a binding inequality
// the circuit checks; it is NOT a calibrated DP scale.
//
// This test pins exactly that structure:
//
//  1. The noise is deterministic given (secret, nonce): the same inputs
//     always produce the same vector, it matches the circuit's own in-circuit
//     formula low16(MiMC(seed, i)) - 2^15, and changing the nonce changes it.
//  2. Every component lies in the centered 16-bit window [-2^15, 2^15-1].
//  3. The derived vector's squared L2 norm satisfies the circuit's integer
//     cap NoiseNormBound^2.
//  4. The configured cap admits the worst case the whole centered window
//     allows, so it filters nothing and selects no distribution: it bounds
//     magnitude, not a probability law.
//  5. DPEpsilon leaves the noise untouched and only moves the UpdateHash.
//
// No proving happens here: only the exported host-side noise derivation and
// the statement derivation are exercised, so the test stays fast.
func TestWeightProofSeeded_DPBoundaryBoundStructure(t *testing.T) {
	in, witness, secret := seededWeightFixture()
	statement, err := internal.DeriveWeightSeededStatement(in, witness, secret)
	if err != nil {
		t.Fatalf("derive statement: %v", err)
	}
	if statement.NoiseNormBound == nil || statement.NoiseNormBound.Sign() <= 0 {
		t.Fatalf("NoiseNormBound must be a positive integer cap")
	}
	if statement.DatasetCommitment.Sign() == 0 {
		t.Fatalf("dataset commitment must be non-zero (circuit constraint)")
	}

	// The noise seed is MiMC(SEED_TAG, RoundNonce, ClientSecret), a different
	// MiMC invocation from the public SecretCommit =
	// MiMC(COMMIT_TAG, ClientSecret). The two chains must not coincide.
	seed, err := internal.SeededNoiseSeed(secret, statement.RoundNonce)
	if err != nil {
		t.Fatalf("derive seed: %v", err)
	}
	if seed.Cmp(statement.SecretCommit) == 0 {
		t.Fatalf("seed equals SecretCommit (distinct MiMC chains broken)")
	}

	center := new(big.Int).Lsh(big.NewInt(1), internal.NoiseSeedBits-1)
	lower := new(big.Int).Neg(center)
	upper := new(big.Int).Sub(center, big.NewInt(1))
	mask := new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), internal.NoiseSeedBits), big.NewInt(1))

	noise := make([]*big.Int, internal.WeightGradientCount)
	sumSq := new(big.Int)
	for i := 0; i < internal.WeightGradientCount; i++ {
		value, err := internal.DeriveWeightNoiseFromSeed(secret, statement.RoundNonce, i)
		if err != nil {
			t.Fatalf("derive noise[%d]: %v", i, err)
		}
		// The exported helper must agree with the circuit's own in-circuit
		// derivation: low16(MiMC(COMPONENT_TAG, i, seed)) - 2^15.
		raw, err := internal.SeededNoiseComponent(seed, i)
		if err != nil {
			t.Fatalf("derive raw noise[%d]: %v", i, err)
		}
		want := new(big.Int).Sub(new(big.Int).And(raw, mask), center)
		if value.Cmp(want) != 0 {
			t.Fatalf("noise[%d]=%s does not match the circuit derivation %s", i, value, want)
		}
		// Every component stays in the centered 16-bit window.
		if value.Cmp(lower) < 0 || value.Cmp(upper) > 0 {
			t.Fatalf("noise[%d]=%s outside the centered %d-bit window [%s,%s]", i, value, internal.NoiseSeedBits, lower, upper)
		}
		noise[i] = value
		sumSq.Add(sumSq, new(big.Int).Mul(value, value))
	}

	// The circuit's integer cap: sum(noise_i^2) <= NoiseNormBound^2.
	capSq := new(big.Int).Mul(statement.NoiseNormBound, statement.NoiseNormBound)
	if sumSq.Cmp(capSq) > 0 {
		t.Fatalf("noise squared norm %s exceeds NoiseNormBound^2 %s", sumSq, capSq)
	}
	// The configured cap admits the worst case the centered window allows, so
	// it is a magnitude ceiling rather than a filter that would pick a
	// distribution.
	worstCase := new(big.Int).Mul(big.NewInt(int64(internal.WeightGradientCount)), new(big.Int).Mul(center, center))
	if worstCase.Cmp(capSq) > 0 {
		t.Fatalf("NoiseNormBound^2 %s cannot admit the worst-case centered window %s", capSq, worstCase)
	}

	// The noise is deterministic: the same (secret, nonce) reproduces the
	// same vector, component for component.
	for i := 0; i < internal.WeightGradientCount; i++ {
		again, err := internal.DeriveWeightNoiseFromSeed(secret, statement.RoundNonce, i)
		if err != nil {
			t.Fatalf("re-derive noise[%d]: %v", i, err)
		}
		if again.Cmp(noise[i]) != 0 {
			t.Fatalf("noise[%d] is not deterministic: %s != %s", i, again, noise[i])
		}
	}

	// The noise is bound to the round: a different nonce must not reproduce
	// the same vector.
	otherNonce := new(big.Int).Add(statement.RoundNonce, big.NewInt(1))
	repeated := true
	for i := 0; i < internal.WeightGradientCount; i++ {
		value, err := internal.DeriveWeightNoiseFromSeed(secret, otherNonce, i)
		if err != nil {
			t.Fatalf("derive noise[%d] for other nonce: %v", i, err)
		}
		if value.Cmp(noise[i]) != 0 {
			repeated = false
		}
	}
	if repeated {
		t.Fatal("noise did not change when the round nonce changed")
	}

	// DPEpsilon is metadata, not a scale: it moves the UpdateHash and
	// nothing else. That is why no (epsilon, delta) claim follows here.
	alt := in
	alt.DPEpsilon = big.NewInt(1 << 40)
	altStatement, err := internal.DeriveWeightSeededStatement(alt, witness, secret)
	if err != nil {
		t.Fatalf("derive statement with other DPEpsilon: %v", err)
	}
	for i := 0; i < internal.WeightGradientCount; i++ {
		value, err := internal.DeriveWeightNoiseFromSeed(secret, altStatement.RoundNonce, i)
		if err != nil {
			t.Fatalf("derive noise[%d] for other DPEpsilon: %v", i, err)
		}
		if value.Cmp(noise[i]) != 0 {
			t.Fatalf("noise[%d]=%s changed with DPEpsilon: noise must depend only on (secret, nonce)", i, value)
		}
	}
	if altStatement.UpdateHash.Cmp(statement.UpdateHash) == 0 {
		t.Fatal("UpdateHash did not change with DPEpsilon")
	}
}

// TestWeightProofSeeded_RejectsFreeFormNoise pins the fail-closed behaviour
// of the production seeded prover.
//
// The seeded circuit derives every noise component internally from the
// private (ClientSecret, RoundNonce) seed, so the prover must refuse a
// caller-supplied free-form noise vector: accepting one would let a prover
// pick a perturbation the circuit never constrains (see
// internal/zkprover/gnark.go, where len(priv.Noise) != 0 is an error).
//
// The same production entry point must also refuse an undersized client
// secret, a non-canonical client secret, and a zero round nonce. Each case
// is asserted against its own error message, which also proves the input
// reached the intended deep guard instead of failing on some earlier
// unrelated check.
//
// Nothing here proves: every rejection happens before the circuit is set up
// or evaluated, so the test stays fast.
func TestWeightProofSeeded_RejectsFreeFormNoise(t *testing.T) {
	ctx := context.Background()
	prover := zkprover.GnarkProver{}
	pub, priv, secret := seededProverFixture(t)
	if secret.BitLen() < internal.WeightSeededMinSecretBits {
		t.Fatalf("fixture secret must clear the %d-bit floor", internal.WeightSeededMinSecretBits)
	}

	// A caller-supplied free-form noise vector must be rejected outright.
	noisy := priv
	noisy.Noise = []float64{0.5, -0.25, 1, -1.5, 2, -0.75, 0.125, -0.5}
	if _, err := prover.Prove(ctx, pub, noisy); err == nil {
		t.Fatal("expected the seeded prover to reject a caller-supplied noise vector")
	} else if !strings.Contains(err.Error(), "omit PrivateInputs.Noise") {
		t.Fatalf("expected the free-form noise rejection, got %v", err)
	}

	// The node-side production producer must reject it as well. In
	// production mode it fails closed on the setup provenance before it
	// reaches the prover, which is also a rejection.
	if _, _, err := zkprover.ProduceWeightProof(ctx, prover, pub, noisy); err == nil {
		t.Fatal("expected ProduceWeightProof to reject a caller-supplied noise vector")
	} else if !strings.Contains(err.Error(), "omit PrivateInputs.Noise") && !strings.Contains(err.Error(), "FAIL CLOSED") {
		t.Fatalf("expected the free-form noise rejection (or a production fail-closed) from ProduceWeightProof, got %v", err)
	}

	// An undersized client secret must be rejected by the secret-strength
	// guard, which demands at least WeightSeededMinSecretBits of entropy.
	weakSecret := big.NewInt(404)
	weakCommit, err := internal.SeededSecretCommit(weakSecret)
	if err != nil {
		t.Fatalf("derive SecretCommit: %v", err)
	}
	weakPub := pub
	weakPub.SecretCommit = "0x" + weakCommit.Text(16)
	weakPriv := priv
	weakPriv.ClientSecret = "0x" + weakSecret.Text(16)
	weakFloor := fmt.Sprintf("at least %d bits", internal.WeightSeededMinSecretBits)
	if _, err := prover.Prove(ctx, weakPub, weakPriv); err == nil {
		t.Fatal("expected the seeded prover to reject an undersized client secret")
	} else if !strings.Contains(err.Error(), weakFloor) {
		t.Fatalf("expected the weak-secret rejection (%q), got %v", weakFloor, err)
	}

	// A non-canonical client secret (at or above the scalar modulus) must be
	// rejected before it can be used as a field element.
	modulus := new(big.Int).Set(fr.Modulus())
	modCommit, err := internal.SeededSecretCommit(modulus)
	if err != nil {
		t.Fatalf("derive SecretCommit: %v", err)
	}
	modPub := pub
	modPub.SecretCommit = "0x" + modCommit.Text(16)
	modPriv := priv
	modPriv.ClientSecret = "0x" + modulus.Text(16)
	if _, err := prover.Prove(ctx, modPub, modPriv); err == nil {
		t.Fatal("expected the seeded prover to reject a non-canonical client secret")
	} else if !strings.Contains(err.Error(), "canonical field element") {
		t.Fatalf("expected the non-canonical-secret rejection, got %v", err)
	}

	// A zero round nonce must be rejected: it is not a usable round
	// identifier, and reusing it would make two rounds share a noise vector.
	zeroNoncePub := pub
	zeroNoncePub.RoundNonce = "0x0"
	if _, err := prover.Prove(ctx, zeroNoncePub, priv); err == nil {
		t.Fatal("expected the seeded prover to reject a zero round nonce")
	} else if !strings.Contains(err.Error(), "round nonce must be non-zero") {
		t.Fatalf("expected the zero-nonce rejection, got %v", err)
	}
}
