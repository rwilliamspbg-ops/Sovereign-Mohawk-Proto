package main

import (
	"encoding/json"
	"fmt"
	"log"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal"
	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/metrics"
	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/reputation"
)

// processLiveMultiKrumIndices runs the real Multi-Krum aggregator and returns
// the indices of surviving gradients.
func processLiveMultiKrumIndices(batch [][]float64, f, m int) ([]int, error) {
	_, indices, _, err := internal.MultiKrumAggregate(batch, f, m)
	return indices, err
}

func processLiveMultiKrum(batch [][]float64, f, m int) (selected int, filtered int, err error) {
	indices, err := processLiveMultiKrumIndices(batch, f, m)
	if err != nil {
		return 0, 0, err
	}
	return len(indices), len(batch) - len(indices), nil
}

type liveGradientEntry struct {
	node   string
	task   string
	round  int
	vector []float64
}

// gradientBatchCollector buffers live gradient submissions until a batch is
// full, then emits one Multi-Krum decision with per-batch and per-node metrics.
type gradientBatchCollector struct {
	mu                      sync.Mutex
	pending                 []liveGradientEntry
	size                    int
	f                       int
	m                       int
	postKrumAgg             string
	postKrumTrimFraction    float64
	coherentBiasGuard       bool
	robustBiasMax           float64
	guard                   *replayGuard
	aggregator              string
	reputation              *reputation.Tracker
	lastReputation          *reputation.Result
	lastReputationAggregate []float64
	lastDecisionLog         *decisionLog
	lastMu                  sync.Mutex

	// Fork A: pre-Krum coherent-exclusion guard (opt-in, default off). When
	// enabled a pairwise-coherent Byzantine sub-cluster is removed from the
	// pool before the Multi-Krum m-draw; the remaining honest pool is aggregated
	// in full (f'=0, m'=n').
	preKrumExclusion bool
	preKrumCfg       internal.PreKrumExclusionConfig
}

type robustEntryLog struct {
	Node   string    `json:"node"`
	Task   string    `json:"task"`
	Round  int       `json:"round"`
	Vector []float64 `json:"vector"`
}

// decisionLog carries the exact selected/filtered node lists, the aggregate,
// and every submitted vector for a live decision. It is used for both the
// Multi-Krum and robust paths so a low-bias replay can audit the post-Krum
// aggregate against the honest entries, not just the selected node names.
type decisionLog struct {
	Type          string             `json:"type"`
	Batch         int                `json:"batch"`
	F             int                `json:"f"`
	M             int                `json:"m"`
	SelectedNodes []string           `json:"selected_nodes"`
	FilteredNodes []string           `json:"filtered_nodes"`
	Aggregate     []float64          `json:"aggregate"`
	KrumAggregate []float64          `json:"krum_aggregate"`
	Entries       []robustEntryLog   `json:"entries"`
	Reputation    *reputation.Result `json:"reputation,omitempty"`
	Result        string             `json:"result"`

	// Fork A (pre-Krum coherent exclusion) transparency. These are omitempty,
	// so with the guard off (or when no cluster is excluded) the decision JSON
	// is byte-identical to the pre-fork schema. When the guard fires they carry
	// the effective Multi-Krum f/m after exclusion (the honest pool is
	// aggregated in full at f'=0, m'=n') and the excluded node labels.
	EffectiveF           int      `json:"effective_f,omitempty"`
	EffectiveM           int      `json:"effective_m,omitempty"`
	PreKrumExcluded      []string `json:"pre_krum_excluded,omitempty"`
	PreKrumExcludedCount int      `json:"pre_krum_excluded_count,omitempty"`
	PreKrumReason        string   `json:"pre_krum_reason,omitempty"`
}

func newGradientBatchCollector(size, f, m int) *gradientBatchCollector {
	return newGradientBatchCollectorWithModeAndGuard(size, f, m, "multikrum", newReplayGuardAt(replayStatePath(), parseReplayResync()))
}

func newGradientBatchCollectorWithGuard(size, f, m int, guard *replayGuard) *gradientBatchCollector {
	return newGradientBatchCollectorWithModeAndGuard(size, f, m, "multikrum", guard)
}

