// Copyright 2026 Sovereign-Mohawk Core Team
// Licensed under the Apache License, Version 2.0
//
// Differential test for the federation committee aggregation path isolated by
// proofs/Refinement/FederationCommitteeAggregation.lean
// (namespace Refinement.FederationCommitteeAggregation).
//
// Path: RPCHandler.aggregateCommittee (DeriveByzantineF + inner n > 2f+2 guard)
//   → RPCHandler.multiKrumAggregateF → internal.MultiKrumAggregate(updates, f, 0)
//   → internal.MultiKrumSelect(updates, f, 0) + mean.
//
// The Lean file proves the exact-real structural refinement: the composite path
// aggregates with exactly the configured f iff n > 2f+2 and rejects otherwise
// (cA_reject_iff, cA_aggregate_eq_configured), the published selection is the
// first n-f-2 entries of the committee's (score, index) ranking with distinct
// members (cASelected_length, cASelected_nodup), and the published aggregate is
// the elementwise mean of the selection, equal to sum × 1/m
// (cAAggregate_eq_mean, cAAggregate_eq_sum_div, cAAggregate_perm).
//
// This test is the falsifiable *float* counterpart: fixed dyadic vectors, an
// exact big.Rat reference for the Krum scores, the selection and the mean, and
// a bit-exact or tolerance comparison of the Go aggregate. It pins the
// correspondence empirically for these vectors and pins the rejection /
// fail-closed paths. It does NOT prove any IEEE-754 fact; overflow to +Inf,
// the scaled recomputation in internal/multikrum.go, and the errScoreOverflow
// rejection are intentionally not covered (see the Lean non-claims).

package federation

import (
	"fmt"
	"math"
	"math/big"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal"
)

// diffGradMsg builds a gradient message without touching the signing/identity
// plumbing (aggregateCommittee does not verify signatures; committeeGradients
// does, and is a different step).
func diffGradMsg(id string, data []float64) *GradientMessage {
	g := &GradientMessage{
		GradientID:       "grad-" + id,
		SourceNodeID:     id,
		AggregationRound: 1,
		DimensionCount:   len(data),
		GradientData:     data,
	}
	for _, v := range data {
		g.Norm += v * v
	}
	return g
}

// fixedVectors returns n deterministic dyadic vectors of dimension dim: every
// component is a multiple of 1/8, so all pairwise squared distances and every
// partial sum in the accumulation are exact in float64 for the small counts
// used here (the test asserts this explicitly rather than assuming it).
func fixedVectors(n, dim int) [][]float64 {
	out := make([][]float64, n)
	for i := 0; i < n; i++ {
		v := make([]float64, dim)
		for c := 0; c < dim; c++ {
			v[c] = float64(((i*7+c*3)%17 - 8)) / 8
		}
		out[i] = v
	}
	return out
}

// withOutliers replaces the given indices with far-away dyadic vectors so the
// case exercises Byzantine exclusion (the exact reference decides whether they
// are in fact excluded; the test asserts it for the declared byz indices).
func withOutliers(base [][]float64, byz map[int]float64) [][]float64 {
	out := make([][]float64, len(base))
	for i := range base {
		out[i] = append([]float64(nil), base[i]...)
		if scale, ok := byz[i]; ok {
			for c := range out[i] {
				out[i][c] = scale
			}
		}
	}
	return out
}

// exactRatSquaredL2 returns the exact squared L2 distance between two vectors
// (each float64 is converted to its exact rational before subtracting).
func exactRatSquaredL2(a, b []float64) *big.Rat {
	sum := new(big.Rat)
	for i := range a {
		ra := new(big.Rat).SetFloat64(a[i])
		rb := new(big.Rat).SetFloat64(b[i])
		d := new(big.Rat).Sub(ra, rb)
		sum.Add(sum, new(big.Rat).Mul(d, d))
	}
	return sum
}

