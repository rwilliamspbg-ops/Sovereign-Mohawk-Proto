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

package internal

import (
	"math"
	"math/rand"
	"reflect"
	"strings"
	"testing"
)

// vec builds a dimension-d vector with a constant value plus a small
// per-index spread, so updates are not bit-identical (which would make Krum's
// tie-breaking trivially "everything is equal").
func vec(dim, value int) []float64 {
	out := make([]float64, dim)
	for i := range out {
		out[i] = float64(value) + float64(i%3)*0.001
	}
	return out
}

func closeTo(a, b []float64, tol float64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if math.Abs(a[i]-b[i]) > tol {
			return false
		}
	}
	return true
}

func wantErr(t *testing.T, err error, substr string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error containing %q, got nil", substr)
	}
	if !strings.Contains(err.Error(), substr) {
		t.Fatalf("got %q, want it to contain %q", err, substr)
	}
}

func TestHierarchicalKrumPreconditions(t *testing.T) {
	updates := make([][]float64, 20)
	for i := range updates {
		updates[i] = vec(4, i)
	}
	tests := []struct {
		name    string
		opts    HierarchicalKrumOptions
		wantErr string
	}{
		{
			name:    "tier too small for f_group",
			opts:    HierarchicalKrumOptions{GroupSize: 5, FGroup: 2, FRoot: 0, Partition: HierarchicalPartitionRoundRobin},
			wantErr: "tier 0 has n=5",
		},
		{
			name:    "root too small for f_root",
			opts:    HierarchicalKrumOptions{GroupSize: 5, FGroup: 1, FRoot: 1, Partition: HierarchicalPartitionRoundRobin},
			wantErr: "root has 4 tier results",
		},
		{
			name:    "unknown partition",
			opts:    HierarchicalKrumOptions{GroupSize: 5, FGroup: 1, FRoot: 0, Partition: "interleaved"},
			wantErr: "unknown partition",
		},
		{
			name:    "group size below 2",
			opts:    HierarchicalKrumOptions{GroupSize: 1, FGroup: 0, FRoot: 0, Partition: HierarchicalPartitionRoundRobin},
			wantErr: "group size must be >= 2",
		},
		{
			name:    "empty batch",
			opts:    HierarchicalKrumOptions{GroupSize: 5, FGroup: 1, FRoot: 0, Partition: HierarchicalPartitionRoundRobin},
			wantErr: "empty update batch",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			in := updates
			if tc.name == "empty batch" {
				in = nil
			}
			_, err := HierarchicalKrumAggregate(in, tc.opts)
			wantErr(t, err, tc.wantErr)
		})
	}
}

