// Copyright 2026 Sovereign-Mohawk Core Team
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package dpwire

import (
	"context"
	"errors"
	"math"
	"sort"
	"testing"

	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/dpmechanism"
)

// topKByNorm returns the indices of the k updates with the largest L2 norm.
// Ties break by ascending index, which makes the selected set deterministic.
// This is a data-dependent selector: the membership of the averaging set is
// a function of the update values.
func topKByNorm(vals [][]float64, k int) []int {
	idx := make([]int, len(vals))
	for i := range idx {
		idx[i] = i
	}
	norm := func(i int) float64 {
		sum := 0.0
		for _, v := range vals[i] {
			sum += v * v
		}
		return math.Sqrt(sum)
	}
	sort.SliceStable(idx, func(a, b int) bool {
		na, nb := norm(idx[a]), norm(idx[b])
		if na != nb {
			return na > nb
		}
		return idx[a] < idx[b]
	})
	if k > len(idx) {
		k = len(idx)
	}
	return idx[:k]
}

func meanOfSelected(vals [][]float64, selected []int) []float64 {
	out := make([]float64, len(vals[0]))
	for _, i := range selected {
		for j, v := range vals[i] {
			out[j] += v
		}
	}
	for j := range out {
		out[j] /= float64(len(selected))
	}
	return out
}

func diffNorm(a, b []float64) float64 {
	sum := 0.0
	for i := range a {
		d := a[i] - b[i]
		sum += d * d
	}
	return math.Sqrt(sum)
}

func sameInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	seen := make(map[int]struct{}, len(a))
	for _, v := range a {
		seen[v] = struct{}{}
	}
	for _, v := range b {
		if _, ok := seen[v]; !ok {
			return false
		}
	}
	return true
}

// TestTopKByNormInvalidatesFixedParticipationSensitivity is the executable
// form of the design follow-up: a data-dependent selector produces a
// different averaging set under a one-client replacement, so the
// fixed-participation bound 2C/n does not bound the selected mean, and the
// DP releaser must reject the configuration rather than silently claim it.
func TestTopKByNormInvalidatesFixedParticipationSensitivity(t *testing.T) {
	const (
		dimension = 1
		n         = 8
		k         = 2
		clipNorm  = 1.0
	)
	tiny := 0.01
	smaller := 0.001
	d := make([][]float64, n)
	dPrime := make([][]float64, n)
	for i := range d {
		d[i] = make([]float64, dimension)
		dPrime[i] = make([]float64, dimension)
	}
	// Two unit-norm outliers and six tiny updates.
	for i := range d {
		d[i][0] = tiny
		dPrime[i][0] = tiny
	}
	d[0][0] = 1
	d[1][0] = 1
	dPrime[0][0] = 1
	// Replace one outlier (index 1) with an update smaller than the tiny
	// updates. The top-2 selection must move from {0,1} to {0,2}.
	dPrime[1][0] = smaller

	selD := topKByNorm(d, k)
	selDPrime := topKByNorm(dPrime, k)
	if sameInts(selD, selDPrime) {
		t.Fatalf("selected sets did not change under a one-client replacement: %v vs %v", selD, selDPrime)
	}
	if selD[0] != 0 || selD[1] != 1 || selDPrime[0] != 0 || selDPrime[1] != 2 {
		t.Fatalf("unexpected selections: D=%v D'=%v, want {0,1} and {0,2}", selD, selDPrime)
	}

	meanD := meanOfSelected(d, selD)
	meanDPrime := meanOfSelected(dPrime, selDPrime)
	diff := diffNorm(meanD, meanDPrime)
	fixedBound := 2 * clipNorm / float64(n)
	if diff <= fixedBound {
		t.Fatalf("selected-mean difference %v does not exceed the fixed-participation bound %v; this is not a counterexample", diff, fixedBound)
	}
	if diff > 2*clipNorm {
		t.Fatalf("selected-mean difference %v exceeds the safe 2C wrapper bound %v", diff, 2*clipNorm)
	}
	t.Logf("selected means differ by %v, while the fixed-participation bound 2C/n = %v and the safe Multi-Krum wrapper 2C = %v",
		diff, fixedBound, 2*clipNorm)

	// The DP releaser must reject the data-dependent configuration. The
	// ledger must not consume a step.
	ledger, err := NewAccountantLedger(LedgerConfig{MaxEpsilon: 100, Delta: 1e-5})
	if err != nil {
		t.Fatalf("NewAccountantLedger: %v", err)
	}
	cfg := Config{
		Dimension:       dimension,
		ClipNorm:        clipNorm,
		Participation:   n,
		Adjacency:       dpmechanism.AdjacencyReplaceOne,
		NoiseMultiplier: 1,
		Selection:       SelectionMultiKrum,
	}
	_, err = AggregateDP(context.Background(), ledger, cfg, d)
	if !errors.Is(err, ErrDataDependentSelection) {
		t.Fatalf("AggregateDP with SelectionMultiKrum error = %v, want ErrDataDependentSelection", err)
	}
	if got := len(ledger.Records()); got != 0 {
		t.Fatalf("rejected Multi-Krum configuration consumed %d records, want 0", got)
	}
}
