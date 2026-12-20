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

package hbft

import (
	"sort"
	"strings"
	"testing"
)

// This file tests a Go-side accounting correspondence only. It ports the Lean
// predicates so the runtime's credited-weight accounting can be compared with
// them; it does not prove anything in Lean and does not modify proofs/.
// See docs/research/runtime_credited_weight_to_fractionSafe.md for the mapping,
// the results, and the explicit non-claims.
//
// Lean sources ported here (read-only):
//   - proofs/LeanFormalization/Theorem1BFT.lean: HTree, HTree.totalLeaves,
//     HTree.byzantineLeaves, HTree.safeLeafWeight, HTree.safe
//   - proofs/LeanFormalization/ProtocolSafety.lean: HTree.fractionSafe,
//     HTree.fractionSafe_node_of_forall,
//     hierarchical_counterexample_safeButFractionUnsafe
//
// Runtime side: internal/hbft/simulator.go. CommitteeResult.LocallySafe is
// 2*(honest) > total (line 278, the count-based committee rule). RunRound
// aggregates a tier with TotalLeaves/ByzantineLeaves sums and credits a
// committee its full leaf count in SafeLeafWeight only when LocallySafe
// (lines 188-190), then requires 2*SafeLeafWeight > TotalLeaves per tier
// (line 193) and ANDs the per-tier flags into RootSafe (lines 209).
//
// The port is a test oracle, not a Lean proof: it mirrors the Lean definitions
// over small finite trees so the runtime's accounting can be compared with
// them. It does not claim machine-checked cross-language equality.

type leanHTree struct {
	isLeaf    bool
	byzantine bool
	children  []*leanHTree
}

func leanLeaf(byz bool) *leanHTree {
	return &leanHTree{isLeaf: true, byzantine: byz}
}

func leanNode(children ...*leanHTree) *leanHTree {
	return &leanHTree{children: children}
}

// totalLeaves is Lean's HTree.totalLeaves.
func (t *leanHTree) totalLeaves() int {
	if t.isLeaf {
		return 1
	}
	n := 0
	for _, c := range t.children {
		n += c.totalLeaves()
	}
	return n
}

// byzantineLeaves is Lean's HTree.byzantineLeaves (ground-truth leaf count).
func (t *leanHTree) byzantineLeaves() int {
	if t.isLeaf {
		if t.byzantine {
			return 1
		}
		return 0
	}
	n := 0
	for _, c := range t.children {
		n += c.byzantineLeaves()
	}
	return n
}

// safeLeafWeight is Lean's HTree.safeLeafWeight: a leaf is credited 1 iff
// honest; a node is credited the full leaf count of each safe child, else 0.
// This is the credited-weight rule that breaks composition.
func (t *leanHTree) safeLeafWeight() int {
	if t.isLeaf {
		if t.byzantine {
			return 0
		}
		return 1
	}
	w := 0
	for _, c := range t.children {
		if 2*c.safeLeafWeight() > c.totalLeaves() {
			w += c.totalLeaves()
		}
	}
	return w
}

// safe is Lean's HTree.safe: 2 * safeLeafWeight > totalLeaves.
func (t *leanHTree) safe() bool {
	return 2*t.safeLeafWeight() > t.totalLeaves()
}

// fractionSafe is Lean's HTree.fractionSafe: 2 * byzantineLeaves < totalLeaves.
// It is stated about actual counts, not credited weight, and is the corrected
// predicate that composes (HTree.fractionSafe_node_of_forall).
func (t *leanHTree) fractionSafe() bool {
	return 2*t.byzantineLeaves() < t.totalLeaves()
}

// runtimeCommittee builds a CommitteeResult whose LocallySafe applies the
// runtime's committee rule (2*honest > total), the same rule
// internal/hbft/simulator.go's runCommittee uses at line 278.
func runtimeCommittee(labels []bool) CommitteeResult {
	byz := countTrue(labels)
	return CommitteeResult{
		Labels:      append([]bool(nil), labels...),
		ByzantineF:  0,
		LocallySafe: 2*(len(labels)-byz) > len(labels),
	}
}

// runtimeTierTotals applies the exact tier aggregation in RunRound:
// TotalLeaves and ByzantineLeaves are sums over the tier's committees, and
// SafeLeafWeight credits a committee its full leaf count only when
// CommitteeResult.LocallySafe holds (simulator.go lines 188-190).
func runtimeTierTotals(crs []CommitteeResult) (total, byz, safeWeight int) {
	for _, cr := range crs {
		total += len(cr.Labels)
		byz += countTrue(cr.Labels)
		if cr.LocallySafe {
			safeWeight += len(cr.Labels)
		}
	}
	return total, byz, safeWeight
}

