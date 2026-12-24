package test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	internal "github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal"
)

type adversarialResult struct {
	Name          string `json:"name"`
	Category      string `json:"category"`
	Expected      string `json:"expected"` // "accept" or "reject"
	Actual        string `json:"actual"`
	Passed        bool   `json:"passed"`
	StatementHash string `json:"statement_hash,omitempty"`
	ProofHash     string `json:"proof_hash,omitempty"`
	ErrorClass    string `json:"error_class,omitempty"`
	Note          string `json:"note,omitempty"`
	Detail        string `json:"detail,omitempty"`
	LeanTheorem   string `json:"lean_theorem,omitempty"`
}

func zzCloneSeededStatement(st internal.WeightSeededStatement) internal.WeightSeededStatement {
	clone := func(v *big.Int) *big.Int {
		if v == nil {
			return nil
		}
		return new(big.Int).Set(v)
	}
	return internal.WeightSeededStatement{
		ModelHashBefore:   clone(st.ModelHashBefore),
		ModelHashAfter:    clone(st.ModelHashAfter),
		DatasetCommitment: clone(st.DatasetCommitment),
		GradNormBound:     clone(st.GradNormBound),
		DPEpsilon:         clone(st.DPEpsilon),
		NoiseNormBound:    clone(st.NoiseNormBound),
		UpdateHash:        clone(st.UpdateHash),
		SecretCommit:      clone(st.SecretCommit),
		RoundNonce:        clone(st.RoundNonce),
	}
}

func zzLegacySeededStatement(st internal.WeightSeededStatement) internal.WeightStatement {
	return internal.WeightStatement(st)
}

// zzMutateSeededStatement returns a false statement with one public input
// incremented by one. The same valid proof must not verify against it.
func zzMutateSeededStatement(st internal.WeightSeededStatement, field int) internal.WeightSeededStatement {
	out := zzCloneSeededStatement(st)
	one := big.NewInt(1)
	switch field {
	case 0:
		out.ModelHashBefore.Add(out.ModelHashBefore, one)
	case 1:
		out.ModelHashAfter.Add(out.ModelHashAfter, one)
	case 2:
		out.DatasetCommitment.Add(out.DatasetCommitment, one)
	case 3:
		out.GradNormBound.Add(out.GradNormBound, one)
	case 4:
		out.DPEpsilon.Add(out.DPEpsilon, one)
	case 5:
		out.NoiseNormBound.Add(out.NoiseNormBound, one)
	case 6:
		out.UpdateHash.Add(out.UpdateHash, one)
	case 7:
		out.SecretCommit.Add(out.SecretCommit, one)
	case 8:
		out.RoundNonce.Add(out.RoundNonce, one)
	}
	return out
}

func zzCloneSeededWitness(w internal.WeightSeededWitness) internal.WeightSeededWitness {
	out := internal.WeightSeededWitness{TrainingSteps: w.TrainingSteps}
	for i := range w.Gradients {
		out.Gradients[i] = new(big.Int).Set(w.Gradients[i])
	}
	return out
}

func zzSetSeededGradient(w internal.WeightSeededWitness, i int, v *big.Int) internal.WeightSeededWitness {
	out := zzCloneSeededWitness(w)
	out.Gradients[i] = new(big.Int).Set(v)
	return out
}

func zzZeroSeededGradients(w internal.WeightSeededWitness) internal.WeightSeededWitness {
	out := zzCloneSeededWitness(w)
	for i := range out.Gradients {
		out.Gradients[i] = big.NewInt(0)
	}
	return out
}

func zzWithBounds(in internal.WeightSeededPublicInputs, grad, noise *big.Int) internal.WeightSeededPublicInputs {
	out := in
	out.GradNormBound = new(big.Int).Set(grad)
	out.NoiseNormBound = new(big.Int).Set(noise)
	return out
}

func zzWithDataset(in internal.WeightSeededPublicInputs, dataset *big.Int) internal.WeightSeededPublicInputs {
	out := in
	out.DatasetCommitment = new(big.Int).Set(dataset)
	return out
}

