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

// Package dpbatch provides a reusable fixed-participation DP aggregation
// facade built on internal/dpwire.
//
// The facade intentionally has no roster inference, no Multi-Krum/top-utility
// selection, and no accounting-only fallback. It requires a fixed roster and
// a ledger that is the sole budget authority; construction and every release
// fail closed on an invalid query or a ledger rejection.
package dpbatch

import (
	"context"

	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/dpwire"
)

// Aggregator binds a validated fixed-participation query to a ledger.
type Aggregator struct {
	cfg      dpwire.Config
	ledger   dpwire.Ledger
	releaser *dpwire.Releaser
}

// New validates the query and binds it to ledger. It fails closed on a
// data-dependent selection, an invalid participation/clip/noise configuration,
// or a nil ledger.
func New(cfg dpwire.Config, ledger dpwire.Ledger) (*Aggregator, error) {
	if ledger == nil {
		return nil, errNilLedger
	}
	rel, err := dpwire.NewReleaser(cfg, ledger)
	if err != nil {
		return nil, err
	}
	return &Aggregator{cfg: cfg, ledger: ledger, releaser: rel}, nil
}

// Aggregate clips, forms the fixed query, adds one calibrated noise draw, and
// commits exactly one ledger step. A returned vector means the ledger
// committed the step; an error means no step was committed by this facade and
// no vector is returned.
func (a *Aggregator) Aggregate(ctx context.Context, updates [][]float64) (dpwire.ReleaseResult, error) {
	return a.releaser.ReleaseWithDP(ctx, updates)
}

// Config returns the immutable query configuration.
func (a *Aggregator) Config() dpwire.Config { return a.cfg }

// Ledger returns the authoritative budget ledger.
func (a *Aggregator) Ledger() dpwire.Ledger { return a.ledger }

var errNilLedger = errString("dpbatch: nil Ledger")

type errString string

func (e errString) Error() string { return string(e) }
