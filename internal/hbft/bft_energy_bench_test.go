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

import (
	"testing"

	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/energy"
)

// BenchmarkRunRound_BoundsBytes reports bytes/op for a fixed BFT round and,
// when a RAPL counter is available, joules/op. It is the Go benchmark entry
// point for the same modeled workload as cmd/bftbench.
func BenchmarkRunRound_BoundsBytes(b *testing.B) {
	sim := newTestBFTBenchmarkSimulator(b)
	bytesPerRound := uint64(108*(2*8*2+64) + 128)
	meter := energy.Open()
	b.ReportMetric(float64(bytesPerRound), "bytes/op")
	b.ResetTimer()
	meter.Start()
	for i := 0; i < b.N; i++ {
		if _, err := sim.RunRound(); err != nil {
			b.StopTimer()
			b.Fatalf("RunRound: %v", err)
		}
	}
	joules, source, err := meter.Stop()
	if err != nil || source != "rapl" {
		// No usable hardware counter; the bytes/op and ns/op metrics remain.
		return
	}
	b.ReportMetric(joules/float64(b.N), "joules/op")
	if joules > 0 {
		b.ReportMetric(float64(bytesPerRound)*float64(b.N)/joules, "bytes/joule")
	}
}

// BenchmarkChernoffFailureBound reports the cost of evaluating one BFT
// Chernoff bound. bytes/op is the serialized five-parameter input plus the
// scalar output.
func BenchmarkChernoffFailureBound(b *testing.B) {
	const (
		t  = 12
		c  = 27
		k  = c / 2
		p  = 0.1
		zz = 2
	)
	b.ReportMetric(48, "bytes/op")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = ChernoffFailureBound(t, c, k, p, zz)
	}
}

func newTestBFTBenchmarkSimulator(b *testing.B) *Simulator {
	b.Helper()
	sim, err := NewSimulator(SimulatorConfig{
		Topology: TopologyConfig{
			Tiers:             2,
			CommitteesPerTier: 2,
			NodesPerCommittee: 27,
		},
		ByzantineRate: 0.1,
		Adversary:     OutlierAdversary{Magnitude: 100},
		Dimension:     2,
		Seed:          42,
	})
	if err != nil {
		b.Fatalf("NewSimulator: %v", err)
	}
	return sim
}
