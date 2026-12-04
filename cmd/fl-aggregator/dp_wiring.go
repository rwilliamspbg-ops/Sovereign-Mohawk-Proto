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

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/dpmechanism"
	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/dpwire"
)

// This file wires the design's authoritative v1 DP release path into the
// existing FL aggregator service. It is opt-in: when FL_DP_ENABLED is not
// set, the binary behaves exactly as before and /fl/dp/release is not
// mounted. The existing /fl/submit path is untouched and remains non-DP.
//
// The path is fixed-participation only: the roster, dimension, clip bound,
// and budget are fixed at startup; every release divides by the roster
// size; no update selection (Multi-Krum, top-utility, norm trimming,
// adaptive quorum, async mixing) is accepted. A durable, fsynced,
// single-writer ledger is the sole budget authority.

const (
	dpEnabledEnv      = "FL_DP_ENABLED"
	dpLedgerEnv       = "FL_DP_LEDGER"
	dpLedgerCreateEnv = "FL_DP_LEDGER_CREATE"
	dpRosterEnv       = "FL_DP_ROSTER"
	dpDimEnv          = "FL_DP_DIM"
	dpClipEnv         = "FL_DP_CLIP"
	dpNoiseEnv        = "FL_DP_NOISE_MULTIPLIER"
	dpSensitivityEnv  = "FL_DP_SENSITIVITY"
	dpBudgetEnv       = "FL_DP_BUDGET"
	dpDeltaEnv        = "FL_DP_DELTA"
	dpAlphaEnv        = "FL_DP_ALPHA"
	dpAdjacencyEnv    = "FL_DP_ADJACENCY"
	dpRateEnv         = "FL_DP_RATE"
	dpMaxRecordsEnv   = "FL_DP_MAX_RECORDS"
	dpMaxBodyEnv      = "FL_DP_MAX_BODY_BYTES"

	defaultDPDelta      = 1e-5
	defaultDPAlpha      = 10.0
	defaultDPRate       = 1.0
	defaultDPMaxRecords = 1_000_000
	defaultDPMaxBody    = int64(8 << 20)
)

type dpWiringConfig struct {
	Enabled         bool
	LedgerPath      string
	CreateLedger    bool
	Roster          []string
	Dimension       int
	ClipNorm        float64
	NoiseMultiplier float64
	Sensitivity     float64
	Budget          float64
	Delta           float64
	Alpha           float64
	Adjacency       dpmechanism.Adjacency
	Rate            float64
	MaxRecords      int
	MaxBodyBytes    int64
}

