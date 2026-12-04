// Command rdp_bridge exercises the real Go RDP accountant
// (internal/rdp_accountant.go) and prints the pinned correspondence values.
//
// The additive ledger (RecordStepRat/RecordShardStepRat) is exact rational
// arithmetic and must equal Lean's composeRDP/rdpAccountant exactly. The
// (epsilon, delta) conversion applied by CheckBudget/GetCurrentEpsilon is a
// float64 log term that Go's Lean-side formalization models only as the real
// function rdpToApproxDP, so it is printed separately and is NOT part of the
// exact ledger pin.
package main

import (
	"encoding/json"
	"fmt"
	"math/big"
	"os"
	"strings"

	smp "github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal"
)

type ledgerCase struct {
	Name             string            `json:"name"`
	TotalEpsilon     string            `json:"total_epsilon"`
	Shards           map[string]string `json:"shards,omitempty"`
	ConvertedEpsilon float64           `json:"converted_epsilon"`
	ConversionTerm   float64           `json:"conversion_term"`
	CheckBudget      string            `json:"check_budget"`
	CanRecord        *canRecord        `json:"can_record,omitempty"`
}

type canRecord struct {
	Allowed   bool    `json:"allowed"`
	Projected float64 `json:"projected_epsilon"`
}

func ratString(r *big.Rat) string {
	if r == nil {
		return ""
	}
	return r.RatString()
}

func newAcc(budget float64) *smp.RDPAccountant {
	return smp.NewRDPAccountant(budget, 1e-5)
}

func main() {
	out := map[string]interface{}{}

	// 1. Flat ledger: composeRDP [1/10, 3/20, 7/100, 1/5] = 13/25.
	acc := newAcc(1000.0)
	for _, r := range []*big.Rat{big.NewRat(1, 10), big.NewRat(3, 20), big.NewRat(7, 100), big.NewRat(1, 5)} {
		acc.RecordStepRat(r)
	}
	out["flat_ledger"] = ledgerCase{
		Name:             "flat_13_25",
		TotalEpsilon:     ratString(acc.TotalEpsilon),
		ConvertedEpsilon: acc.GetCurrentEpsilon(),
		ConversionTerm:   conversionTerm(acc),
		CheckBudget:      checkBudget(acc),
	}

	// 2. Same four steps split across two shards (grouping must not matter).
	acc2 := newAcc(1000.0)
	acc2.RecordShardStepRat("shard-a", big.NewRat(1, 10))
	acc2.RecordShardStepRat("shard-a", big.NewRat(3, 20))
	acc2.RecordShardStepRat("shard-b", big.NewRat(7, 100))
	acc2.RecordShardStepRat("shard-b", big.NewRat(1, 5))
	out["shard_split"] = ledgerCase{
		Name:         "shard_split_13_25",
		TotalEpsilon: ratString(acc2.TotalEpsilon),
		Shards: map[string]string{
			"shard-a": ratString(acc2.GetShardEpsilonRat("shard-a")),
			"shard-b": ratString(acc2.GetShardEpsilonRat("shard-b")),
		},
		ConvertedEpsilon: acc2.GetCurrentEpsilon(),
		ConversionTerm:   conversionTerm(acc2),
		CheckBudget:      checkBudget(acc2),
	}

	// 3. Gaussian step: alpha=10, sigma=2 -> 10/(2*4) = 5/4.
	acc3 := newAcc(1000.0)
	if err := acc3.RecordGaussianStepRDP(2.0); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	out["gaussian_step"] = ledgerCase{
		Name:             "gaussian_sigma2_5_4",
		TotalEpsilon:     ratString(acc3.TotalEpsilon),
		ConvertedEpsilon: acc3.GetCurrentEpsilon(),
		ConversionTerm:   conversionTerm(acc3),
		CheckBudget:      checkBudget(acc3),
	}

	// 4. Empty ledger.
	acc4 := newAcc(1000.0)
	out["empty_ledger"] = ledgerCase{
		Name:             "empty",
		TotalEpsilon:     ratString(acc4.TotalEpsilon),
		ConvertedEpsilon: acc4.GetCurrentEpsilon(),
		ConversionTerm:   conversionTerm(acc4),
		CheckBudget:      checkBudget(acc4),
	}

	// 5. The documented conversion gap: raw ledger 13/25 = 0.52 is under a
	//    0.6 budget, but the converted value 0.52 + log(1/1e-5)/9 is not.
	acc5 := newAcc(0.6)
	for _, r := range []*big.Rat{big.NewRat(1, 10), big.NewRat(3, 20), big.NewRat(7, 100), big.NewRat(1, 5)} {
		acc5.RecordStepRat(r)
	}
	allowed, projected := acc5.CanRecordRDP(0.0)
	out["conversion_gap"] = ledgerCase{
		Name:             "raw_under_budget_converted_over",
		TotalEpsilon:     ratString(acc5.TotalEpsilon),
		ConvertedEpsilon: acc5.GetCurrentEpsilon(),
		ConversionTerm:   conversionTerm(acc5),
		CheckBudget:      checkBudget(acc5),
		CanRecord:        &canRecord{Allowed: allowed, Projected: projected},
	}

	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(out); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func conversionTerm(a *smp.RDPAccountant) float64 {
	return a.GetCurrentEpsilon() - mustFloat(a.TotalEpsilon)
}

func mustFloat(r *big.Rat) float64 {
	f, _ := r.Float64()
	return f
}

func checkBudget(a *smp.RDPAccountant) string {
	if err := a.CheckBudget(); err != nil {
		return "exceeded: " + strings.TrimPrefix(err.Error(), "privacy budget exhausted: ")
	}
	return "ok"
}
