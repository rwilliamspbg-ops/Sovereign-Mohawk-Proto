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
	mu                   sync.Mutex
	pending              []liveGradientEntry
	size                 int
	f                    int
	m                    int
	postKrumAgg          string
	postKrumTrimFraction float64
	guard                *replayGuard
	aggregator           string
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
	Type          string           `json:"type"`
	Batch         int              `json:"batch"`
	F             int              `json:"f"`
	M             int              `json:"m"`
	SelectedNodes []string         `json:"selected_nodes"`
	FilteredNodes []string         `json:"filtered_nodes"`
	Aggregate     []float64        `json:"aggregate"`
	Entries       []robustEntryLog `json:"entries"`
	Result        string           `json:"result"`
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
	var kept []int
	var err error
	if c.aggregator == "robust" {
		kept, err = robustKeptIndices(vectors, c.f)
	} else {
		kept, err = processLiveMultiKrumIndices(vectors, c.f, c.m)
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
	if c.aggregator == "robust" {
		entryLogs := make([]robustEntryLog, 0, len(entries))
		for _, e := range entries {
			entryLogs = append(entryLogs, robustEntryLog{Node: e.node, Task: e.task, Round: e.round, Vector: e.vector})
		}
		aggregate, aggregateErr := vectorsToAggregate(vectors, kept, string(internal.PostKrumMean), 0)
		if aggregateErr != nil {
			log.Printf("CRITICAL: robust aggregate recomputation failed; rejecting batch=%d err=%v", len(entries), aggregateErr)
			return false, "robust_aggregate_recompute_failed"
		}
		payload, marshalErr := json.Marshal(decisionLog{
			Type:          "robust_decision",
			Batch:         len(entries),
			F:             c.f,
			M:             c.m,
			SelectedNodes: selectedNodes,
			FilteredNodes: filteredNodes,
			Aggregate:     aggregate,
			Entries:       entryLogs,
			Result:        "success",
		})
		if marshalErr != nil {
			log.Printf("CRITICAL: robust decision marshal failed; rejecting batch=%d err=%v", len(entries), marshalErr)
			return false, "robust_decision_marshal_failed"
		}
		log.Printf("robust_decision %s", payload)
		return true, ""
	}

	aggregate, aggregateErr := vectorsToAggregate(vectors, kept, c.postKrumAgg, c.postKrumTrimFraction)
	if aggregateErr != nil {
		log.Printf("CRITICAL: post-Krum aggregation failed; rejecting batch=%d post=%s trim=%v err=%v", len(entries), c.postKrumAgg, c.postKrumTrimFraction, aggregateErr)
		return false, "post_krum_aggregation_failed"
	}
	aggregateJSON, jsonErr := json.Marshal(aggregate)
	if jsonErr != nil {
		log.Printf("CRITICAL: post-Krum aggregate encode failed; rejecting batch=%d err=%v", len(entries), jsonErr)
		return false, "post_krum_aggregate_encode_failed"
	}
	entryLogs := make([]robustEntryLog, 0, len(entries))
	for _, e := range entries {
		entryLogs = append(entryLogs, robustEntryLog{Node: e.node, Task: e.task, Round: e.round, Vector: e.vector})
	}
	payload, marshalErr := json.Marshal(decisionLog{
		Type:          "multikrum_decision",
		Batch:         len(entries),
		F:             c.f,
		M:             c.m,
		SelectedNodes: selectedNodes,
		FilteredNodes: filteredNodes,
		Aggregate:     aggregate,
		Entries:       entryLogs,
		Result:        "success",
	})
	if marshalErr != nil {
		log.Printf("CRITICAL: multikrum decision encode failed; rejecting batch=%d err=%v", len(entries), marshalErr)
		return false, "multikrum_decision_encode_failed"
	}
	log.Printf("multikrum_decision_json %s", payload)
	log.Printf("multikrum decision: batch=%d f=%d m=%d selected=%d filtered=%d selected_nodes=%s filtered_nodes=%s post_krum=%s trim=%v aggregate_json=%s result=success",
		len(entries), c.f, c.m, len(kept), len(filteredNodes),
		strings.Join(selectedNodes, ","), strings.Join(filteredNodes, ","),
		c.postKrumAgg, c.postKrumTrimFraction, aggregateJSON)
	return true, ""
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