// exactKrumScores computes the exact Multi-Krum scores: for each candidate, the
// sum of the k = n-f-2 smallest exact pairwise squared distances.
func exactKrumScores(updates [][]float64, k int) ([]*big.Rat, error) {
	n := len(updates)
	if n == 0 {
		return nil, fmt.Errorf("exact: empty update set")
	}
	scores := make([]*big.Rat, n)
	for i := 0; i < n; i++ {
		dists := make([]*big.Rat, 0, n-1)
		for j := 0; j < n; j++ {
			if j == i {
				continue
			}
			dists = append(dists, exactRatSquaredL2(updates[i], updates[j]))
		}
		sort.Slice(dists, func(a, b int) bool { return dists[a].Cmp(dists[b]) < 0 })
		if k > len(dists) {
			return nil, fmt.Errorf("exact: k=%d exceeds n-1=%d", k, len(dists))
		}
		s := new(big.Rat)
		for t := 0; t < k; t++ {
			s.Add(s, dists[t])
		}
		scores[i] = s
	}
	return scores, nil
}

// exactCommitteeSelection returns the exact selection: the m = n-f-2 candidates
// with the smallest (score, index) pairs, i.e. Go's score-then-index tie-break,
// together with the exact scores.
func exactCommitteeSelection(updates [][]float64, f int) ([]int, []*big.Rat, error) {
	n := len(updates)
	if n <= 2*f+2 {
		return nil, nil, fmt.Errorf("exact: guard n > 2f+2 violated (n=%d f=%d)", n, f)
	}
	m := n - f - 2
	scores, err := exactKrumScores(updates, m)
	if err != nil {
		return nil, nil, err
	}
	order := make([]int, n)
	for i := range order {
		order[i] = i
	}
	sort.Slice(order, func(a, b int) bool {
		if c := scores[order[a]].Cmp(scores[order[b]]); c != 0 {
			return c < 0
		}
		return order[a] < order[b]
	})
	sel := append([]int(nil), order[:m]...)
	return sel, scores, nil
}

// exactCommitteeMean returns the exact elementwise mean of the selected updates.
func exactCommitteeMean(updates [][]float64, sel []int) []*big.Rat {
	dim := len(updates[0])
	mean := make([]*big.Rat, dim)
	for c := range mean {
		mean[c] = new(big.Rat)
	}
	for _, idx := range sel {
		for c := 0; c < dim; c++ {
			mean[c].Add(mean[c], new(big.Rat).SetFloat64(updates[idx][c]))
		}
	}
	denom := new(big.Rat).SetInt64(int64(len(sel)))
	for c := range mean {
		mean[c].Quo(mean[c], denom)
	}
	return mean
}

// ratToFloatExact converts a rational to float64, reporting whether the value is
// exactly representable (no rounding).
func ratToFloatExact(r *big.Rat) (float64, bool) {
	hi := new(big.Float).SetPrec(200).SetRat(r)
	f, _ := hi.Float64()
	if math.IsInf(f, 0) || math.IsNaN(f) {
		return 0, false
	}
	back := new(big.Rat).SetFloat64(f)
	if back == nil || back.Cmp(r) != 0 {
		return 0, false
	}
	return f, true
}

// float64KrumScores mirrors internal.MultiKrumSelect's score computation
// (pairwise squared L2 in float64, the k smallest summed per candidate). It
// states the test's exactness precondition: on the fixed dyadic vectors below,
// every partial sum is exact, so each float64 score equals the exact rational
// score converted to float64.
func float64KrumScores(updates [][]float64, k int) ([]float64, error) {
	n := len(updates)
	if k > n-1 {
		return nil, fmt.Errorf("float64KrumScores: k=%d exceeds n-1=%d", k, n-1)
	}
	scores := make([]float64, n)
	for i := 0; i < n; i++ {
		row := make([]float64, 0, n-1)
		for j := 0; j < n; j++ {
			if j == i {
				continue
			}
			row = append(row, squaredL2Float64(updates[i], updates[j]))
		}
		sort.Float64s(row)
		var sum float64
		for t := 0; t < k; t++ {
			sum += row[t]
		}
		scores[i] = sum
	}
	return scores, nil
}

