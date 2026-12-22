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
	"fmt"
	"math/rand"
)

// Hierarchical Krum composition: run Multi-Krum per tier (group), then run
// Multi-Krum again over the tier results.
//
// Scope, stated plainly: this is a runtime heuristic, not a safety proof.
// docs/NEGATIVE_RESULT_HIERARCHICAL_KRUM.md records a machine-checked Lean
// counterexample (hierarchical_composition_counterexample) showing that the
// *credited-weight accounting* rule used by the proposed hierarchical guard
// does not compose: a child that passes its local majority check is credited
// its full leaf count, so its Byzantine leaves are laundered into "honest"
// weight at the parent. That theorem is about the accounting rule, and this
// file does not implement it. What this file implements is the simpler
// per-tier-then-root Krum composition: each tier runs the repository's real
// MultiKrumAggregate under its own Byzantine budget, and the root runs
// MultiKrumAggregate over the tier results. Whether that composition is
// accurate under a given attack is an empirical question -- see
// benchmarks/adaptive_noniid/hierarchical_vs_flat.py -- not something this
// file claims.
//
// Every level keeps the repository's Krum precondition n > 2f+2
// (see MultiKrumSelect). A level that cannot satisfy it is a hard error,
// never a silent reduction of f: silently lowering f would turn a
// misconfiguration into an unguarded aggregation.

// Partition modes for HierarchicalKrumOptions.Partition.
const (
	HierarchicalPartitionContiguous = "contiguous"
	HierarchicalPartitionRoundRobin = "round_robin"
	HierarchicalPartitionShuffled   = "shuffled"
)

// HierarchicalKrumOptions configures a two-level Multi-Krum aggregation.
//
// GroupSize is the per-tier (leaf) committee size. FGroup is the Byzantine
// budget assumed per tier; MGroup is the number of updates each tier selects
// root over the tier results; MRoot is the number of tier results the root
// selects (<= 0 defaults to nGroups-FRoot-2). Partition controls how the
// input indices are mapped to tiers: "contiguous" (consecutive blocks, the
// same order as hierarchicalAverage), "round_robin" (strided, spreads a
// contiguous block of Byzantine clients across tiers), or "shuffled" (seeded
// random order, then consecutive blocks). Empty Partition means "contiguous".
type HierarchicalKrumOptions struct {
	GroupSize int
	FGroup    int
	MGroup    int
	FRoot     int
	MRoot     int
	Partition string
	Seed      int64
}

// HierarchicalKrumResult is the realized composition, including the per-tier
// selections needed to audit which updates each level kept.
type HierarchicalKrumResult struct {
	Mean            []float64   `json:"mean"`
	GroupSizes      []int       `json:"group_sizes"`
	GroupMeans      [][]float64 `json:"group_means"`
	GroupSelected   [][]int     `json:"group_selected"`
	RootSelected    []int       `json:"root_selected"`
	GroupAssignment []int       `json:"group_assignment"` // input index -> tier
	NumGroups       int         `json:"num_groups"`
	Levels          int         `json:"levels"`
	Partition       string      `json:"partition"`
	FGroup          int         `json:"f_group"`
	FRoot           int         `json:"f_root"`
	MGroup          int         `json:"m_group"`
	MRoot           int         `json:"m_root"`
}

// MaxByzantineForKrum returns the largest f for which MultiKrumSelect can run
// on n updates: the largest f with n > 2f+2, i.e. floor((n-3)/2).
//
// This is deliberately NOT hva.MaximumByzantineNodes (the 5/9 profile guard).
// The 5/9 profile would allow f=2 for n=5, but MultiKrumSelect's precondition
// n > 2f+2 rejects that (5 > 6 is false), so using it here would produce
// configurations that fail at runtime. The two numbers answer different
// questions; see docs/NEGATIVE_RESULT_HIERARCHICAL_KRUM.md section 4.2.
func MaxByzantineForKrum(n int) int {
	if n < 3 {
		return 0
	}
	return (n - 3) / 2
}

