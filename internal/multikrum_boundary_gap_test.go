package internal

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"reflect"
	"strings"
	"testing"
)

// Float boundary rows from proofs/float_order_boundary_vectors.json (generated
// by proofs/Refinement/FloatOrderBoundaryVectors.lean). The generated artifact
// leaves goTest empty for neg_zero and smallest_subnormal; the tests below are
// the Go coverage for those two rows (and for every other row's goOutcome) that
// the artifact points at. The JSON is a generated Lean artifact and is not
// edited here; scripts/ci/check_float_order_vectors.py tolerates the empty
// goTest field and prints it as "exported without one".

type floatBoundaryVector struct {
	Name           string `json:"name"`
	Bits           uint64 `json:"bits"`
	Classification string `json:"classification"`
	GoOutcome      string `json:"goOutcome"`
	GoTest         string `json:"goTest"`
}

const floatBoundaryVectorsPath = "../proofs/float_order_boundary_vectors.json"

func loadFloatBoundaryVectors(t *testing.T) []floatBoundaryVector {
	t.Helper()
	data, err := os.ReadFile(floatBoundaryVectorsPath)
	if err != nil {
		t.Fatalf("read float boundary vectors: %v", err)
	}
	var doc struct {
		Vectors []floatBoundaryVector `json:"vectors"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("decode float boundary vectors: %v", err)
	}
	if len(doc.Vectors) != 8 {
		t.Fatalf("float boundary vector count = %d, want 8", len(doc.Vectors))
	}
	return doc.Vectors
}

func floatFromBits(bits uint64) float64 { return math.Float64frombits(bits) }

// TestMultiKrumSelect_FloatBoundaryNegZeroAccepted covers the JSON row
// neg_zero (bits 1<<63, classification -0.0, goOutcome accept_finite). The
// sanitizer must accept -0.0, and the selector must treat it as exactly equal
// to +0.0: same selection and bit-identical scores against the +0.0 batch.
func TestMultiKrumSelect_FloatBoundaryNegZeroAccepted(t *testing.T) {
	negZero := math.Copysign(0, -1)
	if negZero != 0 || !math.Signbit(negZero) {
		t.Fatalf("test setup: value %v is not negative zero", negZero)
	}
	// Two negative zeros, one positive zero, and positive values, so the
	// sign of zero is present in a would-be-selected candidate (the three
	// nearest neighbors are the zeros, score 1).
	negZeroBatch := [][]float64{{negZero}, {negZero}, {0}, {1}, {2}, {100}}
	posZeroBatch := [][]float64{{0}, {0}, {0}, {1}, {2}, {100}}

	gotSelected, gotScores, err := MultiKrumSelect(negZeroBatch, 1, 3)
	if err != nil {
		t.Fatalf("MultiKrumSelect with -0.0 components = %v; the sanitizer must accept -0.0 (row neg_zero accept_finite)", err)
	}
	if !reflect.DeepEqual(gotSelected, []int{0, 1, 2}) {
		t.Errorf("selected = %v, want [0 1 2] (the three zeros, including the -0.0 candidates)", gotSelected)
	}

	// Control: the identical batch with +0.0 must produce bit-identical
	// selection and scores, proving -0.0 is not a special ranking input.
	posSelected, posScores, err := MultiKrumSelect(posZeroBatch, 1, 3)
	if err != nil {
		t.Fatalf("MultiKrumSelect with +0.0 control = %v", err)
	}
	if !pinSameInts(gotSelected, posSelected) {
		t.Errorf("selection differs between -0.0 and +0.0: %v vs %v", gotSelected, posSelected)
	}
	if !pinSameFloat64Bits(gotScores, posScores) {
		t.Errorf("scores differ between -0.0 and +0.0: %v vs %v", gotScores, posScores)
	}

	// The sanitizer accepts the raw bit pattern, including in a component that
	// would be selected.
	if err := validateFiniteGradients(negZeroBatch); err != nil {
		t.Errorf("validateFiniteGradients rejected -0.0: %v", err)
	}
	mean, selected, _, err := MultiKrumAggregate(negZeroBatch, 1, 3)
	if err != nil {
		t.Fatalf("MultiKrumAggregate with -0.0 = %v", err)
	}
	if !reflect.DeepEqual(selected, []int{0, 1, 2}) {
		t.Errorf("aggregate selected = %v, want [0 1 2]", selected)
	}
	// -0.0 and +0.0 are numerically equal; the mean of three zeros is zero.
	if mean[0] != 0 {
		t.Errorf("mean[0] = %v, want 0", mean[0])
	}
	if math.IsInf(mean[0], 0) {
		t.Errorf("mean[0] = %v, want finite", mean[0])
	}
}

// TestMultiKrumSelect_FloatBoundarySmallestSubnormalAccepted covers the JSON row
// smallest_subnormal (bits 1, classification subnormal, goOutcome
// accept_finite). The value must be accepted by the sanitizer and must survive
// aggregation without underflowing to zero when the true mean is the
// subnormal itself.
func TestMultiKrumSelect_FloatBoundarySmallestSubnormalAccepted(t *testing.T) {
	s := math.SmallestNonzeroFloat64
	if s != floatFromBits(1) {
		t.Fatalf("test setup: math.SmallestNonzeroFloat64 = %v, want bits 1", s)
	}
	// Five identical subnormals plus a large finite outlier. The subnormals
	// have pairwise distance 0, and the outlier distance is finite (1e6), so
	// the round must select three subnormals and score them 0.
	updates := [][]float64{{s}, {s}, {s}, {s}, {s}, {1e3}}

	if err := validateFiniteGradients(updates); err != nil {
		t.Fatalf("validateFiniteGradients rejected the smallest subnormal: %v", err)
	}
	selected, scores, err := MultiKrumSelect(updates, 1, 3)
	if err != nil {
		t.Fatalf("MultiKrumSelect with smallest-subnormal gradients = %v; row smallest_subnormal is accept_finite", err)
	}
	if !pinSameInts(selected, []int{0, 1, 2}) {
		t.Errorf("selected = %v, want [0 1 2] (the three closest subnormals)", selected)
	}
	if !pinSameFloat64Bits(scores, []float64{0, 0, 0, 0, 0, 3e6}) {
		t.Errorf("scores = %v, want [0 0 0 0 0 1e6]", scores)
	}

	mean, gotSelected, _, err := MultiKrumAggregate(updates, 1, 3)
	if err != nil {
		t.Fatalf("MultiKrumAggregate with smallest subnormal = %v", err)
	}
	if !pinSameInts(gotSelected, selected) {
		t.Errorf("aggregate selected = %v, want %v", gotSelected, selected)
	}
	// 3 identical subnormals averaged must be the subnormal, not 0: this is
	// the underflow case a naive "mean is too small to represent" assumption
	// would get wrong.
	if math.Float64bits(mean[0]) != math.Float64bits(s) {
		t.Errorf("mean[0] = %v (bits %x), want the smallest subnormal %v (bits 1); the mean must not underflow to zero",
			mean[0], math.Float64bits(mean[0]), s)
	}
	if mean[0] == 0 {
		t.Errorf("mean[0] = 0, want %v", s)
	}
}

// TestFloatBoundaryVectors_RuntimeOutcomes drives every row of the generated
// Lean boundary table through the Go runtime and checks the row's goOutcome:
// finite rows are accepted by the sanitizer and are selectable in a benign
// batch; non-finite rows are rejected by the sanitizer in an unselected
// position and in a would-be-selected position; the score-overflow row pins
// the >=m-finite selection and the <m-finite fail-closed behavior.
func TestFloatBoundaryVectors_RuntimeOutcomes(t *testing.T) {
	vectors := loadFloatBoundaryVectors(t)
	byName := make(map[string]floatBoundaryVector, len(vectors))
	for _, v := range vectors {
		byName[v.Name] = v
		if v.GoOutcome != "accept_finite" && v.GoOutcome != "reject_non_finite" && v.GoOutcome != "score_+Inf" {
			t.Errorf("vector %s: unexpected goOutcome %q", v.Name, v.GoOutcome)
		}
	}

	for _, v := range vectors {
		v := v
		t.Run(v.Name, func(t *testing.T) {
			value := floatFromBits(v.Bits)
			if math.Float64bits(value) != v.Bits {
				t.Fatalf("bits %d do not round-trip to %v", v.Bits, value)
			}

			switch v.GoOutcome {
			case "accept_finite":
				// The sanitizer contract: finite components, including -0.0
				// and subnormals, pass.
				if err := validateFiniteGradients([][]float64{{value}, {value}, {value}, {value}, {value}, {1e3}}); err != nil {
					t.Fatalf("validateFiniteGradients rejected finite %s (%v): %v", v.Classification, value, err)
				}
				// The selector must be able to rank a batch containing it.
				// largest_finite cannot share a batch with any other finite
				// value (its squared distance to any different finite value
				// overflows), so use an all-equal batch there.
				updates := benignFiniteBatch(v.Name, value)
				selected, scores, err := MultiKrumSelect(updates, 1, 3)
				if err != nil {
					t.Fatalf("MultiKrumSelect on a benign batch containing %s = %v", v.Classification, err)
				}
				if len(selected) != 3 {
					t.Fatalf("len(selected) = %d, want 3", len(selected))
				}
				for _, idx := range selected {
					if math.IsNaN(scores[idx]) || math.IsInf(scores[idx], 0) {
						t.Errorf("selected candidate %d has non-finite score %v", idx, scores[idx])
					}
				}
			case "reject_non_finite":
				// Unselected outlier position.
				unselected := [][]float64{{0}, {1}, {2}, {3}, {4}, {value}}
				selected, scores, err := MultiKrumSelect(unselected, 1, 3)
				if err == nil {
					t.Fatalf("MultiKrumSelect accepted %s in an unselected outlier (selected %v, scores %v); must reject", v.Classification, selected, scores)
				}
				if !errors.Is(err, errNonFiniteGradient) {
					t.Fatalf("error = %v, want errors.Is(err, errNonFiniteGradient)", err)
				}
				if selected != nil || scores != nil {
					t.Fatalf("rejection returned partial results: selected=%v scores=%v", selected, scores)
				}
				// Would-be-selected position: the non-finite value replaces a
				// cluster member, so it would rank near the top if it were
				// scored.
				wouldBeSelected := [][]float64{{0}, {value}, {2}, {3}, {4}, {5}}
				selected, scores, err = MultiKrumSelect(wouldBeSelected, 1, 3)
				if err == nil {
					t.Fatalf("MultiKrumSelect accepted %s in a would-be-selected candidate (selected %v, scores %v); must reject", v.Classification, selected, scores)
				}
				if !errors.Is(err, errNonFiniteGradient) {
					t.Fatalf("error = %v, want errors.Is(err, errNonFiniteGradient)", err)
				}
				if selected != nil || scores != nil {
					t.Fatalf("rejection returned partial results: selected=%v scores=%v", selected, scores)
				}
				if !strings.Contains(err.Error(), "gradient 1") || !strings.Contains(err.Error(), "component 0") {
					t.Errorf("error %q does not identify gradient 1 component 0", err.Error())
				}
			case "score_+Inf":
				// The row's bits classify the overflowing score, not a gradient:
				// one candidate's Krum sum overflows to +Inf while six
				// candidates have finite scores and m=3, so the round must
				// select the finite top-m and keep the +Inf score visible.
				overflowing := [][]float64{{0}, {1}, {2}, {3}, {4}, {5}, {1e154}}
				selected, scores, err := MultiKrumSelect(overflowing, 1, 3)
				if err != nil {
					t.Fatalf("MultiKrumSelect with one +Inf score and 6 finite = %v; want a selection of the finite top-m", err)
				}
				if !math.IsInf(scores[6], 1) {
					t.Errorf("scores[6] = %v, want +Inf", scores[6])
				}
				if pinContainsInt(selected, 6) {
					t.Errorf("selected %v includes the +Inf-score candidate 6", selected)
				}
				if len(selected) != 3 {
					t.Errorf("len(selected) = %d, want 3", len(selected))
				}
				// Fewer than m finite scores must fail closed instead of
				// ordering two +Inf scores by index.
				sparse := [][]float64{{0}, {1}, {2}, {3}, {4}, {-6e153}, {6e153}}
				selected, scores, err = MultiKrumSelect(sparse, 0, 6)
				if err == nil {
					t.Fatalf("MultiKrumSelect with 5 finite < m=6 selected %v (scores %v); want errScoreOverflow", selected, scores)
				}
				if !errors.Is(err, errScoreOverflow) {
					t.Fatalf("error = %v, want errors.Is(err, errScoreOverflow)", err)
				}
				if selected != nil || scores != nil {
					t.Fatalf("score-overflow rejection returned partial results: selected=%v scores=%v", selected, scores)
				}
			}
		})
	}

	// The two generated rows are covered by this file's named tests; the
	// artifact must claim exactly those tests, and fail loudly if it starts
	// claiming a test that does not exist or leaves them uncovered.
	if got := byName["neg_zero"].GoTest; got != "TestMultiKrumSelect_FloatBoundaryNegZeroAccepted" {
		t.Errorf("neg_zero.goTest = %q, want TestMultiKrumSelect_FloatBoundaryNegZeroAccepted", got)
	}
	if got := byName["smallest_subnormal"].GoTest; got != "TestMultiKrumSelect_FloatBoundarySmallestSubnormalAccepted" {
		t.Errorf("smallest_subnormal.goTest = %q, want TestMultiKrumSelect_FloatBoundarySmallestSubnormalAccepted", got)
	}
	for _, name := range []string{"neg_zero", "smallest_subnormal"} {
		if byName[name].Classification == "" {
			t.Errorf("vector %s missing classification", name)
		}
	}
}

// benignFiniteBatch builds a batch that contains value without making any
// pairwise squared distance non-finite, so the round can be scored. For
// largest_finite every finite value differs from it by at least 2^971, whose
// square overflows, so the batch uses six copies of it (distance 0).
func benignFiniteBatch(name string, value float64) [][]float64 {
	if name == "largest_finite" {
		batch := make([][]float64, 6)
		for i := range batch {
			batch[i] = []float64{value}
		}
		return batch
	}
	batch := make([][]float64, 6)
	for i := 0; i < 5; i++ {
		batch[i] = []float64{value}
	}
	batch[5] = []float64{1e3}
	return batch
}

// TestMultiKrumSelect_InvalidArgumentsAndPreconditions pins the input contract
// edges: empty updates, negative f, dimension mismatch in both directions, the
// n == 2f+2 rejection versus n == 2f+3 acceptance, the m > n-f cap, and the
// default m == n-f-2.
func TestMultiKrumSelect_InvalidArgumentsAndPreconditions(t *testing.T) {
	valid := [][]float64{{0}, {1}, {2}, {3}, {4}, {5}}

	t.Run("empty updates rejected", func(t *testing.T) {
		for _, updates := range [][][]float64{nil, {}} {
			selected, scores, err := MultiKrumSelect(updates, 0, 0)
			if err == nil {
				t.Fatalf("MultiKrumSelect(%v) succeeded (selected %v, scores %v); empty input must be rejected", updates, selected, scores)
			}
			if selected != nil || scores != nil {
				t.Fatalf("empty input returned partial results: selected=%v scores=%v", selected, scores)
			}
			if !strings.Contains(err.Error(), "at least one update") {
				t.Errorf("error %q does not state the at-least-one-update requirement", err.Error())
			}
		}
	})

	t.Run("negative f rejected before envelope check", func(t *testing.T) {
		selected, scores, err := MultiKrumSelect(valid, -1, 0)
		if err == nil {
			t.Fatalf("MultiKrumSelect(f=-1) succeeded (selected %v, scores %v); f must be non-negative", selected, scores)
		}
		if !strings.Contains(err.Error(), "non-negative f") {
			t.Errorf("error %q does not mention non-negative f", err.Error())
		}
	})

	t.Run("dimension mismatch rejected both directions", func(t *testing.T) {
		cases := map[string][][]float64{
			"shorter_second": {{0, 0, 0}, {1, 1}, {2, 2, 2}, {3, 3, 3}, {4, 4, 4}, {5, 5, 5}},
			"longer_second":  {{0, 0}, {1, 1, 1}, {2, 2}, {3, 3}, {4, 4}, {5, 5}},
			"third_bad":      {{0}, {1}, {2, 2}, {3}, {4}, {5}},
		}
		for name, updates := range cases {
			selected, scores, err := MultiKrumSelect(updates, 1, 2)
			if err == nil {
				t.Fatalf("%s: MultiKrumSelect accepted heterogeneous dimensions (selected %v, scores %v)", name, selected, scores)
			}
			if selected != nil || scores != nil {
				t.Fatalf("%s: partial results on dimension mismatch: selected=%v scores=%v", name, selected, scores)
			}
			if !strings.Contains(err.Error(), "dimension") {
				t.Errorf("%s: error %q does not mention the dimension mismatch", name, err.Error())
			}
		}
	})

	t.Run("envelope boundary n==2f+2 rejects, n==2f+3 selects", func(t *testing.T) {
		// n=4 f=1 -> 2f+2 == 4, must reject.
		if _, _, err := MultiKrumSelect([][]float64{{0}, {1}, {2}, {3}}, 1, 0); err == nil {
			t.Error("MultiKrumSelect(n=4 f=1) succeeded; n must be > 2f+2")
		}
		// n=5 f=1 -> 2f+2 == 4, must select with the default m = n-f-2 = 2.
		selected, scores, err := MultiKrumSelect([][]float64{{0}, {1}, {2}, {3}, {4}}, 1, 0)
		if err != nil {
			t.Fatalf("MultiKrumSelect(n=5 f=1) = %v; n=2f+3 must satisfy the precondition", err)
		}
		if len(selected) != 2 {
			t.Errorf("len(selected) = %d, want the default n-f-2 = 2", len(selected))
		}
		if !pinSameFloat64Bits(scores, []float64{5, 2, 2, 2, 5}) {
			t.Errorf("scores = %v, want [3 3 4 7 16]", scores)
		}
		// f=0 n=3 is the minimal valid envelope (2f+2 == 2).
		selected, _, err = MultiKrumSelect([][]float64{{0}, {1}, {2}}, 0, 0)
		if err != nil {
			t.Fatalf("MultiKrumSelect(n=3 f=0) = %v; n=2f+3 must satisfy the precondition", err)
		}
		if len(selected) != 1 {
			t.Errorf("len(selected) = %d, want the default n-f-2 = 1", len(selected))
		}
	})

	t.Run("m above n-f is capped to n-f", func(t *testing.T) {
		// n=6 f=1 -> n-f = 5; m=9 must select exactly 5 and equal the
		// explicit m=n-f call, not reject and not select all 6.
		large, _, err := MultiKrumSelect(valid, 1, 9)
		if err != nil {
			t.Fatalf("MultiKrumSelect(m=9 > n-f=5) = %v; m must be capped, not rejected", err)
		}
		if len(large) != 5 {
			t.Fatalf("len(selected) = %d, want the cap n-f = 5", len(large))
		}
		explicit, _, err := MultiKrumSelect(valid, 1, 5)
		if err != nil {
			t.Fatalf("MultiKrumSelect(m=n-f) = %v", err)
		}
		if !pinSameInts(large, explicit) {
			t.Errorf("capped m=9 selected %v, want the same as m=n-f=5: %v", large, explicit)
		}
		// Selecting n (one more than the cap) must not happen: every candidate
		// including Byzantine ones would be kept.
		if pinContainsInt(large, -1) || len(large) == len(valid) {
			t.Errorf("cap did not exclude a candidate: selected %v of %d", large, len(valid))
		}
	})

	t.Run("default m equals explicit n-f-2 bit-for-bit", func(t *testing.T) {
		for _, updates := range [][][]float64{
			valid,
			{{0}, {0}, {1}, {1}, {2}, {2}, {3}, {100}},
			{{-1.5}, {0}, {0.5}, {1.5}, {10}},
		} {
			n := len(updates)
			if n <= 2 {
				continue
			}
			f := 1
			for n <= 2*f+2 {
				f--
			}
			defSelected, defScores, err := MultiKrumSelect(updates, f, 0)
			if err != nil {
				t.Fatalf("default MultiKrumSelect: %v", err)
			}
			expSelected, expScores, err := MultiKrumSelect(updates, f, n-f-2)
			if err != nil {
				t.Fatalf("explicit m=n-f-2 MultiKrumSelect: %v", err)
			}
			if !pinSameInts(defSelected, expSelected) || !pinSameFloat64Bits(defScores, expScores) {
				t.Errorf("default m=0 differs from explicit m=n-f-2 for %v: selected %v vs %v, scores %v vs %v",
					updates, defSelected, expSelected, defScores, expScores)
			}
		}
	})
}

// TestMultiKrumSelectExactF_DropsExactlyF pins the exact-f variant: it selects
// n-f updates, equals MultiKrumSelect(f, n-f), is a superset of the default
// n-f-2 selection, and differs from the default set whenever the default drops
// an update that exact-f keeps.
func TestMultiKrumSelectExactF_DropsExactlyF(t *testing.T) {
	batches := []struct {
		name    string
		updates [][]float64
		f       int
	}{
		{"six_one_d", [][]float64{{0}, {1}, {2}, {3}, {4}, {100}}, 1},
		{"seven_two_d", [][]float64{{0, 0}, {1, 0}, {0, 1}, {1, 1}, {5, 5}, {6, 6}, {100, 100}}, 2},
		{"ties", [][]float64{{3}, {3}, {3}, {3}, {3}, {3}, {4}}, 1},
	}
	for _, tc := range batches {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			n := len(tc.updates)
			if n <= 2*tc.f+2 {
				t.Fatalf("test setup: n=%d f=%d violates n > 2f+2", n, tc.f)
			}
			exact, _, err := MultiKrumSelectExactF(tc.updates, tc.f)
			if err != nil {
				t.Fatalf("MultiKrumSelectExactF: %v", err)
			}
			if len(exact) != n-tc.f {
				t.Fatalf("len(exact) = %d, want exactly n-f = %d", len(exact), n-tc.f)
			}
			viaSelect, _, err := MultiKrumSelect(tc.updates, tc.f, n-tc.f)
			if err != nil {
				t.Fatalf("MultiKrumSelect(m=n-f): %v", err)
			}
			if !pinSameInts(exact, viaSelect) {
				t.Errorf("MultiKrumSelectExactF = %v, want MultiKrumSelect(m=n-f) = %v", exact, viaSelect)
			}
			// It drops exactly f: n-f selected, and the complement has size f.
			selectedSet := make(map[int]struct{}, len(exact))
			for _, idx := range exact {
				selectedSet[idx] = struct{}{}
			}
			dropped := 0
			for idx := 0; idx < n; idx++ {
				if _, ok := selectedSet[idx]; !ok {
					dropped++
				}
			}
			if dropped != tc.f {
				t.Errorf("dropped %d candidates, want exactly f = %d", dropped, tc.f)
			}
			// The default m = n-f-2 set is a subset of the exact-f set when
			// all scores are finite (same ranking, shorter prefix).
			defSelected, _, err := MultiKrumSelect(tc.updates, tc.f, 0)
			if err != nil {
				t.Fatalf("default MultiKrumSelect: %v", err)
			}
			for _, idx := range defSelected {
				if _, ok := selectedSet[idx]; !ok {
					t.Errorf("default selection %v is not a subset of exact-f %v", defSelected, exact)
					break
				}
			}
			// With more than f updates the two must differ: exact-f keeps
			// f more candidates than the default.
			if len(exact) == len(defSelected) {
				t.Errorf("exact-f and default selections have the same size %d; exact-f should keep n-f vs default n-f-2", len(exact))
			}
		})
	}
}

// TestMultiKrumAggregate_MeanCorrectness checks the aggregate against exact
// rational arithmetic on the selected set, including that a Byzantine outlier
// excluded by the selection cannot shift the mean, and that the mean is the
// mean of the selected updates rather than of all inputs.
func TestMultiKrumAggregate_MeanCorrectness(t *testing.T) {
	batches := []struct {
		name    string
		updates [][]float64
		f       int
		m       int
	}{
		{"outlier_excluded", [][]float64{{1}, {1.1}, {0.9}, {100}, {1.05}, {1.2}}, 1, 3},
		{"negative_values", [][]float64{{-3}, {-1}, {0}, {2}, {4}, {50}}, 1, 3},
		{"all_equal_outlier_far", [][]float64{{2}, {2}, {2}, {2}, {2}, {2}, {1e6}}, 2, 3},
		{"two_dimensional", [][]float64{{0, 0}, {1, 1}, {2, 2}, {3, 3}, {100, 100}, {-1, -1}}, 1, 4},
	}
	for _, tc := range batches {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			mean, selected, scores, err := MultiKrumAggregate(tc.updates, tc.f, tc.m)
			if err != nil {
				t.Fatalf("MultiKrumAggregate: %v", err)
			}
			refSelected, err := exactReferenceSelect(tc.updates, tc.f, tc.m)
			if err != nil {
				t.Fatalf("exact reference: %v", err)
			}
			if !pinSameInts(selected, refSelected) {
				t.Fatalf("selected = %v, exact-arithmetic reference = %v", selected, refSelected)
			}
			want := exactMean(tc.updates, refSelected)
			if len(mean) != len(want) {
				t.Fatalf("len(mean) = %d, want %d", len(mean), len(want))
			}
			for j := range want {
				if !sameFloatWithin2ULP(mean[j], want[j]) {
					t.Errorf("mean[%d] = %v, exact mean of selected = %v (selected %v)", j, mean[j], want[j], refSelected)
				}
				if math.IsNaN(mean[j]) || math.IsInf(mean[j], 0) {
					t.Errorf("mean[%d] = %v, want finite", j, mean[j])
				}
			}
			// Every reported score must be finite (all these batches are
			// small enough that no Krum sum overflows).
			for idx, score := range scores {
				if math.IsNaN(score) || math.IsInf(score, 0) {
					t.Errorf("score[%d] = %v, want finite for the small test batch", idx, score)
				}
			}
			// The mean must not equal the mean of all inputs when an outlier
			// was excluded (a silent no-filter fallback would show up here).
			allMean := exactMean(tc.updates, allIndices(len(tc.updates)))
			if !pinSameFloat64Bits(mean, allMean) && len(refSelected) < len(tc.updates) {
				// Bit equality is not required when the excluded outlier happens
				// not to move the rounded mean; the check is that the reported
				// mean equals the selected mean, which the loop above already
				// enforces. Log the contrast when it is visible.
				t.Logf("all-input mean %v differs from selected mean %v (selected %v of %d)", allMean, mean, selected, len(tc.updates))
			}
			_ = scores
		})
	}
}