// squaredL2Float64 is the plain float64 squared L2 distance (the same arithmetic
// as internal.squaredL2; the unrolled grouping is equivalent whenever the
// partial sums are exact, which the test asserts).
func squaredL2Float64(a, b []float64) float64 {
	sum := 0.0
	for i := range a {
		d := a[i] - b[i]
		sum += d * d
	}
	return sum
}

func containsInt(xs []int, v int) bool {
	for _, x := range xs {
		if x == v {
			return true
		}
	}
	return false
}

// TestCommitteeAggregationDifferentialFixedVectors pins, on fixed dyadic vectors,
// the Lean refinement's three claims against the Go implementation: (1) the
// selection is the exact-rational (score, index) top-m; (2) the published
// aggregate is the exact mean of that selection (bit-exact where representable,
// otherwise within a few ulps); (3) Byzantine members declared as outliers are
// excluded.
func TestCommitteeAggregationDifferentialFixedVectors(t *testing.T) {
	cases := []struct {
		name     string
		n, f     int
		updates  [][]float64
		bitExact bool  // exact mean representable and all partial sums exact
		byz      []int // indices the exact reference must exclude
	}{
		{
			name:     "n8_f2_m4_dyadic_bitexact",
			n:        8,
			f:        2,
			updates:  withOutliers(fixedVectors(8, 3), map[int]float64{6: 64, 7: -64}),
			bitExact: true,
			byz:      []int{6, 7},
		},
		{
			name:    "n8_f1_m5_dyadic_general",
			n:       8,
			f:       1,
			updates: withOutliers(fixedVectors(8, 3), map[int]float64{7: 64}),
			byz:     []int{7},
		},
		{
			name:     "n16_f2_m12_dyadic_general",
			n:        16,
			f:        2,
			updates:  withOutliers(fixedVectors(16, 4), map[int]float64{15: -128}),
			bitExact: false,
			byz:      []int{15},
		},
		{
			name:     "n32_f14_m16_dyadic_bitexact",
			n:        32,
			f:        14,
			updates:  fixedVectors(32, 2),
			bitExact: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if len(tc.updates) != tc.n {
				t.Fatalf("case %s: %d updates, want %d", tc.name, len(tc.updates), tc.n)
			}
			// The production configuration must derive exactly f with no
			// adjustment, so the case exercises the aggregate (not reject) branch.
			frac := float64(tc.f) / float64(tc.n)
			config := TierConfig{
				TierID:                 "diff-" + tc.name,
				MinQuorumSize:          1,
				ByzantineToleranceFrac: frac,
			}
			handler, err := NewRPCHandler(config, ":0")
			if err != nil {
				t.Fatalf("NewRPCHandler: %v", err)
			}
			der := internal.DeriveByzantineF(tc.n, frac)
			if der.ConfiguredF != tc.f || der.F != tc.f || der.Adjusted {
				t.Fatalf("case %s: DeriveByzantineF = %+v, want configured=F=%d adjusted=false", tc.name, der, tc.f)
			}

			msgs := make([]*GradientMessage, tc.n)
			for i := range tc.updates {
				msgs[i] = diffGradMsg(fmt.Sprintf("node-%02d", i), tc.updates[i])
			}
			got, method, localF, err := handler.aggregateCommittee(msgs)
			if err != nil {
				t.Fatalf("case %s: aggregateCommittee rejected a satisfiable configuration: %v", tc.name, err)
			}
			if method != "multi-krum" {
				t.Fatalf("case %s: method = %q, want multi-krum", tc.name, method)
			}
			if localF != tc.f {
				t.Fatalf("case %s: localF = %d, want %d", tc.name, localF, tc.f)
			}
			if got == nil || len(got.GradientData) != len(tc.updates[0]) {
				t.Fatalf("case %s: unexpected aggregate %v", tc.name, got)
			}

			// Exact reference: selection, scores, mean.
			wantSel, wantScores, err := exactCommitteeSelection(tc.updates, tc.f)
			if err != nil {
				t.Fatalf("case %s: exact reference: %v", tc.name, err)
			}
			wantMean := exactCommitteeMean(tc.updates, wantSel)

			// Non-vacuity: with declared Byzantine outliers, the filtered mean
			// must differ from the plain mean of all updates, otherwise the
			// aggregate comparison would not discriminate filtering at all.
			if len(tc.byz) > 0 {
				all := make([]int, tc.n)
				for i := range all {
					all[i] = i
				}
				fullMean := exactCommitteeMean(tc.updates, all)
				differs := false
				for c := range wantMean {
					if fullMean[c].Cmp(wantMean[c]) != 0 {
						differs = true
						break
					}
				}
				if !differs {
					t.Fatalf("case %s: filtered and full means coincide; the aggregate comparison would not discriminate filtering", tc.name)
				}
			}

			// (1) Selection: Go's pure core equals the exact-rational top-m.
			goMean, goSel, goScores, err := internal.MultiKrumAggregate(tc.updates, tc.f, 0)
			if err != nil {
				t.Fatalf("case %s: MultiKrumAggregate: %v", tc.name, err)
			}
			if !reflect.DeepEqual(goSel, wantSel) {
				t.Fatalf("case %s: selection mismatch\n go  = %v\n exact = %v", tc.name, goSel, wantSel)
			}
			if len(goSel) != tc.n-tc.f-2 {
				t.Fatalf("case %s: selection size %d, want n-f-2 = %d", tc.name, len(goSel), tc.n-tc.f-2)
			}
			if tc.f > 0 && len(goSel) == tc.n {
				t.Fatalf("case %s: filtering disabled (selected all %d)", tc.name, tc.n)
			}
			for _, b := range tc.byz {
				if containsInt(goSel, b) {
					t.Fatalf("case %s: Byzantine node %d was selected (goSel=%v)", tc.name, b, goSel)
				}
			}

			// Exactness precondition: the induced (score, index) order must agree in
			// float64 and in exact arithmetic, so the selection comparison is
			// exact-vs-exact on these vectors (not a coincidence of rounding).
			// Per-score bit equality is asserted when the exact score is
			// float64-representable; very large scores may exceed 53 bits and
			// are covered by the order equality instead.
			floatScores, err := float64KrumScores(tc.updates, tc.n-tc.f-2)
			if err != nil {
				t.Fatalf("case %s: %v", tc.name, err)
			}
			orderByScores := func(scores []float64) []int {
				order := make([]int, len(scores))
				for i := range order {
					order[i] = i
				}
				sort.Slice(order, func(a, b int) bool {
					if scores[order[a]] != scores[order[b]] {
						return scores[order[a]] < scores[order[b]]
					}
					return order[a] < order[b]
				})
				return order
			}
			exactOrder := make([]int, len(wantScores))
			for i := range exactOrder {
				exactOrder[i] = i
			}
			sort.Slice(exactOrder, func(a, b int) bool {
				if c := wantScores[exactOrder[a]].Cmp(wantScores[exactOrder[b]]); c != 0 {
					return c < 0
				}
				return exactOrder[a] < exactOrder[b]
			})
			if got, want := orderByScores(goScores), exactOrder; !reflect.DeepEqual(got, want) {
				t.Fatalf("case %s: float64 score order %v != exact score order %v", tc.name, got, want)
			}
			for i := range goScores {
				want, ok := ratToFloatExact(wantScores[i])
				if !ok {
					t.Logf("case %s: exact score %d not float64-representable; order equality still pins the selection", tc.name, i)
					continue
				}
				if math.Float64bits(goScores[i]) != math.Float64bits(want) {
					t.Fatalf("case %s: score %d: go=%v exact=%v (float64 rounding changed the order)",
						tc.name, i, goScores[i], want)
				}
				if math.Float64bits(floatScores[i]) != math.Float64bits(goScores[i]) {
					t.Fatalf("case %s: score %d: mirrored float64 score=%v, go=%v",
						tc.name, i, floatScores[i], goScores[i])
				}
			}

			// (2) Aggregate: the handler's mean equals the pure core's mean and
			// the exact mean of the selection.
			if !reflect.DeepEqual(got.GradientData, goMean) {
				t.Fatalf("case %s: handler aggregate %v != MultiKrumAggregate mean %v",
					tc.name, got.GradientData, goMean)
			}
			for c := range wantMean {
				want, ok := ratToFloatExact(wantMean[c])
				if tc.bitExact {
					if !ok {
						t.Fatalf("case %s: exact mean component %d not float64-representable", tc.name, c)
					}
					if math.Float64bits(got.GradientData[c]) != math.Float64bits(want) {
						t.Fatalf("case %s: mean component %d not bit-exact: go=%v want=%v",
							tc.name, c, got.GradientData[c], want)
					}
				} else {
					// Not exactly representable (e.g. m not a power of two):
					// compare against the correctly rounded exact mean.
					wantRounded, _ := new(big.Float).SetPrec(200).SetRat(wantMean[c]).Float64()
					if math.Abs(float64(got.GradientData[c])-wantRounded) > 1e-12*math.Max(1, math.Abs(wantRounded)) {
						t.Fatalf("case %s: mean component %d off by %v (go=%v exact rounded=%v)",
							tc.name, c, got.GradientData[c]-wantRounded, got.GradientData[c], wantRounded)
					}
				}
			}
		})
	}
}

