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

package dpmechanism

import (
	"fmt"
	"io"
	"sync"
)

// Mechanism is the operational DP mechanism: it clips a client update to
// ClipNorm, adds independent Gaussian noise, and accounts the resulting
// Gaussian mechanism step against a total (epsilon, delta) budget.
//
// The sensitivity is either derived from ClipNorm and Adjacency or supplied
// explicitly by the integrator. The integrator owns the correctness of the
// sensitivity: it must match the clipping and aggregation rule actually used.
// A zero Sensitivity means "derive from ClipNorm and Adjacency".
type Mechanism struct {
	cfg         Config
	sensitivity float64
	accountant  *Accountant
	rand        io.Reader
	mu          sync.Mutex
}

// NewMechanism validates cfg and builds the accountant. The returned
// Mechanism is safe for concurrent use; Step serializes the budget check,
// noise sampling, and accounting so a failed step cannot consume budget.
func NewMechanism(cfg Config) (*Mechanism, error) {
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	adj, err := cfg.normalizedAdjacency()
	if err != nil {
		return nil, err
	}
	sensitivity, err := cfg.effectiveSensitivity(adj)
	if err != nil {
		return nil, err
	}
	accountant, err := NewAccountant(cfg.MaxEpsilon, cfg.Delta, cfg.Alpha)
	if err != nil {
		return nil, err
	}
	return &Mechanism{
		cfg:         cfg,
		sensitivity: sensitivity,
		accountant:  accountant,
		rand:        newReader(cfg.Rand),
	}, nil
}

// Sensitivity returns the effective L2 sensitivity used for accounting and
// for scaling the absolute noise.
func (m *Mechanism) Sensitivity() float64 { return m.sensitivity }

// Step clips grad to ClipNorm, samples independent Gaussian noise, and
// records one mechanism step. It returns the noisy update. If Step returns an
// error, the output must not be used: a budget-exhausted or invalid step is
// fail-closed and consumes no budget.
func (m *Mechanism) Step(grad []float64) ([]float64, error) {
	if len(grad) != m.cfg.Dim {
		return nil, fmt.Errorf("dpmechanism: gradient dimension %d != configured %d", len(grad), m.cfg.Dim)
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	sigma := m.cfg.NoiseMultiplier * m.sensitivity
	rate := m.cfg.Rate
	if rate == 0 {
		rate = 1
	}
	step := &SampledGaussian{
		Gaussian: Gaussian{
			Sensitivity: m.sensitivity,
			Sigma:       sigma,
			Delta:       m.cfg.Delta,
		},
		Rate: rate,
	}
	rdp, err := step.RDP(m.accountant.Inner().Alpha)
	if err != nil {
		return nil, fmt.Errorf("dpmechanism: mechanism RDP: %w", err)
	}
	ok, projected := m.accountant.Inner().CanRecordRDP(rdp)
	if !ok {
		return nil, fmt.Errorf(
			"dpmechanism: privacy budget exhausted: next step would reach epsilon %.6g > budget %.6g",
			projected, m.accountant.MaxEpsilon(),
		)
	}

	clipped, _, _, err := ClipVector(grad, m.cfg.ClipNorm)
	if err != nil {
		return nil, err
	}
	noise, err := GaussianNoise(len(clipped), sigma, m.rand)
	if err != nil {
		return nil, err
	}
	out := make([]float64, len(clipped))
	for i := range clipped {
		out[i] = clipped[i] + noise[i]
	}
	if err := m.accountant.Record(step); err != nil {
		return nil, err
	}
	return out, nil
}
