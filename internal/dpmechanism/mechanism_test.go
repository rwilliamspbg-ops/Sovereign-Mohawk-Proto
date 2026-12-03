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
	"strings"
	"sync"
	"testing"
)

// repeatingReader supplies a deterministic byte stream for tests. It is not
// cryptographically secure and must never be used in production.
type repeatingReader struct {
	data []byte
	next int
}

func (r *repeatingReader) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = r.data[r.next%len(r.data)]
		r.next++
	}
	return len(p), nil
}

func newTestMechanism(t *testing.T, cfg Config) *Mechanism {
	t.Helper()
	if cfg.Rand == nil {
		cfg.Rand = &repeatingReader{data: []byte{0x00, 0x11, 0x22, 0x33, 0x44, 0x55, 0x66, 0x77}}
	}
	m, err := NewMechanism(cfg)
	if err != nil {
		t.Fatalf("NewMechanism: %v", err)
	}
	return m
}

func TestMechanismStepClipsAddsNoiseAndAccounts(t *testing.T) {
	m := newTestMechanism(t, Config{
		Dim:             4,
		ClipNorm:        1,
		NoiseMultiplier: 2,
		Sensitivity:     1,
		MaxEpsilon:      100,
		Delta:           1e-5,
		Alpha:           10,
	})

	out, err := m.Step([]float64{10, 0, 0, 0})
	if err != nil {
		t.Fatalf("Step: %v", err)
	}
	if len(out) != 4 {
		t.Fatalf("output dimension = %d, want 4", len(out))
	}
	if got := m.accountant.Steps(); got != 1 {
		t.Fatalf("Steps = %d, want 1", got)
	}
	if got := m.accountant.Epsilon(); got <= 0 {
		t.Fatalf("Epsilon = %g, want > 0", got)
	}
	// The clipped input has norm 1; the added noise has standard deviation
	// 2 per coordinate, so the output norm is well above the clip bound.
	if norm := GradientNorm(out); norm < 0.5 {
		t.Fatalf("output norm = %g, expected the configured noise to dominate", norm)
	}
}

func TestMechanismRejectsDimensionMismatch(t *testing.T) {
	m := newTestMechanism(t, Config{
		Dim:             4,
		ClipNorm:        1,
		NoiseMultiplier: 2,
		Sensitivity:     1,
		MaxEpsilon:      100,
		Delta:           1e-5,
		Alpha:           10,
	})
	out, err := m.Step([]float64{1, 2, 3})
	if err == nil {
		t.Fatal("Step with the wrong dimension = nil error, want rejection")
	}
	if out != nil {
		t.Fatalf("Step returned output %v with an error, want nil", out)
	}
	if got := m.accountant.Steps(); got != 0 {
		t.Fatalf("rejected Step advanced the ledger: Steps = %d", got)
	}
}

func TestMechanismBudgetFailClosed(t *testing.T) {
	m := newTestMechanism(t, Config{
		Dim:             4,
		ClipNorm:        1,
		NoiseMultiplier: 2,
		Sensitivity:     1,
		MaxEpsilon:      20,
		Delta:           1e-5,
		Alpha:           10,
	})

	const attempts = 20
	successes := 0
	var lastErr error
	for i := 0; i < attempts; i++ {
		out, err := m.Step([]float64{0.1, 0.2, 0.3, 0.4})
		if err != nil {
			lastErr = err
			break
		}
		if out == nil {
			t.Fatalf("step %d returned a nil output with nil error", i)
		}
		successes++
	}
	if successes != 14 {
		t.Fatalf("successful steps = %d, want 14 (14*1.25 + conversion < 20, the 15th exceeds it)", successes)
	}
	if lastErr == nil {
		t.Fatal("expected a budget-exhausted error after 14 successful steps")
	}
	if !strings.Contains(lastErr.Error(), "budget exhausted") {
		t.Fatalf("last error = %v, want a budget-exhausted error", lastErr)
	}
	if got := m.accountant.Steps(); got != 14 {
		t.Fatalf("Steps = %d after the failed step, want 14", got)
	}
	if err := m.accountant.Check(); err != nil {
		t.Fatalf("Check after the rejected step: %v", err)
	}
}

