package internal

import (
	"math"
	"math/big"
	"strings"
	"testing"

	"github.com/consensys/gnark-crypto/ecc/bn254/fr"
)

// This file is the Go half of the WeightUpdateCircuit <-> Lean correspondence
// check that issue #793 asked for. The Lean half lives in
// proofs/LeanFormalization/Theorem5Cryptography.lean (the WeightRelation
// conjuncts and their Bool characteristic functions) and is emitted into
// proofs/correspondence_vectors.json by proofs/CorrespondenceVectors.lean.
//
// Both sides evaluate *their own* acceptance predicate on the same probe, so a
// change to either side that moves a verdict fails here:
//
//   - Lean `weightComponentInRangeBool` vs Go's mirror of the circuit's
//     `ToBinary(component + weightSignOffset, WeightComponentBits)` check;
//   - Lean `weightBoundInRangeBool` vs Go's mirror of `ToBinary(bound,
//     WeightNormBoundBits)`;
//   - Lean `weightTrainingStepsInRangeBool` vs the Go witness type, whose
//     `TrainingSteps` field is a `uint32`.
//
// scripts/ci/check_correspondence_vectors.py --check fails first if the Lean
// bound moves without the JSON being regenerated, so the two cannot drift.

// vectorInt parses a committed correspondence vector as an exact integer.
func vectorInt(t *testing.T, vectors map[string]string, key string) *big.Int {
	t.Helper()
	raw, ok := vectors[key]
	if !ok {
		t.Fatalf("vector %s missing from %s; regenerate with scripts/ci/check_correspondence_vectors.py --write", key, correspondenceVectorsPath)
	}
	n, ok := new(big.Int).SetString(raw, 10)
	if !ok {
		t.Fatalf("vector %s = %q is not an integer", key, raw)
	}
	return n
}

// vectorProbes returns the integer probes committed under prefix as a map from
// the exact probe value to the Bool verdict Lean emitted for it. The probe set
// is declared in proofs/CorrespondenceVectors.lean, so adding a probe there
// extends this check automatically.
func vectorProbes(t *testing.T, vectors map[string]string, prefix string) map[string]bool {
	t.Helper()
	out := make(map[string]bool)
	for key, raw := range vectors {
		probe, ok := strings.CutPrefix(key, prefix)
		if !ok {
			continue
		}
		if _, ok := new(big.Int).SetString(probe, 10); !ok {
			t.Fatalf("vector %s has a non-integer probe %q", key, probe)
		}
		switch raw {
		case "true":
			out[probe] = true
		case "false":
			out[probe] = false
		default:
			t.Fatalf("vector %s = %q is not a Bool", key, raw)
		}
	}
	return out
}

// componentPassesCircuitRangeCheck mirrors WeightUpdateCircuit.Define's
// `ToBinary(component + weightSignOffset, WeightComponentBits)` constraint,
// applied to the canonical field representative of a signed Q32.32 component.
// The offset is reduced mod p again, exactly as the R1CS does.
func componentPassesCircuitRangeCheck(v *big.Int) bool {
	offset := fieldElement(new(big.Int).Add(fieldElement(v), weightSignOffset))
	return offset.BitLen() <= WeightComponentBits
}

// boundPassesCircuitRangeCheck mirrors the circuit's `ToBinary(bound,
// WeightNormBoundBits)` constraint: the check is unsigned.
func boundPassesCircuitRangeCheck(v *big.Int) bool {
	return v.Sign() >= 0 && v.BitLen() <= WeightNormBoundBits
}

// trainingStepsFitsWitnessType mirrors the Go witness type: an honestly
// constructed WeightWitness has `0 <= TrainingSteps < 2^32` because the field is
// a uint32. The circuit itself does not range-check it (it is absorbed into both
// MiMC chains as an unconstrained private variable), which is why the Lean
// relation labels this conjunct a prover-side bound.
func trainingStepsFitsWitnessType(steps *big.Int) bool {
	return steps.Sign() >= 0 && steps.IsUint64() && steps.Uint64() <= math.MaxUint32
}

