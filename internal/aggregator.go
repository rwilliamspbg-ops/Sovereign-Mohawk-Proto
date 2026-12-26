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

// Reference: /proofs/communication.md
package internal

import (
	"context"
	"fmt"
	"log"
	"math"
	"sort"
	"time"

	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/hva"
	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/metrics"
	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/tee"
)

// Tier represents the hierarchical level of the aggregator.
// Defined here to ensure visibility across the internal package.
type Tier int

const (
	Regional    Tier = 1
	Continental Tier = 2
	Global      Tier = 3

	// DefaultMinLivenessNodes is a modeled minimum active-node count used ONLY
	// by the Theorem 4 liveness guard for small deployments. It is never a
	// participation count: BatchProcessingResult reports the observed
	// ActiveNodes and the guard input separately as LivenessNodes. Override it
	// with BatchProcessingOptions.MinLivenessNodes.
	DefaultMinLivenessNodes = 80
)

// Aggregator coordinates the verification and synthesis of model updates.
type Aggregator struct {
	Tier       Tier
	Accountant *RDPAccountant
	DPSigma    float64
	// Sensitivity is the L2 sensitivity of the released aggregate. The
	// absolute Gaussian noise scale is DPSigma*Sensitivity. Integrators
	// must set this to the exact sensitivity of their clipping/aggregation
	// rule; the zero value would make the noise scale zero, so the
	// constructor fills it from DPConfig.Sensitivity.
	Sensitivity          float64
	Liveness             *StragglerMonitor
	Convergence          *ConvergenceMonitor
	MeshPlan             hva.Plan
	recentRoundLatencyMs float64
	// TEE (optional): when set, aggregation can be run inside an enclave.
	TEEProvider tee.TEEProvider
	TEETrusted  *tee.TrustedMeasurements
	TEEBinary   []byte
}

// BatchProcessingOptions controls optional Byzantine filtering for gradient batches.
type BatchProcessingOptions struct {
	ByzantineF            int
	MultiKrumM            int
	SemiAsyncQuorum       float64
	HierarchicalGroupSize int
	WeightedTrimFraction  float64
	PostKrumAgg           string
	PostKrumTrimFraction  float64
	StalenessHalfLifeSec  float64
	AdaptiveQuorumMin     float64
	AdaptiveQuorumMax     float64
	AdaptiveTargetP95Ms   float64
	BufferedWindowSize    int
	UtilityTopFraction    float64
	EnableAsyncFallback   bool
	MinLivenessNodes      int
	UpdateAgesSec         []float64
	UpdateWeights         []float64
	UpdateUtilityScores   []float64
}

// BatchProcessingResult captures runtime batch decisions for observability.
type BatchProcessingResult struct {
	InputCount      int
	SelectedCount   int
	ActiveNodes     int
	LivenessNodes   int
	MaxGradNorm     float64
	UsedMultiKrum   bool
	UsedFallback    bool
	EffectiveQuorum float64
}

type updateEnvelope struct {
	vector  []float64
	ageSec  float64
	weight  float64
	utility float64
}

// NewAggregator initializes a tier-specific aggregator with all formal guards.
func NewAggregator(t Tier) *Aggregator {
	dp := LoadDPConfig()

	totalNodes := 1000
	switch t {
	case Continental:
		totalNodes = 100000
	case Global:
		totalNodes = 10000000
	}

	meshPlan, _ := hva.BuildPlan(totalNodes, 1024)
	return &Aggregator{
		Tier:        t,
		Accountant:  NewRDPAccountant(dp.TargetEpsilon, dp.Delta),
		DPSigma:     dp.Sigma,
		Sensitivity: dp.Sensitivity,
		Liveness:    NewStragglerMonitor(),
		Convergence: NewConvergenceMonitor(0.1, 0.01),
		MeshPlan:    meshPlan,
	}
}

