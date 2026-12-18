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

// Command bftnetbench measures a serialized committee round over TCP loopback
// and independent wire fault levels. It is intentionally separate from
// cmd/bftbench: the latter is the compute-only simulator; this command is the
// wire-side companion and does not claim full 486-node distributed execution.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/hbft"
)

type wireSuite struct {
	Nodes       int                          `json:"nodes"`
	Dimension   int                          `json:"dimension"`
	Rounds      int                          `json:"rounds"`
	Seed        uint64                       `json:"seed"`
	GOOS        string                       `json:"goos"`
	GOARCH      string                       `json:"goarch"`
	GOMAXPROCS  int                          `json:"gomaxprocs"`
	Hostname    string                       `json:"hostname"`
	FaultLevels []hbft.SerializedRoundResult `json:"fault_levels"`
}

func main() {
	var cfg hbft.SerializedRoundConfig
	flag.IntVar(&cfg.Nodes, "nodes", 27, "nodes in the serialized committee")
	flag.IntVar(&cfg.Dimension, "dimension", 4, "gradient dimension")
	flag.IntVar(&cfg.Rounds, "rounds", 200, "rounds per fault level")
	flag.Uint64Var(&cfg.Seed, "seed", 42, "deterministic seed")
	flag.StringVar(&cfg.ListenAddr, "listen", "127.0.0.1:0", "TCP listen address (loopback by default)")
	out := flag.String("out", "", "write JSON report to path (default: stdout)")
	flag.Parse()

	results, err := hbft.RunSerializedFaultSuite(cfg)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	host, _ := os.Hostname()
	report := wireSuite{
		Nodes:       cfg.Nodes,
		Dimension:   cfg.Dimension,
		Rounds:      cfg.Rounds,
		Seed:        cfg.Seed,
		GOOS:        runtime.GOOS,
		GOARCH:      runtime.GOARCH,
		GOMAXPROCS:  runtime.GOMAXPROCS(0),
		Hostname:    host,
		FaultLevels: results,
	}
	raw, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	raw = append(raw, '\n')
	if *out != "" {
		if err := os.MkdirAll(filepath.Dir(*out), 0o755); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if err := os.WriteFile(*out, raw, 0o644); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	fmt.Print(string(raw))
}