func newGradientBatchCollectorWithModeAndGuard(size, f, m int, aggregator string, guard *replayGuard) *gradientBatchCollector {
	c, err := newGradientBatchCollectorWithPostModeAndGuard(size, f, m, aggregator, string(internal.PostKrumMean), 0, guard)
	if err != nil {
		log.Fatalf("default post-Krum configuration invalid: %v", err)
	}
	return c
}

// newGradientBatchCollectorWithReputationAndGuard constructs the live batch
// collector with the opt-in reputation layer. A nil tracker disables the layer
// and preserves the exact Multi-Krum + post-Krum path and decision schema.
func newGradientBatchCollectorWithReputationAndGuard(size, f, m int, aggregator, postAgg string, postTrim float64, rep *reputation.Tracker, guard *replayGuard) (*gradientBatchCollector, error) {
	c, err := newGradientBatchCollectorWithPostModeAndGuard(size, f, m, aggregator, postAgg, postTrim, guard)
	if err != nil {
		return nil, err
	}
	c.reputation = rep
	return c, nil
}

// newGradientBatchCollectorWithCoherentBiasAndReputationAndGuard constructs the
// live batch collector with the opt-in coherent-bias guard. When coherentBiasGuard
// is true, Stage-B replaces the configured post-Krum reduction with the robust
// reduction (median, or trim if the static reduction is trim) only when the
// update cloud is coherent (low dispersion); otherwise it keeps the configured
// reduction. With the guard off the collector is bit-identical to the plain
// Multi-Krum + post-Krum path. robustBiasMax is the robust-Z threshold
// (default coherentBiasMaxRobustZ); an invalid threshold (non-finite or <= 0)
// is rejected fail-closed.
func newGradientBatchCollectorWithCoherentBiasAndReputationAndGuard(size, f, m int, aggregator, postAgg string, postTrim float64, rep *reputation.Tracker, guard *replayGuard, coherentBiasGuard bool, robustBiasMax float64) (*gradientBatchCollector, error) {
	c, err := newGradientBatchCollectorWithPostModeAndGuard(size, f, m, aggregator, postAgg, postTrim, guard)
	if err != nil {
		return nil, err
	}
	if coherentBiasGuard && !(robustBiasMax > 0 && !math.IsInf(robustBiasMax, 0) && !math.IsNaN(robustBiasMax)) {
		return nil, fmt.Errorf("coherent-bias guard enabled but robustBiasMax=%v is invalid (must be finite and > 0)", robustBiasMax)
	}
	c.reputation = rep
	c.coherentBiasGuard = coherentBiasGuard
	c.robustBiasMax = robustBiasMax
	return c, nil
}

// newGradientBatchCollectorWithCoherentBiasGuard constructs the collector with
// the coherent-bias guard and no reputation layer (for tests).
func newGradientBatchCollectorWithCoherentBiasGuard(size, f, m int, aggregator, postAgg string, postTrim float64, guard *replayGuard, coherentBiasGuard bool, robustBiasMax float64) (*gradientBatchCollector, error) {
	return newGradientBatchCollectorWithCoherentBiasAndReputationAndGuard(size, f, m, aggregator, postAgg, postTrim, nil, guard, coherentBiasGuard, robustBiasMax)
}

// newGradientBatchCollectorWithPreKrumExclusionAndCoherentBiasAndReputationAndGuard
// constructs the live collector with the opt-in pre-Krum coherent-exclusion
// guard (Fork A) on top of the coherent-bias/reputation layers. When
// preKrumExclusion is true the collector removes a pairwise-coherent Byzantine
// sub-cluster from the pool before the Multi-Krum m-draw and aggregates the
// remaining honest pool in full. It requires the multikrum aggregator and
// validates the pre-Krum config fail-closed. With the guard off the collector
// is bit-identical to newGradientBatchCollectorWithCoherentBiasAndReputationAndGuard.
func newGradientBatchCollectorWithPreKrumExclusionAndCoherentBiasAndReputationAndGuard(size, f, m int, aggregator, postAgg string, postTrim float64, rep *reputation.Tracker, guard *replayGuard, coherentBiasGuard bool, robustBiasMax float64, preKrumExclusion bool, preKrumCfg internal.PreKrumExclusionConfig) (*gradientBatchCollector, error) {
	c, err := newGradientBatchCollectorWithCoherentBiasAndReputationAndGuard(size, f, m, aggregator, postAgg, postTrim, rep, guard, coherentBiasGuard, robustBiasMax)
	if err != nil {
		return nil, err
	}
	if preKrumExclusion {
		if aggregator != "multikrum" {
			return nil, fmt.Errorf("pre-Krum exclusion requires the multikrum aggregator (got %q)", aggregator)
		}
		if err := preKrumCfg.Validate(); err != nil {
			return nil, fmt.Errorf("pre-Krum exclusion enabled but config invalid: %w", err)
		}
	}
	c.preKrumExclusion = preKrumExclusion
	c.preKrumCfg = preKrumCfg
	return c, nil
}

