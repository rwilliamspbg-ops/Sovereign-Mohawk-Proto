//go:build zkintegration

package batch

import (
	"context"
	"crypto/rand"
	"math/big"
	"testing"

	internalpkg "github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal"
	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/zknonce"
	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/zkprover"
)

// TestSeededNonceGate_RealProof exercises the gate and the guarded aggregator
// path with a real Groth16 seeded proof. It is tagged because the one-time GNARK
// compile/trusted setup takes tens of seconds; run it explicitly with:
//
//	go test -tags zkintegration ./internal/batch -run TestSeededNonceGate_RealProof -v
//
// The proof is generated with the same node-side producer as cmd/simulate. The
// test asserts first acceptance and idempotent retry of the same encoded proof.
func TestSeededNonceGate_RealProof(t *testing.T) {
	ctx := context.Background()

	// 31 bytes keeps the secret below the BN254 scalar modulus, so it is a
	// canonical field element for the seeded circuit.
	secretBytes := make([]byte, 31)
	if _, err := rand.Read(secretBytes); err != nil {
		t.Fatalf("read client secret: %v", err)
	}
	nonceBytes := make([]byte, 16)
	if _, err := rand.Read(nonceBytes); err != nil {
		t.Fatalf("read nonce: %v", err)
	}
	clientSecret := new(big.Int).SetBytes(secretBytes)
	roundNonce := new(big.Int).SetBytes(nonceBytes)
	secretCommit, err := internalpkg.SeededSecretCommit(clientSecret)
	if err != nil {
		t.Fatalf("seeded secret commit: %v", err)
	}

	pub := zkprover.PublicInputs{
		ModelHashBefore:   "0x4d4f4841574b",
		DatasetCommitment: "0xc0ffee",
		GradNormBound:     3.0,
		DPEpsilon:         3.0,
		NoiseNormBound:    0.001,
		SecretCommit:      "0x" + secretCommit.Text(16),
		RoundNonce:        "0x" + roundNonce.Text(16),
	}
	priv := zkprover.PrivateInputs{
		Gradients:     []float64{0.5, -0.25, 1.0, -1.5, 2.0, -0.75, 0.125, -0.5},
		ClientSecret:  "0x" + clientSecret.Text(16),
		TrainingSteps: 7,
	}

	proof, stmt, err := zkprover.ProduceWeightProof(ctx, zkprover.GnarkProver{}, pub, priv)
	if err != nil {
		t.Fatalf("ProduceWeightProof: %v", err)
	}

	store := zknonce.NewMemoryStore()
	gate := NewSeededNonceGate(store)
	nonce, err := zknonce.NonceFromField(stmt.RoundNonce)
	if err != nil {
		t.Fatalf("NonceFromField: %v", err)
	}
	if _, err := gate.Accept(ctx, "real-client", 1, proof, &stmt); err != nil {
		t.Fatalf("gate accept: %v", err)
	}
	if _, err := gate.Accept(ctx, "real-client", 1, proof, &stmt); err != nil {
		t.Fatalf("idempotent gate retry: %v", err)
	}

	agg := NewAggregator(&Config{TotalNodes: 10, HonestNodes: 10, MaliciousNodes: 0})
	agg.NonceStore = store
	agg.WeightProof = proof
	agg.WeightStatement = &stmt
	if err := agg.ProcessRoundWithNonce(ctx, "real-client", 1, ModeHonest); err != nil {
		t.Fatalf("guarded ProcessRoundWithNonce: %v", err)
	}
	if err := agg.ProcessRoundWithNonce(ctx, "real-client", 1, ModeHonest); err != nil {
		t.Fatalf("idempotent guarded ProcessRoundWithNonce: %v", err)
	}
	if nonce == (zknonce.Nonce{}) {
		t.Fatal("derived nonce is zero")
	}
}