func zzStatementHash(st internal.WeightSeededStatement) string {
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

func zzHashBytes(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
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

func zzOutcome(ok bool, err error) (actual, errClass string) {
	if err == nil && ok {
		return "accept", "none"
	}
	if err != nil {
		return "reject", "error"
	}
	return "reject", "verify_reject"
}

func zzRecord(results *[]adversarialResult, name, category, expected string, ok bool, err error, note, detail, lean string, st *internal.WeightSeededStatement, proof []byte) {
	actual, errClass := zzOutcome(ok, err)
	passed := actual == expected
	r := adversarialResult{
		Name: name, Category: category, Expected: expected, Actual: actual, Passed: passed,
		ErrorClass: errClass, Note: note, Detail: detail, LeanTheorem: lean,
	}
	if st != nil {
		r.StatementHash = zzStatementHash(*st)
	}
	if proof != nil {
		r.ProofHash = zzHashBytes(proof)
	}
	*results = append(*results, r)
	if !passed {
		fmt.Printf("ADVERSARIAL FAIL %-58s expected=%s actual=%s class=%s detail=%s\n", name, expected, actual, errClass, detail)
	}
}

// TestWeightProofSeededAdversarialFastMatrix is the fast conformance matrix for
// the seeded weight-update circuit. It exercises the production prover/verifier:
//
//   - every public input is mutated, both through the envelope and through a
//     re-encoded proof, so the Groth16 public inputs (not just the envelope
//     comparison) are covered;
//   - a valid proof is replayed against a different valid client/round/dataset;
//   - range boundaries and one-past cases are checked against the Lean relation;
//   - a malicious prover with the real proving key attempts witnesses that violate
//     the gradient/noise norm, gradient range, or dataset-nonzero constraints.
//
// This is implementation/adversarial conformance, not a proof of Groth16
// knowledge soundness. Groth16/q-SDH soundness and the QAP/model-to-circuit
// correspondence remain external assumptions (see docs/ZK_ADVERSARIAL_SUITE.md).
// The long-running mutant differential is in
// internal/zkweight_seeded_circuit_adversarial_test.go behind the zkadversarial
// build tag.
func TestWeightProofSeededAdversarialFastMatrix(t *testing.T) {
	skipWeightProofInRace(t)

	in, witness, secret := seededWeightFixture()
	proof, st, err := internal.ProveWeightUpdateSeeded(in, witness, secret)
	if err != nil {
		t.Fatalf("baseline prove: %v", err)
	}
	raw, embedded, err := internal.DecodeWeightSeededProof(proof)
	if err != nil {
		t.Fatalf("baseline decode: %v", err)
	}
	if ok, err := internal.VerifyWeightSeededProofStrict(proof, zzLegacySeededStatement(st)); !ok || err != nil {
		t.Fatalf("baseline control did not verify: ok=%v err=%v", ok, err)
	}
	if zzStatementHash(embedded) != zzStatementHash(st) {
		t.Fatalf("baseline embedded statement mismatch")
	}

	results := make([]adversarialResult, 0, 96)
	leanRelation := "seededWeight_relation_of_derived / seededWeight_completeness"

	// 1. Every public input is mutated, both in the original envelope and in a
	// re-encoded proof. The second path exercises the Groth16 public inputs.
	publicFields := []string{
		"ModelHashBefore", "ModelHashAfter", "DatasetCommitment", "GradNormBound",
		"DPEpsilon", "NoiseNormBound", "UpdateHash", "SecretCommit", "RoundNonce",
	}
	for i, name := range publicFields {
		mutated := zzMutateSeededStatement(st, i)
		okEnv, errEnv := internal.VerifyWeightSeededProofStrict(proof, zzLegacySeededStatement(mutated))
		reencoded, errEncode := internal.EncodeWeightSeededProof(raw, mutated)
		if errEncode != nil {
			t.Fatalf("re-encode mutated %s: %v", name, errEncode)
		}
		okGroth, errGroth := internal.VerifyWeightSeededProofStrict(reencoded, zzLegacySeededStatement(mutated))
		detail := fmt.Sprintf("envelope ok=%v err=%v; reencoded groth16 ok=%v err=%v", okEnv, errEnv, okGroth, errGroth)
		passed := !okEnv && errEnv != nil && !okGroth && errGroth != nil
		actual := "accept"
		if !okEnv && !okGroth {
			actual = "reject"
		}
		results = append(results, adversarialResult{
			Name:          "public_input_" + name,
			Category:      "public_binding",
			Expected:      "reject",
			Actual:        actual,
			Passed:        passed,
			StatementHash: zzStatementHash(mutated),
			ProofHash:     zzHashBytes(reencoded),
			ErrorClass:    "envelope+groth16",
			Detail:        detail,
			LeanTheorem:   leanRelation,
		})
		if !passed {
			t.Errorf("public input %s was accepted: %s", name, detail)
		}
	}

	// 2. Replay a valid proof against a different valid client/round/dataset.
	in2 := zzWithBounds(in, big.NewInt(1<<34), big.NewInt(1<<17))
	in2.ModelHashBefore = big.NewInt(999)
	in2.DatasetCommitment = big.NewInt(303)
	in2.RoundNonce = big.NewInt(404)
	w2 := zzCloneSeededWitness(witness)
	secret2 := new(big.Int).Lsh(big.NewInt(1), 201)
	proof2, st2, err := internal.ProveWeightUpdateSeeded(in2, w2, secret2)
	if err != nil {
		t.Fatalf("replay fixture prove: %v", err)
	}
	raw2, _, err := internal.DecodeWeightSeededProof(proof2)
	if err != nil {
		t.Fatalf("replay fixture decode: %v", err)
	}
	if ok, err := internal.VerifyWeightSeededProofStrict(proof2, zzLegacySeededStatement(st2)); !ok || err != nil {
		t.Fatalf("replay fixture control did not verify: ok=%v err=%v", ok, err)
	}
	_ = raw2

	checkReplay := func(name string, fromProof, fromRaw []byte, fromSt, toSt internal.WeightSeededStatement) {
		okEnv, errEnv := internal.VerifyWeightSeededProofStrict(fromProof, zzLegacySeededStatement(toSt))
		reencoded, errEncode := internal.EncodeWeightSeededProof(fromRaw, toSt)
		if errEncode != nil {
			t.Fatalf("%s re-encode: %v", name, errEncode)
		}
		okGroth, errGroth := internal.VerifyWeightSeededProofStrict(reencoded, zzLegacySeededStatement(toSt))
		detail := fmt.Sprintf("envelope ok=%v err=%v; reencoded groth16 ok=%v err=%v", okEnv, errEnv, okGroth, errGroth)
		passed := !okEnv && errEnv != nil && !okGroth && errGroth != nil
		actual := "accept"
		if !okEnv && !okGroth {
			actual = "reject"
		}
		results = append(results, adversarialResult{
			Name: name, Category: "replay", Expected: "reject",
			Actual:        actual,
			Passed:        passed,
			StatementHash: zzStatementHash(toSt),
			ProofHash:     zzHashBytes(reencoded),
			ErrorClass:    "envelope+groth16",
			Detail:        detail,
			LeanTheorem:   leanRelation,
		})
		if !passed {
			t.Errorf("%s was accepted: %s", name, detail)
		}
	}
	checkReplay("replay_clientA_roundN_to_clientB_roundN1", proof, raw, st, st2)
	checkReplay("replay_clientB_roundN1_to_clientA_roundN", proof2, raw2, st2, st)

	// 3. Boundary/encoding matrix. In-range but vacuous bounds (2^62) are
	// policy-dependent: the circuit enforces only the 63-bit range, so they are
	// recorded as accepts with an explicit note, not as a soundness failure.
	mod := new(big.Int).Lsh(big.NewInt(1), 63)
	hi := new(big.Int).Sub(mod, big.NewInt(1))
	boundaryCases := []struct {
		name     string
		in       internal.WeightSeededPublicInputs
		w        internal.WeightSeededWitness
		expected string
		note     string
	}{
		{"baseline_accept", in, witness, "accept", ""},
		{"grad_bound_2_62_policy_dependent_accept", zzWithBounds(in, new(big.Int).Lsh(big.NewInt(1), 62), in.NoiseNormBound), witness, "accept", "in-range but vacuous; circuit range is 63-bit, policy cap would be separate"},
		{"grad_bound_2_63_reject", zzWithBounds(in, mod, in.NoiseNormBound), witness, "reject", "one past the 63-bit range"},
		{"zero_gradients_grad_bound_2_63_reject", zzWithBounds(in, mod, in.NoiseNormBound), zzZeroSeededGradients(witness), "reject", "one past the 63-bit range, even with zero gradients"},
		{"noise_bound_2_62_policy_dependent_accept", zzWithBounds(in, in.GradNormBound, new(big.Int).Lsh(big.NewInt(1), 62)), witness, "accept", "in-range but vacuous; policy cap would be separate"},
		{"noise_bound_2_63_reject", zzWithBounds(in, in.GradNormBound, mod), witness, "reject", "one past the 63-bit range"},
		{"grad_max_2_63_minus_1_accept", zzWithBounds(in, hi, in.NoiseNormBound), zzSetSeededGradient(zzZeroSeededGradients(witness), 0, hi), "accept", "maximum signed 64-bit component with a matching bound"},
	}
	for _, tc := range boundaryCases {
		p, gotSt, err := internal.ProveWeightUpdateSeeded(tc.in, tc.w, secret)
		if err != nil {
			zzRecord(&results, tc.name, "boundary", tc.expected, false, err, tc.note, "prove error", leanRelation, nil, p)
			continue
		}
		ok, verr := internal.VerifyWeightUpdateSeeded(p, gotSt)
		zzRecord(&results, tc.name, "boundary", tc.expected, ok, verr, tc.note, "", leanRelation, &gotSt, p)
	}

	// 4. Groth16 soundness attack: a malicious prover with the real proving key
	// attempts witnesses/statements that violate the relation. These must not
	// produce an acceptable proof. The real proving key is used; this is a
	// forgery/conformance test, not a formal proof of Groth16 soundness.
	soundnessCases := []struct {
		name string
		in   internal.WeightSeededPublicInputs
		w    internal.WeightSeededWitness
		note string
		lean string
	}{
		{"malicious_small_grad_bound_1_reject", zzWithBounds(in, big.NewInt(1), in.NoiseNormBound), witness, "witness gradient norm exceeds the public bound", "seededWeight_grad_norm_violation_rejected"},
		{"malicious_small_noise_bound_1_reject", zzWithBounds(in, in.GradNormBound, big.NewInt(1)), witness, "derived noise norm exceeds the public bound", "seededWeight_noise_norm_violation_rejected"},
		{"malicious_gradient_out_of_range_reject", zzWithBounds(in, hi, in.NoiseNormBound), zzSetSeededGradient(zzZeroSeededGradients(witness), 0, mod), "gradient 2^63 is outside the signed 64-bit range and the norm exceeds the bound", "seededWeight_gradient_out_of_range_rejected"},
		{"malicious_dataset_zero_reject", zzWithDataset(in, big.NewInt(0)), witness, "zero dataset commitment is rejected by the relation/derivation", "seededWeight_zero_dataset_rejected"},
	}
	for _, tc := range soundnessCases {
		p, gotSt, err := internal.ProveWeightUpdateSeeded(tc.in, tc.w, secret)
		if err != nil {
			zzRecord(&results, tc.name, "groth16_soundness", "reject", false, err, tc.note, "prove error", tc.lean, nil, p)
			continue
		}
		ok, verr := internal.VerifyWeightUpdateSeeded(p, gotSt)
		zzRecord(&results, tc.name, "groth16_soundness", "reject", ok, verr, tc.note, "", tc.lean, &gotSt, p)
	}

	// 5. Manifest. The results directory is gitignored; CI uploads this as the
	// audit artifact. The committed PR carries the curated doc and the test.
	constraints, err := internal.WeightSeededCircuitConstraintCount()
	if err != nil {
		t.Fatalf("constraint count: %v", err)
	}
	manifest := struct {
		GeneratedAt string              `json:"generated_at"`
		Mode        string              `json:"mode"`
		Constraints int                 `json:"constraints"`
		Cases       []adversarialResult `json:"cases"`
	}{
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		Mode:        "WeightUpdateCircuitSeeded",
		Constraints: constraints,
		Cases:       results,
	}
	if err := os.MkdirAll(filepath.Join(zzRepoRoot(), "results", "zk-adversarial"), 0o755); err != nil {
		t.Fatalf("mkdir manifest: %v", err)
	}
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		t.Fatalf("marshal manifest: %v", err)
	}
	if err := os.WriteFile(filepath.Join(zzRepoRoot(), "results", "zk-adversarial", "latest.json"), data, 0o644); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	passed := 0
	for _, r := range results {
		if r.Passed {
			passed++
		}
	}
	t.Logf("adversarial fast matrix: %d/%d passed; constraints=%d; manifest=results/zk-adversarial/latest.json", passed, len(results), constraints)
	if passed != len(results) {
		t.Fatalf("adversarial fast matrix failed: %d/%d passed", passed, len(results))
	}
}