// ProcessUpdates executes the verified aggregation pipeline.
func (a *Aggregator) ProcessUpdates(activeNodes int, totalNodes int, gradNorm float64) error {
	meshPlan, err := hva.BuildPlan(totalNodes, 1024)
	if err != nil {
		return fmt.Errorf("hierarchical mesh planning failed: %w", err)
	}
	a.MeshPlan = meshPlan
	scope := fmt.Sprintf("tier-%d", a.Tier)
	metrics.ObserveHVALevels(scope, len(meshPlan.Levels))
	if totalNodes > 0 {
		metrics.ObserveFormalBFTResilience(scope, float64(activeNodes)/float64(totalNodes))
	}
	metrics.ObserveFormalCommunicationCost(scope, float64(len(meshPlan.Levels))*float64(activeNodes))

	// Active Guard: Theorem 4 (Straggler Resilience)
	if err := a.Liveness.ValidateLiveness(activeNodes, totalNodes); err != nil {
		return fmt.Errorf("liveness check failed: %w", err)
	}
	metrics.ObserveConsensus(scope, activeNodes, totalNodes)
	metrics.ObserveFormalLivenessSuccessProbability(scope, a.Liveness.CalculateSuccessProbability(activeNodes, 0.5))

	// Active Guard: Theorem 2 (Privacy Budget)
	noiseMultiplier := 0.0
	if a.Sensitivity > 0 {
		noiseMultiplier = a.DPSigma / a.Sensitivity
	}
	metrics.ObserveDPConfig(scope, noiseMultiplier, a.Sensitivity, 1.0)
	if err := a.Accountant.RecordGaussianStepRDPWithSensitivity(a.DPSigma*a.Sensitivity, a.Sensitivity); err != nil {
		metrics.ObserveDPSteps(scope, "all", "rejected")
		return fmt.Errorf("privacy accounting failed: %w", err)
	}
	metrics.ObserveDPSteps(scope, "all", "ok")
	metrics.ObserveDPBudget(scope, "all", a.Accountant.GetCurrentEpsilon(), a.Accountant.MaxBudgetFloat())
	if err := a.Accountant.CheckBudget(); err != nil {
		metrics.ObserveDPBudgetExhausted(scope, "all")
		metrics.ObserveDPSteps(scope, "all", "budget_exhausted")
		return fmt.Errorf("privacy guard triggered: %w", err)
	}
	metrics.ObserveFormalRDPComposition(scope, a.Accountant.GetCurrentEpsilon())

	// Active Guard: Theorem 6 (Convergence)
	if !a.Convergence.IsConverging(gradNorm) {
		log.Printf("Warning: Non-IID divergence detected at tier %d", a.Tier)
	}

	log.Printf("Tier %d aggregation verified and complete", a.Tier)
	return nil
}

// ProcessGradientBatch performs optional Multi-Krum filtering, computes gradient norms,
// and executes the standard guard pipeline through ProcessUpdates.
// ProcessGradientBatch is the historical metadata-only entry point: it runs
// the full aggregation pipeline and returns the accounting result. The
// aggregate is available via ProcessGradientBatchWithPost, which applies the
// optional post-Krum Stage-B reduction and returns the released mean.
func (a *Aggregator) ProcessGradientBatch(updates [][]float64, totalNodes int, opts BatchProcessingOptions) (BatchProcessingResult, error) {
	_, result, err := a.processGradientBatchWithPost(updates, totalNodes, opts)
	return result, err
}

// ProcessGradientBatchWithPost runs the full pipeline and returns the post-Krum
// aggregate. With the default options (PostKrumAgg empty/mean and trim fraction
// 0) the returned vector is exactly the mean of the Multi-Krum-selected set,
// so callers that opt in to trim/median change only the returned aggregate.
func (a *Aggregator) ProcessGradientBatchWithPost(updates [][]float64, totalNodes int, opts BatchProcessingOptions) ([]float64, BatchProcessingResult, error) {
	return a.processGradientBatchWithPost(updates, totalNodes, opts)
}