func TestMechanismRejectsInvalidConfig(t *testing.T) {
	for _, tc := range []struct {
		name string
		cfg  Config
	}{
		{"zero dim", Config{Dim: 0, ClipNorm: 1, NoiseMultiplier: 1, MaxEpsilon: 10, Delta: 1e-5}},
		{"zero clip", Config{Dim: 2, ClipNorm: 0, NoiseMultiplier: 1, MaxEpsilon: 10, Delta: 1e-5}},
		{"zero noise", Config{Dim: 2, ClipNorm: 1, NoiseMultiplier: 0, MaxEpsilon: 10, Delta: 1e-5}},
		{"negative sensitivity override", Config{Dim: 2, ClipNorm: 1, NoiseMultiplier: 1, Sensitivity: -1, MaxEpsilon: 10, Delta: 1e-5}},
		{"zero epsilon budget", Config{Dim: 2, ClipNorm: 1, NoiseMultiplier: 1, MaxEpsilon: 0, Delta: 1e-5}},
		{"zero delta", Config{Dim: 2, ClipNorm: 1, NoiseMultiplier: 1, MaxEpsilon: 10, Delta: 0}},
		{"delta one", Config{Dim: 2, ClipNorm: 1, NoiseMultiplier: 1, MaxEpsilon: 10, Delta: 1}},
		{"alpha one", Config{Dim: 2, ClipNorm: 1, NoiseMultiplier: 1, MaxEpsilon: 10, Delta: 1e-5, Alpha: 1}},
		{"invalid rate", Config{Dim: 2, ClipNorm: 1, NoiseMultiplier: 1, MaxEpsilon: 10, Delta: 1e-5, Rate: 1.5}},
		{"invalid adjacency", Config{Dim: 2, ClipNorm: 1, NoiseMultiplier: 1, MaxEpsilon: 10, Delta: 1e-5, Adjacency: "bogus"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := NewMechanism(tc.cfg); err == nil {
				t.Fatal("NewMechanism accepted an invalid config")
			}
		})
	}
}

func TestMechanismSensitivityDerivationAndOverride(t *testing.T) {
	replace := newTestMechanism(t, Config{
		Dim: 2, ClipNorm: 1, NoiseMultiplier: 1, Adjacency: AdjacencyReplaceOne,
		MaxEpsilon: 100, Delta: 1e-5, Alpha: 10,
	})
	if got := replace.Sensitivity(); got != 2 {
		t.Fatalf("replace-one sensitivity = %g, want 2*ClipNorm = 2", got)
	}

	addRemove := newTestMechanism(t, Config{
		Dim: 2, ClipNorm: 1, NoiseMultiplier: 1, Adjacency: AdjacencyAddRemove,
		MaxEpsilon: 100, Delta: 1e-5, Alpha: 10,
	})
	if got := addRemove.Sensitivity(); got != 1 {
		t.Fatalf("add-remove sensitivity = %g, want ClipNorm = 1", got)
	}

	override := newTestMechanism(t, Config{
		Dim: 2, ClipNorm: 1, NoiseMultiplier: 1, Sensitivity: 0.25,
		MaxEpsilon: 100, Delta: 1e-5, Alpha: 10,
	})
	if got := override.Sensitivity(); got != 0.25 {
		t.Fatalf("override sensitivity = %g, want 0.25", got)
	}
}

func TestMechanismConcurrentSteps(t *testing.T) {
	m := newTestMechanism(t, Config{
		Dim:             4,
		ClipNorm:        1,
		NoiseMultiplier: 2,
		Sensitivity:     1,
		MaxEpsilon:      10000,
		Delta:           1e-5,
		Alpha:           10,
	})

	const workers, perWorker = 10, 20
	var wg sync.WaitGroup
	errs := make(chan error, workers*perWorker)
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < perWorker; i++ {
				if _, err := m.Step([]float64{0.1, 0.2, 0.3, 0.4}); err != nil {
					errs <- err
					return
				}
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent Step: %v", err)
	}
	if got := m.accountant.Steps(); got != workers*perWorker {
		t.Fatalf("Steps = %d, want %d", got, workers*perWorker)
	}
}