// runtimeTierSafe is the runtime's per-tier gate (simulator.go line 193):
// 2*SafeLeafWeight > TotalLeaves.
func runtimeTierSafe(total, safeWeight int) bool {
	return 2*safeWeight > total
}

// leanTreeFromCommittees builds the Lean HTree for a tier: each committee is a
// node whose children are the member leaves (labels are ground truth). A
// committee's Lean safeLeafWeight is its honest count, so its Lean safe equals
// CommitteeResult.LocallySafe; the tier's Lean safeLeafWeight is the sum of the
// full leaf counts of safe committees, which is the runtime's SafeLeafWeight.
func leanTreeFromCommittees(crs []CommitteeResult) *leanHTree {
	committees := make([]*leanHTree, 0, len(crs))
	for _, cr := range crs {
		leaves := make([]*leanHTree, len(cr.Labels))
		for i, b := range cr.Labels {
			leaves[i] = leanLeaf(b)
		}
		committees = append(committees, leanNode(leaves...))
	}
	return leanNode(committees...)
}

// leanCommitteeLabels builds a committee label slice with `honest` honest
// nodes followed by `byz` Byzantine nodes.
func leanCommitteeLabels(honest, byz int) []bool {
	labels := make([]bool, 0, honest+byz)
	for i := 0; i < honest; i++ {
		labels = append(labels, false)
	}
	for i := 0; i < byz; i++ {
		labels = append(labels, true)
	}
	return labels
}

