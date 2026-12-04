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

// Package dpwire implements the production DP release boundary for
// fixed-participation aggregation.
//
// The package is intentionally narrow. It answers one question: given a fixed
// roster of n clients, per-update clipping bound C, and a Gaussian or
// Poisson-sampled-Gaussian mechanism, what is the one release that may be
// claimed to satisfy (epsilon, delta)-DP, and how is that release recorded
// exactly once in a fail-closed ledger?
//
// The release is the fixed-denominator mean
//
//	(D / n) + N(0, (sigma * sensitivity)^2)^d
//
// where D is the sum of the per-client clipped updates and sensitivity is the
// L2 sensitivity of that mean: 2C/n for replace-one adjacency and C/n for
// add-remove adjacency. The sum form is also available for operators who
// cannot pin a roster; its sensitivity is 2C or C and no denominator is used.
//
// What this package does not do:
//   - It does not implement Byzantine-robust selection. Data-dependent
//     selection (Multi-Krum, top-utility, norm trimming, adaptive quorum) is
//     rejected with ErrDataDependentSelection. See
//     docs/DP_SENSITIVITY_MULTIKRUM.md for why the 2C/n bound does not
//     apply once the averaging set is chosen from the data.
//   - It does not clip or release anything on its own. It is a library; the
//     integrator chooses the call site. The coordinator defaults in
//     internal/federation/dp_tier_tracking.go are placeholders and are not
//     changed by this package.
//   - It does not make the ZK circuit DP. The circuit proves a deterministic
//     relation; its seeded 16-bit noise is not Gaussian DP noise.
//
// The Rand field must be cryptographically secure in production. A deterministic
// reader is accepted only so unit tests can exercise the arithmetic; using a
// non-cryptographic source would destroy the guarantee while leaving the
// accounting unchanged.
package dpwire

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"sync"

	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/dpmechanism"
)

// DefaultAlpha is the RDP order used when a ledger is configured with Alpha 0.
const DefaultAlpha = 10.0

// Selection describes how the set of updates entering the DP query was chosen.
//
// The DP guarantee in this package holds only for SelectionNone: every
// supplied update is included and the query is the fixed-denominator sum (or
// mean) over the roster. Any selection whose membership depends on the values
// of the updates is data-dependent and invalidates the fixed-denominator
// sensitivity analysis.
type Selection string

const (
	// SelectionNone means no data-dependent selection was applied. This is
	// the only value the DP release path accepts.
	SelectionNone Selection = "none"

	// SelectionMultiKrum marks a Multi-Krum (or equivalent data-dependent)
	// selection. It is rejected by ReleaseWithDP with
	// ErrDataDependentSelection.
	SelectionMultiKrum Selection = "multi-krum"
)

// ErrDataDependentSelection is returned when a caller asks the DP release path
// to use a selection whose membership is a function of the updates.
var ErrDataDependentSelection = errors.New(
	"dpwire: data-dependent selection is not DP-valid for the fixed-denominator query; " +
		"use SelectionNone, or apply the analyzed DP-robust alternative in docs/DP_SENSITIVITY_MULTIKRUM.md")

// ReleaseMode selects the released statistic.
type ReleaseMode string

const (
	// ReleaseMean releases (1/n) * sum(clipped updates) plus noise, where n
	// is the fixed Participation roster size. Missing roster slots are zero.
	// This is the v1 authoritative mode.
	ReleaseMean ReleaseMode = "mean"

	// ReleaseSum releases sum(clipped updates) plus noise, with no
	// denominator. Use it when the operator cannot pin a fixed roster; the
	// sensitivity is then 2C (replace-one) or C (add-remove), independent of n.
	ReleaseSum ReleaseMode = "sum"
)

