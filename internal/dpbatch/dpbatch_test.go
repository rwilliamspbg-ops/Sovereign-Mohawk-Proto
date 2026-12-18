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

package dpbatch

import (
	"context"
	"errors"
	"math"
	"testing"

	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/dpwire"
)

const (
	testDelta = 1e-5
	testAlpha = 10.0
	testRDP   = 5.0 // alpha * (2C/n)^2 / (2*(noise*2C/n)^2)
)

func testConversion() float64 {
	return math.Log(1/testDelta) / (testAlpha - 1)
}

func testConfig() dpwire.Config {
	return dpwire.Config{
		Dimension:       3,
		ClipNorm:        1,
		Participation:   4,
		Adjacency:       "replace-one",
		NoiseMultiplier: 1,
	}
}

func newTestAggregator(t *testing.T, budget float64) (*Aggregator, *dpwire.AccountantLedger) {
	t.Helper()
	ledger, err := dpwire.NewAccountantLedger(dpwire.LedgerConfig{
		MaxEpsilon: budget,
		Delta:      testDelta,
		Alpha:      testAlpha,
	})
	if err != nil {
		t.Fatalf("NewAccountantLedger: %v", err)
	}
	agg, err := New(testConfig(), ledger)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return agg, ledger
}

func updates() [][]float64 {
	return [][]float64{
		{3, 0, 0},
		{0, 4, 0},
		{0, 0, 0},
	}
}

func TestDPBatchAggregatorFixedParticipation(t *testing.T) {
	agg, ledger := newTestAggregator(t, 1000)
	res, err := agg.Aggregate(context.Background(), updates())
	if err != nil {
		t.Fatalf("Aggregate: %v", err)
	}
	if len(res.Vector) != 3 {
		t.Fatalf("vector length = %d, want 3", len(res.Vector))
	}
	for i, v := range res.Vector {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			t.Fatalf("vector[%d] = %v, want finite", i, v)
		}
	}
	if res.Participation != 4 || res.InputCount != 3 {
		t.Errorf("participation/input = %d/%d, want 4/3 (missing slot is zero)", res.Participation, res.InputCount)
	}
	if res.Sensitivity != 0.5 {
		t.Errorf("sensitivity = %v, want 0.5 (2C/n)", res.Sensitivity)
	}
	if res.Selection != "none" {
		t.Errorf("selection = %q, want none", res.Selection)
	}
	if res.RecordSeq != 1 || res.Steps != 1 {
		t.Errorf("record_seq/steps = %d/%d, want 1/1", res.RecordSeq, res.Steps)
	}
	records := ledger.Records()
	if len(records) != 1 || records[0].Seq != 1 {
		t.Fatalf("ledger records = %+v, want one seq-1 record", records)
	}
	if got := records[0].InputCount; got != 3 {
		t.Errorf("record input count = %d, want 3", got)
	}
	if got := records[0].Participation; got != 4 {
		t.Errorf("record participation = %d, want 4", got)
	}
}

func TestDPBatchAggregatorBudgetExhaustedIsFailClosed(t *testing.T) {
	budget := testConversion() + 1.5*testRDP
	agg, ledger := newTestAggregator(t, budget)

	if _, err := agg.Aggregate(context.Background(), updates()); err != nil {
		t.Fatalf("first Aggregate: %v", err)
	}
	res, err := agg.Aggregate(context.Background(), updates())
	if !errors.Is(err, dpwire.ErrBudgetExhausted) {
		t.Fatalf("second Aggregate error = %v, want ErrBudgetExhausted", err)
	}
	if res.Vector != nil {
		t.Errorf("budget-exhausted result carried a vector: %v", res.Vector)
	}
	if got := len(ledger.Records()); got != 1 {
		t.Fatalf("records = %d after rejected release, want 1", got)
	}
	if snap, err := ledger.Snapshot(); err != nil || snap.Steps != 1 {
		t.Fatalf("snapshot = %+v, err = %v, want steps=1", snap, err)
	}
}

func TestDPBatchAggregatorRejectsDataDependentSelection(t *testing.T) {
	ledger, err := dpwire.NewAccountantLedger(dpwire.LedgerConfig{MaxEpsilon: 1000, Delta: testDelta, Alpha: testAlpha})
	if err != nil {
		t.Fatalf("NewAccountantLedger: %v", err)
	}
	cfg := testConfig()
	cfg.Selection = dpwire.SelectionMultiKrum
	if _, err := New(cfg, ledger); !errors.Is(err, dpwire.ErrDataDependentSelection) {
		t.Fatalf("New error = %v, want ErrDataDependentSelection", err)
	}
	if got := len(ledger.Records()); got != 0 {
		t.Fatalf("rejected construction consumed %d records, want 0", got)
	}
}

func TestDPBatchAggregatorRejectsNilLedger(t *testing.T) {
	if _, err := New(testConfig(), nil); err == nil {
		t.Fatal("New with nil ledger succeeded; want fail-closed")
	}
}
