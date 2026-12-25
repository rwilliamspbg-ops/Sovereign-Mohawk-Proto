package main

import (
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
	mu      sync.Mutex
	pending []liveGradientEntry
	size    int
	f       int
	m       int
	guard   *replayGuard
}

func newGradientBatchCollector(size, f, m int) *gradientBatchCollector {
	return newGradientBatchCollectorWithGuard(size, f, m, newReplayGuardAt(replayStatePath(), parseReplayResync()))
}

func newGradientBatchCollectorWithGuard(size, f, m int, guard *replayGuard) *gradientBatchCollector {
	if size <= 0 {
		size = 2*f + 4
	}
	if size < 1 {
		size = 1
	}
	return &gradientBatchCollector{size: size, f: f, m: m, guard: guard}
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
	indices, err := processLiveMultiKrumIndices(vectors, c.f, c.m)
	selectedSet := make(map[int]bool, len(indices))
	for _, idx := range indices {
		selectedSet[idx] = true
	}
	selectedNodes := make([]string, 0, len(indices))
	filteredNodes := make([]string, 0, len(entries)-len(indices))
	for i, e := range entries {
		metrics.ObserveMultiKrumNodeDecision(e.node, selectedSet[i])
		if selectedSet[i] {
			selectedNodes = append(selectedNodes, sanitizeLogValue(e.node))
		} else {
			filteredNodes = append(filteredNodes, sanitizeLogValue(e.node))
		}
	}
	metrics.ObserveMultiKrumDecision(len(entries), len(indices), len(filteredNodes), err == nil)
	if err != nil {
		// Do not ack the completing submission and drop the batch: nothing
		// from it is aggregated or used. Admission acks already sent for
		// earlier gradients in the same batch cannot be recalled, but the
		// batch is discarded so no unaggregated update is used. The replay
		// guard retains their hashes so a retry must regenerate the vectors
		// rather than replay them.
		log.Printf("CRITICAL: multikrum aggregation failed; rejecting batch=%d f=%d m=%d selected=0 err=%v", len(entries), c.f, c.m, err)
		return false, "multikrum_aggregation_failed"
	}
	log.Printf("multikrum decision: batch=%d f=%d m=%d selected=%d filtered=%d selected_nodes=%s filtered_nodes=%s result=success",
		len(entries), c.f, c.m, len(indices), len(filteredNodes),
		strings.Join(selectedNodes, ","), strings.Join(filteredNodes, ","))
	return true, ""
}