// TestWeightCircuitLeanCorrespondence pins the relation shape issue #793 found
// missing from the Lean model -- fixed vector arity, signed Q32.32 component
// range, and the TrainingSteps width -- plus the public-input count, against the
// vectors Lean emits.
func TestWeightCircuitLeanCorrespondence(t *testing.T) {
	vectors := loadCorrespondenceVectors(t)
	if vectors == nil {
		t.Fatalf("%s not found; regenerate it with scripts/ci/check_correspondence_vectors.py --write", correspondenceVectorsPath)
	}

	// --- fixed arity: WeightGradientCount = 8 ------------------------------
	arity := vectorInt(t, vectors, "weightCircuit.gradientArity")
	if !arity.IsInt64() || arity.Int64() != int64(WeightGradientCount) {
		t.Fatalf("Lean gradient arity %s, Go WeightGradientCount=%d", arity, WeightGradientCount)
	}
	var zeroWitness WeightWitness
	if len(zeroWitness.Gradients) != WeightGradientCount || len(zeroWitness.Noise) != WeightGradientCount {
		t.Fatalf("witness vectors are [%d]/[%d], want [%d] each",
			len(zeroWitness.Gradients), len(zeroWitness.Noise), WeightGradientCount)
	}
	witnessArity := vectorInt(t, vectors, "weightCircuit.witnessArity")
	if want := int64(2*WeightGradientCount + 1); !witnessArity.IsInt64() || witnessArity.Int64() != want {
		t.Fatalf("Lean witness arity %s, want 2*WeightGradientCount+1 = %d", witnessArity, want)
	}

	// --- signed Q32.32 component range -------------------------------------
	// 2^63 is both the offset the circuit applies and the exclusive upper bound
	// of the signed range, so it is derived here rather than hard-coded.
	signedBound := new(big.Int).Lsh(big.NewInt(1), uint(WeightComponentBits-1))
	if signedBound.Cmp(weightSignOffset) != 0 {
		t.Fatalf("2^%d = %s, Go weightSignOffset = %s", WeightComponentBits-1, signedBound, weightSignOffset)
	}
	componentProbes := vectorProbes(t, vectors, "weightCircuit.componentRange.")
	if len(componentProbes) < 6 {
		t.Fatalf("only %d component probes committed, want at least 6", len(componentProbes))
	}
	// The committed probes must straddle both endpoints of the offset check, so
	// a Lean-side bound change cannot pass by shrinking the probe set.
	negBound := new(big.Int).Neg(signedBound)
	for _, required := range []*big.Int{
		negBound, // -2^63: inclusive lower endpoint
		new(big.Int).Sub(negBound, big.NewInt(1)),    // -2^63-1: rejected
		new(big.Int).Sub(signedBound, big.NewInt(1)), // 2^63-1: accepted
		new(big.Int).Set(signedBound),                // 2^63: exclusive upper endpoint
	} {
		if _, ok := componentProbes[required.String()]; !ok {
			t.Fatalf("component probe %s missing from %s; the probe set must straddle both endpoints of the circuit's offset check",
				required, correspondenceVectorsPath)
		}
	}
	for probe, leanVerdict := range componentProbes {
		v, _ := new(big.Int).SetString(probe, 10)
		if got := componentPassesCircuitRangeCheck(v); got != leanVerdict {
			t.Fatalf("component probe %s: Lean says %v, Go circuit says %v", probe, leanVerdict, got)
		}
	}

	// --- unsigned 63-bit norm-bound range ----------------------------------
	boundProbes := vectorProbes(t, vectors, "weightCircuit.boundRange.")
	if len(boundProbes) < 5 {
		t.Fatalf("only %d norm-bound probes committed, want at least 5", len(boundProbes))
	}
	for probe, leanVerdict := range boundProbes {
		v, _ := new(big.Int).SetString(probe, 10)
		if got := boundPassesCircuitRangeCheck(v); got != leanVerdict {
			t.Fatalf("norm-bound probe %s: Lean says %v, Go circuit says %v", probe, leanVerdict, got)
		}
	}

	// --- TrainingSteps: the Go witness type is a uint32 ---------------------
	stepProbes := vectorProbes(t, vectors, "weightCircuit.trainingStepsRange.")
	if len(stepProbes) < 5 {
		t.Fatalf("only %d training-step probes committed, want at least 5", len(stepProbes))
	}
	for probe, leanVerdict := range stepProbes {
		v, _ := new(big.Int).SetString(probe, 10)
		if got := trainingStepsFitsWitnessType(v); got != leanVerdict {
			t.Fatalf("training-step probe %s: Lean says %v, Go witness type says %v", probe, leanVerdict, got)
		}
	}
	maxUint32 := new(big.Int).SetUint64(math.MaxUint32)
	if verdict, ok := stepProbes[maxUint32.String()]; !ok || !verdict {
		t.Fatalf("training-step probe %s (uint32 max) missing or rejected (verdict %v, present %v)", maxUint32, verdict, ok)
	}
	overUint32 := new(big.Int).Add(new(big.Int).Set(maxUint32), big.NewInt(1))
	if verdict, ok := stepProbes[overUint32.String()]; !ok || verdict {
		t.Fatalf("training-step probe %s (uint32 max + 1) missing or accepted (verdict %v, present %v)", overUint32, verdict, ok)
	}

	// --- the real-unit limit maps onto the circuit's signed bound ----------
	scaledLimit := new(big.Int).Lsh(big.NewInt(weightFixedPointLimit), uint(WeightFixedPointShift))
	if scaledLimit.Cmp(signedBound) != 0 {
		t.Fatalf("weightFixedPointLimit<<WeightFixedPointShift = %s, want the circuit's signed bound %s", scaledLimit, signedBound)
	}
	for _, v := range []float64{float64(weightFixedPointLimit), -float64(weightFixedPointLimit)} {
		if _, err := EncodeFixedPoint(v); err == nil {
			t.Fatalf("EncodeFixedPoint(%v) accepted; the circuit's component bound is exclusive", v)
		}
	}
	neg, err := EncodeFixedPoint(-1.0)
	if err != nil {
		t.Fatalf("EncodeFixedPoint(-1.0): %v", err)
	}
	if want := new(big.Int).Neg(new(big.Int).Lsh(big.NewInt(1), uint(WeightFixedPointShift))); neg.Cmp(want) != 0 {
		t.Fatalf("EncodeFixedPoint(-1.0) = %s, want %s (a negative Q32.32 component)", neg, want)
	}

	// --- public-input count (seven) ----------------------------------------
	publicInputs := vectorInt(t, vectors, "weightCircuit.publicInputCount")
	if !publicInputs.IsInt64() || publicInputs.Int64() <= 0 {
		t.Fatalf("Lean public-input count %s is not a positive integer", publicInputs)
	}
	wantHeader := 4 + 1 + 2 + int(publicInputs.Int64())*fr.Bytes
	if weightProofHeader != wantHeader {
		t.Fatalf("weightProofHeader=%d, want %d for %s public inputs", weightProofHeader, wantHeader, publicInputs)
	}
	zero := new(big.Int)
	encoded, err := EncodeWeightProof(nil, WeightStatement{
		ModelHashBefore:   zero,
		ModelHashAfter:    zero,
		DatasetCommitment: big.NewInt(1),
		GradNormBound:     zero,
		DPEpsilon:         zero,
		NoiseNormBound:    zero,
		UpdateHash:        zero,
	})
	if err != nil {
		t.Fatalf("EncodeWeightProof with an empty proof: %v", err)
	}
	if len(encoded) != wantHeader {
		t.Fatalf("encoded envelope is %d bytes, want %d (header for %s public inputs)", len(encoded), wantHeader, publicInputs)
	}
	// The Lean statement carries the same number of public fields; the encoder
	// length above is what ties the two together, so a Go-side field addition
	// without a Lean update fails here.
}

