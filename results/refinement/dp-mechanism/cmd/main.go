// Command dp-mechanism prints the pinned Gaussian-mechanism correspondence
// values: the RDP guarantee D_alpha(M(x) || M(x')) <= alpha*Delta^2/(2*sigma^2)
// for adjacent inputs, and the noise multiplier sigma/Delta, on four fixed
// inputs, each as an exact rational.
//
// Lean counterpart: LeanFormalization.GaussianMechanism
// (proofs/LeanFormalization/GaussianMechanism.lean), traceability-matrix row 50.
// The exact declarations this corresponds to are gaussianMechanism_rdp and
// gaussianRDPBound_measure_general. internal/dpmechanism implements the
// mechanism in Go; this entrypoint evaluates the Go implementation on the same
// rows so run.sh can diff it against the Lean bridge
// (results/refinement/dp-mechanism/Lean/Bridge.lean).
//
// This is a PINNED EMPIRICAL CORRESPONDENCE, not a machine-checked
// cross-language equality: Lean cannot invoke Go (and Go cannot invoke Lean).
// Every float64 the mechanism returns is converted to the *exact* rational value
// of that float with big.Rat.SetFloat64 (no tolerance). SetFloat64 returns nil
// only for non-finite inputs (+/-Inf and NaN); every finite float64 has an exact
// rational value.
package main

import (
	"encoding/json"
	"fmt"
	"math/big"
	"os"

	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/dpmechanism"
)

// row is one pinned input and its two exact-rational results.
type row struct {
	Sensitivity     string `json:"sensitivity"`
	Sigma           string `json:"sigma"`
	Alpha           string `json:"alpha"`
	RDP             string `json:"rdp"`
	NoiseMultiplier string `json:"noise_multiplier"`
}

// output is the deterministic JSON document printed to stdout.
type output struct {
	Package   string `json:"package"`
	MatrixRow int    `json:"matrix_row"`
	Rows      []row  `json:"rows"`
}

// pinnedInput is one (sensitivity, sigma, alpha) triple.
type pinnedInput struct {
	sensitivity float64
	sigma       float64
	alpha       float64
}

// pinnedInputs MUST stay in the Lean bridge's order: (1,1,10), (3,2,2),
// (2,4,4), (1,2,8). An ordered slice, not a map, so the JSON row order is fixed.
var pinnedInputs = []pinnedInput{
	{1, 1, 10},
	{3, 2, 2},
	{2, 4, 4},
	{1, 2, 8},
}

// ratString converts a finite float64 to the exact rational value of that float
// as a string. It returns "" for non-finite inputs (SetFloat64 returns nil).
func ratString(x float64) string {
	r := new(big.Rat).SetFloat64(x)
	if r == nil {
		return ""
	}
	return r.RatString()
}

func main() {
	out := output{
		Package:   "dp-mechanism",
		MatrixRow: 50,
		Rows:      make([]row, 0, len(pinnedInputs)),
	}
	for _, in := range pinnedInputs {
		g, err := dpmechanism.NewGaussian(in.sensitivity, in.sigma, 1e-5)
		if err != nil {
			fmt.Fprintf(os.Stderr, "NewGaussian(%g, %g): %v\n", in.sensitivity, in.sigma, err)
			os.Exit(1)
		}
		rdp, err := g.RDP(in.alpha)
		if err != nil {
			fmt.Fprintf(os.Stderr, "RDP(%g): %v\n", in.alpha, err)
			os.Exit(1)
		}
		out.Rows = append(out.Rows, row{
			Sensitivity:     ratString(in.sensitivity),
			Sigma:           ratString(in.sigma),
			Alpha:           ratString(in.alpha),
			RDP:             ratString(rdp),
			NoiseMultiplier: ratString(g.NoiseMultiplier()),
		})
	}

	b, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(string(b))
}