// TestRuntimeCreditedWeight_MatchesLeanAccountingOnRealRounds is the positive
// control: on a real Simulator round, the runtime's recorded per-tier totals
// and SafeLeafWeight equal the Lean port's counts, the runtime's per-tier gate
// equals Lean's HTree.safe, RootSafe equals the conjunction of those per-tier
// safes, and the fractionSafe predicate derived from the runtime's own counts
// equals Lean's HTree.fractionSafe on the same tree.
//
// It does not claim the runtime computes fractionSafe: it shows the runtime's
// recorded accounting determines it, and that the runtime's own verdict is the
// credited-weight one, not the count-based one.
func TestRuntimeCreditedWeight_MatchesLeanAccountingOnRealRounds(t *testing.T) {
	sim, err := NewSimulator(SimulatorConfig{
		Topology:      TopologyConfig{Tiers: 3, CommitteesPerTier: 4, NodesPerCommittee: 11},
		ByzantineRate: 0.3,
		Adversary:     OutlierAdversary{Magnitude: 50},
		Dimension:     4,
		Seed:          7,
	})
	if err != nil {
		t.Fatalf("NewSimulator failed: %v", err)
	}
	round, err := sim.RunRound()
	if err != nil {
		t.Fatalf("RunRound failed: %v", err)
	}

	tierTrees := make([]*leanHTree, 0, len(round.Tiers))
	var totalByz, totalLeaves int
	for _, tier := range round.Tiers {
		tree := leanTreeFromCommittees(tier.Committees)
		tierTrees = append(tierTrees, tree)

		rtTotal, rtByz, rtWeight := runtimeTierTotals(tier.Committees)
		if tier.TotalLeaves != rtTotal || tier.ByzantineLeaves != rtByz || tier.SafeLeafWeight != rtWeight {
			t.Fatalf("tier %d: runtime totals (%d,%d,%d) != recomputed (%d,%d,%d)",
				tier.TierID, tier.TotalLeaves, tier.ByzantineLeaves, tier.SafeLeafWeight,
				rtTotal, rtByz, rtWeight)
		}
		// The runtime's recorded totals are the Lean node counts.
		if tier.TotalLeaves != tree.totalLeaves() {
			t.Errorf("tier %d: TotalLeaves=%d != Lean totalLeaves=%d",
				tier.TierID, tier.TotalLeaves, tree.totalLeaves())
		}
		if tier.ByzantineLeaves != tree.byzantineLeaves() {
			t.Errorf("tier %d: ByzantineLeaves=%d != Lean byzantineLeaves=%d",
				tier.TierID, tier.ByzantineLeaves, tree.byzantineLeaves())
		}
		if tier.SafeLeafWeight != tree.safeLeafWeight() {
			t.Errorf("tier %d: SafeLeafWeight=%d != Lean safeLeafWeight=%d",
				tier.TierID, tier.SafeLeafWeight, tree.safeLeafWeight())
		}
		// The runtime's per-tier gate is Lean's HTree.safe on the same tree.
		if got, want := runtimeTierSafe(tier.TotalLeaves, tier.SafeLeafWeight), tree.safe(); got != want {
			t.Errorf("tier %d: runtime safe=%v != Lean safe=%v (total=%d safeWeight=%d)",
				tier.TierID, got, want, tier.TotalLeaves, tier.SafeLeafWeight)
		}
		totalByz += tier.ByzantineLeaves
		totalLeaves += tier.TotalLeaves

		t.Logf("tier %d: total=%d byz=%d safeWeight=%d runtimeSafe=%v leanSafe=%v leanFractionSafe=%v",
			tier.TierID, tier.TotalLeaves, tier.ByzantineLeaves, tier.SafeLeafWeight,
			runtimeTierSafe(tier.TotalLeaves, tier.SafeLeafWeight), tree.safe(), tree.fractionSafe())
	}

	// RootSafe is the conjunction of the per-tier safes (simulator.go:71-76,
	// 209), not a recursive fold over tiers. Check the conjunction exactly.
	conj := true
	for _, tier := range round.Tiers {
		if !runtimeTierSafe(tier.TotalLeaves, tier.SafeLeafWeight) {
			conj = false
		}
	}
	if round.RootSafe != conj {
		t.Errorf("RootSafe=%v != conjunction of per-tier safes=%v", round.RootSafe, conj)
	}

	// The runtime does not compute fractionSafe. Derive it from the runtime's
	// own recorded counts and check it against the Lean predicate on the same
	// tree; this is the accounting correspondence, not a runtime feature.
	derivedFractionSafe := 2*totalByz < totalLeaves
	root := leanNode(tierTrees...)
	if derivedFractionSafe != root.fractionSafe() {
		t.Errorf("fractionSafe from runtime counts=%v != Lean fractionSafe=%v (byz=%d total=%d)",
			derivedFractionSafe, root.fractionSafe(), totalByz, totalLeaves)
	}
	t.Logf("root: total=%d byz=%d derivedFractionSafe=%v leanFractionSafe=%v rootSafe(conjunction)=%v recursiveLeanRootSafe=%v",
		totalLeaves, totalByz, derivedFractionSafe, root.fractionSafe(), round.RootSafe, root.safe())
	if round.RootSafe != root.safe() {
		t.Logf("note: RootSafe (per-tier conjunction) differs from the recursive Lean root safe on this round; " +
			"RootSafe is the conjunction, not the recursive fold")
	}
}

// TestRuntimeCreditedWeight_SafeTierCanBeFractionUnsafe is the negative control
// for the residual: a tier the runtime credits as safe can be fraction-unsafe
// by actual counts, using only committee sizes the runtime can form (10 nodes,
// f=3, 2f+2=8 < 10). Two committees are 40% Byzantine and locally safe; the
// third is wholly Byzantine and unsafe, so it contributes no credited weight.
// The runtime's gate is true, but the tier is 18/30 Byzantine.
//
// The committees are 11 nodes, a size the runtime forms (f=4 via
// hva.MaximumByzantineNodes, 2f+2=10 < 11; even sizes are rejected by the
// same precondition). This reproduces the documented residual at
// runtime-accounting level. It is a label configuration, not a claim about the
// probability of such a draw.
func TestRuntimeCreditedWeight_SafeTierCanBeFractionUnsafe(t *testing.T) {
	committees := [][]bool{
		leanCommitteeLabels(6, 5),  // 6 honest, 5 Byzantine: safe (12 > 11)
		leanCommitteeLabels(6, 5),  // same
		leanCommitteeLabels(0, 11), // wholly Byzantine: unsafe
	}
	crs := make([]CommitteeResult, len(committees))
	for i, labels := range committees {
		crs[i] = runtimeCommittee(labels)
	}

	total, byz, weight := runtimeTierTotals(crs)
	tree := leanTreeFromCommittees(crs)

	if !runtimeTierSafe(total, weight) {
		t.Fatalf("expected the runtime to credit this tier safe: total=%d safeWeight=%d", total, weight)
	}
	if !tree.safe() {
		t.Fatalf("Lean safe should agree with the runtime: total=%d safeWeight=%d", total, weight)
	}
	if tree.fractionSafe() {
		t.Fatalf("expected a fraction-unsafe tier: byz=%d total=%d", byz, total)
	}
	t.Logf("confirmed: runtime gate=%v but fractionSafe=false (byz=%d/%d, credited=%d); "+
		"the runtime never computes the latter",
		runtimeTierSafe(total, weight), byz, total, weight)
}