// loadDPWiringConfig reads the opt-in DP configuration. When the feature is
// disabled it returns immediately and ignores the other variables, preserving
// the existing service behavior. When enabled, every value needed for a
// fixed-participation release must be present and valid; a missing or
// malformed value is a startup failure, not a default.
func loadDPWiringConfig() (dpWiringConfig, error) {
	enabled, err := envBool(dpEnabledEnv)
	if err != nil {
		return dpWiringConfig{}, err
	}
	if !enabled {
		return dpWiringConfig{Enabled: false}, nil
	}

	ledgerPath, err := envRequired(dpLedgerEnv)
	if err != nil {
		return dpWiringConfig{}, err
	}
	createLedger, err := envBool(dpLedgerCreateEnv)
	if err != nil {
		return dpWiringConfig{}, err
	}
	rosterRaw, err := envRequired(dpRosterEnv)
	if err != nil {
		return dpWiringConfig{}, err
	}
	roster, err := parseRoster(rosterRaw)
	if err != nil {
		return dpWiringConfig{}, err
	}
	dimension, err := envRequiredInt(dpDimEnv)
	if err != nil {
		return dpWiringConfig{}, err
	}
	clipNorm, err := envRequiredFloat(dpClipEnv)
	if err != nil {
		return dpWiringConfig{}, err
	}
	noiseMultiplier, err := envRequiredFloat(dpNoiseEnv)
	if err != nil {
		return dpWiringConfig{}, err
	}
	sensitivity, err := envOptionalFloat(dpSensitivityEnv, 0)
	if err != nil {
		return dpWiringConfig{}, err
	}
	budget, err := envRequiredFloat(dpBudgetEnv)
	if err != nil {
		return dpWiringConfig{}, err
	}
	delta, err := envOptionalFloat(dpDeltaEnv, defaultDPDelta)
	if err != nil {
		return dpWiringConfig{}, err
	}
	alpha, err := envOptionalFloat(dpAlphaEnv, defaultDPAlpha)
	if err != nil {
		return dpWiringConfig{}, err
	}
	rate, err := envOptionalFloat(dpRateEnv, defaultDPRate)
	if err != nil {
		return dpWiringConfig{}, err
	}
	maxRecords, err := envOptionalInt(dpMaxRecordsEnv, defaultDPMaxRecords)
	if err != nil {
		return dpWiringConfig{}, err
	}
	maxBody, err := envOptionalInt64(dpMaxBodyEnv, defaultDPMaxBody)
	if err != nil {
		return dpWiringConfig{}, err
	}

	adjacencyRaw, err := envOptional(dpAdjacencyEnv, string(dpmechanism.AdjacencyReplaceOne))
	if err != nil {
		return dpWiringConfig{}, err
	}
	adjacency := dpmechanism.Adjacency(adjacencyRaw)
	switch adjacency {
	case dpmechanism.AdjacencyReplaceOne, dpmechanism.AdjacencyAddRemove:
	default:
		return dpWiringConfig{}, fmt.Errorf("%s must be %q or %q, got %q",
			dpAdjacencyEnv, dpmechanism.AdjacencyReplaceOne, dpmechanism.AdjacencyAddRemove, adjacencyRaw)
	}

	cfg := dpWiringConfig{
		Enabled:         true,
		LedgerPath:      ledgerPath,
		CreateLedger:    createLedger,
		Roster:          roster,
		Dimension:       dimension,
		ClipNorm:        clipNorm,
		NoiseMultiplier: noiseMultiplier,
		Sensitivity:     sensitivity,
		Budget:          budget,
		Delta:           delta,
		Alpha:           alpha,
		Adjacency:       adjacency,
		Rate:            rate,
		MaxRecords:      maxRecords,
		MaxBodyBytes:    maxBody,
	}
	if err := cfg.validate(); err != nil {
		return dpWiringConfig{}, err
	}
	return cfg, nil
}

func (c dpWiringConfig) validate() error {
	if c.Dimension <= 0 {
		return fmt.Errorf("%s must be positive, got %d", dpDimEnv, c.Dimension)
	}
	if !isPositiveFinite(c.ClipNorm) {
		return fmt.Errorf("%s must be finite and positive, got %g", dpClipEnv, c.ClipNorm)
	}
	if !isPositiveFinite(c.NoiseMultiplier) {
		return fmt.Errorf("%s must be finite and positive, got %g", dpNoiseEnv, c.NoiseMultiplier)
	}
	if c.Sensitivity != 0 && !isPositiveFinite(c.Sensitivity) {
		return fmt.Errorf("%s must be positive and finite when set, got %g", dpSensitivityEnv, c.Sensitivity)
	}
	if !isPositiveFinite(c.Budget) {
		return fmt.Errorf("%s must be finite and positive, got %g", dpBudgetEnv, c.Budget)
	}
	if !(c.Delta > 0 && c.Delta < 1) {
		return fmt.Errorf("%s must be strictly between 0 and 1, got %g", dpDeltaEnv, c.Delta)
	}
	if !(c.Alpha > 1) {
		return fmt.Errorf("%s must be > 1, got %g", dpAlphaEnv, c.Alpha)
	}
	if c.Rate < 0 || c.Rate > 1 {
		return fmt.Errorf("%s must be in [0,1], got %g", dpRateEnv, c.Rate)
	}
	if c.MaxRecords < 0 {
		return fmt.Errorf("%s must be non-negative, got %d", dpMaxRecordsEnv, c.MaxRecords)
	}
	if c.MaxBodyBytes <= 0 {
		return fmt.Errorf("%s must be positive, got %d", dpMaxBodyEnv, c.MaxBodyBytes)
	}
	return nil
}

