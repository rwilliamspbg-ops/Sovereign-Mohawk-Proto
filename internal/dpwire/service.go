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

package dpwire

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"strings"
	"time"
	"unicode"

	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/dpmechanism"
)

// ServiceConfig configures the production HTTP DP release endpoint. The
// service is the authoritative fixed-participation path: it accepts a batch
// of updates from a pinned roster, clips each to ClipNorm, forms the
// fixed-denominator mean over the full roster size (missing slots are
// zero), adds one Gaussian step, and commits exactly one ledger record
// before returning the vector.
//
// The service intentionally supports ReleaseMean only. The library also
// provides ReleaseSum for operators who cannot pin a roster; the production
// service does not expose a mode that would let a caller choose a
// data-dependent averaging set or a data-dependent denominator.
type ServiceConfig struct {
	// Roster is the fixed set of client slots. The roster and its size n
	// must be fixed by protocol before the first release. The roster is
	// not derived from update values. Every accepted update must name a
	// roster member, and a member may appear at most once per release.
	Roster []string

	// Dimension is the length of every gradient vector.
	Dimension int

	// ClipNorm is the per-update L2 clipping bound C.
	ClipNorm float64

	// NoiseMultiplier is sigma / sensitivity. It must be positive and finite.
	NoiseMultiplier float64

	// Sensitivity optionally overrides the derived L2 sensitivity. When
	// zero, the exact 2C/n (replace-one) or C/n (add-remove) value is
	// derived. An explicit override is trusted by the mechanism; see
	// docs/DP_PRODUCTION_POLICY.md section 4.1.
	Sensitivity float64

	// Adjacency selects the derived sensitivity when Sensitivity is zero.
	// The zero value is AdjacencyReplaceOne.
	Adjacency dpmechanism.Adjacency

	// Rate is the Poisson subsampling rate. Zero selects 1.0 (no
	// subsampling). The roster and denominator n do not change.
	Rate float64

	// Ledger is the single authority for budget and audit records. A
	// production deployment must supply a durable implementation such as
	// FileLedger; the in-memory AccountantLedger is a reference only.
	Ledger Ledger

	// Rand supplies Gaussian randomness. Nil selects crypto/rand, which is
	// required in production. A non-nil reader is for tests only.
	Rand io.Reader

	// Selection is the selection policy. Only SelectionNone is accepted;
	// constructing a service with data-dependent selection fails closed.
	Selection Selection

	// Logger receives structured release metadata. Nil uses the standard
	// logger. Logs never contain gradients, norms, or released vectors.
	Logger *log.Logger

	// MaxBodyBytes bounds the HTTP request body. Zero selects 8 MiB.
	MaxBodyBytes int64
}

// Service is a production DP release endpoint. It is safe for concurrent
// use; the ledger serializes commits.
type Service struct {
	cfg      ServiceConfig
	releaser *Releaser
	ledger   Ledger
	logger   *log.Logger
	mux      http.Handler
}

type releaseRequest struct {
	ReleaseID string          `json:"release_id"`
	Selection string          `json:"selection"`
	Updates   []releaseUpdate `json:"updates"`
}

type releaseUpdate struct {
	NodeID string    `json:"node_id"`
	Grads  []float64 `json:"grads"`
}

type releaseResponse struct {
	Status          string    `json:"status"`
	Vector          []float64 `json:"vector"`
	ReleaseID       string    `json:"release_id"`
	RecordSeq       int64     `json:"record_seq"`
	Steps           int       `json:"steps"`
	Epsilon         float64   `json:"epsilon"`
	Sensitivity     float64   `json:"sensitivity"`
	NoiseMultiplier float64   `json:"noise_multiplier"`
	Rate            float64   `json:"rate"`
	Participation   int       `json:"participation"`
	InputCount      int       `json:"input_count"`
	ClippedCount    int       `json:"clipped_count"`
	Alpha           float64   `json:"alpha"`
	Delta           float64   `json:"delta"`
	Selection       string    `json:"selection"`
}

type releaseError struct {
	Status string `json:"status"`
	Error  string `json:"error"`
	Code   string `json:"code"`
}