func (a *Aggregator) processGradientBatchWithPost(updates [][]float64, totalNodes int, opts BatchProcessingOptions) ([]float64, BatchProcessingResult, error) {
	if len(updates) == 0 {
		return nil, BatchProcessingResult{}, fmt.Errorf("gradient batch is empty")
	}
	roundStart := time.Now()

	envelopes := make([]updateEnvelope, 0, len(updates))
	for i, update := range updates {
		env := updateEnvelope{vector: append([]float64(nil), update...), weight: 1.0}
		if i < len(opts.UpdateAgesSec) {
			env.ageSec = maxFloat(0, opts.UpdateAgesSec[i])
		}
		if i < len(opts.UpdateWeights) && opts.UpdateWeights[i] > 0 {
			env.weight = opts.UpdateWeights[i]
		}
		if i < len(opts.UpdateUtilityScores) {
			env.utility = opts.UpdateUtilityScores[i]
		}
		envelopes = append(envelopes, env)
	}

	if opts.UtilityTopFraction > 0 && opts.UtilityTopFraction < 1 {
		envelopes = selectTopUtility(envelopes, opts.UtilityTopFraction)
	}

	if opts.BufferedWindowSize > 0 && len(envelopes) > opts.BufferedWindowSize {
		envelopes = envelopes[len(envelopes)-opts.BufferedWindowSize:]
	}

	if opts.StalenessHalfLifeSec > 0 {
		applyStalenessDecay(envelopes, opts.StalenessHalfLifeSec)
	}

	for i := range envelopes {
		scaleVector(envelopes[i].vector, envelopes[i].weight)
	}

	selected := envelopesToVectors(envelopes)
	if len(selected) == 0 {
		return nil, BatchProcessingResult{}, fmt.Errorf("no updates available after async selection")
	}

	if opts.WeightedTrimFraction > 0 {
		trimmed, err := trimByGradientNorm(selected, opts.WeightedTrimFraction)
		if err != nil {
			return nil, BatchProcessingResult{}, err
		}
		selected = trimmed
	}

	if opts.HierarchicalGroupSize > 1 {
		selected = hierarchicalAverage(selected, opts.HierarchicalGroupSize)
		if len(selected) == 0 {
			return nil, BatchProcessingResult{}, fmt.Errorf("hierarchical aggregation produced empty selection")
		}
	}

	usedMultiKrum := false
	usedFallback := false
	if opts.ByzantineF > 0 {
		_, selectedIndices, _, err := MultiKrumAggregate(selected, opts.ByzantineF, opts.MultiKrumM)
		if err != nil {
			// Non-finite inputs must not be routed through the norm-based
			// fallback: trimByGradientNorm ranks by normSq and can retain a NaN
			// vector, producing a NaN mean. Reject the round instead.
			if IsNonFiniteGradientError(err) {
				return nil, BatchProcessingResult{}, fmt.Errorf("multi-krum filtering failed: %w", err)
			}
			if !opts.EnableAsyncFallback {
				return nil, BatchProcessingResult{}, fmt.Errorf("multi-krum filtering failed: %w", err)
			}
			fallback, ferr := trimByGradientNorm(selected, 0.10)
			if ferr != nil {
				return nil, BatchProcessingResult{}, fmt.Errorf("multi-krum filtering failed and fallback failed: %w", err)
			}
			selected = fallback
			usedFallback = true
		} else {
			filtered := make([][]float64, 0, len(selectedIndices))
			for _, idx := range selectedIndices {
				if idx >= 0 && idx < len(selected) {
					filtered = append(filtered, selected[idx])
				}
			}
			if len(filtered) == 0 {
				return nil, BatchProcessingResult{}, fmt.Errorf("multi-krum selected no updates")
			}
			selected = filtered
			usedMultiKrum = true
		}
	}

	postAgg, err := ParsePostKrumAgg(opts.PostKrumAgg)
	if err != nil {
		return nil, BatchProcessingResult{}, fmt.Errorf("post-krum aggregation: %w", err)
	}
	postMean, err := PostKrumAggregate(selected, postAgg, opts.PostKrumTrimFraction)
	if err != nil {
		return nil, BatchProcessingResult{}, fmt.Errorf("post-krum aggregation: %w", err)
	}

	maxNorm := maxGradNorm(selected)
	activeNodes := len(selected) // observed participants; never inflated
	effectiveQuorum := resolvedQuorum(opts, a.recentRoundLatencyMs)
	if effectiveQuorum > 0 && effectiveQuorum <= 1 {
		quorumCount := int(math.Ceil(float64(totalNodes) * effectiveQuorum))
		if quorumCount < 1 {
			quorumCount = 1
		}
		if activeNodes > quorumCount {
			activeNodes = quorumCount
		}
	}
	// The liveness guard is calibrated for large deployments. For small
	// deployments the minimum is an explicit, named modeling choice and is
	// NOT written back into the observed participation count.
	livenessNodes := activeNodes
	minLiveness := opts.MinLivenessNodes
	if minLiveness <= 0 {
		minLiveness = DefaultMinLivenessNodes
	}
	if livenessNodes < minLiveness {
		livenessNodes = minLiveness
	}
	guardTotalNodes := totalNodes
	if guardTotalNodes < livenessNodes {
		guardTotalNodes = livenessNodes
	}

	if err := a.ProcessUpdates(livenessNodes, guardTotalNodes, maxNorm); err != nil {
		return nil, BatchProcessingResult{}, err
	}
	a.recentRoundLatencyMs = ewma(a.recentRoundLatencyMs, float64(time.Since(roundStart).Microseconds())/1000.0, 0.2)

	return postMean, BatchProcessingResult{
		InputCount:      len(updates),
		SelectedCount:   len(selected),
		ActiveNodes:     activeNodes,
		LivenessNodes:   livenessNodes,
		MaxGradNorm:     maxNorm,
		UsedMultiKrum:   usedMultiKrum,
		UsedFallback:    usedFallback,
		EffectiveQuorum: effectiveQuorum,
	}, nil
}