// newGradientBatchCollectorWithPreKrumExclusion constructs the collector with
// the pre-Krum coherent-exclusion guard and no reputation/coherent-bias layers
// (for tests). The aggregator must be multikrum when the guard is enabled.
func newGradientBatchCollectorWithPreKrumExclusion(size, f, m int, aggregator, postAgg string, postTrim float64, guard *replayGuard, preKrumExclusion bool, preKrumCfg internal.PreKrumExclusionConfig) (*gradientBatchCollector, error) {
	return newGradientBatchCollectorWithPreKrumExclusionAndCoherentBiasAndReputationAndGuard(size, f, m, aggregator, postAgg, postTrim, nil, guard, false, 10, preKrumExclusion, preKrumCfg)
}

type reputationDecisionLog struct {
	Type              string             `json:"type"`
	Batch             int                `json:"batch"`
	Round             int                `json:"round"`
	Aggregator        string             `json:"aggregator"`
	NUsed             int                `json:"n_used"`
	SelectedNodes     []string           `json:"selected_nodes"`
	KrumFilteredNodes []string           `json:"krum_filtered_nodes"`
	Reputation        *reputation.Result `json:"reputation"`
	KrumAggregate     []float64          `json:"krum_aggregate"`
	Aggregate         []float64          `json:"aggregate"`
	Result            string             `json:"result"`
}

// newGradientBatchCollectorWithPostModeAndGuard constructs the live batch
// collector with the optional Stage-B reduction. Post-Krum applies only to the
// multikrum path; the robust aggregator keeps its own semantics and rejects a
// non-default post-stage configuration instead of silently mixing stages.
func newGradientBatchCollectorWithPostModeAndGuard(size, f, m int, aggregator, postAgg string, postTrim float64, guard *replayGuard) (*gradientBatchCollector, error) {
	parsed, err := internal.ParsePostKrumAgg(postAgg)
	if err != nil {
		return nil, err
	}
	if aggregator == "robust" && parsed != internal.PostKrumMean {
		return nil, fmt.Errorf("post-Krum reduction %q is not supported by the robust aggregator; use MOHAWK_LIVE_AGGREGATOR=multikrum", postAgg)
	}
	if parsed == internal.PostKrumMean && postTrim != 0 {
		return nil, fmt.Errorf("mean post-Krum aggregation requires trim fraction 0 (got %v)", postTrim)
	}
	if parsed == internal.PostKrumTrim && (postTrim < 0 || postTrim >= 0.5) {
		return nil, fmt.Errorf("post-Krum trim fraction must be in [0, 0.5) (got %v)", postTrim)
	}
	if parsed == internal.PostKrumMedian && postTrim != 0 {
		return nil, fmt.Errorf("median post-Krum aggregation requires trim fraction 0 (got %v)", postTrim)
	}
	if size <= 0 {
		size = 2*f + 4
	}
	if size < 1 {
		size = 1
	}
	if aggregator == "" {
		aggregator = "multikrum"
	}
	return &gradientBatchCollector{
		size:                 size,
		f:                    f,
		m:                    m,
		postKrumAgg:          string(parsed),
		postKrumTrimFraction: postTrim,
		guard:                guard,
		aggregator:           aggregator,
	}, nil
}

// finiteGradient reports whether every component is finite. Non-finite
// gradients cannot be ranked (internal/multikrum.go rejects them), so admitting
// them would only defer the failure to batch aggregation where the ack for
// earlier gradients has already been sent. Reject them at admission instead.
func finiteGradient(vector []float64) bool {
	for _, v := range vector {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}
	return true
}

