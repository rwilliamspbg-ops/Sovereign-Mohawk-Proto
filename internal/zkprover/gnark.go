package zkprover

import (
	"context"
	"fmt"
	"math/big"

	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal"
)

// GnarkProver proves the optional private-seed WeightUpdateCircuitSeeded mode.
type GnarkProver struct{}

func (GnarkProver) Name() string                     { return "gnark-groth16-seeded" }
func (GnarkProver) Available(_ context.Context) bool { return true }

func weightStatementFromPublic(pub PublicInputs) (internal.WeightStatement, error) {
	var st internal.WeightStatement
	var err error
	if st.ModelHashBefore, err = requiredHex(pub.ModelHashBefore, "model_hash_before"); err != nil {
		return st, err
	}
	if st.DatasetCommitment, err = requiredHex(pub.DatasetCommitment, "dataset_commitment"); err != nil {
		return st, err
	}
	if st.GradNormBound, err = internal.EncodeFixedPoint(pub.GradNormBound); err != nil {
		return st, fmt.Errorf("grad_norm_bound: %w", err)
	}
	if st.DPEpsilon, err = internal.EncodeFixedPoint(pub.DPEpsilon); err != nil {
		return st, fmt.Errorf("dp_epsilon: %w", err)
	}
	if st.NoiseNormBound, err = internal.EncodeFixedPoint(pub.NoiseNormBound); err != nil {
		return st, fmt.Errorf("noise_norm_bound: %w", err)
	}
	if st.RoundNonce, err = requiredHex(pub.RoundNonce, "round_nonce"); err != nil {
		return st, err
	}
	if st.SecretCommit, err = requiredHex(pub.SecretCommit, "secret_commit"); err != nil {
		return st, err
	}
	if pub.ModelHashAfter != "" {
		if st.ModelHashAfter, err = requiredHex(pub.ModelHashAfter, "model_hash_after"); err != nil {
			return st, err
		}
	}
	if pub.UpdateHash != "" {
		if st.UpdateHash, err = requiredHex(pub.UpdateHash, "update_hash"); err != nil {
			return st, err
		}
	}
	return st, nil
}

func requiredHex(raw, field string) (*big.Int, error) {
	v, err := internal.ParseCommitmentHex(raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", field, err)
	}
	if v == nil {
		return nil, fmt.Errorf("%s is required", field)
	}
	return v, nil
}

func (GnarkProver) Prove(_ context.Context, pub PublicInputs, priv PrivateInputs) (Proof, error) {
	if len(priv.Gradients) != internal.WeightGradientCount {
		return Proof{}, fmt.Errorf("zkprover: got %d gradients, need exactly %d", len(priv.Gradients), internal.WeightGradientCount)
	}
	if len(priv.Noise) != 0 {
		return Proof{}, fmt.Errorf("zkprover: seeded circuit derives noise internally; omit PrivateInputs.Noise")
	}
	secret, err := requiredHex(priv.ClientSecret, "client_secret")
	if err != nil {
		return Proof{}, err
	}
	st, err := weightStatementFromPublic(pub)
	if err != nil {
		return Proof{}, err
	}
	secretCommit, err := internal.SeededSecretCommit(secret)
	if err != nil {
		return Proof{}, fmt.Errorf("derive SecretCommit: %w", err)
	}
	if st.SecretCommit.Cmp(secretCommit) != 0 {
		return Proof{}, fmt.Errorf("zkprover: SecretCommit does not match ClientSecret")
	}

	in := internal.WeightSeededPublicInputs{
		ModelHashBefore: st.ModelHashBefore, DatasetCommitment: st.DatasetCommitment,
		GradNormBound: st.GradNormBound, DPEpsilon: st.DPEpsilon,
		NoiseNormBound: st.NoiseNormBound, RoundNonce: st.RoundNonce,
	}
	var witness internal.WeightSeededWitness
	for i, g := range priv.Gradients {
		encoded, err := internal.EncodeFixedPoint(g)
		if err != nil {
			return Proof{}, fmt.Errorf("gradient %d: %w", i, err)
		}
		witness.Gradients[i] = encoded
	}
	witness.TrainingSteps = priv.TrainingSteps
	encoded, _, err := internal.ProveWeightUpdateSeeded(in, witness, secret)
	if err != nil {
		return Proof{}, fmt.Errorf("zkprover: seeded prove failed: %w", err)
	}
	return Proof{Bytes: encoded, Backend: "gnark-groth16-seeded"}, nil
}

// Verify requires caller-supplied SecretCommit and RoundNonce and optionally
// checks ModelHashAfter/UpdateHash when the caller has independently computed them.
func (GnarkProver) Verify(_ context.Context, pub PublicInputs, proof Proof) (bool, error) {
	if proof.Backend != "gnark-groth16-seeded" {
		return false, fmt.Errorf("zkprover: backend mismatch")
	}
	want, err := weightStatementFromPublic(pub)
	if err != nil {
		return false, err
	}
	_, embedded, err := internal.DecodeWeightSeededProof(proof.Bytes)
	if err != nil {
		return false, err
	}
	if want.ModelHashBefore.Cmp(embedded.ModelHashBefore) != 0 ||
		want.DatasetCommitment.Cmp(embedded.DatasetCommitment) != 0 ||
		want.GradNormBound.Cmp(embedded.GradNormBound) != 0 ||
		want.DPEpsilon.Cmp(embedded.DPEpsilon) != 0 ||
		want.NoiseNormBound.Cmp(embedded.NoiseNormBound) != 0 ||
		want.SecretCommit.Cmp(embedded.SecretCommit) != 0 ||
		want.RoundNonce.Cmp(embedded.RoundNonce) != 0 {
		return false, nil
	}
	if want.ModelHashAfter != nil && want.ModelHashAfter.Cmp(embedded.ModelHashAfter) != 0 {
		return false, nil
	}
	if want.UpdateHash != nil && want.UpdateHash.Cmp(embedded.UpdateHash) != 0 {
		return false, nil
	}
	return internal.VerifyWeightUpdateSeeded(proof.Bytes, embedded)
}
