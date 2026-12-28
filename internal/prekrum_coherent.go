package internal

import (
	"fmt"
	"math"
	"sort"
)

// Pre-Krum coherent-exclusion guard (Fork A, AG-01 follow-up option a).
//
// Why this exists: the live AG-08 adaptive low-bias residual shows Multi-Krum
// selecting a Byzantine minority whose updates sit INSIDE the honest cloud
// (coherent bias 0.01-0.05, center ~1.01 vs honest mean ~1.0). Distance-based
// selection cannot separate them because they are close to the honest centroid,
// and the post-Krum median guard cannot either because they are already in the
// m-selected set. The one signal that separates them is MUTUAL COHERENCE: the
// Byzantine vectors form a tight, nearly-identical cluster (pairwise cosine
// ~0.9999), while honest non-IID gradients are mutually incoherent (pairwise
// cosine ~0.68-0.83 on the AG-08 honest cloud). This guard runs BEFORE the
// Multi-Krum m-draw, finds the largest pairwise-coherent sub-cluster (a clique
// in the cosine>Tau graph), and excludes it from the selection pool so the
// aggregation operates on honest-only.
//
// Safety and default-off:
//   - The guard is opt-in (MOHAWK_PRE_KRUM_EXCLUSION, default OFF). With the
//     flag off the collector is bit-identical to the plain Multi-Krum path
//     (same math, same n_used, same decision schema).
//   - Exclusion is capped by MaxExcludeFraction (a large coherent set is
//     ambiguous and is NOT excluded) and requires at least 3 updates to remain
//     (the pool is then aggregated in full with f'=0; see the caller). If the
//     exclusion would be unsafe, the original pool is kept unchanged and a
//     safety_fallback metric/reason is emitted.
//   - The largest coherent cluster is excluded only when it is a tight clique
//     (all pairwise cosines > Tau); honest near-identical gradients would be
//     the false-positive residual, bounded by Tau calibration and default-off.
//
// After exclusion the caller aggregates the full remaining pool (f'=0, m'=n')
// rather than re-running Multi-Krum with f>=1: with the Byzantine removed the
// pool is honest, and Multi-Krum's m-draw would drop honest slack and bias the
// aggregate against the all-honest reference the live evidence checks.

// PreKrumExclusionConfig tunes the pre-Krum coherent-exclusion guard. All
// fields are validated (fail-closed) when the guard is enabled.
type PreKrumExclusionConfig struct {
	// Tau is the pairwise cosine threshold at which two gradients count as
	// mutually coherent (same tight cluster). Default 0.95: the AG-08 adaptive
	// Byzantine pair sits at ~0.9999 while honest pairs top out ~0.83, so the
	// threshold sits in a wide margin.
	Tau float64
	// MaxExcludeFraction caps the fraction of the pool excluded in one batch so
	// a large coherent set (ambiguous, possibly honest non-IID) is not dropped.
	// Default 0.4.
	MaxExcludeFraction float64
}

// DefaultPreKrumExclusionConfig returns the calibrated defaults (Tau=0.95,
// MaxExcludeFraction=0.4) validated by Validate.
func DefaultPreKrumExclusionConfig() PreKrumExclusionConfig {
	return PreKrumExclusionConfig{Tau: 0.95, MaxExcludeFraction: 0.4}
}

// Validate rejects an out-of-range config so the caller fails closed rather
// than running with a nonsensical threshold/cap.
func (c PreKrumExclusionConfig) Validate() error {
	if math.IsNaN(c.Tau) || math.IsInf(c.Tau, 0) || c.Tau <= 0 || c.Tau >= 1 {
		return fmt.Errorf("pre-krum tau=%v invalid (must be finite and in (0,1))", c.Tau)
	}
	if math.IsNaN(c.MaxExcludeFraction) || math.IsInf(c.MaxExcludeFraction, 0) || c.MaxExcludeFraction <= 0 || c.MaxExcludeFraction >= 1 {
		return fmt.Errorf("pre-krum maxExcludeFraction=%v invalid (must be finite and in (0,1))", c.MaxExcludeFraction)
	}
	return nil
}

// PreKrumExclusionResult is the outcome of ExcludeCoherentCluster. Keep has one
// entry per input (true = keep in the aggregation pool). Excluded lists the
// excluded indices in increasing order. Reason is one of:
//   - "excluded": the largest coherent clique was removed (Keep has false at
//     those indices);
//   - "no_coherent_cluster": no pair is coherent above Tau, nothing excluded;
//   - "unsafe": the only coherent cluster is too large (> cap) or would leave
//     fewer than 3 updates, so nothing was excluded (caller keeps the original
//     pool unchanged).
type PreKrumExclusionResult struct {
	Keep     []bool
	Excluded []int
	Reason   string
}

const (
	PreKrumReasonExcluded          = "excluded"
	PreKrumReasonNoCoherentCluster = "no_coherent_cluster"
	PreKrumReasonUnsafe            = "unsafe"
)