// HierarchicalGroupPlan is the resolved partition of n input indices into
// tiers, before any selection happens.
type HierarchicalGroupPlan struct {
	GroupSizes   []int
	Assignment   []int // input index -> tier id
	NumGroups    int
	MinGroupSize int
	MaxGroupSize int
}

// PlanHierarchicalGroups resolves how n updates are split into tiers of at
// most groupSize. The number of tiers is ceil(n/groupSize). "round_robin"
// and "shuffled" produce balanced tiers; "contiguous" uses consecutive
// blocks, so the last tier can be smaller.
func PlanHierarchicalGroups(n, groupSize int, partition string, seed int64) (*HierarchicalGroupPlan, error) {
	if n <= 0 {
		return nil, fmt.Errorf("hierarchical krum: n must be positive")
	}
	if groupSize < 2 {
		return nil, fmt.Errorf("hierarchical krum: group size must be >= 2, got %d", groupSize)
	}
	switch partition {
	case "", HierarchicalPartitionContiguous, HierarchicalPartitionRoundRobin, HierarchicalPartitionShuffled:
	default:
		return nil, fmt.Errorf("hierarchical krum: unknown partition %q", partition)
	}
	if partition == "" {
		partition = HierarchicalPartitionContiguous
	}

	order := make([]int, n)
	for i := range order {
		order[i] = i
	}
	switch partition {
	case HierarchicalPartitionShuffled:
		rng := rand.New(rand.NewSource(seed))
		rng.Shuffle(n, func(i, j int) { order[i], order[j] = order[j], order[i] })
	}

	numGroups := (n + groupSize - 1) / groupSize
	plan := &HierarchicalGroupPlan{NumGroups: numGroups, Assignment: make([]int, n)}
	if partition == HierarchicalPartitionRoundRobin {
		// Strided assignment: tier g receives indices g, g+numGroups, ...
		// This is what keeps a contiguous block of Byzantine clients spread
		// over tiers instead of concentrated in one.
		for i := 0; i < n; i++ {
			tier := i % numGroups
			plan.Assignment[i] = tier
		}
		sizes := make([]int, numGroups)
		for _, tier := range plan.Assignment {
			sizes[tier]++
		}
		plan.GroupSizes = sizes
	} else {
		// Contiguous (or shuffled-then-contiguous) blocks of groupSize.
		sizes := make([]int, numGroups)
		tierOfPos := make([]int, n)
		for g := 0; g < numGroups; g++ {
			start := g * groupSize
			end := start + groupSize
			if end > n {
				end = n
			}
			sizes[g] = end - start
			for pos := start; pos < end; pos++ {
				tierOfPos[pos] = g
			}
		}
		// Map the (possibly shuffled) order back to input indices: the tier
		// of input i is the tier of its position in the order.
		for pos, idx := range order {
			plan.Assignment[idx] = tierOfPos[pos]
		}
		plan.GroupSizes = sizes
	}
	plan.MinGroupSize, plan.MaxGroupSize = sizesMinMax(plan.GroupSizes)
	return plan, nil
}

func sizesMinMax(sizes []int) (int, int) {
	min, max := sizes[0], sizes[0]
	for _, s := range sizes[1:] {
		if s < min {
			min = s
		}
		if s > max {
			max = s
		}
	}
	return min, max
}