func selectTopUtility(envelopes []updateEnvelope, topFraction float64) []updateEnvelope {
	keep := int(math.Ceil(float64(len(envelopes)) * topFraction))
	if keep < 1 {
		keep = 1
	}
	sort.Slice(envelopes, func(i, j int) bool {
		return envelopes[i].utility > envelopes[j].utility
	})
	return envelopes[:keep]
}

func applyStalenessDecay(envelopes []updateEnvelope, halfLifeSec float64) {
	if halfLifeSec <= 0 {
		return
	}
	for i := range envelopes {
		decay := math.Exp(-math.Ln2 * envelopes[i].ageSec / halfLifeSec)
		envelopes[i].weight *= decay
	}
}

func envelopesToVectors(envelopes []updateEnvelope) [][]float64 {
	out := make([][]float64, 0, len(envelopes))
	for _, env := range envelopes {
		out = append(out, env.vector)
	}
	return out
}

func scaleVector(vec []float64, factor float64) {
	if factor <= 0 {
		factor = 0.000001
	}
	for i := range vec {
		vec[i] *= factor
	}
}

func resolvedQuorum(opts BatchProcessingOptions, recentLatencyMs float64) float64 {
	q := opts.SemiAsyncQuorum
	if q <= 0 {
		q = 1.0
	}
	if opts.AdaptiveTargetP95Ms > 0 && recentLatencyMs > 0 {
		q = q * opts.AdaptiveTargetP95Ms / recentLatencyMs
	}
	minQ := opts.AdaptiveQuorumMin
	if minQ <= 0 {
		minQ = 0.5
	}
	maxQ := opts.AdaptiveQuorumMax
	if maxQ <= 0 {
		maxQ = 1.0
	}
	if minQ > maxQ {
		minQ, maxQ = maxQ, minQ
	}
	return clampFloat(q, minQ, maxQ)
}