// Config describes the query and the noise scale. It deliberately contains no
// privacy budget, delta, or RDP order: those belong to the Ledger, which is
// the single authority for what may be released and for the audit record.
type Config struct {
	// Dimension is the length of every update.
	Dimension int

	// ClipNorm is the per-update L2 clipping bound C. Every supplied update
	// is clipped to this norm before the query is formed. It must be finite
	// and positive.
	ClipNorm float64

	// Participation is the fixed roster size n used by ReleaseMean. It is
	// the denominator and the roster size. It must be positive. For
	// ReleaseSum it is recorded as metadata but does not affect the query.
	Participation int

	// Adjacency selects the sensitivity derivation when Sensitivity is zero:
	// dpmechanism.AdjacencyReplaceOne (2C/n for the mean, 2C for the sum)
	// or dpmechanism.AdjacencyAddRemove (C/n for the mean, C for the sum).
	// The zero value is AdjacencyReplaceOne.
	Adjacency dpmechanism.Adjacency

	// Sensitivity optionally overrides the derived L2 sensitivity of the
	// released query. When zero, it is derived from ClipNorm, Participation,
	// Adjacency, and ReleaseMode. An integrator that releases a different
	// query (for example a weighted mean with non-uniform weights) must set
	// this to the exact sensitivity of that query; the mechanism does not
	// inspect the data to verify it.
	Sensitivity float64

	// ReleaseMode selects ReleaseMean (default when empty) or ReleaseSum.
	ReleaseMode ReleaseMode

	// Selection is the selection policy. Only SelectionNone (or the empty
	// string) is accepted by the DP release path. A data-dependent selection
	// such as SelectionMultiKrum is rejected with ErrDataDependentSelection
	// because the averaging set would be chosen from the protected updates.
	Selection Selection

	// NoiseMultiplier is sigma / sensitivity, where sigma is the absolute
	// Gaussian standard deviation added to each coordinate of the released
	// statistic. It must be finite and positive.
	NoiseMultiplier float64

	// Rate is the Poisson subsampling rate used by the sampled-Gaussian
	// accountant. Zero selects 1.0 (no subsampling). This package does NOT
	// perform the sampling: the curator/coordinator must have already
	// selected a subset of roster slots independently of the update values
	// and must pass only those updates. Missing slots contribute zero, so
	// the denominator stays the fixed n. Supplying the full roster with
	// Rate < 1 makes the accountant understate the privacy cost; that
	// caller error is not detectable from the batch.
	Rate float64

	// Rand supplies the Gaussian randomness. It must be cryptographically
	// secure in production; nil selects crypto/rand. Deterministic readers
	// are for tests only.
	Rand io.Reader
}

// Validate checks the query configuration. It does not validate the ledger.
func (c Config) Validate() error {
	if c.Dimension <= 0 {
		return fmt.Errorf("dpwire: Dimension must be positive, got %d", c.Dimension)
	}
	if math.IsNaN(c.ClipNorm) || math.IsInf(c.ClipNorm, 0) || c.ClipNorm <= 0 {
		return fmt.Errorf("dpwire: ClipNorm must be finite and positive, got %g", c.ClipNorm)
	}
	if c.Participation <= 0 {
		return fmt.Errorf("dpwire: Participation must be positive, got %d", c.Participation)
	}
	switch c.Adjacency {
	case "", dpmechanism.AdjacencyReplaceOne, dpmechanism.AdjacencyAddRemove:
	default:
		return fmt.Errorf("dpwire: unknown Adjacency %q", c.Adjacency)
	}
	switch c.ReleaseMode {
	case "", ReleaseMean, ReleaseSum:
	default:
		return fmt.Errorf("dpwire: unknown ReleaseMode %q", c.ReleaseMode)
	}
	switch c.Selection {
	case "", SelectionNone:
	case SelectionMultiKrum:
		return fmt.Errorf("%w (got %q)", ErrDataDependentSelection, c.Selection)
	default:
		return fmt.Errorf("dpwire: unknown Selection %q", c.Selection)
	}
	if c.Sensitivity != 0 && (!isPositiveFinite(c.Sensitivity)) {
		return fmt.Errorf("dpwire: Sensitivity must be positive and finite when set, got %g", c.Sensitivity)
	}
	if math.IsNaN(c.NoiseMultiplier) || math.IsInf(c.NoiseMultiplier, 0) || c.NoiseMultiplier <= 0 {
		return fmt.Errorf("dpwire: NoiseMultiplier must be finite and positive, got %g", c.NoiseMultiplier)
	}
	if c.Rate != 0 && (math.IsNaN(c.Rate) || math.IsInf(c.Rate, 0) || c.Rate <= 0 || c.Rate > 1) {
		return fmt.Errorf("dpwire: Rate must be in (0,1] or 0, got %g", c.Rate)
	}
	return nil
}