// TestCommitteeAggregationRejectsUnsatisfiableGuard pins cA_reject_iff on the
// two rejection routes: the decrement loop lowering a satisfiable-but-unsatisfiable
// configured tolerance (the weaker f is reported but never used), and the
// zero-tolerance edge where the decrement does not adjust but the inner
// precondition still rejects.
func TestCommitteeAggregationRejectsUnsatisfiableGuard(t *testing.T) {
	t.Run("configured_tolerance_adjusts_and_rejects", func(t *testing.T) {
		// n=12, tolerance 0.5 → configured f=6; 12 <= 2*6+2=14, so the loop
		// decrements 6 → 4 and reports Adjusted. The round must be rejected:
		// it must not aggregate with the weaker f=4.
		config := TierConfig{TierID: "reject-adjust", MinQuorumSize: 1, ByzantineToleranceFrac: 0.5}
		handler, err := NewRPCHandler(config, ":0")
		if err != nil {
			t.Fatalf("NewRPCHandler: %v", err)
		}
		der := internal.DeriveByzantineF(12, config.ByzantineToleranceFrac)
		if der.ConfiguredF != 6 || der.F != 4 || !der.Adjusted {
			t.Fatalf("DeriveByzantineF = %+v, want configured=6 F=4 adjusted=true", der)
		}
		msgs := make([]*GradientMessage, 12)
		for i := 0; i < 12; i++ {
			msgs[i] = diffGradMsg(fmt.Sprintf("n%d", i), []float64{float64(i), 1})
		}
		got, method, localF, err := handler.aggregateCommittee(msgs)
		if err == nil {
			t.Fatalf("expected rejection for unsatisfiable guard, got mean=%v method=%s", got, method)
		}
		if method != "rejected" {
			t.Fatalf("method = %q, want rejected", method)
		}
		if got != nil {
			t.Fatalf("aggregate published on rejection: %v", got)
		}
		if localF != 4 {
			t.Fatalf("reported local f = %d, want the decremented 4 (reported only, never used)", localF)
		}
		if !strings.Contains(err.Error(), "configured f=6") {
			t.Fatalf("error = %v, want it to name the configured f=6", err)
		}
	})

	t.Run("zero_tolerance_edge_inner_guard_rejects", func(t *testing.T) {
		// n=2, f=0: the decrement loop leaves f unchanged (0 == 0), so only the
		// inner n > 2f+2 precondition rejects. This is the f=0 edge of
		// cA_reject_iff.
		config := TierConfig{TierID: "reject-f0", MinQuorumSize: 1, ByzantineToleranceFrac: 0}
		handler, err := NewRPCHandler(config, ":0")
		if err != nil {
			t.Fatalf("NewRPCHandler: %v", err)
		}
		der := internal.DeriveByzantineF(2, 0)
		if der.ConfiguredF != 0 || der.F != 0 || der.Adjusted {
			t.Fatalf("DeriveByzantineF(2, 0) = %+v, want configured=F=0 adjusted=false", der)
		}
		msgs := make([]*GradientMessage, 2)
		for i := 0; i < 2; i++ {
			msgs[i] = diffGradMsg(fmt.Sprintf("n%d", i), []float64{float64(i), 1})
		}
		got, method, localF, err := handler.aggregateCommittee(msgs)
		if err == nil {
			t.Fatalf("expected rejection for n=2 f=0, got mean=%v method=%s", got, method)
		}
		if method != "rejected" || got != nil {
			t.Fatalf("method=%s mean=%v, want rejected/nil", method, got)
		}
		if localF != 0 {
			t.Fatalf("reported local f = %d, want 0", localF)
		}
	})
}