func TestHierarchicalKrumPlanModes(t *testing.T) {
	n, groupSize := 20, 5

	contig, err := PlanHierarchicalGroups(n, groupSize, HierarchicalPartitionContiguous, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(contig.GroupSizes, []int{5, 5, 5, 5}) {
		t.Fatalf("contiguous sizes = %v, want [5 5 5 5]", contig.GroupSizes)
	}
	for i := 0; i < n; i++ {
		if want := i / groupSize; contig.Assignment[i] != want {
			t.Fatalf("contiguous assignment[%d] = %d, want %d", i, contig.Assignment[i], want)
		}
	}

	rr, err := PlanHierarchicalGroups(n, groupSize, HierarchicalPartitionRoundRobin, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(rr.GroupSizes, []int{5, 5, 5, 5}) {
		t.Fatalf("round_robin sizes = %v, want [5 5 5 5]", rr.GroupSizes)
	}
	// A contiguous block of Byzantine clients (indices 14..19) must be spread
	// over tiers, not concentrated: with 4 tiers and 6 Byzantine, every tier
	// gets at least one.
	byzInTier := make([]int, rr.NumGroups)
	for i := 14; i < 20; i++ {
		byzInTier[rr.Assignment[i]]++
	}
	for tier, count := range byzInTier {
		if count == 0 {
			t.Errorf("round_robin left tier %d with no Byzantine from a contiguous block", tier)
		}
	}

	shuffledA, err := PlanHierarchicalGroups(n, groupSize, HierarchicalPartitionShuffled, 7)
	if err != nil {
		t.Fatal(err)
	}
	shuffledB, err := PlanHierarchicalGroups(n, groupSize, HierarchicalPartitionShuffled, 7)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(shuffledA.Assignment, shuffledB.Assignment) {
		t.Fatal("shuffled partition is not deterministic for a fixed seed")
	}
	shuffledC, err := PlanHierarchicalGroups(n, groupSize, HierarchicalPartitionShuffled, 8)
	if err != nil {
		t.Fatal(err)
	}
	if reflect.DeepEqual(shuffledA.Assignment, shuffledC.Assignment) {
		t.Error("shuffled partition ignored the seed")
	}
}

func TestHierarchicalKrumCleanRecovers(t *testing.T) {
	// All clients honest and near-identical: any reasonable composition must
	// return that common point.
	common := []float64{1, -2, 0.5, 4}
	updates := make([][]float64, 20)
	for i := range updates {
		updates[i] = append([]float64(nil), common...)
		updates[i][0] += float64(i%5) * 1e-9
	}
	res, err := HierarchicalKrumAggregate(updates, HierarchicalKrumOptions{
		GroupSize: 5, FGroup: 1, FRoot: 0,
		Partition: HierarchicalPartitionRoundRobin,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.NumGroups != 4 || res.Levels != 2 {
		t.Fatalf("got %d groups / %d levels, want 4 / 2", res.NumGroups, res.Levels)
	}
	if !closeTo(res.Mean, common, 1e-6) {
		t.Fatalf("mean = %v, want ~%v", res.Mean, common)
	}
	// Every tier must have selected exactly mGroup = n-f-2 updates.
	for g, sel := range res.GroupSelected {
		if len(sel) != 2 {
			t.Errorf("tier %d selected %d, want 2", g, len(sel))
		}
	}
	if len(res.RootSelected) != 2 {
		t.Errorf("root selected %d, want 2", len(res.RootSelected))
	}
}

// TestHierarchicalKrumPerGroupBudgetBinding encodes the negative result
// empirically: a tier whose Byzantine count exceeds f_group is not guarded,
// and the composition inherits that corruption. Two of three tiers hold two
// Byzantine each under f_group=1 (with m_group = n-f, so only one Byzantine
// is dropped per tier); the root then keeps both corrupted tier means. With
// f_group=2 -- and flat Krum with f=2 on the same 21 updates -- both
// Byzantine per tier are excluded.
//
// This is the runtime analogue of the Lean counterexample's mechanism: the
// per-level budget, not the tree shape, is what bounds damage.
func TestHierarchicalKrumPerGroupBudgetBinding(t *testing.T) {
	clean := []float64{0, 0, 0}
	byz := []float64{1000, 0, 0} // far along axis 0

	clone := func(v []float64) []float64 { return append([]float64(nil), v...) }

	// Three tiers of 7: tiers 0 and 2 are 5 honest + 2 Byzantine, tier 1 is
	// all honest. Contiguous grouping keeps each tier intact.
	makeBatch := func() [][]float64 {
		batch := make([][]float64, 0, 21)
		tier := func(honest, byzCount int) [][]float64 {
			t := make([][]float64, 7)
			for i := 0; i < 7; i++ {
				if i < honest {
					t[i] = clone(clean)
				} else {
					t[i] = clone(byz)
				}
			}
			return t
		}
		batch = append(batch, tier(5, 2)...)
		batch = append(batch, tier(7, 0)...)
		batch = append(batch, tier(5, 2)...)
		return batch
	}

	// Strong: f_group=2, default m = 7-2-2 = 3 drops both Byzantine per
	// tier; the root (f_root=0, m_root=1) then picks a clean tier mean.
	resStrong, err := HierarchicalKrumAggregate(makeBatch(), HierarchicalKrumOptions{
		GroupSize: 7, FGroup: 2, FRoot: 0,
		Partition: HierarchicalPartitionContiguous,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !closeTo(resStrong.Mean, clean, 1e-9) {
		t.Fatalf("f_group=2 hierarchical mean = %v, want clean %v", resStrong.Mean, clean)
	}

	// Weak: f_group=1, m_group = n-f = 6 drops only one Byzantine per
	// corrupted tier; the root keeps both corrupted tier means (m_root=2),
	// so the final mean is contaminated.
	resWeak, err := HierarchicalKrumAggregate(makeBatch(), HierarchicalKrumOptions{
		GroupSize: 7, FGroup: 1, MGroup: 6, FRoot: 0, MRoot: 2,
		Partition: HierarchicalPartitionContiguous,
	})
	if err != nil {
		t.Fatal(err)
	}
	devWeak := math.Abs(resWeak.Mean[0] - clean[0])
	if devWeak < 100 {
		t.Fatalf("expected weak composition to retain Byzantine influence, got %v (dev %v)", resWeak.Mean, devWeak)
	}

	// Flat Krum with the correct f=2 on the same 21 updates excludes both
	// Byzantine per tier and recovers the clean point.
	flatMean, _, _, err := MultiKrumAggregate(makeBatch(), 2, 17)
	if err != nil {
		t.Fatal(err)
	}
	if !closeTo(flatMean, clean, 1e-9) {
		t.Fatalf("flat Krum f=2 mean = %v, want clean %v", flatMean, clean)
	}
	if math.Abs(resWeak.Mean[0]-flatMean[0]) < 100 {
		t.Fatalf("weak hierarchical mean %v indistinguishable from flat Krum %v", resWeak.Mean, flatMean)
	}
}

func TestHierarchicalKrumDeterministic(t *testing.T) {
	updates := make([][]float64, 20)
	rng := rand.New(rand.NewSource(1))
	for i := range updates {
		updates[i] = make([]float64, 6)
		for d := range updates[i] {
			updates[i][d] = rng.Float64()
		}
	}
	opts := HierarchicalKrumOptions{GroupSize: 5, FGroup: 1, FRoot: 0, Partition: HierarchicalPartitionShuffled, Seed: 3}
	a, err := HierarchicalKrumAggregate(updates, opts)
	if err != nil {
		t.Fatal(err)
	}
	b, err := HierarchicalKrumAggregate(updates, opts)
	if err != nil {
		t.Fatal(err)
	}
	if !closeTo(a.Mean, b.Mean, 0) {
		t.Fatal("hierarchical krum is not deterministic for identical inputs/options")
	}
	if !reflect.DeepEqual(a.GroupSelected, b.GroupSelected) {
		t.Fatal("hierarchical krum selections differ between identical runs")
	}
}