// resolvedConfig is the validated query configuration with the sensitivity
// already derived. The Releaser owns one of these for its lifetime.
type resolvedConfig struct {
	cfg         Config
	sensitivity float64
	rate        float64
	releaseMode ReleaseMode
	adjacency   dpmechanism.Adjacency
}

func (r *Releaser) resolve() error {
	cfg := r.cfg
	if err := cfg.Validate(); err != nil {
		return err
	}
	mode := cfg.ReleaseMode
	if mode == "" {
		mode = ReleaseMean
	}
	adj := cfg.Adjacency
	if adj == "" {
		adj = dpmechanism.AdjacencyReplaceOne
	}
	rate := cfg.Rate
	if rate == 0 {
		rate = 1
	}

	sens := cfg.Sensitivity
	if sens == 0 {
		switch mode {
		case ReleaseMean:
			switch adj {
			case dpmechanism.AdjacencyAddRemove:
				sens = cfg.ClipNorm / float64(cfg.Participation)
			default:
				sens = 2 * cfg.ClipNorm / float64(cfg.Participation)
			}
		case ReleaseSum:
			switch adj {
			case dpmechanism.AdjacencyAddRemove:
				sens = cfg.ClipNorm
			default:
				sens = 2 * cfg.ClipNorm
			}
		}
	}
	if !isPositiveFinite(sens) {
		return fmt.Errorf("dpwire: resolved sensitivity is not positive and finite: %g", sens)
	}
	r.resolved = resolvedConfig{
		cfg:         cfg,
		sensitivity: sens,
		rate:        rate,
		releaseMode: mode,
		adjacency:   adj,
	}
	return nil
}

func isPositiveFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

// Step is the mechanism-step description handed to a Ledger. The Ledger owns
// delta and the RDP order, so they are not repeated here; the ledger computes
// the RDP from the sensitivity, noise multiplier, and rate and records exactly
// one step.
type Step struct {
	// Sensitivity is the L2 sensitivity of the released query.
	Sensitivity float64 `json:"sensitivity"`

	// NoiseMultiplier is sigma / sensitivity.
	NoiseMultiplier float64 `json:"noise_multiplier"`

	// Rate is the Poisson subsampling rate. Zero means 1.0.
	Rate float64 `json:"rate"`

	// Participation is the fixed roster size n.
	Participation int `json:"participation"`

	// InputCount is the number of updates actually supplied.
	InputCount int `json:"input_count"`

	// ClippedCount is the number of updates whose norm exceeded ClipNorm.
	ClippedCount int `json:"clipped_count"`

	// Adjacency is the adjacency relation used for the sensitivity.
	Adjacency string `json:"adjacency"`

	// Selection is the selection policy. It must be SelectionNone for the
	// DP path.
	Selection string `json:"selection"`
}

// CheckResult is the non-mutating answer to Precheck.
type CheckResult struct {
	// Allowed reports whether recording the step would keep the ledger within
	// its budget.
	Allowed bool

	// RDP is the step's RDP cost at the ledger's order.
	RDP float64

	// ProjectedEpsilon is the converted epsilon after adding RDP to the
	// current total, or +Inf when the step is not admissible.
	ProjectedEpsilon float64
}