// TestCommitteeAggregationRejectsNonFiniteAndBadRanks pins the fail-closed
// rejection paths the Lean model does not attempt to formalize: non-finite
// components and non-rectangular inputs are rejected rather than aggregated
// (and never silently replaced by a plain mean).
func TestCommitteeAggregationRejectsNonFiniteAndBadRanks(t *testing.T) {
	newHandler := func(t *testing.T, frac float64) *RPCHandler {
		t.Helper()
		h, err := NewRPCHandler(TierConfig{TierID: "reject-bad", MinQuorumSize: 1, ByzantineToleranceFrac: frac}, ":0")
		if err != nil {
			t.Fatalf("NewRPCHandler: %v", err)
		}
		return h
	}
	messages := func(n int, mutate func([]float64)) []*GradientMessage {
		msgs := make([]*GradientMessage, n)
		for i := 0; i < n; i++ {
			v := []float64{float64(i), float64(i) + 1}
			mutate(v)
			msgs[i] = diffGradMsg(fmt.Sprintf("n%d", i), v)
		}
		return msgs
	}

	t.Run("non_finite_gradient_rejected", func(t *testing.T) {
		h := newHandler(t, 0.125) // n=8 → f=1
		msgs := messages(8, func(v []float64) { v[1] = math.NaN() })
		got, method, localF, err := h.aggregateCommittee(msgs)
		if err == nil {
			t.Fatalf("expected rejection for NaN input, got mean=%v method=%s", got, method)
		}
		if method != "rejected" || got != nil {
			t.Fatalf("method=%s mean=%v, want rejected/nil", method, got)
		}
		if localF != 1 {
			t.Fatalf("reported local f = %d, want 1", localF)
		}
	})

	t.Run("rectangularity_violation_rejected", func(t *testing.T) {
		h := newHandler(t, 0.125) // n=8 → f=1
		msgs := messages(8, func(v []float64) {})
		msgs[4].GradientData = []float64{1, 2, 3} // dimension 3, others dimension 2
		got, method, _, err := h.aggregateCommittee(msgs)
		if err == nil {
			t.Fatalf("expected rejection for ragged inputs, got mean=%v method=%s", got, method)
		}
		if method != "rejected" || got != nil {
			t.Fatalf("method=%s mean=%v, want rejected/nil", method, got)
		}
	})
}
