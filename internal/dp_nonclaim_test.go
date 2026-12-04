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

package internal

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestMultiKrumBatchProcessingIsNotLabeledDP pins the design non-claim in
// executable form: the metadata-only Multi-Krum path records accounting
// without applying a mechanism to a released vector, and its result carries
// no DP claim, epsilon, or vector. It must never be described or surfaced as
// differentially private.
func TestMultiKrumBatchProcessingIsNotLabeledDP(t *testing.T) {
	a := NewAggregator(Global)
	// Give the accounting-only path enough budget that the test exercises
	// the Multi-Krum pipeline rather than failing on the default 2.0
	// accounting-only budget. This path still adds no noise and releases
	// no vector.
	a.Accountant = NewRDPAccountant(100, 1e-5)
	a.DPSigma = 0.5
	a.Sensitivity = 1.0

	updates := make([][]float64, 300)
	for i := range updates {
		updates[i] = []float64{
			float64(i%17) - 8,
			float64((i*3)%13) - 6,
			float64((i*7)%11) - 5,
		}
	}
	opts := BatchProcessingOptions{
		ByzantineF:          2,
		MinLivenessNodes:    200,
		EnableAsyncFallback: false,
	}
	res, err := a.ProcessGradientBatch(updates, 1000, opts)
	if err != nil {
		t.Fatalf("ProcessGradientBatch: %v", err)
	}
	if !res.UsedMultiKrum {
		t.Fatal("UsedMultiKrum = false; the test must exercise the Multi-Krum path")
	}
	if res.SelectedCount >= res.InputCount {
		t.Fatalf("SelectedCount = %d, InputCount = %d; Multi-Krum filtering did not change the set", res.SelectedCount, res.InputCount)
	}
	if res.UsedFallback {
		t.Fatalf("UsedFallback = true; the test must exercise Multi-Krum, not the norm-trim fallback")
	}

	b, err := json.Marshal(res)
	if err != nil {
		t.Fatalf("marshal result: %v", err)
	}
	s := string(b)
	for _, forbidden := range []string{`"epsilon"`, `"dp"`, `"differential"`, `"privacy"`, `"vector"`, `"noise"`} {
		if strings.Contains(strings.ToLower(s), forbidden) {
			t.Errorf("Multi-Krum BatchProcessingResult is labeled DP or releases a vector: %s", s)
		}
	}
	// The result is observability metadata only: it must not carry the
	// aggregate or any per-client data.
	if strings.Contains(s, `"SelectedCount":0`) {
		t.Errorf("unexpected empty selection: %s", s)
	}
}
