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

package hbft

import "testing"

func TestSerializedRoundFaultSuite(t *testing.T) {
	cfg := SerializedRoundConfig{
		Nodes:     27,
		Dimension: 4,
		Rounds:    6,
		Seed:      42,
	}
	results, err := RunSerializedFaultSuite(cfg)
	if err != nil {
		t.Fatalf("RunSerializedFaultSuite: %v", err)
	}
	if len(results) != 5 {
		t.Fatalf("fault levels = %d, want 5", len(results))
	}
	for _, r := range results {
		if r.Rounds != cfg.Rounds {
			t.Errorf("%s rounds = %d, want %d", r.Fault, r.Rounds, cfg.Rounds)
		}
		if r.SuccessfulRounds+r.FailedRounds != r.Rounds {
			t.Errorf("%s successful+failed = %d, want %d", r.Fault, r.SuccessfulRounds+r.FailedRounds, r.Rounds)
		}
		if r.SerializedBytesTotal == 0 {
			t.Errorf("%s serialized bytes = 0", r.Fault)
		}
		if r.ModeledBytesPerRound == 0 {
			t.Errorf("%s modeled bytes = 0", r.Fault)
		}
		if r.ElapsedNS <= 0 {
			t.Errorf("%s elapsed = %d, want > 0", r.Fault, r.ElapsedNS)
		}
	}
	// Clean and duplicate paths should complete every round; the lossy and
	// offline paths are expected to fail at least some rounds, but the suite
	// must still report a complete tally rather than aborting.
	if results[0].SuccessfulRounds != cfg.Rounds {
		t.Errorf("clean successful = %d, want %d", results[0].SuccessfulRounds, cfg.Rounds)
	}
	if results[3].SuccessfulRounds != cfg.Rounds {
		t.Errorf("duplicate successful = %d, want %d", results[3].SuccessfulRounds, cfg.Rounds)
	}
	if results[1].FailedRounds == 0 || results[2].FailedRounds == 0 || results[4].FailedRounds == 0 {
		t.Errorf("fault levels did not inject failures: %+v", results)
	}
}