// RecordResult is returned after a ledger step is committed.
type RecordResult struct {
	// Seq is the one-based audit sequence number of this record.
	Seq int64

	// RDP is the step's RDP cost at the ledger's order.
	RDP float64

	// Epsilon is the converted cumulative epsilon after this step.
	Epsilon float64

	// Steps is the ledger's step count after this step.
	Steps int

	// Alpha is the ledger's RDP order.
	Alpha float64

	// Delta is the ledger's target delta.
	Delta float64
}

// Snapshot is a read-only view of ledger state.
type Snapshot struct {
	Steps       int
	Epsilon     float64
	MaxEpsilon  float64
	Alpha       float64
	Delta       float64
	Exhausted   bool
	RecordCount int
}

// Record is the append-only audit record for one released step. It is a copy
// of the committed step; the ledger remains the source of truth for the budget.
type Record struct {
	Seq             int64
	RDP             float64
	Epsilon         float64
	Sensitivity     float64
	NoiseMultiplier float64
	Rate            float64
	Participation   int
	InputCount      int
	ClippedCount    int
	Adjacency       string
	Selection       string
}

// ReleaseResult is the output of a successful DP release. Vector is the only
// value the caller should treat as the released statistic; the remaining
// fields are the audit metadata needed to reproduce the ledger record.
type ReleaseResult struct {
	// Vector is the released fixed-denominator mean (or sum) plus noise.
	Vector []float64

	// Sensitivity is the L2 sensitivity of the released query.
	Sensitivity float64

	// NoiseMultiplier is sigma / sensitivity.
	NoiseMultiplier float64

	// Rate is the effective Poisson rate (0 in the input becomes 1).
	Rate float64

	// Participation is the fixed roster size n.
	Participation int

	// InputCount is the number of updates supplied.
	InputCount int

	// ClippedCount is the number of updates clipped to ClipNorm.
	ClippedCount int

	// Adjacency is the adjacency relation used for the sensitivity.
	Adjacency string

	// Selection is the selection policy; always SelectionNone on success.
	Selection string

	// RDP is the step's RDP cost at Alpha.
	RDP float64

	// Epsilon is the converted cumulative epsilon after this step.
	Epsilon float64

	// Steps is the ledger's step count after this step.
	Steps int

	// RecordSeq is the one-based audit sequence number.
	RecordSeq int64

	// Alpha is the ledger's RDP order.
	Alpha float64

	// Delta is the ledger's target delta.
	Delta float64
}

// Ledger is the single authority for privacy budget and the audit record of a
// released statistic. It must be safe for concurrent use.
//
// Precheck is non-mutating and advisory. It exists for planning, monitoring,
// and tests. Production release paths must use Record: Record performs the
// budget check and the audit append atomically under the ledger's lock, so a
// failed record never consumes budget and a concurrent release cannot slip
// between a check and a commit. Treating a successful Precheck as a reservation
// is a time-of-check/time-of-use bug.
type Ledger interface {
	// Precheck reports whether recording step would fit in the remaining
	// budget. It does not modify the ledger.
	Precheck(step Step) (CheckResult, error)

	// Record atomically checks the budget, commits the step exactly once, and
	// appends one audit record. If the step would exceed the budget it
	// returns ErrBudgetExhausted (or ErrLedgerFull when a record limit is
	// configured) and changes no state. If it returns a non-nil error, the
	// caller must not use a release for that step.
	Record(step Step) (RecordResult, error)

	// Snapshot returns a read-only view of the ledger's budget and step count.
	Snapshot() (Snapshot, error)

	// Records returns a copy of the append-only audit records, in commit
	// order. It is intended for audit and for tests that verify one record
	// per release and no double counting.
	Records() []Record
}

// ErrBudgetExhausted is returned when a step would take the ledger past its
// configured epsilon budget. The ledger is not modified.
var ErrBudgetExhausted = errors.New("dpwire: privacy budget exhausted")

