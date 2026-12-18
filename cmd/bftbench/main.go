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

// Command bftbench measures BFT simulation rounds and reports the modeled
// data volume and, when a hardware energy counter is available, measured
// Joules per round. The byte count is an explicit model: each node's gradient
// is counted twice (upload and download) plus signature/VRF bytes and a fixed
// proof overhead. It is not a packet capture and does not claim a production
// wire count.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/energy"
	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/hbft"
	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/procstats"
)

type benchConfig struct {
	Tiers             int
	CommitteesPerTier int
	NodesPerCommittee int
	Dimension         int
	Iterations        int
	Seed              uint64
	Byzantine         float64
	Out               string
}

type result struct {
	Topo              hbft.TopologyConfig `json:"topology"`
	Nodes             int                 `json:"nodes"`
	Dimension         int                 `json:"dimension"`
	Rounds            int                 `json:"rounds"`
	BytesPerRound     uint64              `json:"bytes_per_round"`
	BytesTotal        uint64              `json:"bytes_total"`
	ElapsedNS         int64               `json:"elapsed_ns"`
	NSPerRound        float64             `json:"ns_per_round"`
	ChernoffBound     float64             `json:"chernoff_bound"`
	EnergySource      string              `json:"energy_source"`
	JoulesTotal       *float64            `json:"joules_total,omitempty"`
	JoulesPerRound    *float64            `json:"joules_per_round,omitempty"`
	BytesPerJoule     *float64            `json:"bytes_per_joule,omitempty"`
	GoVersion         string              `json:"go_version"`
	GOOS              string              `json:"goos"`
	GOARCH            string              `json:"goarch"`
	GOMAXPROCS        int                 `json:"gomaxprocs"`
	Hostname          string              `json:"hostname"`
	HeapAllocBytes    uint64              `json:"heap_alloc_bytes"`
	HeapSysBytes      uint64              `json:"heap_sys_bytes"`
	TotalAllocBytes   uint64              `json:"total_alloc_bytes"`
	NumGC             uint32              `json:"num_gc"`
	PeakRSSBytes      uint64              `json:"peak_rss_bytes"`
	PeakRSSAvailable  bool                `json:"peak_rss_available"`
	PeakRSSError      string              `json:"peak_rss_error,omitempty"`
	ProcessCPUSeconds float64             `json:"process_cpu_seconds"`
}

func runBench(cfg benchConfig) (result, error) {
	if cfg.Tiers <= 0 || cfg.CommitteesPerTier <= 0 || cfg.NodesPerCommittee <= 0 || cfg.Dimension <= 0 || cfg.Iterations <= 0 {
		return result{}, fmt.Errorf("bftbench: tiers, committees, nodes, dimension, and iterations must be positive")
	}
	sim, err := hbft.NewSimulator(hbft.SimulatorConfig{
		Topology: hbft.TopologyConfig{
			Tiers:             cfg.Tiers,
			CommitteesPerTier: cfg.CommitteesPerTier,
			NodesPerCommittee: cfg.NodesPerCommittee,
		},
		ByzantineRate: cfg.Byzantine,
		Adversary:     hbft.OutlierAdversary{Magnitude: 100},
		Dimension:     cfg.Dimension,
		Seed:          cfg.Seed,
	})
	if err != nil {
		return result{}, fmt.Errorf("bftbench: new simulator: %w", err)
	}

	nodes := cfg.Tiers * cfg.CommitteesPerTier * cfg.NodesPerCommittee
	bytesPerRound := uint64(nodes*(cfg.Dimension*8*2+64) + 128)
	chernoff, err := hbft.ChernoffFailureBound(
		cfg.Tiers*cfg.CommitteesPerTier,
		cfg.NodesPerCommittee,
		cfg.NodesPerCommittee/2,
		cfg.Byzantine,
		2,
	)
	if err != nil {
		return result{}, fmt.Errorf("bftbench: chernoff bound: %w", err)
	}
	if math.IsNaN(chernoff) || math.IsInf(chernoff, 0) {
		chernoff = 1
	}
	if chernoff > 1 {
		chernoff = 1
	}

	meter := energy.Open()
	meter.Start()
	start := time.Now()
	for i := 0; i < cfg.Iterations; i++ {
		if _, err := sim.RunRound(); err != nil {
			meter.Stop()
			return result{}, fmt.Errorf("bftbench: round %d: %w", i, err)
		}
	}
	elapsed := time.Since(start)
	joules, source, energyErr := meter.Stop()

	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	out := result{
		Topo: hbft.TopologyConfig{
			Tiers:             cfg.Tiers,
			CommitteesPerTier: cfg.CommitteesPerTier,
			NodesPerCommittee: cfg.NodesPerCommittee,
		},
		Nodes:           nodes,
		Dimension:       cfg.Dimension,
		Rounds:          cfg.Iterations,
		BytesPerRound:   bytesPerRound,
		BytesTotal:      bytesPerRound * uint64(cfg.Iterations),
		ElapsedNS:       elapsed.Nanoseconds(),
		NSPerRound:      float64(elapsed.Nanoseconds()) / float64(cfg.Iterations),
		ChernoffBound:   chernoff,
		EnergySource:    source,
		GoVersion:       runtime.Version(),
		GOOS:            runtime.GOOS,
		GOARCH:          runtime.GOARCH,
		GOMAXPROCS:      runtime.GOMAXPROCS(0),
		Hostname:        hostname(),
		HeapAllocBytes:  mem.HeapAlloc,
		HeapSysBytes:    mem.HeapSys,
		TotalAllocBytes: mem.TotalAlloc,
		NumGC:           mem.NumGC,
	}
	if peakRSS, peakErr := procstats.PeakRSSBytes(); peakErr == nil {
		out.PeakRSSBytes = peakRSS
		out.PeakRSSAvailable = true
	} else {
		out.PeakRSSError = peakErr.Error()
	}
	if cpu, cpuErr := procstats.ProcessCPUTime(); cpuErr == nil {
		out.ProcessCPUSeconds = cpu
	}
	if energyErr != nil {
		out.EnergySource = "unavailable"
	} else if joules >= 0 {
		jTotal := joules
		jPer := joules / float64(cfg.Iterations)
		out.JoulesTotal = &jTotal
		out.JoulesPerRound = &jPer
		if joules > 0 {
			bpj := float64(out.BytesTotal) / joules
			out.BytesPerJoule = &bpj
		}
	}
	return out, nil
}

func hostname() string {
	if h, err := os.Hostname(); err == nil {
		return h
	}
	return "unknown"
}

func writeResult(r result, path string) error {
	raw, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	if path == "" {
		_, err = fmt.Println(string(raw))
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, append(raw, '\n'), 0o644)
}

func main() {
	var cfg benchConfig
	flag.IntVar(&cfg.Tiers, "tiers", 3, "number of tiers")
	flag.IntVar(&cfg.CommitteesPerTier, "committees", 6, "committees per tier")
	flag.IntVar(&cfg.NodesPerCommittee, "nodes", 27, "nodes per committee")
	flag.IntVar(&cfg.Dimension, "dimension", 4, "gradient dimension")
	flag.IntVar(&cfg.Iterations, "iterations", 5000, "rounds to measure")
	flag.Uint64Var(&cfg.Seed, "seed", 42, "deterministic simulator seed")
	flag.Float64Var(&cfg.Byzantine, "byzantine", 0.1, "ground-truth Byzantine rate")
	flag.StringVar(&cfg.Out, "out", "", "write JSON report to path (default: stdout)")
	flag.Parse()

	r, err := runBench(cfg)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := writeResult(r, cfg.Out); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