// add admits a gradient only if the replay guard accepts it and Multi-Krum
// aggregation is enabled. It returns (false, reason) for a disabled aggregator,
// non-finite gradients, stale rounds or replays so the caller can fail closed
// instead of acking an update that will never be aggregated or filtered.
func (c *gradientBatchCollector) add(node, task string, round int, vector []float64) (bool, string) {
	if c == nil {
		return false, "collector_unavailable"
	}
	if c.f <= 0 {
		// Fail closed: with Multi-Krum disabled there is no aggregation to
		// attest to, so accepting (and acking) a gradient would ack an update
		// that is never filtered. The shipped compose/helm defaults set
		// MOHAWK_LIVE_MULTIKRUM_F > 0; a bare binary run must opt in
		// explicitly rather than silently fall back to unfiltered aggregation.
		return false, "multikrum_disabled_failclosed"
	}
	if !finiteGradient(vector) {
		return false, "non_finite_gradient"
	}
	if c.guard == nil {
		c.guard = newReplayGuard(parseReplayResync())
	}
	d := c.guard.allow(node, task, round, vector, time.Now())
	if !d.accepted {
		return false, d.reason
	}
	c.mu.Lock()
	// Keep only the newest pending round per node. Without this, a stale
	// pending gradient from an earlier round and the current round for the
	// same node both enter Multi-Krum; the filter can then select/filter the
	// same node twice and mask a Byzantine node or drop an honest one from
	// the batch. The replay guard rejects older rounds before this point;
	// this is the final in-batch de-duplication.
	replaced := false
	for i := range c.pending {
		if c.pending[i].node != node {
			continue
		}
		if c.pending[i].round >= round {
			c.mu.Unlock()
			return false, "duplicate_or_stale_node"
		}
		c.pending[i] = liveGradientEntry{node: node, task: task, round: round, vector: vector}
		replaced = true
		break
	}
	if !replaced {
		c.pending = append(c.pending, liveGradientEntry{node: node, task: task, round: round, vector: vector})
	}

	if len(c.pending) < c.size {
		c.mu.Unlock()
		return true, ""
	}
	entries := c.pending
	c.pending = nil
	c.mu.Unlock()

	vectors := make([][]float64, len(entries))
	for i, e := range entries {
		vectors[i] = e.vector
	}
	// Fork A: pre-Krum coherent exclusion (opt-in, default off, multikrum
	// only). When enabled, a pairwise-coherent Byzantine sub-cluster is removed
	// from the pool BEFORE the Multi-Krum m-draw; the remaining honest pool is
	// then aggregated in full (f'=0, m'=n') so Multi-Krum does not drop honest
	// slack and bias the aggregate vs the all-honest reference. With the guard
	// off, or when no cluster is excluded, this is the original Multi-Krum path
	// with c.f/c.m (bit-identical).
	workVectors := vectors
	workF := c.f
	workM := c.m
	origIdx := make([]int, 0, len(vectors)) // workIndex -> original index; set when filtering
	preKrumFiltered := false
	preKrumExcluded := []int(nil)
	preKrumEffectiveF := c.f
	preKrumEffectiveM := c.m
	preKrumReason := ""
	preKrumAttempted := c.preKrumExclusion && c.aggregator == "multikrum"
	if preKrumAttempted {
		res, derr := internal.ExcludeCoherentCluster(vectors, c.preKrumCfg)
		if derr != nil {
			log.Printf("CRITICAL: pre-Krum exclusion evaluation failed; rejecting batch=%d err=%v", len(entries), derr)
			metrics.ObservePreKrumExclusion("error", 0, 0, false)
			return false, "pre_krum_exclusion_failed"
		}
		preKrumReason = res.Reason
		if res.Reason == internal.PreKrumReasonExcluded && len(res.Excluded) > 0 {
			filteredVecs := make([][]float64, 0, len(res.Keep))
			origIdx = make([]int, 0, len(res.Keep))
			for i, keep := range res.Keep {
				if keep {
					filteredVecs = append(filteredVecs, vectors[i])
					origIdx = append(origIdx, i)
				}
			}
			_, kerr := processLiveMultiKrumIndices(filteredVecs, 0, len(filteredVecs))
			if kerr != nil {
				log.Printf("CRITICAL: pre-Krum exclusion follow-on Multi-Krum failed; rejecting batch=%d err=%v", len(entries), kerr)
				metrics.ObservePreKrumExclusion("error", 0, 0, false)
				return false, "pre_krum_exclusion_aggregation_failed"
			}
			workVectors = filteredVecs
			workF = 0
			workM = len(filteredVecs)
			preKrumFiltered = true
			preKrumExcluded = res.Excluded
			preKrumEffectiveF = 0
			preKrumEffectiveM = len(filteredVecs)
			metrics.ObservePreKrumExclusion("excluded", len(res.Excluded), len(filteredVecs), true)
		} else {
			metrics.ObservePreKrumExclusion("no_cluster", 0, len(vectors), false)
		}
	}
	var kept []int
	var err error
	if c.aggregator == "robust" {
		kept, err = robustKeptIndices(workVectors, workF)
	} else {
		kept, err = processLiveMultiKrumIndices(workVectors, workF, workM)
	}
	if err != nil {
		// Do not ack the completing submission and drop the batch: nothing
		// from it is aggregated or used. Admission acks already sent for
		// earlier gradients in the same batch cannot be recalled, but the
		// batch is discarded so no unaggregated update is used. The replay
		// guard retains their hashes so a retry must regenerate the vectors
		// rather than replay them.
		if c.aggregator == "robust" {
			log.Printf("CRITICAL: robust aggregation failed; rejecting batch=%d f=%d selected=0 err=%v", len(entries), c.f, err)
			return false, "robust_aggregation_failed"
		}
		log.Printf("CRITICAL: multikrum aggregation failed; rejecting batch=%d f=%d m=%d selected=0 err=%v", len(entries), c.f, c.m, err)
		return false, "multikrum_aggregation_failed"
	}
	if preKrumFiltered {
		// Map kept indices (into the filtered pool) back to original entries.
		mapped := make([]int, len(kept))
		for i, idx := range kept {
			mapped[i] = origIdx[idx]
		}
		kept = mapped
	}
	selectedSet := make(map[int]bool, len(kept))
	for _, idx := range kept {
		selectedSet[idx] = true
	}
	selectedNodes := make([]string, 0, len(kept))
	filteredNodes := make([]string, 0, len(entries)-len(kept))
	for i, e := range entries {
		metrics.ObserveMultiKrumNodeDecision(e.node, selectedSet[i])
		if selectedSet[i] {
			selectedNodes = append(selectedNodes, sanitizeLogValue(e.node))
		} else {
			filteredNodes = append(filteredNodes, sanitizeLogValue(e.node))
		}
	}
	metrics.ObserveMultiKrumDecision(len(entries), len(kept), len(filteredNodes), true)
	entryLogs := make([]robustEntryLog, 0, len(entries))
	for _, e := range entries {
		entryLogs = append(entryLogs, robustEntryLog{Node: e.node, Task: e.task, Round: e.round, Vector: e.vector})
	}

	batchRound := entries[0].round
	mixedRounds := false
	for _, e := range entries[1:] {
		if e.round != batchRound {
			mixedRounds = true
			break
		}
	}

	var repResult *reputation.Result
	var repAggregate []float64
	if c.reputation != nil {
		if mixedRounds {
			log.Printf("CRITICAL: reputation layer requires a single round per batch; rejecting batch=%d rounds=%v...", len(entries), roundsIn(entries))
			metrics.ObserveReputationDecision(0, 0, 1, false)
			return false, "reputation_mixed_rounds_failclosed"
		}
		keptNodes := make([]string, len(kept))
		keptVectors := make([][]float64, len(kept))
		for i, idx := range kept {
			keptNodes[i] = entries[idx].node
			keptVectors[i] = entries[idx].vector
		}
		res, err := c.reputation.Apply(keptNodes, keptVectors, batchRound)
		if err != nil {
			log.Printf("CRITICAL: reputation apply failed; rejecting batch=%d round=%d err=%v", len(entries), batchRound, err)
			metrics.ObserveReputationDecision(0, 0, 1, false)
			return false, "reputation_apply_failed: " + err.Error()
		}
		if len(res.Decisions) != len(kept) {
			log.Printf("CRITICAL: reputation returned %d decisions for %d kept gradients; rejecting batch=%d", len(res.Decisions), len(kept), len(entries))
			metrics.ObserveReputationDecision(0, 0, 1, false)
			return false, "reputation_decision_count_mismatch"
		}
		weights := make([]float64, len(kept))
		weightSum := 0.0
		for i, d := range res.Decisions {
			weights[i] = d.Weight
			weightSum += d.Weight
		}
		if weightSum <= 0 {
			log.Printf("CRITICAL: reputation quarantined/downweighted every kept gradient; rejecting batch=%d round=%d", len(entries), batchRound)
			metrics.ObserveReputationDecision(len(res.Quarantined), len(res.Downweighted), 1, false)
			return false, "reputation_all_quarantined_failclosed"
		}
		agg, err := reputation.WeightedMean(keptVectors, weights)
		if err != nil {
			log.Printf("CRITICAL: reputation weighted aggregation failed; rejecting batch=%d round=%d err=%v", len(entries), batchRound, err)
			metrics.ObserveReputationDecision(len(res.Quarantined), len(res.Downweighted), 1, false)
			return false, "reputation_aggregation_failed: " + err.Error()
		}
		repResult = &res
		repAggregate = agg
		metrics.ObserveReputationDecision(len(res.Quarantined), len(res.Downweighted), 0, true)
	}

	// Coherent-bias guard (opt-in, default off). When enabled and the update
	// cloud is coherent, Stage-B uses the robust reduction (median, or trim if
	// the static reduction is trim) on the Multi-Krum-selected set; otherwise
	// the configured reduction is used unchanged. The guard applies only to the
	// multikrum aggregator (the robust aggregator applies its own robust
	// reduction to its selected set).
	effectivePost, effectiveTrim, coherent, dispersion, override, guardErr := c.coherentBiasEffectivePost(workVectors)
	if guardErr != nil {
		log.Printf("CRITICAL: coherent-bias guard evaluation failed; rejecting batch=%d err=%v", len(entries), guardErr)
		return false, "coherent_bias_guard_failed"
	}
	if c.coherentBiasGuard {
		logCoherentBiasDecision(len(entries), len(kept), len(filteredNodes), coherent, dispersion, effectivePost, effectiveTrim, override, c.robustBiasMax)
	}
	plainAggregate, aggregateErr := vectorsToAggregate(vectors, kept, effectivePost, effectiveTrim)
	if aggregateErr != nil {
		if c.aggregator == "robust" {
			log.Printf("CRITICAL: robust aggregate recomputation failed; rejecting batch=%d err=%v", len(entries), aggregateErr)
			return false, "robust_aggregate_recompute_failed"
		}
		log.Printf("CRITICAL: post-Krum aggregation failed; rejecting batch=%d post=%s trim=%v err=%v", len(entries), c.postKrumAgg, c.postKrumTrimFraction, aggregateErr)
		return false, "post_krum_aggregation_failed"
	}
	aggregate := plainAggregate
	if repAggregate != nil {
		aggregate = repAggregate
	}
	if repResult != nil {
		repLog := reputationDecisionLog{
			Type:              "reputation_decision",
			Batch:             len(entries),
			Round:             batchRound,
			Aggregator:        c.aggregator,
			NUsed:             len(kept),
			SelectedNodes:     selectedNodes,
			KrumFilteredNodes: filteredNodes,
			Reputation:        repResult,
			KrumAggregate:     plainAggregate,
			Aggregate:         aggregate,
			Result:            "success",
		}
		payload, marshalErr := json.Marshal(repLog)
		if marshalErr != nil {
			log.Printf("CRITICAL: reputation decision marshal failed; rejecting batch=%d err=%v", len(entries), marshalErr)
			return false, "reputation_decision_marshal_failed"
		}
		log.Printf("reputation_decision %s", payload)
	}

	// Fork A: surface the pre-Krum exclusion in the decision record. When the
	// guard is off these are zero/empty and omitempty keeps the JSON identical
	// to the pre-fork schema; when it fires they carry the effective f/m (the
	// honest pool aggregated in full at f'=0) and the excluded labels.
	preKrumExcludedNodes := []string(nil)
	if preKrumFiltered {
		for _, idx := range preKrumExcluded {
			preKrumExcludedNodes = append(preKrumExcludedNodes, sanitizeLogValue(entries[idx].node))
		}
	}
	preKrumReasonForLog := ""
	if preKrumAttempted {
		preKrumReasonForLog = preKrumReason
	}
	effF, effM := 0, 0
	if preKrumFiltered {
		effF, effM = preKrumEffectiveF, preKrumEffectiveM
	}
	decision := decisionLog{
		Type:                 decisionTypeName(c.aggregator),
		Batch:                len(entries),
		F:                    c.f,
		M:                    c.m,
		SelectedNodes:        selectedNodes,
		FilteredNodes:        filteredNodes,
		Aggregate:            aggregate,
		KrumAggregate:        plainAggregate,
		Entries:              entryLogs,
		Reputation:           repResult,
		Result:               "success",
		EffectiveF:           effF,
		EffectiveM:           effM,
		PreKrumExcluded:      preKrumExcludedNodes,
		PreKrumExcludedCount: len(preKrumExcluded),
		PreKrumReason:        preKrumReasonForLog,
	}
	payload, marshalErr := json.Marshal(decision)
	if marshalErr != nil {
		if c.aggregator == "robust" {
			log.Printf("CRITICAL: robust decision marshal failed; rejecting batch=%d err=%v", len(entries), marshalErr)
			return false, "robust_decision_marshal_failed"
		}
		log.Printf("CRITICAL: multikrum decision encode failed; rejecting batch=%d err=%v", len(entries), marshalErr)
		return false, "multikrum_decision_encode_failed"
	}
	c.lastMu.Lock()
	c.lastDecisionLog = &decision
	c.lastReputation = repResult
	if aggregate != nil {
		c.lastReputationAggregate = append([]float64(nil), aggregate...)
	} else {
		c.lastReputationAggregate = nil
	}
	c.lastMu.Unlock()
	if c.aggregator == "robust" {
		log.Printf("robust_decision %s", payload)
	} else {
		log.Printf("multikrum_decision_json %s", payload)
	}
	if preKrumAttempted {
		logPreKrumExclusionDecision(len(entries), len(preKrumExcluded), preKrumEffectiveF, preKrumEffectiveM, preKrumReasonForLog, preKrumExcludedNodes)
	}
	suffix := ""
	if repResult != nil {
		suffix = fmt.Sprintf(" reputation=applied krum_aggregate_json=%s", mustJSON(plainAggregate))
	}
	if c.aggregator == "robust" {
		// The robust decision line above is the machine-readable record; the
		// human line carries the same post-reputation aggregate and the pre-
		// reputation Krum aggregate for the live evidence parser.
		log.Printf("robust_decision_summary: batch=%d f=%d m=%d selected=%d filtered=%d reputation=applied krum_aggregate_json=%s aggregate_json=%s",
			len(entries), c.f, c.m, len(kept), len(filteredNodes), mustJSON(plainAggregate), mustJSON(aggregate))
	} else {
		log.Printf("multikrum decision: batch=%d f=%d m=%d selected=%d filtered=%d selected_nodes=%s filtered_nodes=%s post_krum=%s trim=%v aggregate_json=%s result=success%s",
			len(entries), c.f, c.m, len(kept), len(filteredNodes),
			strings.Join(selectedNodes, ","), strings.Join(filteredNodes, ","),
			effectivePost, effectiveTrim, mustJSON(aggregate), suffix)
	}
	return true, ""
}