// ErrLedgerFull is returned when a configured audit-record limit is reached.
var ErrLedgerFull = errors.New("dpwire: audit record limit reached")

// LedgerConfig configures the built-in accountant-backed ledger.
type LedgerConfig struct {
	// MaxEpsilon is the total (epsilon, delta) budget. The check is applied
	// to the converted epsilon, including the fixed conversion term at the
	// ledger's delta and alpha.
	MaxEpsilon float64

	// Delta is the target delta. It must be strictly between 0 and 1.
	Delta float64

	// Alpha is the RDP order. Zero selects DefaultAlpha (10).
	Alpha float64

	// MaxRecords caps the in-memory audit log. Zero means unbounded. A
	// production deployment should supply a durable Ledger implementation
	// rather than an unbounded in-memory log; when the cap is reached, Record
	// fails closed and releases nothing.
	MaxRecords int
}

// AccountantLedger is a Ledger backed by internal/dpmechanism's accountant
// plus an append-only in-memory audit log. It is the reference implementation
// for the spike; production should supply a durable implementation of Ledger
// (for example an append-only, fsynced, single-writer log) while keeping the
// same Precheck/Record/Snapshot contract.
type AccountantLedger struct {
	mu         sync.Mutex
	acc        *dpmechanism.Accountant
	alpha      float64
	delta      float64
	maxEpsilon float64
	maxRecords int
	records    []Record
}

// NewAccountantLedger creates the built-in ledger. It fails closed on an
// invalid budget, delta, alpha, or record limit.
func NewAccountantLedger(cfg LedgerConfig) (*AccountantLedger, error) {
	alpha := cfg.Alpha
	if alpha == 0 {
		alpha = DefaultAlpha
	}
	if math.IsNaN(alpha) || math.IsInf(alpha, 0) || alpha <= 1 {
		return nil, fmt.Errorf("dpwire: ledger Alpha must be finite and > 1, got %g", alpha)
	}
	if math.IsNaN(cfg.MaxEpsilon) || math.IsInf(cfg.MaxEpsilon, 0) || cfg.MaxEpsilon <= 0 {
		return nil, fmt.Errorf("dpwire: ledger MaxEpsilon must be finite and positive, got %g", cfg.MaxEpsilon)
	}
	if math.IsNaN(cfg.Delta) || math.IsInf(cfg.Delta, 0) || cfg.Delta <= 0 || cfg.Delta >= 1 {
		return nil, fmt.Errorf("dpwire: ledger Delta must be strictly between 0 and 1, got %g", cfg.Delta)
	}
	if cfg.MaxRecords < 0 {
		return nil, fmt.Errorf("dpwire: ledger MaxRecords must be non-negative, got %d", cfg.MaxRecords)
	}
	acc, err := dpmechanism.NewAccountant(cfg.MaxEpsilon, cfg.Delta, alpha)
	if err != nil {
		return nil, fmt.Errorf("dpwire: ledger accountant: %w", err)
	}
	return &AccountantLedger{
		acc:        acc,
		alpha:      alpha,
		delta:      cfg.Delta,
		maxEpsilon: cfg.MaxEpsilon,
		maxRecords: cfg.MaxRecords,
	}, nil
}