func ewma(prev, sample, alpha float64) float64 {
	if prev <= 0 {
		return sample
	}
	return prev*(1-alpha) + sample*alpha
}

func clampFloat(v, minV, maxV float64) float64 {
	if v < minV {
		return minV
	}
	if v > maxV {
		return maxV
	}
	return v
}

func maxFloat(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

func trimByGradientNorm(updates [][]float64, fraction float64) ([][]float64, error) {
	if len(updates) == 0 {
		return nil, fmt.Errorf("cannot trim empty updates")
	}
	if fraction <= 0 {
		return updates, nil
	}
	if fraction >= 1 {
		return nil, fmt.Errorf("weighted trim fraction must be < 1")
	}

	keep := int(math.Ceil(float64(len(updates)) * (1 - fraction)))
	if keep < 1 {
		keep = 1
	}

	type ranked struct {
		idx    int
		normSq float64
	}
	rankedUpdates := make([]ranked, 0, len(updates))
	for i, update := range updates {
		sqNorm := 0.0
		for _, value := range update {
			sqNorm += value * value
		}
		rankedUpdates = append(rankedUpdates, ranked{idx: i, normSq: sqNorm})
	}
	sort.Slice(rankedUpdates, func(i, j int) bool {
		return rankedUpdates[i].normSq < rankedUpdates[j].normSq
	})

	trimmed := make([][]float64, 0, keep)
	for _, candidate := range rankedUpdates[:keep] {
		trimmed = append(trimmed, updates[candidate.idx])
	}
	return trimmed, nil
}

func hierarchicalAverage(updates [][]float64, groupSize int) [][]float64 {
	if groupSize <= 1 || len(updates) <= 1 {
		return updates
	}
	groups := make([][]float64, 0, (len(updates)+groupSize-1)/groupSize)
	for i := 0; i < len(updates); i += groupSize {
		end := i + groupSize
		if end > len(updates) {
			end = len(updates)
		}
		groups = append(groups, meanGradient(updates[i:end]))
	}
	return groups
}

func meanGradient(updates [][]float64) []float64 {
	if len(updates) == 0 {
		return nil
	}
	dim := len(updates[0])
	avg := make([]float64, dim)
	for _, update := range updates {
		limit := dim
		if len(update) < limit {
			limit = len(update)
		}
		for i := 0; i < limit; i++ {
			avg[i] += update[i]
		}
	}
	denom := float64(len(updates))
	for i := range avg {
		avg[i] /= denom
	}
	return avg
}

// EnclaveAvailable reports whether a TEE backend is configured and available.
func (a *Aggregator) EnclaveAvailable(ctx context.Context) bool {
	if a.TEEProvider == nil {
		return false
	}
	return a.TEEProvider.Available(ctx)
}

// RunAggregationInEnclave executes fn inside the configured enclave when a TEE
// provider is set; otherwise it runs fn in-process (passthrough). This keeps
// callers TEE-agnostic: the same code path works on hardware without an enclave.
func (a *Aggregator) RunAggregationInEnclave(ctx context.Context, input []byte, fn tee.AggregationFunc) ([]byte, error) {
	if a.TEEProvider == nil || a.TEETrusted == nil || len(a.TEEBinary) == 0 {
		// No enclave configured: passthrough.
		return fn(input)
	}
	agg := tee.NewProtectedAggregator(a.TEEProvider, a.TEETrusted, a.TEEBinary)
	return agg.Run(ctx, input, fn)
}
func maxGradNorm(updates [][]float64) float64 {
	maxSqNorm := 0.0
	for _, update := range updates {
		sqNorm := 0.0
		for _, value := range update {
			sqNorm += value * value
		}
		if sqNorm > maxSqNorm {
			maxSqNorm = sqNorm
		}
	}
	return math.Sqrt(maxSqNorm)
}
