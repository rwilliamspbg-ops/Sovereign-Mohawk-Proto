// Command multikrum_bridge computes the pinned Multi-Krum correspondence
// vectors with the real Go implementation (internal/multikrum.go) and prints
// them as JSON.
//
// The same inputs, with the expected selections/gradients, are hardcoded in
// internal/multikrum_lean_correspondence_test.go and
// internal/multikrum_lean_correspondence_test.go's general-m case, so this
// entrypoint is an independent re-derivation of the numbers the Go test
// asserts. Lean's side of the bridge is proofs/Refinement/MultiKrum.lean;
// see Lean/Bridge.lean.
package main

import (
	"encoding/json"
	"fmt"
	"os"

	smp "github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal"
)

type vec struct {
	Name      string      `json:"name"`
	Updates   [][]float64 `json:"updates"`
	F         int         `json:"f"`
	M         int         `json:"m"`
	Selected  []int       `json:"selected"`
	Gradients [][]float64 `json:"gradients"`
	Scores    []float64   `json:"scores"`
	Err       string      `json:"error,omitempty"`
}

type envCase struct {
	Name      string `json:"name"`
	Updates   [][]float64 `json:"updates"`
	F         int         `json:"f"`
	M         int         `json:"m"`
	Selected  []int       `json:"selected"`
	Err       string      `json:"error,omitempty"`
}

func run(name string, u [][]float64, f, m int) vec {
	sel, scores, err := smp.MultiKrumSelect(u, f, m)
	v := vec{Name: name, F: f, M: m, Updates: u, Selected: sel, Scores: scores}
	if err != nil {
		v.Err = err.Error()
		return v
	}
	dim := 0
	if len(u) > 0 {
		dim = len(u[0])
	}
	v.Gradients = make([][]float64, len(sel))
	for i, idx := range sel {
		row := make([]float64, dim)
		copy(row, u[idx])
		v.Gradients[i] = row
	}
	return v
}

func runEnv(name string, u [][]float64, f, m int) envCase {
	sel, _, err := smp.MultiKrumSelect(u, f, m)
	c := envCase{Name: name, Updates: u, F: f, M: m, Selected: sel}
	if err != nil {
		c.Err = err.Error()
	}
	return c
}

func main() {
	// 1. n=5, f=1 -> neighbors=2. Three honest gradients clustered near
	//    [0.1,0.1], two far Byzantine outliers. (Lean #eval: index 0.)
	n5 := [][]float64{
		{0.1, 0.1}, {0.1, 0.1}, {0.12, 0.09}, {100.0, -100.0}, {-99.0, 98.0},
	}
	// 2. n=7, f=2 -> neighbors=3. Four honest near [1,1,1], three outliers.
	n7 := [][]float64{
		{1.0, 1.0, 1.0}, {1.1, 0.9, 1.0}, {0.9, 1.1, 1.0}, {1.0, 1.0, 1.1},
		{100.0, -100.0, 0.0}, {-90.0, 90.0, 90.0}, {0.0, 0.0, -200.0},
	}
	// 3. n=4, f=0 -> neighbors=2, all honest.
	n4 := [][]float64{
		{2.0, 3.0}, {2.1, 2.9}, {1.9, 3.1}, {2.0, 3.05},
	}
	// 4. n=3, f=0 -> neighbors=1, exact 3-way score tie (each 1.0).
	n3 := [][]float64{{0.0}, {1.0}, {2.0}}
	// 5. n=7, f=1, m=2. Five honest near [1,1], two outliers.
	n7b := [][]float64{
		{1.0, 1.0}, {1.05, 0.95}, {0.95, 1.05}, {1.02, 0.98}, {0.98, 1.02},
		{50.0, -50.0}, {-50.0, 50.0},
	}
	// 6. n=6, f=1, m=3. Four honest near [2,2,2], two outliers.
	n6 := [][]float64{
		{2.0, 2.0, 2.0}, {2.1, 1.9, 2.0}, {1.9, 2.1, 2.0}, {2.0, 2.0, 2.1},
		{100.0, -100.0, 0.0}, {-100.0, 100.0, 0.0},
	}
	// 7. n=6, f=0, m=4: no Byzantine, general m over an all-honest set.
	n6c := [][]float64{
		{0.0, 0.0}, {0.5, 0.25}, {1.0, 1.0}, {2.0, 2.0}, {3.0, 3.0}, {4.0, 4.0},
	}

	out := map[string]interface{}{
		"correspondence": []vec{
			run("n5_f1_m1_honest_cluster", n5, 1, 1),
			run("n7_f2_m1_honest_cluster", n7, 2, 1),
			run("n4_f0_m1_all_honest", n4, 0, 1),
			run("n3_f0_m1_score_tie", n3, 0, 1),
			run("n7_f1_m2_honest_cluster", n7b, 1, 2),
			run("n6_f1_m3_honest_cluster", n6, 1, 3),
			run("n6_f0_m4_all_honest", n6c, 0, 4),
		},
		"envelope": []envCase{
			runEnv("reject_n_le_2f_plus_2", n4, 1, 1),
			// The caller-controlled m is capped at n-f (never n), so a
			// request to select everything still leaves one candidate out.
			runEnv("m_capped_at_n_minus_f", n7b, 1, 99),
			// m=0 is the default: m = neighbors = n-f-2.
			runEnv("m_zero_defaults_to_neighbors", n7b, 1, 0),
		},
	}

	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(out); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}