// coherentBiasEffectivePost returns the post-Krum reduction to apply for this
// batch. When the coherent-bias guard is off (or the aggregator is robust) it
// returns the configured static reduction. When the guard is on and the cloud is
// coherent it returns the robust reduction (median, or trim if the static
// reduction is trim with a valid fraction) and override=true; otherwise it
// returns the static reduction with coherent=false and override=false. An
// invalid matrix or threshold returns an error (fail closed).
func (c *gradientBatchCollector) coherentBiasEffectivePost(vectors [][]float64) (post string, trim float64, coherent bool, dispersion float64, override bool, err error) {
	post = c.postKrumAgg
	trim = c.postKrumTrimFraction
	if c.aggregator != "multikrum" || !c.coherentBiasGuard {
		return post, trim, false, 0, false, nil
	}
	coherent, dispersion, err = internal.CoherentBiasThreshold(vectors, c.robustBiasMax)
	if err != nil {
		return "", 0, false, 0, false, err
	}
	if !coherent {
		return post, trim, coherent, dispersion, false, nil
	}
	// Coherent: force a robust reduction. Keep trim when the static reduction
	// is already trim (valid fraction); otherwise median (strongest, no fraction).
	if c.postKrumAgg == string(internal.PostKrumTrim) && c.postKrumTrimFraction >= 0 && c.postKrumTrimFraction < 0.5 {
		return string(internal.PostKrumTrim), c.postKrumTrimFraction, coherent, dispersion, true, nil
	}
	return string(internal.PostKrumMedian), 0, coherent, dispersion, true, nil
}

