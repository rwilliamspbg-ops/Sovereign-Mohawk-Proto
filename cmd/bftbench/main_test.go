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
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestRunBenchSmallReport(t *testing.T) {
	cfg := benchConfig{
		Tiers:             2,
		CommitteesPerTier: 2,
		NodesPerCommittee: 27,
		Dimension:         2,
		Iterations:        1,
		Seed:              42,
		Byzantine:         0.1,
	}
	r, err := runBench(cfg)
	if err != nil {
		t.Fatalf("runBench: %v", err)
	}
	if r.Nodes != 108 {
		t.Errorf("nodes = %d, want 108", r.Nodes)
	}
	if r.Rounds != 1 {
		t.Errorf("rounds = %d, want 1", r.Rounds)
	}
	wantBytes := uint64(108*(2*8*2+64) + 128)
	if r.BytesPerRound != wantBytes {
		t.Errorf("bytes_per_round = %d, want %d", r.BytesPerRound, wantBytes)
	}
	if r.BytesTotal != wantBytes {
		t.Errorf("bytes_total = %d, want %d", r.BytesTotal, wantBytes)
	}
	if r.ChernoffBound < 0 || r.ChernoffBound > 1 {
		t.Errorf("chernoff_bound = %v, want [0,1]", r.ChernoffBound)
	}
	if r.EnergySource == "" {
		t.Error("energy_source is empty")
	}
	if r.JoulesPerRound != nil && *r.JoulesPerRound < 0 {
		t.Errorf("joules_per_round = %v, want non-negative", *r.JoulesPerRound)
	}
	if r.BytesPerJoule != nil && *r.BytesPerJoule < 0 {
		t.Errorf("bytes_per_joule = %v, want non-negative", *r.BytesPerJoule)
	}

	out := filepath.Join(t.TempDir(), "bft.json")
	if err := writeResult(r, out); err != nil {
		t.Fatalf("writeResult: %v", err)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read report: %v", err)
	}
	var decoded result
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal report: %v", err)
	}
	if decoded.Nodes != r.Nodes || decoded.BytesPerRound != r.BytesPerRound {
		t.Errorf("round-trip report mismatch: %+v vs %+v", decoded, r)
	}
}
