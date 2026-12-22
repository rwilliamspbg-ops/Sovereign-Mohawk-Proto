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

// Command hierarchical_krum_helper is a thin stdin/stdout JSON bridge around
// the repository's two-level HierarchicalKrumAggregate
// (internal/hierarchical_krum.go: per-tier Multi-Krum, then root Multi-Krum).
//
// It is a NEW helper, deliberately separate from
// benchmarks/cifar10_byzantine/multikrum_helper (which wraps the flat
// internal.MultiKrumAggregate and must not be edited for this work).
//
// Protocol (one JSON object per invocation, on stdin):
//
//	{"updates": [[float64,...], ...], "group_size": 5, "partition": "round_robin",
//	 "seed": 0, "f_group": -1, "f_root": -1, "m_group": 0, "m_root": 0}
//
// f_group/f_root of -1 mean "largest budget that satisfies n > 2f+2 at that
// level" (MaxByzantineForKrum), m_group/m_root of 0 mean the repository
// default m = n-f-2. Response:
//
//	{"ok": true, "mean": [...], "group_sizes": [...], "group_means": [[...]],
//	 "group_selected": [[...]], "root_selected": [...], "group_assignment": [...],
//	 "num_groups": 4, "levels": 2, "partition": "round_robin",
//	 "f_group": 1, "f_root": 0, "m_group": 2, "m_root": 2}
//
// Any precondition violation (including a tier that cannot satisfy n > 2f+2)
// is returned as {"ok": false, "error": "..."} with a non-zero exit code,
// never as a silently weakened aggregation.
package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal"
)

type request struct {
	Updates   [][]float64 `json:"updates"`
	GroupSize int         `json:"group_size"`
	Partition string      `json:"partition"`
	Seed      int64       `json:"seed"`
	FGroup    int         `json:"f_group"`
	FRoot     int         `json:"f_root"`
	MGroup    int         `json:"m_group"`
	MRoot     int         `json:"m_root"`
}

type response struct {
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
	internal.HierarchicalKrumResult
}

func main() {
	dec := json.NewDecoder(os.Stdin)
	var req request
	if err := dec.Decode(&req); err != nil {
		writeResp(response{OK: false, Error: fmt.Sprintf("decode request: %v", err)})
		os.Exit(2)
	}
	if len(req.Updates) == 0 {
		writeResp(response{OK: false, Error: "hierarchical_krum_helper: empty update batch"})
		os.Exit(1)
	}

	// Resolve "-1" budgets against the actual partition, so "auto" always
	// means the largest f that satisfies this level's n > 2f+2 precondition.
	plan, err := internal.PlanHierarchicalGroups(len(req.Updates), req.GroupSize, req.Partition, req.Seed)
	if err != nil {
		writeResp(response{OK: false, Error: err.Error()})
		os.Exit(1)
	}
	fGroup, fRoot := req.FGroup, req.FRoot
	if fGroup < 0 {
		fGroup = internal.MaxByzantineForKrum(plan.MinGroupSize)
	}
	if fRoot < 0 {
		fRoot = internal.MaxByzantineForKrum(plan.NumGroups)
	}

	res, err := internal.HierarchicalKrumAggregate(req.Updates, internal.HierarchicalKrumOptions{
		GroupSize: req.GroupSize,
		FGroup:    fGroup,
		MGroup:    req.MGroup,
		FRoot:     fRoot,
		MRoot:     req.MRoot,
		Partition: req.Partition,
		Seed:      req.Seed,
	})
	if err != nil {
		writeResp(response{OK: false, Error: err.Error()})
		os.Exit(1)
	}
	writeResp(response{OK: true, HierarchicalKrumResult: *res})
}

func writeResp(r response) {
	enc := json.NewEncoder(os.Stdout)
	if err := enc.Encode(r); err != nil {
		fmt.Fprintf(os.Stderr, "encode response: %v\n", err)
	}
}