// logCoherentBiasDecision emits the machine-readable guard decision for a batch.
// It carries counts and the coarse verdict/reduction only -- no identity-bearing
// values (per AG-06).
func logCoherentBiasDecision(batch, kept, filtered int, coherent bool, dispersion float64, reduction string, trim float64, override bool, zMax float64) {
	payload, err := json.Marshal(map[string]any{
		"type":         "coherent_bias_decision",
		"batch":        batch,
		"kept":         kept,
		"filtered":     filtered,
		"coherent":     coherent,
		"dispersion":   dispersion,
		"reduction":    reduction,
		"trim":         trim,
		"override":     override,
		"robust_z_max": zMax,
		"result":       "success",
	})
	if err != nil {
		log.Printf("CRITICAL: coherent-bias decision marshal failed; batch=%d err=%v", batch, err)
		return
	}
	log.Printf("coherent_bias_decision %s", payload)
}

// logPreKrumExclusionDecision emits the machine-readable pre-Krum coherent
// exclusion decision: counts, the effective Multi-Krum f/m after exclusion (the
// honest pool aggregated in full at f'=0), the reason, and -- when applied --
// the excluded node labels (sanitized upstream, AG-06). No identity beyond the
// label policy.
func logPreKrumExclusionDecision(batch, excluded int, effectiveF, effectiveM int, reason string, excludedNodes []string) {
	payload, err := json.Marshal(map[string]any{
		"type":           "pre_krum_exclusion_decision",
		"batch":          batch,
		"excluded":       excluded,
		"effective_f":    effectiveF,
		"effective_m":    effectiveM,
		"reason":         reason,
		"excluded_nodes": excludedNodes,
		"result":         "success",
	})
	if err != nil {
		log.Printf("CRITICAL: pre-Krum exclusion decision marshal failed; batch=%d err=%v", batch, err)
		return
	}
	log.Printf("pre_krum_exclusion_decision %s", payload)
}

