package test

import (
	"math/big"
	"testing"

	internal "github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal"
)

// BenchmarkWeightProofProve measures Groth16 proving for one WeightUpdateCircuit
// statement (8 gradients). The one-time MPC trusted setup is excluded: it runs
// in the sync.Once inside ensureWeightSetup before ResetTimer.
func BenchmarkWeightProofProve(b *testing.B) {
	in, w := honestWeightFixture()
	if _, _, err := internal.ProveWeightUpdate(in, w); err != nil {
		b.Fatalf("warmup prove: %v", err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, _, err := internal.ProveWeightUpdate(in, w); err != nil {
			b.Fatalf("prove: %v", err)
		}
	}
}

// BenchmarkWeightProofVerify measures Groth16 verification of one encoded
// WeightUpdateCircuit proof.
func BenchmarkWeightProofVerify(b *testing.B) {
	in, w := honestWeightFixture()
	encoded, _, err := internal.ProveWeightUpdate(in, w)
	if err != nil {
		b.Fatalf("prove: %v", err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ok, err := internal.VerifyWeightProof(encoded)
		if err != nil || !ok {
			b.Fatalf("verify: ok=%v err=%v", ok, err)
		}
	}
}

func seededBenchmarkFixture(b testing.TB) (internal.WeightSeededPublicInputs, internal.WeightSeededWitness, *big.Int) {
	b.Helper()
	in := internal.WeightSeededPublicInputs{
		ModelHashBefore: big.NewInt(101), DatasetCommitment: big.NewInt(202),
		GradNormBound: big.NewInt(1 << 34), DPEpsilon: big.NewInt(3),
		NoiseNormBound: big.NewInt(1 << 17), RoundNonce: big.NewInt(303),
	}
	secret := new(big.Int).Lsh(big.NewInt(1), 200)
	var witness internal.WeightSeededWitness
	values := []float64{0.5, -0.25, 1, -1.5, 2, -0.75, 0.125, -0.5}
	for i, value := range values {
		encoded, err := internal.EncodeFixedPoint(value)
		if err != nil {
			b.Fatalf("encode gradient %d: %v", i, err)
		}
		witness.Gradients[i] = encoded
	}
	witness.TrainingSteps = 7
	return in, witness, secret
}

// BenchmarkWeightProofSeededProve measures proving after setup warmup.
func BenchmarkWeightProofSeededProve(b *testing.B) {
	in, witness, secret := seededBenchmarkFixture(b)
	if _, _, err := internal.ProveWeightUpdateSeeded(in, witness, secret); err != nil {
		b.Fatalf("warmup prove: %v", err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, _, err := internal.ProveWeightUpdateSeeded(in, witness, secret); err != nil {
			b.Fatalf("prove: %v", err)
		}
	}
}

// BenchmarkWeightProofSeededVerify includes envelope parsing and verification.
func BenchmarkWeightProofSeededVerify(b *testing.B) {
	in, witness, secret := seededBenchmarkFixture(b)
	encoded, statement, err := internal.ProveWeightUpdateSeeded(in, witness, secret)
	if err != nil {
		b.Fatalf("warmup prove: %v", err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ok, err := internal.VerifyWeightUpdateSeeded(encoded, statement)
		if err != nil || !ok {
			b.Fatalf("verify: ok=%v err=%v", ok, err)
		}
	}
}

// BenchmarkWeightProofSeededSetup measures compile plus in-process dev setup.
func BenchmarkWeightProofSeededSetup(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := internal.WeightSeededCircuitConstraintCount(); err != nil {
			b.Fatalf("setup: %v", err)
		}
	}
}

// BenchmarkWeightProofSetup measures the one-time compile + MPC trusted setup.
// Run with -benchtime=1x; it is the dominant cold-start cost.
func BenchmarkWeightProofSetup(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := internal.WeightCircuitConstraintCount(); err != nil {
			b.Fatalf("setup: %v", err)
		}
	}
}