// ExcludeCoherentCluster finds the largest pairwise-coherent sub-cluster (max
// clique in the cosine>Tau graph) and excludes it when it is a tight cluster
// small enough to exclude under the safety caps. It never excludes on distance
// alone and never drops below 3 surviving updates. It returns an error only for
// malformed input (empty batch, ragged/empty gradients); an empty/no-cluster or
// unsafe outcome is reported via Reason with Keep all-true (no exclusion).
func ExcludeCoherentCluster(updates [][]float64, cfg PreKrumExclusionConfig) (PreKrumExclusionResult, error) {
	if err := cfg.Validate(); err != nil {
		return PreKrumExclusionResult{}, err
	}
	n := len(updates)
	if n == 0 {
		return PreKrumExclusionResult{}, fmt.Errorf("pre-krum: empty batch")
	}
	dim := len(updates[0])
	if dim == 0 {
		return PreKrumExclusionResult{}, fmt.Errorf("pre-krum: gradient %d has zero dimension", 0)
	}
	for i := 1; i < n; i++ {
		if len(updates[i]) != dim {
			return PreKrumExclusionResult{}, fmt.Errorf("pre-krum: gradient %d dim %d != %d", i, len(updates[i]), dim)
		}
	}
	keep := make([]bool, n)
	for i := range keep {
		keep[i] = true
	}
	// Pairwise cosine adjacency.
	adj := make([][]bool, n)
	for i := range adj {
		adj[i] = make([]bool, n)
	}
	for i := 0; i < n; i++ {
		for j := i + 1; j < n; j++ {
			if cosineSimilarity(updates[i], updates[j]) > cfg.Tau {
				adj[i][j] = true
				adj[j][i] = true
			}
		}
	}
	clique := maxClique(adj)
	if len(clique) < 2 {
		return PreKrumExclusionResult{Keep: keep, Excluded: []int{}, Reason: PreKrumReasonNoCoherentCluster}, nil
	}
	// Safety caps: the cluster must be small enough to exclude (ambiguous large
	// coherent sets are left alone) and must leave >=3 updates for aggregation.
	if float64(len(clique)) > cfg.MaxExcludeFraction*float64(n) || n-len(clique) < 3 {
		return PreKrumExclusionResult{Keep: keep, Excluded: []int{}, Reason: PreKrumReasonUnsafe}, nil
	}
	for _, idx := range clique {
		keep[idx] = false
	}
	excluded := append([]int(nil), clique...)
	sort.Ints(excluded)
	return PreKrumExclusionResult{Keep: keep, Excluded: excluded, Reason: PreKrumReasonExcluded}, nil
}

// cosineSimilarity returns the cosine similarity of a and b (0 if either is
// zero-norm).
func cosineSimilarity(a, b []float64) float64 {
	dot, na, nb := 0.0, 0.0, 0.0
	for i := range a {
		dot += a[i] * b[i]
		na += a[i] * a[i]
		nb += b[i] * b[i]
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return dot / (math.Sqrt(na) * math.Sqrt(nb))
}

// maxClique returns one maximum clique of the undirected graph adj (adj[i][j]
// true = edge), using Bron-Kerbosch with pivoting. Vertex order is 0..n-1, so
// the result is deterministic for a given input. Returns nil if there is no edge.
func maxClique(adj [][]bool) []int {
	n := len(adj)
	if n == 0 {
		return nil
	}
	// Quick check: any edge at all?
	hasEdge := false
	for i := 0; i < n && !hasEdge; i++ {
		for j := i + 1; j < n; j++ {
			if adj[i][j] {
				hasEdge = true
				break
			}
		}
	}
	if !hasEdge {
		return nil
	}
	best := make([]int, 0, n)
	// Bron-Kerbosch with pivot (R=current, P=possible, X=excluded).
	var bk func(R, P, X []int)
	bk = func(R, P, X []int) {
		if len(P) == 0 && len(X) == 0 {
			if len(R) > len(best) {
				best = append(best[:0], R...)
			}
			return
		}
		// Choose pivot u in P union X with maximum |P intersect N(u)|.
		u := -1
		bestCnt := -1
		union := append(append([]int{}, P...), X...)
		for _, cand := range union {
			cnt := 0
			for _, p := range P {
				if adj[cand][p] {
					cnt++
				}
			}
			if cnt > bestCnt {
				bestCnt = cnt
				u = cand
			}
		}
		// Candidates = P \ N(u).
		var candidates []int
		for _, p := range P {
			if u >= 0 && adj[u][p] {
				continue
			}
			candidates = append(candidates, p)
		}
		for _, v := range candidates {
			newR := append(R, v)
			var newP, newX []int
			for _, p := range P {
				if adj[v][p] {
					newP = append(newP, p)
				}
			}
			for _, x := range X {
				if adj[v][x] {
					newX = append(newX, x)
				}
			}
			bk(newR, newP, newX)
			// move v from P to X
			P = removeInt(P, v)
			X = append(X, v)
		}
	}
	all := make([]int, n)
	for i := range all {
		all[i] = i
	}
	bk(nil, all, nil)
	if len(best) == 0 {
		return nil
	}
	sort.Ints(best)
	return best
}

func removeInt(s []int, v int) []int {
	for i, x := range s {
		if x == v {
			return append(s[:i], s[i+1:]...)
		}
	}
	return s
}
