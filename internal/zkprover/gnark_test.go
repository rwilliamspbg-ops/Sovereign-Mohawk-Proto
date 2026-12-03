package zkprover

import (
	"context"
	"encoding/hex"
	"math/big"
	"testing"

	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal"
)

func testGradients() []float64 {
	return []float64{0.5, -0.25, 1.0, -1.5, 2.0, -0.75, 0.125, -0.5}
}

func testNoise() []float64 {
	return []float64{0.01, -0.02, 0.03, -0.04, 0.05, -0.06, 0.07, -0.08}
}

func hexOf(v *big.Int) string {
	if v == nil {
		return ""
	}
	return "0x" + hex.EncodeToString(v.Bytes())
}

func seededProverFixture(t *testing.T) (PublicInputs, PrivateInputs) {
	t.Helper()
	secret := "0x10000000000000000000000000000000000000000000000000"
	secretValue, _ := new(big.Int).SetString(secret[2:], 16)
	commit, err := internal.SeededSecretCommit(secretValue)
	if err != nil {
		t.Fatal(err)
	}
	return PublicInputs{
		ModelHashBefore: "0x1234", DatasetCommitment: "0xbeef",
		GradNormBound: 3, DPEpsilon: 1, NoiseNormBound: 0.001,
		SecretCommit: hexOf(commit), RoundNonce: "0x55",
	}, PrivateInputs{Gradients: testGradients(), ClientSecret: secret, TrainingSteps: 5}
}

func TestGnarkProverRoundTrip(t *testing.T) {
	p := GnarkProver{}
	pub, priv := seededProverFixture(t)
	proof, err := p.Prove(context.Background(), pub, priv)
	if err != nil {
		t.Fatal(err)
	}
	ok, err := p.Verify(context.Background(), pub, proof)
	if err != nil || !ok {
		t.Fatalf("verify failed: %v %v", err, ok)
	}
}

func TestGnarkProverVerifyRejectsWrongStatement(t *testing.T) {
	p := GnarkProver{}
	pub, priv := seededProverFixture(t)
	proof, err := p.Prove(context.Background(), pub, priv)
	if err != nil {
		t.Fatal(err)
	}
	wrong := pub
	wrong.RoundNonce = "0x56"
	ok, err := p.Verify(context.Background(), wrong, proof)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ok {
		t.Fatal("proof verified against a statement with a different round nonce")
	}
}

func TestGnarkProverRejectsFreeFormNoise(t *testing.T) {
	p := GnarkProver{}
	pub, priv := seededProverFixture(t)
	priv.Noise = testNoise()
	if _, err := p.Prove(context.Background(), pub, priv); err == nil {
		t.Fatal("expected seeded prover to reject caller-supplied noise")
	}
}

func TestGnarkProverRequiresCircuitArity(t *testing.T) {
	p := GnarkProver{}
	ctx := context.Background()
	priv := PrivateInputs{Gradients: []float64{1, 2, 3}, Noise: []float64{0.1, 0.1, 0.1}, TrainingSteps: 5}
	pub := PublicInputs{ModelHashBefore: "0x1", ModelHashAfter: "0x2", DatasetCommitment: "0x3", UpdateHash: "0x4", GradNormBound: 10, DPEpsilon: 1}
	if _, err := p.Prove(ctx, pub, priv); err == nil {
		t.Fatal("expected an arity error for 3 gradients")
	}
}

func TestGnarkProverRequiresStatement(t *testing.T) {
	p := GnarkProver{}
	ctx := context.Background()
	priv := PrivateInputs{Gradients: testGradients(), ClientSecret: "0x44", TrainingSteps: 5}
	pub := PublicInputs{GradNormBound: 3.0, DPEpsilon: 1.0}
	if _, err := p.Prove(ctx, pub, priv); err == nil {
		t.Fatal("expected an error for a missing public statement")
	}
}

func TestGnarkProverAvailable(t *testing.T) {
	if !(GnarkProver{}).Available(context.Background()) {
		t.Fatal("expected available")
	}
}
