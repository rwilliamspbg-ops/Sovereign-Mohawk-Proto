// Command multikrum_helper is a thin stdin/stdout JSON bridge around the
// repository's real Multi-Krum aggregator (internal.MultiKrumAggregate). The
// CIFAR-10 Byzantine-ablation harness shells out to this binary each round so
// the security-critical selection path under test is the Go implementation,
// not a Python re-implementation.
//
// Protocol (one JSON object per invocation, on stdin):
//
//	{"updates": [[float64,...], ...], "f": <int>, "m": <int>}
//
// Response (on stdout):
//
//	{"ok": true, "selected": [int,...], "scores": [float64,...], "mean": [float64,...]}
//	{"ok": false, "error": "..."}
package main

import (
	"encoding/json"
	"fmt"
	"os"

	internal "github.com/rwilliamspbg-ops/sovereign-mohawk-proto/internal"
)

type request struct {
	Updates [][]float64 `json:"updates"`
	F       int         `json:"f"`
	M       int         `json:"m"`
}

type response struct {
	OK       bool      `json:"ok"`
	Error    string    `json:"error,omitempty"`
	Selected []int     `json:"selected,omitempty"`
	Scores   []float64 `json:"scores,omitempty"`
	Mean     []float64 `json:"mean,omitempty"`
}

func main() {
	dec := json.NewDecoder(os.Stdin)
	var req request
	if err := dec.Decode(&req); err != nil {
		writeResp(response{OK: false, Error: fmt.Sprintf("decode request: %v", err)})
		os.Exit(2)
	}
	mean, selected, scores, err := internal.MultiKrumAggregate(req.Updates, req.F, req.M)
	if err != nil {
		writeResp(response{OK: false, Error: err.Error()})
		os.Exit(1)
	}
	writeResp(response{OK: true, Selected: selected, Scores: scores, Mean: mean})
}

func writeResp(r response) {
	enc := json.NewEncoder(os.Stdout)
	if err := enc.Encode(r); err != nil {
		fmt.Fprintf(os.Stderr, "encode response: %v\n", err)
	}
}