// NewService validates the configuration and binds a Releaser to the
// ledger. It fails closed on data-dependent selection, an empty or
// non-positive roster/dimension/clip/noise configuration, or a nil ledger.
func NewService(cfg ServiceConfig, ledger Ledger) (*Service, error) {
	if ledger == nil {
		return nil, errors.New("dpwire: nil Ledger")
	}
	roster := normalizeRoster(cfg.Roster)
	if len(roster) == 0 {
		return nil, errors.New("dpwire: ServiceConfig.Roster must not be empty")
	}
	if cfg.Dimension <= 0 {
		return nil, fmt.Errorf("dpwire: ServiceConfig.Dimension must be positive, got %d", cfg.Dimension)
	}
	if !isPositiveFinite(cfg.ClipNorm) {
		return nil, fmt.Errorf("dpwire: ServiceConfig.ClipNorm must be finite and positive, got %g", cfg.ClipNorm)
	}
	if !isPositiveFinite(cfg.NoiseMultiplier) {
		return nil, fmt.Errorf("dpwire: ServiceConfig.NoiseMultiplier must be finite and positive, got %g", cfg.NoiseMultiplier)
	}
	if cfg.Sensitivity != 0 && !isPositiveFinite(cfg.Sensitivity) {
		return nil, fmt.Errorf("dpwire: ServiceConfig.Sensitivity must be positive and finite when set, got %g", cfg.Sensitivity)
	}
	if cfg.Selection != "" && cfg.Selection != SelectionNone {
		return nil, fmt.Errorf("%w (service selection %q)", ErrDataDependentSelection, cfg.Selection)
	}
	if cfg.Rate < 0 || (!isPositiveFinite(cfg.Rate) && cfg.Rate != 0) || cfg.Rate > 1 {
		return nil, fmt.Errorf("dpwire: ServiceConfig.Rate must be in [0,1], got %g", cfg.Rate)
	}

	wireCfg := Config{
		Dimension:       cfg.Dimension,
		ClipNorm:        cfg.ClipNorm,
		Participation:   len(roster),
		Adjacency:       cfg.Adjacency,
		Sensitivity:     cfg.Sensitivity,
		ReleaseMode:     ReleaseMean,
		Selection:       SelectionNone,
		NoiseMultiplier: cfg.NoiseMultiplier,
		Rate:            cfg.Rate,
		Rand:            cfg.Rand,
	}
	cfg.Roster = roster
	releaser, err := NewReleaser(wireCfg, ledger)
	if err != nil {
		return nil, fmt.Errorf("dpwire: configure DP service: %w", err)
	}
	logger := cfg.Logger
	if logger == nil {
		logger = log.Default()
	}
	maxBody := cfg.MaxBodyBytes
	if maxBody <= 0 {
		maxBody = 8 << 20
	}
	cfg.MaxBodyBytes = maxBody
	registerMetrics()
	return &Service{
		cfg:      cfg,
		releaser: releaser,
		ledger:   ledger,
		logger:   logger,
	}, nil
}

func normalizeRoster(roster []string) []string {
	if len(roster) == 0 {
		return nil
	}
	out := make([]string, len(roster))
	seen := make(map[string]struct{}, len(roster))
	for i, id := range roster {
		id = strings.TrimSpace(id)
		if id == "" {
			return nil
		}
		if _, ok := seen[id]; ok {
			return nil
		}
		seen[id] = struct{}{}
		out[i] = id
	}
	return out
}

