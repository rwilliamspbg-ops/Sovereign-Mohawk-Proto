package zkprover

import (
	"context"
	"math/big"
	"testing"

	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal"
)

func seededBenchmarkInputs(b *testing.B) (PublicInputs, PrivateInputs) {
	b.Helper()
	secret := new(big.Int).Lsh(big.NewInt(1), 200)
	secretCommit, err := internal.SeededSecretCommit(secret)
	if err != nil {
		b.Fatalf("derive SecretCommit: %v", err)
	}
	return PublicInputs{
		ModelHashBefore: "0x65", DatasetCommitment: "0xca",
		GradNormBound: 3, DPEpsilon: 3, NoiseNormBound: 0.001,
		SecretCommit: "0x" + secretCommit.Text(16), RoundNonce: "0x12f",
	}, PrivateInputs{
		Gradients:    []float64{0.5, -0.25, 1, -1.5, 2, -0.75, 0.125, -0.5},
		ClientSecret: "0x" + secret.Text(16), TrainingSteps: 7,
	}
}

// BenchmarkGnarkSeededProve measures the active production prover path after
// setup warmup. The one-time setup remains separately reported by setup bench.
func BenchmarkGnarkSeededProve(b *testing.B) {
	pub, priv := seededBenchmarkInputs(b)
	prover := GnarkProver{}
	if _, err := prover.Prove(context.TODO(), pub, priv); err != nil {
		b.Fatalf("warmup prove: %v", err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := prover.Prove(context.TODO(), pub, priv); err != nil {
			b.Fatalf("prove: %v", err)
		}
	}
}

// BenchmarkGnarkSeededVerify measures the active production verifier path.
func BenchmarkGnarkSeededVerify(b *testing.B) {
	pub, priv := seededBenchmarkInputs(b)
	prover := GnarkProver{}
	proof, err := prover.Prove(context.TODO(), pub, priv)
	if err != nil {
		b.Fatalf("warmup prove: %v", err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ok, err := prover.Verify(context.TODO(), pub, proof)
		if err != nil || !ok {
			b.Fatalf("verify: ok=%v err=%v", ok, err)
		}
	}
}