// mechanism builds the sampled-Gaussian step from a Step. It validates the
// step and applies the zero-rate convention.
func (l *AccountantLedger) mechanism(step Step) (*dpmechanism.SampledGaussian, error) {
	if !isPositiveFinite(step.Sensitivity) {
		return nil, fmt.Errorf("dpwire: step Sensitivity must be positive and finite, got %g", step.Sensitivity)
	}
	if !isPositiveFinite(step.NoiseMultiplier) {
		return nil, fmt.Errorf("dpwire: step NoiseMultiplier must be positive and finite, got %g", step.NoiseMultiplier)
	}
	rate := step.Rate
	if rate == 0 {
		rate = 1
	}
	if math.IsNaN(rate) || math.IsInf(rate, 0) || rate <= 0 || rate > 1 {
		return nil, fmt.Errorf("dpwire: step Rate must be in (0,1] or 0, got %g", rate)
	}
	if step.Participation <= 0 {
		return nil, fmt.Errorf("dpwire: step Participation must be positive, got %d", step.Participation)
	}
	if step.InputCount <= 0 {
		return nil, fmt.Errorf("dpwire: step InputCount must be positive, got %d", step.InputCount)
	}
	if step.ClippedCount < 0 || step.ClippedCount > step.InputCount {
		return nil, fmt.Errorf("dpwire: step ClippedCount %d is out of range for %d inputs",
			step.ClippedCount, step.InputCount)
	}
	if step.Selection != "" && step.Selection != string(SelectionNone) {
		return nil, fmt.Errorf("%w (step selection %q)", ErrDataDependentSelection, step.Selection)
	}
	sigma := step.NoiseMultiplier * step.Sensitivity
	sg, err := dpmechanism.NewSampledGaussian(step.Sensitivity, sigma, l.delta, rate)
	if err != nil {
		return nil, fmt.Errorf("dpwire: build sampled-Gaussian step: %w", err)
	}
	return sg, nil
}

// rdpFor evaluates the step's RDP at the ledger's order.
func (l *AccountantLedger) rdpFor(sg *dpmechanism.SampledGaussian) (float64, error) {
	rdp, err := sg.RDP(l.alpha)
	if err != nil {
		return 0, fmt.Errorf("dpwire: evaluate step RDP: %w", err)
	}
	if math.IsNaN(rdp) || math.IsInf(rdp, 0) || rdp < 0 {
		return 0, fmt.Errorf("dpwire: step RDP is not finite and non-negative: %g", rdp)
	}
	return rdp, nil
}

// Precheck reports whether recording step would fit in the remaining budget.
// It does not modify the ledger.
func (l *AccountantLedger) Precheck(step Step) (CheckResult, error) {
	sg, err := l.mechanism(step)
	if err != nil {
		return CheckResult{}, err
	}
	rdp, err := l.rdpFor(sg)
	if err != nil {
		return CheckResult{}, err
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	if l.maxRecords > 0 && len(l.records) >= l.maxRecords {
		return CheckResult{}, fmt.Errorf("%w: %d", ErrLedgerFull, l.maxRecords)
	}
	ok, projected := l.acc.Inner().CanRecordRDP(rdp)
	if !ok {
		return CheckResult{Allowed: false, RDP: rdp, ProjectedEpsilon: projected}, nil
	}
	return CheckResult{Allowed: true, RDP: rdp, ProjectedEpsilon: projected}, nil
}

// Record atomically checks the budget, commits the step, and appends one audit
// record. It is the only method a release path should use to spend budget.
func (l *AccountantLedger) Record(step Step) (RecordResult, error) {
	sg, err := l.mechanism(step)
	if err != nil {
		return RecordResult{}, err
	}
	rdp, err := l.rdpFor(sg)
	if err != nil {
		return RecordResult{}, err
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	if l.maxRecords > 0 && len(l.records) >= l.maxRecords {
		return RecordResult{}, fmt.Errorf("%w: %d", ErrLedgerFull, l.maxRecords)
	}
	ok, projected := l.acc.Inner().CanRecordRDP(rdp)
	if !ok {
		return RecordResult{}, fmt.Errorf("%w: next step would reach epsilon %.6g > budget %.6g",
			ErrBudgetExhausted, projected, l.maxEpsilon)
	}
	if err := l.acc.Record(sg); err != nil {
		// The check above and Record are under the same lock, so this can only
		// fail on an internal invariant; fail closed without appending.
		return RecordResult{}, fmt.Errorf("dpwire: ledger record rejected: %w", err)
	}

	rec := Record{
		Seq:             int64(len(l.records) + 1),
		RDP:             rdp,
		Epsilon:         l.acc.Epsilon(),
		Sensitivity:     step.Sensitivity,
		NoiseMultiplier: step.NoiseMultiplier,
		Rate:            sg.Rate,
		Participation:   step.Participation,
		InputCount:      step.InputCount,
		ClippedCount:    step.ClippedCount,
		Adjacency:       step.Adjacency,
		Selection:       step.Selection,
	}
	l.records = append(l.records, rec)
	return RecordResult{
		Seq:     rec.Seq,
		RDP:     rec.RDP,
		Epsilon: rec.Epsilon,
		Steps:   len(l.records),
		Alpha:   l.alpha,
		Delta:   l.delta,
	}, nil
}

// Snapshot returns a read-only view of the ledger.
func (l *AccountantLedger) Snapshot() (Snapshot, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return Snapshot{
		Steps:       len(l.records),
		Epsilon:     l.acc.Epsilon(),
		MaxEpsilon:  l.maxEpsilon,
		Alpha:       l.alpha,
		Delta:       l.delta,
		Exhausted:   l.acc.Epsilon() > l.maxEpsilon,
		RecordCount: len(l.records),
	}, nil
}

// Records returns a copy of the audit records in commit order.
func (l *AccountantLedger) Records() []Record {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]Record, len(l.records))
	copy(out, l.records)
	return out
}

