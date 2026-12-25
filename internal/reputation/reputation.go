// Package reputation implements an opt-in client reputation and trusted-reference
// layer for Byzantine-robust federated aggregation.
//
// The layer is deliberately conservative: a single-round outlier is downweighted,
// while quarantine requires cumulative evidence (persistent low-variance offset,
// persistent norm outlier, or a tight collusion group). It is runtime policy, not
// a Lean theorem, and it never changes the default mean-of-Krum behavior unless
// the caller opts in.
package reputation

import (
	"fmt"
	"math"
	"sort"
	"sync"
)

// Mode selects how the reference vector is obtained.
type Mode string

const (
	// ModeTrusted requires an explicit trusted reference (for example, a clean
	// curator replay or a server-held root-dataset update). Apply fails closed
	// when none is set; it never silently substitutes a batch median.
	ModeTrusted Mode = "trusted"
	// ModeProvisional derives a robust reference from the batch (coordinate-wise
	// median by default) and may refresh it under the configured policy.
	ModeProvisional Mode = "provisional"
)

// Action is the per-client decision for the current round.
type Action string

const (
	// ActionAccept leaves the client's weight at 1.
	ActionAccept Action = "accept"
	// ActionDownweight keeps the client in the batch but reduces its weight.
	// This is used for a single-round signal so one noisy/non-IID update cannot
	// cause a hard ban.
	ActionDownweight Action = "downweight"
	// ActionQuarantine excludes the client from the aggregate for this round.
	// Quarantine requires cumulative evidence or a collusion group.
	ActionQuarantine Action = "quarantine"
)

// Config controls the reputation tracker. Zero values are invalid; use
// DefaultConfig and override the fields you need.
type Config struct {
	Mode Mode

	// Window is the number of historical updates retained per client.
	Window int
	// MinHistory is the number of observations required before a cumulative
	// quarantine decision is allowed. A value of 0 would quarantine on the
	// current round; the default avoids that.
	MinHistory int
	// MaxReferenceResidual is the normalized L2 distance from the reference at
	// which a single-round outlier is downweighted. Values above 1 are very
	// permissive; values below the honest spread cause false positives.
	MaxReferenceResidual float64
	// MaxDispersion is the maximum normalized within-client variance for the
	// "tight low-variance shifted cluster" heuristic. It is relative to the
	// squared norm of the client's historical mean.
	MaxDispersion float64
	// MinCumulativeBias is the minimum normalized offset of a client's historical
	// mean from the reference required for the low-variance/bias quarantine.
	MinCumulativeBias float64
	// CollusionCosine is the cosine threshold for grouping clients with nearly
	// identical historical means.
	CollusionCosine float64
	// DownweightWeight is the weight assigned to a downweighted client.
	DownweightWeight float64
	// UpdateReferenceEvery > 0 refreshes a provisional reference every N rounds.
	// Trusted references are never refreshed.
	UpdateReferenceEvery int
	// EnableReferenceOutlier controls the single-round residual downweight and
	// the persistent-norm-outlier quarantine.
	EnableReferenceOutlier bool
	// EnableLowVariance controls the tight low-variance persistent-offset
	// quarantine.
	EnableLowVariance bool
	// EnableCollusion controls the tight identical/historical-mean group
	// quarantine.
	EnableCollusion bool
}

// DefaultConfig returns a conservative starting point. The values are empirical
// defaults, not universal guarantees; the benchmark reports the sensitivity.
func DefaultConfig() Config {
	return Config{
		Mode:                   ModeProvisional,
		Window:                 8,
		MinHistory:             4,
		MaxReferenceResidual:   1.0,
		MaxDispersion:          0.001,
		MinCumulativeBias:      0.02,
		CollusionCosine:        0.999,
		DownweightWeight:       0.1,
		UpdateReferenceEvery:   0,
		EnableReferenceOutlier: true,
		EnableLowVariance:      true,
		EnableCollusion:        true,
	}
}