// HandleRelease implements POST /release (mounted by the production command
// at /fl/dp/release). It is the only HTTP entry point that can produce a DP
// release in this package.
func (s *Service) HandleRelease(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	defer s.updateGauges()

	if r.Method != http.MethodPost {
		s.countResult("invalid_request")
		writeJSON(w, http.StatusMethodNotAllowed, releaseError{Status: "error", Error: "method not allowed", Code: "method_not_allowed"})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, s.cfg.MaxBodyBytes)

	var req releaseRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		result := "invalid_request"
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			result = "invalid_request"
			s.countResult(result)
			writeJSON(w, http.StatusRequestEntityTooLarge, releaseError{Status: "error", Error: "request body too large", Code: "request_too_large"})
			return
		}
		s.countResult(result)
		s.logger.Printf("dp_release result=%s error=%v", result, err)
		writeJSON(w, http.StatusBadRequest, releaseError{Status: "error", Error: "invalid JSON body", Code: "invalid_json"})
		return
	}
	if err := validateReleaseID(req.ReleaseID); err != nil {
		s.countResult("invalid_request")
		s.logger.Printf("dp_release result=invalid_request release_id=%q error=%v", req.ReleaseID, err)
		writeJSON(w, http.StatusBadRequest, releaseError{Status: "error", Error: "invalid release_id", Code: "invalid_release_id"})
		return
	}
	switch req.Selection {
	case "", string(SelectionNone):
	case string(SelectionMultiKrum):
		s.countResult("data_dependent_selection")
		s.logger.Printf("dp_release result=data_dependent_selection release_id=%q", req.ReleaseID)
		writeJSON(w, http.StatusBadRequest, releaseError{Status: "error", Error: "data-dependent selection is not DP-valid for the fixed-participation query", Code: "data_dependent_selection"})
		return
	default:
		s.countResult("invalid_request")
		writeJSON(w, http.StatusBadRequest, releaseError{Status: "error", Error: "unknown selection", Code: "invalid_selection"})
		return
	}

	updates, err := s.normalizeUpdates(req.Updates)
	if err != nil {
		s.countResult("invalid_request")
		s.logger.Printf("dp_release result=invalid_request release_id=%q error=%v", req.ReleaseID, err)
		writeJSON(w, http.StatusBadRequest, releaseError{Status: "error", Error: err.Error(), Code: "invalid_request"})
		return
	}

	res, err := s.releaser.ReleaseWithDP(r.Context(), updates)
	if err != nil {
		result := "internal_error"
		status := http.StatusServiceUnavailable
		switch {
		case errors.Is(err, ErrBudgetExhausted):
			result, status = "budget_exhausted", http.StatusConflict
		case errors.Is(err, ErrLedgerFull):
			result, status = "ledger_full", http.StatusServiceUnavailable
		case errors.Is(err, ErrDataDependentSelection):
			result, status = "data_dependent_selection", http.StatusBadRequest
		default:
			// Fail closed on any ledger or internal error. The pre-
			// validation above rejects malformed requests, so a
			// non-ledger error here is not turned into a release.
			status = http.StatusServiceUnavailable
		}
		s.countResult(result)
		s.logger.Printf("dp_release result=%s release_id=%q error=%v duration_ms=%d", result, req.ReleaseID, err, time.Since(start).Milliseconds())
		writeJSON(w, status, releaseError{Status: "error", Error: "DP release failed", Code: result})
		return
	}

	dpWireReleasesTotal.WithLabelValues("success").Inc()
	dpWireReleaseDuration.Observe(time.Since(start).Seconds())
	if len(updates) > 0 {
		dpWireClippedFraction.Observe(float64(res.ClippedCount) / float64(len(updates)))
	}
	s.logger.Printf(
		"dp_release result=success release_id=%s record_seq=%d steps=%d epsilon=%g sensitivity=%g noise_multiplier=%g rate=%g participation=%d input_count=%d clipped_count=%d duration_ms=%d",
		req.ReleaseID, res.RecordSeq, res.Steps, res.Epsilon, res.Sensitivity, res.NoiseMultiplier, res.Rate,
		res.Participation, res.InputCount, res.ClippedCount, time.Since(start).Milliseconds(),
	)
	writeJSON(w, http.StatusOK, releaseResponse{
		Status:          "success",
		Vector:          res.Vector,
		ReleaseID:       req.ReleaseID,
		RecordSeq:       res.RecordSeq,
		Steps:           res.Steps,
		Epsilon:         res.Epsilon,
		Sensitivity:     res.Sensitivity,
		NoiseMultiplier: res.NoiseMultiplier,
		Rate:            res.Rate,
		Participation:   res.Participation,
		InputCount:      res.InputCount,
		ClippedCount:    res.ClippedCount,
		Alpha:           res.Alpha,
		Delta:           res.Delta,
		Selection:       res.Selection,
	})
}

func (s *Service) normalizeUpdates(in []releaseUpdate) ([][]float64, error) {
	if len(in) == 0 {
		return nil, errors.New("at least one update is required")
	}
	if len(in) > len(s.cfg.Roster) {
		return nil, fmt.Errorf("more updates (%d) than the fixed roster (%d)", len(in), len(s.cfg.Roster))
	}
	roster := make(map[string]struct{}, len(s.cfg.Roster))
	for _, id := range s.cfg.Roster {
		roster[id] = struct{}{}
	}
	seen := make(map[string]struct{}, len(in))
	out := make([][]float64, 0, len(in))
	for i, u := range in {
		if u.NodeID == "" {
			return nil, fmt.Errorf("update %d has an empty node_id", i)
		}
		if _, ok := roster[u.NodeID]; !ok {
			return nil, fmt.Errorf("update %d names node %q, which is not in the fixed roster", i, u.NodeID)
		}
		if _, dup := seen[u.NodeID]; dup {
			return nil, fmt.Errorf("node %q appears more than once", u.NodeID)
		}
		seen[u.NodeID] = struct{}{}
		if len(u.Grads) != s.cfg.Dimension {
			return nil, fmt.Errorf("update %d has dimension %d, want %d", i, len(u.Grads), s.cfg.Dimension)
		}
		for j, v := range u.Grads {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return nil, fmt.Errorf("update %d component %d is not finite", i, j)
			}
		}
		out = append(out, u.Grads)
	}
	return out, nil
}

func validateReleaseID(id string) error {
	if id == "" {
		return errors.New("release_id is required")
	}
	if len(id) > 256 {
		return fmt.Errorf("release_id must be at most 256 bytes, got %d", len(id))
	}
	for _, r := range id {
		if unicode.IsControl(r) {
			return fmt.Errorf("release_id must not contain control characters")
		}
	}
	return nil
}

func (s *Service) countResult(result string) {
	dpWireReleasesTotal.WithLabelValues(result).Inc()
}

func (s *Service) updateGauges() {
	snap, err := s.ledger.Snapshot()
	if err != nil {
		return
	}
	dpWireEpsilon.Set(snap.Epsilon)
	dpWireEpsilonBudget.Set(snap.MaxEpsilon)
	dpWireSteps.Set(float64(snap.Steps))
	dpWireLedgerRecords.Set(float64(snap.RecordCount))
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