// TestRuntimeCreditedWeight_FractionSafeTierCanBeUnsafe is the negative control
// for the converse: a tier can be fraction-safe by actual counts while the
// runtime's credited-weight gate is false. Two 11-node committees (f=4,
// 2f+2=10 < 11): one 10/11 honest (safe, credited 11) and one 5/11 honest
// (unsafe, credited 0). The tier is 7/22 Byzantine, so fractionSafe holds, but
// the credited weight is exactly half the total, so 2*SafeLeafWeight >
// TotalLeaves is false.
//
// Together with TestRuntimeCreditedWeight_SafeTierCanBeFractionUnsafe this
// pins that the runtime's accounting and HTree.fractionSafe are not
// equivalent in either direction.
func TestRuntimeCreditedWeight_FractionSafeTierCanBeUnsafe(t *testing.T) {
	committees := [][]bool{
		leanCommitteeLabels(10, 1), // 10 honest, 1 Byzantine: safe (20 > 11)
		leanCommitteeLabels(5, 6),  // 5 honest, 6 Byzantine: unsafe (10 <= 11)
	}
	crs := make([]CommitteeResult, len(committees))
	for i, labels := range committees {
		crs[i] = runtimeCommittee(labels)
	}

	total, byz, weight := runtimeTierTotals(crs)
	tree := leanTreeFromCommittees(crs)

	if runtimeTierSafe(total, weight) {
		t.Fatalf("expected the runtime to reject this tier: total=%d safeWeight=%d", total, weight)
	}
	if tree.safe() {
		t.Fatalf("Lean safe should agree with the runtime: total=%d safeWeight=%d", total, weight)
	}
	if !tree.fractionSafe() {
		t.Fatalf("expected a fraction-safe tier: byz=%d total=%d", byz, total)
	}
	t.Logf("confirmed: runtime gate=%v but fractionSafe=true (byz=%d/%d, credited=%d); "+
		"neither predicate implies the other",
		runtimeTierSafe(total, weight), byz, total, weight)
}

// TestRuntimeCreditedWeight_NaturalDivergenceInRealRun is the end-to-end
// negative control: a real Simulator round (not a constructed label slice)
// where the runtime's credited-weight gate says the tier is safe while the
// runtime's own recorded counts are fraction-unsafe. Seed 38, one tier of
// three 11-node committees at a 0.6 Byzantine rate: 19/33 Byzantine leaves,
// credited weight 22, so 2*SafeLeafWeight > TotalLeaves holds but 2*Byzantine
// < TotalLeaves does not.
//
// The runtime never computes fractionSafe; the test derives it from
// TierResult.ByzantineLeaves/TotalLeaves, exactly as a caller would. This is
// the residual observed on the real accounting path, not a Lean claim.
func TestRuntimeCreditedWeight_NaturalDivergenceInRealRun(t *testing.T) {
	sim, err := NewSimulator(SimulatorConfig{
		Topology:      TopologyConfig{Tiers: 1, CommitteesPerTier: 3, NodesPerCommittee: 11},
		ByzantineRate: 0.6,
		Adversary:     OutlierAdversary{Magnitude: 50},
		Dimension:     4,
		Seed:          38,
	})
	if err != nil {
		t.Fatalf("NewSimulator failed: %v", err)
	}
	round, err := sim.RunRound()
	if err != nil {
		t.Fatalf("RunRound failed: %v", err)
	}
	if len(round.Tiers) != 1 {
		t.Fatalf("expected 1 tier, got %d", len(round.Tiers))
	}
	tier := round.Tiers[0]
	total, byz, weight := runtimeTierTotals(tier.Committees)
	tree := leanTreeFromCommittees(tier.Committees)

	if tier.TotalLeaves != total || tier.ByzantineLeaves != byz || tier.SafeLeafWeight != weight {
		t.Fatalf("tier totals (%d,%d,%d) != recomputed (%d,%d,%d)",
			tier.TotalLeaves, tier.ByzantineLeaves, tier.SafeLeafWeight, total, byz, weight)
	}
	if !runtimeTierSafe(total, weight) {
		t.Fatalf("expected the runtime gate to be true: total=%d safeWeight=%d", total, weight)
	}
	if tree.fractionSafe() {
		t.Fatalf("expected the tier counts to be fraction-unsafe: byz=%d total=%d", byz, total)
	}
	if round.RootSafe != runtimeTierSafe(total, weight) {
		t.Errorf("RootSafe=%v != tier gate=%v", round.RootSafe, runtimeTierSafe(total, weight))
	}
	t.Logf("seed 38: runtime gate=%v, fractionSafe=%v (byz=%d/%d, credited=%d); "+
		"RootSafe=%v", runtimeTierSafe(total, weight), tree.fractionSafe(), byz, total, weight, round.RootSafe)
	t.Logf("residual observed on the real accounting path: the runtime reports safe=%v "+
		"and records byz=%d/%d, but never computes fractionSafe=%v",
		runtimeTierSafe(total, weight), byz, total, tree.fractionSafe())
}