// Releaser applies a fixed configuration to a Ledger. The zero value is not
// usable; construct one with NewReleaser.
type Releaser struct {
	cfg      Config
	resolved resolvedConfig
	ledger   Ledger
}

// NewReleaser validates cfg and binds it to ledger. The ledger must not be nil.
func NewReleaser(cfg Config, ledger Ledger) (*Releaser, error) {
	if ledger == nil {
		return nil, errors.New("dpwire: nil Ledger")
	}
	r := &Releaser{cfg: cfg, ledger: ledger}
	if err := r.resolve(); err != nil {
		return nil, err
	}
	return r, nil
}

// ReleaseWithDP clips every update to Config.ClipNorm, forms the configured
// fixed-denominator query, adds one Gaussian (or Poisson-sampled-Gaussian)
// noise draw, and records exactly one ledger step. It returns the released
// vector only when the ledger committed the step.
//
// The function is fail-closed: on any error it returns a zero ReleaseResult and
// a non-nil error, and it must not be retried with the same updates without
// accounting for the fact that no step was committed. A returned error means
// no budget was consumed by this call (except for a ledger that records after
// the fact, which this implementation does not do).
//
// Config.Selection must be SelectionNone. Data-dependent selection is
// rejected with ErrDataDependentSelection before any noise is sampled.
func (r *Releaser) ReleaseWithDP(ctx context.Context, updates [][]float64) (ReleaseResult, error) {
	return r.release(ctx, updates)
}

// AggregateDP is a one-shot convenience wrapper around NewReleaser followed by
// ReleaseWithDP. The Ledger carries the budget across calls, so a caller may
// reuse one ledger with many AggregateDP calls.
func AggregateDP(ctx context.Context, ledger Ledger, cfg Config, updates [][]float64) (ReleaseResult, error) {
	rel, err := NewReleaser(cfg, ledger)
	if err != nil {
		return ReleaseResult{}, err
	}
	return rel.ReleaseWithDP(ctx, updates)
}