// TestWeightCircuitSignedCancellation mirrors the Lean positive control
// `theorem_weight_signed_cancellation_admitted` in
// proofs/LeanFormalization/Theorem5Cryptography.lean: a negative gradient and a
// positive noise component cancel, so the derived UpdateHash equals the all-zero
// update's while ModelHashAfter -- which sees the gradients alone -- differs.
// The pre-#793 Lean model used `List Nat` components and could not express this
// witness at all, so the model was strictly narrower than the circuit on exactly
// the case the offset range check exists to permit.
func TestWeightCircuitSignedCancellation(t *testing.T) {
	unit := new(big.Int).Lsh(big.NewInt(1), uint(WeightFixedPointShift)) // 1.0 in Q32.32
	zero := new(big.Int)

	inputs := WeightPublicInputs{
		ModelHashBefore:   zero,
		DatasetCommitment: big.NewInt(1),
		GradNormBound:     unit,
		DPEpsilon:         zero,
		NoiseNormBound:    unit,
	}

	var cancelling, zeroUpdate WeightWitness
	for i := 0; i < WeightGradientCount; i++ {
		cancelling.Gradients[i] = zero
		cancelling.Noise[i] = zero
		zeroUpdate.Gradients[i] = zero
		zeroUpdate.Noise[i] = zero
	}
	cancelling.Gradients[0] = new(big.Int).Neg(unit)
	cancelling.Noise[0] = unit

	cancelStmt, err := DeriveWeightStatement(inputs, cancelling)
	if err != nil {
		t.Fatalf("derive (cancelling witness): %v", err)
	}
	zeroStmt, err := DeriveWeightStatement(inputs, zeroUpdate)
	if err != nil {
		t.Fatalf("derive (zero witness): %v", err)
	}
	if cancelStmt.UpdateHash.Cmp(zeroStmt.UpdateHash) != 0 {
		t.Fatalf("signed cancellation did not cancel in the update chain:\n cancelling=%s\n zero=%s",
			cancelStmt.UpdateHash, zeroStmt.UpdateHash)
	}
	if cancelStmt.ModelHashAfter.Cmp(zeroStmt.ModelHashAfter) == 0 {
		t.Fatalf("model hash unchanged; the gradient vector must still feed the model chain")
	}
	// Both components are inside the circuit's signed range check, so the
	// relation's range conjuncts hold for this witness.
	for _, v := range []*big.Int{new(big.Int).Neg(unit), unit} {
		if !componentPassesCircuitRangeCheck(v) {
			t.Fatalf("component %s must pass the circuit's signed range check", v)
		}
	}
}