// TestRuntimeCreditedWeight_LeanPredicateChecksAndExhaustivePin ports the Lean
// predicate checks to Go and exhaustively pins the Go port against the Lean
// definitions over all unordered full binary trees with 1..7 leaves and all
// labelings.
//
// Checks:
//   - HTree.fractionSafe_leaf_true / HTree.fractionSafe_leaf_false (leaf cases).
//   - HTree.fractionSafe_node_of_forall: if every child is fractionSafe, the
//     node is fractionSafe. Asserted exhaustively in the same sweep.
//   - hierarchical_counterexample_safeButFractionUnsafe: the A/B tree is safe
//     at the root, fraction-unsafe at the root, and fraction-unsafe at B.
//   - The converse divergence: node(H, node(H, B)) is fractionSafe but not
//     safe, so the correspondence is not an equivalence.
//   - Exact divergence counts for n=1..7 (a pin on the Go port's behavior, not
//     a Lean proof; the Lean theorems are the specification).
//
// The counts include the fourth class (neither), which is not printed in the
// pin table but is part of the total.
func TestRuntimeCreditedWeight_LeanPredicateChecksAndExhaustivePin(t *testing.T) {
	// Leaf cases.
	if !leanLeaf(false).fractionSafe() {
		t.Error("fractionSafe(leaf honest) = false, want true")
	}
	if leanLeaf(true).fractionSafe() {
		t.Error("fractionSafe(leaf Byzantine) = true, want false")
	}
	if !leanLeaf(false).safe() {
		t.Error("safe(leaf honest) = false, want true")
	}
	if leanLeaf(true).safe() {
		t.Error("safe(leaf Byzantine) = true, want false")
	}

	// hierarchical_counterexample_safeButFractionUnsafe, ported from
	// ProtocolSafety.lean:111. A is 3 leaves/1 Byzantine and safe; B is
	// 2 leaves/2 Byzantine and unsafe; the root is safe but 60% Byzantine.
	a := leanNode(leanLeaf(false), leanLeaf(false), leanLeaf(true))
	b := leanNode(leanLeaf(true), leanLeaf(true))
	root := leanNode(a, b)
	if !root.safe() {
		t.Error("counterexample root: safe = false, want true")
	}
	if root.fractionSafe() {
		t.Error("counterexample root: fractionSafe = true, want false")
	}
	if b.fractionSafe() {
		t.Error("counterexample child B: fractionSafe = true, want false")
	}
	if !a.fractionSafe() {
		t.Error("counterexample child A: fractionSafe = false, want true")
	}

	// Converse divergence: fractionSafe does not imply safe.
	fragile := leanNode(leanLeaf(false), leanNode(leanLeaf(false), leanLeaf(true)))
	if !fragile.fractionSafe() {
		t.Error("converse witness: fractionSafe = false, want true")
	}
	if fragile.safe() {
		t.Error("converse witness: safe = true, want false")
	}

	// Exhaustive sweep and pin.
	type tally struct {
		total           int
		safeAndFraction int
		safeNotFraction int
		fractionNotSafe int
		neither         int
	}
	pins := map[int]tally{
		1: {total: 2, safeAndFraction: 1, neither: 1},
		2: {total: 4, safeAndFraction: 1, neither: 3},
		3: {total: 8, safeAndFraction: 2, fractionNotSafe: 2, neither: 4},
		4: {total: 32, safeAndFraction: 4, safeNotFraction: 1, fractionNotSafe: 6, neither: 21},
		5: {total: 96, safeAndFraction: 16, safeNotFraction: 2, fractionNotSafe: 32, neither: 46},
		6: {total: 384, safeAndFraction: 45, safeNotFraction: 15, fractionNotSafe: 87, neither: 237},
		7: {total: 1408, safeAndFraction: 196, safeNotFraction: 36, fractionNotSafe: 508, neither: 668},
	}

	cache := map[int][]*leanHTree{}
	for n := 1; n <= 7; n++ {
		var got tally
		for _, shape := range leanTreeShapes(n, cache) {
			for _, labels := range leanLabelings(shape) {
				idx := 0
				tree := leanLabelTree(shape, labels, &idx)
				got.total++
				safe, frac := tree.safe(), tree.fractionSafe()
				switch {
				case safe && frac:
					got.safeAndFraction++
				case safe:
					got.safeNotFraction++
				case frac:
					got.fractionNotSafe++
				default:
					got.neither++
				}
				// HTree.fractionSafe_node_of_forall: all children fractionSafe
				// implies the parent is fractionSafe. Exhaustive here.
				if len(tree.children) > 0 {
					allChildren := true
					for _, c := range tree.children {
						if !c.fractionSafe() {
							allChildren = false
							break
						}
					}
					if allChildren && !frac {
						t.Errorf("fractionSafe_node_of_forall violated (n=%d): children fractionSafe, parent not",
							n)
					}
				}
			}
		}
		if got != pins[n] {
			t.Errorf("n=%d: tally = %+v, want %+v", n, got, pins[n])
		}
		t.Logf("n=%d: %d labelings; safe&fraction=%d safe&!fraction=%d !safe&fraction=%d neither=%d",
			n, got.total, got.safeAndFraction, got.safeNotFraction, got.fractionNotSafe, got.neither)
	}
}