func parseRoster(raw string) ([]string, error) {
	parts := strings.Split(raw, ",")
	roster := make([]string, 0, len(parts))
	seen := make(map[string]struct{}, len(parts))
	for _, part := range parts {
		id := strings.TrimSpace(part)
		if id == "" {
			return nil, fmt.Errorf("%s contains an empty client id", dpRosterEnv)
		}
		if _, ok := seen[id]; ok {
			return nil, fmt.Errorf("%s contains duplicate client id %q", dpRosterEnv, id)
		}
		seen[id] = struct{}{}
		roster = append(roster, id)
	}
	if len(roster) == 0 {
		return nil, fmt.Errorf("%s must contain at least one client id", dpRosterEnv)
	}
	return roster, nil
}

// dpRunHash binds the ledger header to the fixed run configuration
// (roster, dimension, clip bound, noise multiplier, sensitivity, adjacency,
// and rate). It is computed once at startup; if any of these change and the
// operator reuses the ledger, startup fails closed instead of silently
// changing the query under the existing budget.
func dpRunHash(cfg dpWiringConfig) string {
	h := sha256.New()
	fmt.Fprintf(h, "dimension=%d\n", cfg.Dimension)
	for _, name := range cfg.Roster {
		fmt.Fprintf(h, "roster:%d:%s\n", len(name), name)
	}
	fmt.Fprintf(h, "clip=%0.17g\n", cfg.ClipNorm)
	fmt.Fprintf(h, "noise=%0.17g\n", cfg.NoiseMultiplier)
	fmt.Fprintf(h, "sensitivity=%0.17g\n", cfg.Sensitivity)
	fmt.Fprintf(h, "adjacency=%s\n", cfg.Adjacency)
	fmt.Fprintf(h, "rate=%0.17g\n", cfg.Rate)
	return hex.EncodeToString(h.Sum(nil))
}

func newDPWiring(cfg dpWiringConfig) (*dpwire.Service, *dpwire.FileLedger, error) {
	// Bind the ledger header to the fixed run configuration. If the roster,
	// clip, noise, sensitivity, adjacency, or rate changes while the ledger
	// is reused, startup fails closed instead of silently composing a
	// different query under the old budget.
	if !cfg.CreateLedger {
		if _, err := os.Stat(cfg.LedgerPath); err != nil {
			if os.IsNotExist(err) {
				return nil, nil, fmt.Errorf("open durable DP ledger: %w; create it with %s=1 or pass an existing ledger path", err, dpLedgerCreateEnv)
			}
			return nil, nil, fmt.Errorf("open durable DP ledger: %w", err)
		}
	}
	ledger, err := dpwire.NewFileLedgerWithRun(cfg.LedgerPath, dpwire.LedgerConfig{
		MaxEpsilon: cfg.Budget,
		Delta:      cfg.Delta,
		Alpha:      cfg.Alpha,
		MaxRecords: cfg.MaxRecords,
	}, dpRunHash(cfg))
	if err != nil {
		return nil, nil, fmt.Errorf("open durable DP ledger: %w", err)
	}
	svc, err := dpwire.NewService(dpwire.ServiceConfig{
		Roster:          cfg.Roster,
		Dimension:       cfg.Dimension,
		ClipNorm:        cfg.ClipNorm,
		NoiseMultiplier: cfg.NoiseMultiplier,
		Sensitivity:     cfg.Sensitivity,
		Adjacency:       cfg.Adjacency,
		Rate:            cfg.Rate,
		Ledger:          ledger,
		MaxBodyBytes:    cfg.MaxBodyBytes,
	}, ledger)
	if err != nil {
		_ = ledger.Close()
		return nil, nil, fmt.Errorf("configure DP release service: %w", err)
	}
	return svc, ledger, nil
}