// Point is one stored update and its residual against the reference active for
// that round.
type Point struct {
	Vector   []float64
	Round    int
	Residual float64
}

// Decision is the per-client outcome for one round.
type Decision struct {
	Node       string  `json:"node"`
	Action     Action  `json:"action"`
	Weight     float64 `json:"weight"`
	Score      float64 `json:"score"`
	Cosine     float64 `json:"cosine"`
	Residual   float64 `json:"residual"`
	Bias       float64 `json:"bias"`
	Dispersion float64 `json:"dispersion"`
	Reason     string  `json:"reason,omitempty"`
	HistoryLen int     `json:"history_len"`
}

// Result is the outcome of scoring one batch.
type Result struct {
	Decisions      []Decision `json:"decisions"`
	Reference      []float64  `json:"reference"`
	ReferenceMode  string     `json:"reference_mode"`
	Quarantined    []string   `json:"quarantined"`
	Accepted       []string   `json:"accepted"`
	Downweighted   []string   `json:"downweighted"`
	ReferenceRound int        `json:"reference_round"`
}

// Decision returns the decision for node, or the zero Decision if the node was
// not in the batch (for example, it was already filtered by Multi-Krum before
// the reputation layer saw it).
func (r Result) Decision(node string) Decision {
	for _, d := range r.Decisions {
		if d.Node == node {
			return d
		}
	}
	return Decision{}
}

// Tracker scores batches against a trusted or provisional reference and keeps
// per-client history. It is safe for concurrent use; the orchestrator's batch
// mutex also serializes it.
type Tracker struct {
	cfg           Config
	mu            sync.Mutex
	history       map[string][]Point
	reference     []float64
	referenceMode string
	last          map[string]Decision
	rounds        int
}

// New validates cfg and returns an empty tracker.
func New(cfg Config) (*Tracker, error) {
	if cfg.Mode != ModeTrusted && cfg.Mode != ModeProvisional {
		return nil, fmt.Errorf("reputation mode %q must be %q or %q", cfg.Mode, ModeTrusted, ModeProvisional)
	}
	if cfg.Window < 1 {
		return nil, fmt.Errorf("reputation Window must be >= 1 (got %d)", cfg.Window)
	}
	if cfg.MinHistory < 0 {
		return nil, fmt.Errorf("reputation MinHistory must be >= 0 (got %d)", cfg.MinHistory)
	}
	if cfg.MaxReferenceResidual <= 0 {
		return nil, fmt.Errorf("reputation MaxReferenceResidual must be > 0 (got %v)", cfg.MaxReferenceResidual)
	}
	if cfg.MaxDispersion < 0 {
		return nil, fmt.Errorf("reputation MaxDispersion must be >= 0 (got %v)", cfg.MaxDispersion)
	}
	if cfg.MinCumulativeBias < 0 {
		return nil, fmt.Errorf("reputation MinCumulativeBias must be >= 0 (got %v)", cfg.MinCumulativeBias)
	}
	if cfg.CollusionCosine < -1 || cfg.CollusionCosine > 1 {
		return nil, fmt.Errorf("reputation CollusionCosine must be in [-1,1] (got %v)", cfg.CollusionCosine)
	}
	if cfg.DownweightWeight < 0 || cfg.DownweightWeight >= 1 {
		return nil, fmt.Errorf("reputation DownweightWeight must be in [0,1) (got %v)", cfg.DownweightWeight)
	}
	if cfg.UpdateReferenceEvery < 0 {
		return nil, fmt.Errorf("reputation UpdateReferenceEvery must be >= 0 (got %d)", cfg.UpdateReferenceEvery)
	}
	return &Tracker{
		cfg:           cfg,
		history:       make(map[string][]Point),
		referenceMode: string(cfg.Mode),
		last:          make(map[string]Decision),
	}, nil
}

