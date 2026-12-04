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
	"net/http"
	"sync"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// The metrics in this file describe the DP release path only. They carry
// fixed-label counts and budget metadata; they never include updates, norms,
// released vectors, or client identifiers. Release IDs are per-round
// identifiers and are logged, not put in metric labels (which would create
// unbounded cardinality).
var (
	dpWireReleasesTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "mohawk_dp_wire_releases_total",
			Help: "DP release attempts by result (success, budget_exhausted, ledger_full, data_dependent_selection, invalid_request, internal_error).",
		},
		[]string{"result"},
	)
	dpWireReleaseDuration = prometheus.NewHistogram(
		prometheus.HistogramOpts{
			Name:    "mohawk_dp_wire_release_duration_seconds",
			Help:    "Duration of a DP release attempt, including ledger commit.",
			Buckets: []float64{0.0005, 0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10},
		},
	)
	dpWireEpsilon = prometheus.NewGauge(
		prometheus.GaugeOpts{
			Name: "mohawk_dp_wire_epsilon_composed",
			Help: "Composed (epsilon, delta) epsilon of the authoritative DP ledger.",
		},
	)
	dpWireEpsilonBudget = prometheus.NewGauge(
		prometheus.GaugeOpts{
			Name: "mohawk_dp_wire_epsilon_budget",
			Help: "Run-level epsilon budget configured for the authoritative DP ledger.",
		},
	)
	dpWireSteps = prometheus.NewGauge(
		prometheus.GaugeOpts{
			Name: "mohawk_dp_wire_steps",
			Help: "Number of committed DP release steps in the authoritative ledger.",
		},
	)
	dpWireLedgerRecords = prometheus.NewGauge(
		prometheus.GaugeOpts{
			Name: "mohawk_dp_wire_ledger_records",
			Help: "Number of append-only audit records in the durable ledger.",
		},
	)
	dpWireClippedFraction = prometheus.NewHistogram(
		prometheus.HistogramOpts{
			Name:    "mohawk_dp_wire_clipped_fraction",
			Help:    "Fraction of roster updates whose norm exceeded the clip bound, per release.",
			Buckets: []float64{0, 0.01, 0.05, 0.1, 0.25, 0.5, 0.75, 0.9, 0.99, 1},
		},
	)
)

var registerMetricsOnce sync.Once

func registerMetrics() {
	registerMetricsOnce.Do(func() {
		// MustRegister is safe once per process; a duplicate registration
		// would indicate a metric name collision and should fail closed.
		prometheus.MustRegister(
			dpWireReleasesTotal,
			dpWireReleaseDuration,
			dpWireEpsilon,
			dpWireEpsilonBudget,
			dpWireSteps,
			dpWireLedgerRecords,
			dpWireClippedFraction,
		)
	})
}

// MetricsHandler exposes the DP release metrics. The service records to the
// default Prometheus registry; the production command mounts this handler
// at /metrics when DP wiring is enabled.
func MetricsHandler() http.Handler {
	registerMetrics()
	return promhttp.Handler()
}
