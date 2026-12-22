// Command multikrum_helper is a thin stdin/stdout JSON bridge around the
// repository's real aggregation implementations in internal: flat Multi-Krum
// by default, with the plain mean, coordinate-wise trimmed mean and median
// available as explicit modes. The CIFAR-10 Byzantine-ablation harness and the
// synthetic non-IID experiment shell out to this binary each round so the
// aggregation path under test is the Go implementation, not a Python
// re-implementation.
//
// Protocol (one JSON object per invocation, on stdin):
//
//	{"updates": [[float64,...], ...], "f": <int>, "m": <int>, "mode": "<name>"}
//
// mode is one of:
//
//	"krum"    (default) internal.MultiKrumAggregate -- flat Multi-Krum; m is
//	          interpreted by the Go implementation (default n-f-2 when <= 0)
//	"mean"    internal.Mean -- plain elementwise mean (FedAvg baseline)
//	"trimmed" internal.TrimmedMean -- coordinate-wise trimmed mean: drops the
//	          f lowest and f highest values per coordinate and averages the
//	          rest (plain mean when n <= 2*f, matching the benchmark reference)
//	"median"  internal.Median -- coordinate-wise median; for even n the average
//	          of the two middle values (numpy semantics)
//
// Response (on stdout):
//
//	{"ok": true, "selected": [int,...], "scores": [float64,...], "mean": [float64,...]}
//	{"ok": false, "error": "..."}
//
// "selected" and "scores" are only populated by the krum mode; the other modes
// return just "mean". Omitting "mode" keeps the previous krum behavior and
// response exactly.
package main

import (
	"encoding/json"
	"fmt"
	"os"

	internal "github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal"
)

type request struct {
	Updates [][]float64 `json:"updates"`
	F       int         `json:"f"`
	M       int         `json:"m"`
	// Mode selects the aggregation; empty means "krum" so existing callers
	// (which omit the field) keep their exact behavior and output.
	Mode string `json:"mode"`
}

type response struct {
	OK       bool      `json:"ok"`
	Error    string    `json:"error,omitempty"`
	Selected []int     `json:"selected,omitempty"`
	Scores   []float64 `json:"scores,omitempty"`
	Mean     []float64 `json:"mean,omitempty"`
}

// aggregate dispatches one mode to the internal implementation.
func aggregate(req request) ([]float64, []int, []float64, error) {
	switch req.Mode {
	case "", "krum":
		return internal.MultiKrumAggregate(req.Updates, req.F, req.M)
	case "mean":
		mean, err := internal.Mean(req.Updates)
		return mean, nil, nil, err
	case "trimmed", "trim", "trimmed_mean":
		mean, err := internal.TrimmedMean(req.Updates, req.F)
		return mean, nil, nil, err
	case "median":
		mean, err := internal.Median(req.Updates)
		return mean, nil, nil, err
	default:
		return nil, nil, nil, fmt.Errorf("unknown mode %q (want krum, mean, trimmed or median)", req.Mode)
	}
}

func main() {
	dec := json.NewDecoder(os.Stdin)
	var req request
	if err := dec.Decode(&req); err != nil {
		writeResp(response{OK: false, Error: fmt.Sprintf("decode request: %v", err)})
		os.Exit(2)
	}
	mean, selected, scores, err := aggregate(req)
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