// SetReference installs an explicit trusted reference and clears history so a
// switch from provisional to trusted cannot mix reference regimes.
func (t *Tracker) SetReference(vector []float64) error {
	if t == nil {
		return fmt.Errorf("nil reputation tracker")
	}
	if len(vector) == 0 {
		return fmt.Errorf("trusted reference must be non-empty")
	}
	for i, v := range vector {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return fmt.Errorf("trusted reference component %d is %v", i, v)
		}
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.reference = append([]float64(nil), vector...)
	t.referenceMode = string(ModeTrusted)
	t.history = make(map[string][]Point)
	t.last = make(map[string]Decision)
	return nil
}

// Apply scores one batch and updates history. It returns the per-client
// decisions, the reference used, and the quarantine/downweight lists.
func (t *Tracker) Apply(nodes []string, vectors [][]float64, round int) (Result, error) {
	if t == nil {
		return Result{}, fmt.Errorf("nil reputation tracker")
	}
	if round < 0 {
		return Result{}, fmt.Errorf("reputation round must be >= 0 (got %d)", round)
	}
	if len(nodes) == 0 {
		return Result{}, fmt.Errorf("reputation batch has no clients")
	}
	if len(nodes) != len(vectors) {
		return Result{}, fmt.Errorf("reputation nodes=%d vectors=%d must match", len(nodes), len(vectors))
	}
	dim := 0
	for i, v := range vectors {
		if i == 0 {
			dim = len(v)
			if dim == 0 {
				return Result{}, fmt.Errorf("reputation updates must be non-empty")
			}
		} else if len(v) != dim {
			return Result{}, fmt.Errorf("reputation update %d has dimension %d, want %d", i, len(v), dim)
		}
		for j, x := range v {
			if math.IsNaN(x) || math.IsInf(x, 0) {
				return Result{}, fmt.Errorf("reputation update %d component %d is %v; refusing to aggregate non-finite input", i, j, x)
			}
		}
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	if t.reference != nil && len(t.reference) != dim {
		return Result{}, fmt.Errorf("reputation reference dimension %d != update dimension %d", len(t.reference), dim)
	}

	if t.reference == nil {
		if t.cfg.Mode == ModeTrusted {
			return Result{}, fmt.Errorf("trusted reputation mode requires SetReference; refusing to filter without a trusted reference")
		}
		t.reference = coordinateMedian(vectors)
		t.referenceMode = string(ModeProvisional)
		t.rounds = round
	} else if t.cfg.Mode == ModeProvisional && t.cfg.UpdateReferenceEvery > 0 && round%t.cfg.UpdateReferenceEvery == 0 {
		t.reference = coordinateMedian(vectors)
		t.referenceMode = string(ModeProvisional)
		t.rounds = round
	} else {
		t.rounds = round
	}

	refNorm := vectorNorm(t.reference)
	if refNorm == 0 || math.IsInf(refNorm, 0) || math.IsNaN(refNorm) {
		return Result{}, fmt.Errorf("reputation reference has invalid norm %v", refNorm)
	}

	// Append the current observation and trim the per-client window.
	for i, node := range nodes {
		pts := t.history[node]
		pts = append(pts, Point{Vector: append([]float64(nil), vectors[i]...), Round: round})
		if len(pts) > t.cfg.Window {
			pts = pts[len(pts)-t.cfg.Window:]
		}
		t.history[node] = pts
	}

	type scored struct {
		node       string
		point      Point
		mean       []float64
		dispersion float64
		bias       float64
		residual   float64
		cosine     float64
	}
	scoredList := make([]scored, len(nodes))
	for i, node := range nodes {
		pts := t.history[node]
		mean := make([]float64, dim)
		for _, p := range pts {
			for j := 0; j < dim; j++ {
				mean[j] += p.Vector[j]
			}
		}
		for j := range mean {
			mean[j] /= float64(len(pts))
		}
		ss := 0.0
		for _, p := range pts {
			for j := 0; j < dim; j++ {
				d := p.Vector[j] - mean[j]
				ss += d * d
			}
		}
		dispersion := ss / (float64(len(pts)) * float64(dim) * (dot(t.reference, t.reference) + 1e-12))
		bias := vectorNorm(sub(mean, t.reference)) / refNorm
		residual := vectorNorm(sub(vectors[i], t.reference)) / refNorm
		cosine := cosine(vectors[i], t.reference)
		scoredList[i] = scored{node: node, point: Point{Vector: vectors[i], Round: round, Residual: residual}, mean: mean, dispersion: dispersion, bias: bias, residual: residual, cosine: cosine}
	}

	// Collusion grouping: nearly identical historical means with low
	// dispersion. Only compute pairwise for small batches; large deployments
	// should use a sampled/gridded detector, because O(n^2) is not scalable.
	collusion := make(map[string]bool, len(nodes))
	if len(nodes) <= 64 {
		for i := 0; i < len(scoredList); i++ {
			for j := i + 1; j < len(scoredList); j++ {
				a, b := scoredList[i], scoredList[j]
				if a.dispersion >= t.cfg.MaxDispersion || b.dispersion >= t.cfg.MaxDispersion {
					continue
				}
				if cosine(a.mean, b.mean) >= t.cfg.CollusionCosine {
					collusion[a.node] = true
					collusion[b.node] = true
				}
			}
		}
	}

	decisions := make([]Decision, len(nodes))
	quarantined := make([]string, 0, len(nodes))
	accepted := make([]string, 0, len(nodes))
	downweighted := make([]string, 0, len(nodes))
	for i, s := range scoredList {
		d := Decision{Node: s.node, Cosine: s.cosine, Residual: s.residual, Bias: s.bias, Dispersion: s.dispersion, HistoryLen: len(t.history[s.node])}
		action := ActionAccept
		reason := ""

		// A single-round clear outlier is never a hard ban. It is downweighted
		// unless the same extreme persists for MinHistory observations.
		persistentOutlier := len(t.history[s.node]) >= t.cfg.MinHistory
		if persistentOutlier {
			start := len(t.history[s.node]) - t.cfg.MinHistory
			if start < 0 {
				start = 0
			}
			for _, p := range t.history[s.node][start:] {
				if p.Residual <= t.cfg.MaxReferenceResidual {
					persistentOutlier = false
					break
				}
			}
		}

		switch {
		case t.cfg.EnableReferenceOutlier && persistentOutlier:
			action = ActionQuarantine
			reason = "persistent norm outlier"
		case t.cfg.EnableLowVariance && s.dispersion < t.cfg.MaxDispersion && s.bias > t.cfg.MinCumulativeBias && len(t.history[s.node]) >= t.cfg.MinHistory:
			action = ActionQuarantine
			reason = "low-variance persistent offset"
		case t.cfg.EnableCollusion && collusion[s.node] && s.dispersion < t.cfg.MaxDispersion && s.bias > t.cfg.MinCumulativeBias && len(t.history[s.node]) >= t.cfg.MinHistory:
			action = ActionQuarantine
			reason = "tight collusion cluster"
		case t.cfg.EnableReferenceOutlier && s.residual > t.cfg.MaxReferenceResidual:
			action = ActionDownweight
			reason = "single-round residual outlier"
		}

		if action == ActionQuarantine {
			d.Weight = 0
			quarantined = append(quarantined, s.node)
		} else if action == ActionDownweight {
			d.Weight = t.cfg.DownweightWeight
			downweighted = append(downweighted, s.node)
		} else {
			d.Weight = 1
			accepted = append(accepted, s.node)
		}
		d.Action = action
		d.Reason = reason
		// Score is diagnostic: higher is more trustworthy. It is not a
		// probability and must not be read as a calibrated confidence.
		d.Score = 1.0
		if t.cfg.MaxReferenceResidual > 0 {
			d.Score -= 0.5 * math.Min(1, s.residual/t.cfg.MaxReferenceResidual)
		}
		d.Score -= 0.25 * math.Min(1, s.bias/0.5)
		if action == ActionQuarantine {
			d.Score = math.Min(d.Score, 0.25)
		} else if action == ActionDownweight {
			d.Score = math.Min(d.Score, 0.5)
		}
		decisions[i] = d
		t.last[s.node] = d
	}

	return Result{
		Decisions:      decisions,
		Reference:      append([]float64(nil), t.reference...),
		ReferenceMode:  t.referenceMode,
		Quarantined:    quarantined,
		Accepted:       accepted,
		Downweighted:   downweighted,
		ReferenceRound: t.rounds,
	}, nil
}

// LastDecision returns the most recent decision for a node, if any.
func (t *Tracker) LastDecision(node string) (Decision, bool) {
	if t == nil {
		return Decision{}, false
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	d, ok := t.last[node]
	return d, ok
}

// WeightedMean returns the weighted mean of a matrix. Weights must be finite,
// non-negative, and have positive sum. It is used after reputation quarantine/
// downweighting so the aggregate cannot silently fall back to an unweighted mean.
func WeightedMean(updates [][]float64, weights []float64) ([]float64, error) {
	if len(updates) == 0 {
		return nil, fmt.Errorf("weighted mean requires at least one update")
	}
	if len(weights) != len(updates) {
		return nil, fmt.Errorf("weighted mean weights=%d updates=%d must match", len(weights), len(updates))
	}
	dim := len(updates[0])
	if dim == 0 {
		return nil, fmt.Errorf("weighted mean updates must be non-empty")
	}
	sum := 0.0
	out := make([]float64, dim)
	for i, u := range updates {
		if len(u) != dim {
			return nil, fmt.Errorf("weighted mean update %d has dimension %d, want %d", i, len(u), dim)
		}
		if weights[i] < 0 || math.IsNaN(weights[i]) || math.IsInf(weights[i], 0) {
			return nil, fmt.Errorf("weighted mean weight %d is invalid (%v)", i, weights[i])
		}
		sum += weights[i]
		for j, v := range u {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return nil, fmt.Errorf("weighted mean update %d component %d is non-finite", i, j)
			}
			out[j] += weights[i] * v
		}
	}
	if sum == 0 || math.IsInf(sum, 0) || math.IsNaN(sum) {
		return nil, fmt.Errorf("weighted mean has zero/non-finite weight sum")
	}
	for j := range out {
		out[j] /= sum
		if math.IsNaN(out[j]) || math.IsInf(out[j], 0) {
			return nil, fmt.Errorf("weighted mean component %d is non-finite", j)
		}
	}
	return out, nil
}

func coordinateMedian(values [][]float64) []float64 {
	n := len(values)
	dim := len(values[0])
	out := make([]float64, dim)
	for j := 0; j < dim; j++ {
		col := make([]float64, n)
		for i := 0; i < n; i++ {
			col[i] = values[i][j]
		}
		sort.Float64s(col)
		if n%2 == 1 {
			out[j] = col[n/2]
		} else {
			out[j] = (col[n/2-1] + col[n/2]) / 2
		}
	}
	return out
}

func vectorNorm(v []float64) float64 {
	sum := 0.0
	for _, x := range v {
		sum += x * x
	}
	return math.Sqrt(sum)
}

func dot(a, b []float64) float64 {
	sum := 0.0
	for i := range a {
		sum += a[i] * b[i]
	}
	return sum
}

func sub(a, b []float64) []float64 {
	out := make([]float64, len(a))
	for i := range a {
		out[i] = a[i] - b[i]
	}
	return out
}

func cosine(a, b []float64) float64 {
	da, db := vectorNorm(a), vectorNorm(b)
	if da == 0 || db == 0 {
		return 0
	}
	return dot(a, b) / (da * db)
}