// startDPWiring loads the configuration and, when enabled, opens the durable
// ledger and service. It returns (nil, nil, cfg, nil) when the feature is
// disabled. Any failure while enabled is returned so the caller can fail
// closed at startup rather than silently serving a non-DP endpoint.
func startDPWiring() (*dpwire.Service, *dpwire.FileLedger, dpWiringConfig, error) {
	cfg, err := loadDPWiringConfig()
	if err != nil {
		return nil, nil, dpWiringConfig{}, err
	}
	if !cfg.Enabled {
		return nil, nil, cfg, nil
	}
	if strings.TrimSpace(os.Getenv("FL_AGGREGATOR_AUTH_TOKEN")) == "" {
		return nil, nil, dpWiringConfig{}, fmt.Errorf("FL_DP_ENABLED=1 requires a non-empty FL_AGGREGATOR_AUTH_TOKEN")
	}
	svc, ledger, err := newDPWiring(cfg)
	if err != nil {
		return nil, nil, cfg, err
	}
	return svc, ledger, cfg, nil
}

// registerDPWiring mounts the only DP release route and the DP metrics
// endpoint. The existing /fl/submit route is registered separately and is
// not part of the DP perimeter.
func registerDPWiring(mux *http.ServeMux, svc *dpwire.Service) {
	mux.Handle("/fl/dp/release", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// startDPWiring requires FL_AGGREGATOR_AUTH_TOKEN when DP is
		// enabled, so this gate always has a configured token in DP mode;
		// the gate still fails closed if the token is missing.
		if !authorizeRequest(r) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": "error",
				"error":  "unauthorized",
				"code":   "unauthorized",
			})
			return
		}
		svc.HandleRelease(w, r)
	}))
	mux.Handle("/metrics", dpwire.MetricsHandler())
}

// envOptional reads a string environment variable, returning fallback when
// unset. It does not treat an empty value as a fallback; callers that allow
// empty values handle that explicitly.
func envOptional(name, fallback string) (string, error) {
	raw, ok := os.LookupEnv(name)
	if !ok {
		return fallback, nil
	}
	return strings.TrimSpace(raw), nil
}

func envBool(name string) (bool, error) {
	raw, ok := os.LookupEnv(name)
	if !ok {
		return false, nil
	}
	v, err := strconv.ParseBool(strings.TrimSpace(raw))
	if err != nil {
		return false, fmt.Errorf("%s must be a bool, got %q", name, raw)
	}
	return v, nil
}

func envRequired(name string) (string, error) {
	raw, ok := os.LookupEnv(name)
	if !ok {
		return "", fmt.Errorf("%s is required when %s=1", name, dpEnabledEnv)
	}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", fmt.Errorf("%s must not be empty", name)
	}
	return trimmed, nil
}

func envRequiredFloat(name string) (float64, error) {
	raw, err := envRequired(name)
	if err != nil {
		return 0, err
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("%s must be a finite number, got %q", name, raw)
	}
	return v, nil
}

func envOptionalFloat(name string, fallback float64) (float64, error) {
	raw, ok := os.LookupEnv(name)
	if !ok {
		return fallback, nil
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("%s must be a finite number, got %q", name, raw)
	}
	return v, nil
}

func envRequiredInt(name string) (int, error) {
	raw, err := envRequired(name)
	if err != nil {
		return 0, err
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("%s must be an integer, got %q", name, raw)
	}
	return v, nil
}

func envOptionalInt(name string, fallback int) (int, error) {
	raw, ok := os.LookupEnv(name)
	if !ok {
		return fallback, nil
	}
	v, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return 0, fmt.Errorf("%s must be an integer, got %q", name, raw)
	}
	return v, nil
}

func envOptionalInt64(name string, fallback int64) (int64, error) {
	raw, ok := os.LookupEnv(name)
	if !ok {
		return fallback, nil
	}
	v, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%s must be an integer, got %q", name, raw)
	}
	return v, nil
}

// isPositiveFinite is a small local duplicate of the mechanism helper so the
// command can validate configuration without importing a test-only path.
func isPositiveFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}