// HierarchicalKrumAggregate runs Multi-Krum per tier and then at the root.
//
// It returns an error (fail-closed) if any tier or the root violates
// n > 2f+2, if a dimension mismatch exists, or if the inputs contain
// non-finite values -- all of which MultiKrumSelect would reject anyway, but
// here the error names the level that failed.
func HierarchicalKrumAggregate(updates [][]float64, opts HierarchicalKrumOptions) (*HierarchicalKrumResult, error) {
	n := len(updates)
	if n == 0 {
		return nil, fmt.Errorf("hierarchical krum: empty update batch")
	}
	partition := opts.Partition
	if partition == "" {
		partition = HierarchicalPartitionContiguous
	}
	plan, err := PlanHierarchicalGroups(n, opts.GroupSize, partition, opts.Seed)
	if err != nil {
		return nil, err
	}

	// Defaults: select the same number of updates per level that flat
	// Multi-Krum selects (drop f+2 per level), which is the repository's
	// default m = n-f-2.
	mGroup := opts.MGroup
	if mGroup <= 0 {
		mGroup = plan.MinGroupSize - opts.FGroup - 2
	}
	mRoot := opts.MRoot
	if mRoot <= 0 {
		mRoot = plan.NumGroups - opts.FRoot - 2
	}
	if mGroup < 1 {
		return nil, fmt.Errorf("hierarchical krum: per-tier m=%d leaves no selection (group size %d, f_group %d)", mGroup, plan.MinGroupSize, opts.FGroup)
	}
	if mRoot < 1 {
		return nil, fmt.Errorf("hierarchical krum: root m=%d leaves no selection (%d groups, f_root %d)", mRoot, plan.NumGroups, opts.FRoot)
	}

	// Per-tier precondition: every tier must satisfy n_g > 2*fGroup+2.
	for g, size := range plan.GroupSizes {
		if size <= 2*opts.FGroup+2 {
			return nil, fmt.Errorf("hierarchical krum: tier %d has n=%d, violating Multi-Krum's n > 2f+2 with f_group=%d (need n > %d); raise group size or lower f_group",
				g, size, opts.FGroup, 2*opts.FGroup+2)
		}
	}
	// Root precondition.
	if plan.NumGroups <= 2*opts.FRoot+2 {
		return nil, fmt.Errorf("hierarchical krum: root has %d tier results, violating Multi-Krum's n > 2f+2 with f_root=%d (need n > %d)",
			plan.NumGroups, opts.FRoot, 2*opts.FRoot+2)
	}

	groups := make([][][]float64, plan.NumGroups)
	for g := range groups {
		groups[g] = make([][]float64, 0, plan.GroupSizes[g])
	}
	for i, tier := range plan.Assignment {
		groups[tier] = append(groups[tier], updates[i])
	}

	result := &HierarchicalKrumResult{
		GroupSizes:      append([]int(nil), plan.GroupSizes...),
		GroupMeans:      make([][]float64, plan.NumGroups),
		GroupSelected:   make([][]int, plan.NumGroups),
		RootSelected:    make([]int, 0, mRoot),
		GroupAssignment: append([]int(nil), plan.Assignment...),
		NumGroups:       plan.NumGroups,
		Levels:          2,
		Partition:       partition,
		FGroup:          opts.FGroup,
		FRoot:           opts.FRoot,
		MGroup:          mGroup,
		MRoot:           mRoot,
	}

	dim := len(updates[0])
	for g, members := range groups {
		mean, selected, _, err := MultiKrumAggregate(members, opts.FGroup, mGroup)
		if err != nil {
			return nil, fmt.Errorf("hierarchical krum: tier %d (n=%d, f_group=%d): %w", g, len(members), opts.FGroup, err)
		}
		result.GroupMeans[g] = mean
		result.GroupSelected[g] = selected
		if len(mean) != dim {
			return nil, fmt.Errorf("hierarchical krum: tier %d produced dimension %d, want %d", g, len(mean), dim)
		}
	}

	rootMean, rootSelected, _, err := MultiKrumAggregate(result.GroupMeans, opts.FRoot, mRoot)
	if err != nil {
		return nil, fmt.Errorf("hierarchical krum: root over %d tier results (f_root=%d): %w", plan.NumGroups, opts.FRoot, err)
	}
	result.Mean = rootMean
	result.RootSelected = rootSelected
	return result, nil
}

// HierarchicalKrumAggregateFlat is a convenience wrapper that runs the
// composition with the given per-tier and root Byzantine budgets and the
// repository's default m = n-f-2 at each level.
func HierarchicalKrumAggregateFlat(updates [][]float64, groupSize, fGroup, fRoot int, partition string, seed int64) ([]float64, error) {
	res, err := HierarchicalKrumAggregate(updates, HierarchicalKrumOptions{
		GroupSize: groupSize,
		FGroup:    fGroup,
		FRoot:     fRoot,
		Partition: partition,
		Seed:      seed,
	})
	if err != nil {
		return nil, err
	}
	return res.Mean, nil
}