func (r *Releaser) release(ctx context.Context, updates [][]float64) (ReleaseResult, error) {
	if err := ctx.Err(); err != nil {
		return ReleaseResult{}, err
	}
	if r.resolved.cfg.Selection != "" && r.resolved.cfg.Selection != SelectionNone {
		return ReleaseResult{}, fmt.Errorf("%w (got %q)", ErrDataDependentSelection, r.resolved.cfg.Selection)
	}
	if len(updates) == 0 {
		return ReleaseResult{}, errors.New("dpwire: no updates supplied")
	}
	if r.resolved.releaseMode == ReleaseMean && len(updates) > r.resolved.cfg.Participation {
		return ReleaseResult{}, fmt.Errorf(
			"dpwire: %d updates exceed the fixed participation roster of %d; extra updates would change the fixed-denominator query",
			len(updates), r.resolved.cfg.Participation)
	}

	dim := r.resolved.cfg.Dimension
	clipped := make([][]float64, len(updates))
	clippedCount := 0
	for i, update := range updates {
		if len(update) != dim {
			return ReleaseResult{}, fmt.Errorf("dpwire: update %d has dimension %d, want %d", i, len(update), dim)
		}
		// Reject non-finite components before clipping. dpmechanism.GradientNorm
		// can return 0 for a vector whose largest absolute component is NaN
		// (NaN comparisons are false), which would let a silent zero-norm
		// shortcut through ClipVector; fail closed here instead.
		for j, value := range update {
			if math.IsNaN(value) || math.IsInf(value, 0) {
				return ReleaseResult{}, fmt.Errorf("dpwire: update %d component %d is not finite", i, j)
			}
		}
		vector, _, wasClipped, err := dpmechanism.ClipVector(update, r.resolved.cfg.ClipNorm)
		if err != nil {
			return ReleaseResult{}, fmt.Errorf("dpwire: clip update %d: %w", i, err)
		}
		if wasClipped {
			clippedCount++
		}
		clipped[i] = vector
	}

	// Form the un-noised query in the released domain: the fixed-denominator
	// mean, or the raw sum. Adding noise here means the Step's sensitivity and
	// noise multiplier describe the exact released statistic.
	query := make([]float64, dim)
	for _, vector := range clipped {
		for i := 0; i < dim; i++ {
			query[i] += vector[i]
		}
	}
	if r.resolved.releaseMode == ReleaseMean {
		scale := 1 / float64(r.resolved.cfg.Participation)
		for i := range query {
			query[i] *= scale
		}
	}

	sigma := r.resolved.cfg.NoiseMultiplier * r.resolved.sensitivity
	noise, err := dpmechanism.GaussianNoise(dim, sigma, r.resolved.cfg.Rand)
	if err != nil {
		return ReleaseResult{}, fmt.Errorf("dpwire: sample Gaussian noise: %w", err)
	}
	released := make([]float64, dim)
	for i := range query {
		released[i] = query[i] + noise[i]
	}

	step := Step{
		Sensitivity:     r.resolved.sensitivity,
		NoiseMultiplier: r.resolved.cfg.NoiseMultiplier,
		Rate:            r.resolved.rate,
		Participation:   r.resolved.cfg.Participation,
		InputCount:      len(updates),
		ClippedCount:    clippedCount,
		Adjacency:       string(r.resolved.adjacency),
		Selection:       string(SelectionNone),
	}
	recorded, err := r.ledger.Record(step)
	if err != nil {
		// Fail closed. The noisy vector is discarded and no budget was
		// committed by this call.
		return ReleaseResult{}, fmt.Errorf("dpwire: commit release: %w", err)
	}

	return ReleaseResult{
		Vector:          released,
		Sensitivity:     r.resolved.sensitivity,
		NoiseMultiplier: r.resolved.cfg.NoiseMultiplier,
		Rate:            stepRate(step.Rate),
		Participation:   r.resolved.cfg.Participation,
		InputCount:      len(updates),
		ClippedCount:    clippedCount,
		Adjacency:       step.Adjacency,
		Selection:       step.Selection,
		RDP:             recorded.RDP,
		Epsilon:         recorded.Epsilon,
		Steps:           recorded.Steps,
		RecordSeq:       recorded.Seq,
		Alpha:           recorded.Alpha,
		Delta:           recorded.Delta,
	}, nil
}

func stepRate(rate float64) float64 {
	if rate == 0 {
		return 1
	}
	return rate
}