// leanTreeShapes returns the unordered full binary trees with exactly n leaves,
// deduplicated by canonical form. n <= 7 is tiny (23 shapes at n=7).
func leanTreeShapes(n int, cache map[int][]*leanHTree) []*leanHTree {
	if cached, ok := cache[n]; ok {
		return cached
	}
	if n == 1 {
		one := []*leanHTree{{isLeaf: true}}
		cache[n] = one
		return one
	}
	seen := make(map[string]bool, 16)
	out := make([]*leanHTree, 0, 16)
	for left := 1; left < n; left++ {
		for _, l := range leanTreeShapes(left, cache) {
			for _, r := range leanTreeShapes(n-left, cache) {
				cand := leanNode(l, r)
				key := cand.canon()
				if !seen[key] {
					seen[key] = true
					out = append(out, cand)
				}
			}
		}
	}
	cache[n] = out
	return out
}

// canon returns a canonical string for a tree shape, with children sorted, so
// unordered trees deduplicate.
func (t *leanHTree) canon() string {
	if t.isLeaf {
		return "L"
	}
	parts := make([]string, len(t.children))
	for i, c := range t.children {
		parts[i] = c.canon()
	}
	sort.Strings(parts)
	return "(" + strings.Join(parts, "") + ")"
}

// leanLabelings returns all 2^n labelings of a tree shape in leaf order.
func leanLabelings(t *leanHTree) [][]bool {
	if t.isLeaf {
		return [][]bool{{false}, {true}}
	}
	var out [][]bool
	var rec func(child int, prefix []bool)
	rec = func(child int, prefix []bool) {
		if child == len(t.children) {
			out = append(out, append([]bool(nil), prefix...))
			return
		}
		for _, lab := range leanLabelings(t.children[child]) {
			rec(child+1, append(append([]bool(nil), prefix...), lab...))
		}
	}
	rec(0, nil)
	return out
}

// leanLabelTree builds a labeled copy of a shape, assigning labels in leaf order.
func leanLabelTree(shape *leanHTree, labels []bool, idx *int) *leanHTree {
	if shape.isLeaf {
		b := labels[*idx]
		*idx = *idx + 1
		return leanLeaf(b)
	}
	kids := make([]*leanHTree, len(shape.children))
	for i, c := range shape.children {
		kids[i] = leanLabelTree(c, labels, idx)
	}
	return leanNode(kids...)
}