func (c *gradientBatchCollector) snapshot() (*decisionLog, *reputation.Result, []float64) {
	c.lastMu.Lock()
	defer c.lastMu.Unlock()
	aggregate := append([]float64(nil), c.lastReputationAggregate...)
	return c.lastDecisionLog, c.lastReputation, aggregate
}

func decisionTypeName(aggregator string) string {
	if aggregator == "robust" {
		return "robust_decision"
	}
	return "multikrum_decision"
}

func roundsIn(entries []liveGradientEntry) []int {
	seen := make(map[int]bool, len(entries))
	out := make([]int, 0, len(entries))
	for _, e := range entries {
		if !seen[e.round] {
			seen[e.round] = true
			out = append(out, e.round)
		}
	}
	return out
}

func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "null"
	}
	return string(b)
}

// robustKeptIndices runs the robust aggregator and returns the indices it kept.
// The returned aggregate is not needed here; the robust decision log carries it.
func robustKeptIndices(vectors [][]float64, f int) ([]int, error) {
	_, kept, err := internal.RobustAggregate(vectors, f)
	return kept, err
}

// vectorsToAggregate recomputes the post-Krum aggregate for the kept indices.
// It is kept separate from robustKeptIndices so the decision log carries the
// same values the caller would have aggregated without a second code path.
// The default mean is identical to the historical logged aggregate.
func vectorsToAggregate(vectors [][]float64, kept []int, postAgg string, postTrim float64) ([]float64, error) {
	if len(kept) == 0 {
		return nil, fmt.Errorf("post-Krum aggregation selected no updates")
	}
	selected := make([][]float64, len(kept))
	for i, idx := range kept {
		if idx < 0 || idx >= len(vectors) {
			return nil, fmt.Errorf("post-Krum selected index %d out of range", idx)
		}
		selected[i] = vectors[idx]
	}
	agg, err := internal.ParsePostKrumAgg(postAgg)
	if err != nil {
		return nil, err
	}
	return internal.PostKrumAggregate(selected, agg, postTrim)
}
