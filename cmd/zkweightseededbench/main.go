// Command zkweightseededbench measures the active private-seed production
// prover/verifier path. It writes a separate artifact so legacy benchmark data
// remains attributable to the legacy circuit only.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"time"

	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal"
	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/zkprover"
)

type measurement struct {
	Iterations int     `json:"iterations"`
	TotalMs    float64 `json:"total_ms"`
	MeanMs     float64 `json:"mean_ms"`
}

type budgets struct {
	VerifyMeanMs float64 `json:"verify_mean_ms"`
	ProveMeanMs  float64 `json:"prove_mean_ms"`
	SetupMs      float64 `json:"setup_ms"`
}

type report struct {
	GeneratedAt   string      `json:"generated_at"`
	GitSHA        string      `json:"git_sha,omitempty"`
	Mode          string      `json:"mode"`
	Constraints   int         `json:"constraints"`
	ProofBytes    int         `json:"proof_bytes"`
	EnvelopeBytes int         `json:"envelope_bytes"`
	Prove         measurement `json:"prove"`
	Verify        measurement `json:"verify"`
	Setup         measurement `json:"setup"`
	Budgets       budgets     `json:"budgets"`
	Violations    []string    `json:"violations"`
}

func measure(iterations int, fn func() error) (measurement, error) {
	start := time.Now()
	for i := 0; i < iterations; i++ {
		if err := fn(); err != nil {
			return measurement{}, err
		}
	}
	total := time.Since(start)
	return measurement{Iterations: iterations, TotalMs: float64(total.Microseconds()) / 1000, MeanMs: float64(total.Microseconds()) / 1000 / float64(iterations)}, nil
}

func main() {
	outDir := flag.String("out", "results/zk", "directory for the JSON artifact")
	proveN := flag.Int("prove-n", 3, "number of prove iterations")
	verifyN := flag.Int("verify-n", 50, "number of verify iterations")
	flag.Parse()
	if *proveN < 1 || *verifyN < 1 {
		fmt.Fprintln(os.Stderr, "prove-n and verify-n must be positive")
		os.Exit(2)
	}

	secret := new(big.Int).Lsh(big.NewInt(1), 200)
	secretCommit, err := internal.SeededSecretCommit(secret)
	if err != nil {
		fatal("secret commitment", err)
	}
	pub := zkprover.PublicInputs{
		ModelHashBefore: "0x1234567", DatasetCommitment: "0xdeadbeef",
		GradNormBound: 3, DPEpsilon: 3, NoiseNormBound: 0.001,
		SecretCommit: "0x" + secretCommit.Text(16), RoundNonce: "0x7123",
	}
	priv := zkprover.PrivateInputs{
		Gradients:    []float64{0.5, -0.25, 1, -1.5, 2, -0.75, 0.125, -0.5},
		ClientSecret: "0x" + secret.Text(16), TrainingSteps: 7,
	}
	prover := zkprover.GnarkProver{}

	setup, err := measure(1, func() error {
		_, err := internal.WeightSeededCircuitConstraintCount()
		return err
	})
	if err != nil {
		fatal("setup", err)
	}
	constraints, err := internal.WeightSeededCircuitConstraintCount()
	if err != nil {
		fatal("constraint count", err)
	}

	warm, err := prover.Prove(context.Background(), pub, priv)
	if err != nil {
		fatal("warmup prove", err)
	}
	prove, err := measure(*proveN, func() error {
		_, err := prover.Prove(context.Background(), pub, priv)
		return err
	})
	if err != nil {
		fatal("prove", err)
	}
	verify, err := measure(*verifyN, func() error {
		ok, err := prover.Verify(context.Background(), pub, warm)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("seeded proof did not verify")
		}
		return nil
	})
	if err != nil {
		fatal("verify", err)
	}

	rawProof, _, err := internal.DecodeWeightSeededProof(warm.Bytes)
	if err != nil {
		fatal("decode warm proof", err)
	}
	// Seeded reference budgets. These are the legacy WeightUpdateCircuit
	// budgets (see cmd/zkweightbench) reused as the initial seeded
	// reference values, with one documented exception:
	//
	//   - verify 15 ms: the seeded verifier does the same Groth16 pairing
	//     work as the legacy verifier.
	//   - prove 5000 ms: the seeded circuit is larger, but prove cost is
	//     still dominated by the same field arithmetic.
	//   - setup 600000 ms: the seeded circuit's in-process
	//     mpcSetupBN254 ceremony measured 131.7 s and 181.2 s on two
	//     consecutive runs on a single host (see
	//     results/zk/weight-proof-seeded-latest.json for the latest
	//     sample), so the legacy 120 s budget would have been exceeded
	//     outright, and a 300 s budget leaves only ~1.7x headroom over the
	//     slower sample, which flakes on shared CI runners. 600 s keeps a
	//     ~3.3x margin over the slower measured value while still failing
	//     loudly if the setup path regresses by more than ~3x. It stays
	//     well inside the 30-minute workflow timeout.
	//
	// These are budget ceilings, not performance claims: the artifact
	// records the measured value next to the budget so the two can be
	// compared.
	b := budgets{VerifyMeanMs: 15, ProveMeanMs: 5000, SetupMs: 600000}
	report := report{
		GeneratedAt: time.Now().UTC().Format(time.RFC3339), GitSHA: os.Getenv("GITHUB_SHA"),
		Mode:        "WeightUpdateCircuitSeeded (development setup; deterministic centered 16-bit truncated PRF noise)",
		Constraints: constraints, ProofBytes: len(rawProof), EnvelopeBytes: len(warm.Bytes),
		Prove: prove, Verify: verify, Setup: setup,
		Budgets: b, Violations: []string{},
	}
	if verify.MeanMs > b.VerifyMeanMs {
		report.Violations = append(report.Violations, fmt.Sprintf("verify mean %.3f ms exceeds budget %.3f ms", verify.MeanMs, b.VerifyMeanMs))
	}
	if prove.MeanMs > b.ProveMeanMs {
		report.Violations = append(report.Violations, fmt.Sprintf("prove mean %.3f ms exceeds budget %.3f ms", prove.MeanMs, b.ProveMeanMs))
	}
	if setup.MeanMs > b.SetupMs {
		report.Violations = append(report.Violations, fmt.Sprintf("setup %.3f ms exceeds budget %.3f ms", setup.MeanMs, b.SetupMs))
	}
	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		fatal("mkdir", err)
	}
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		fatal("marshal", err)
	}
	for _, file := range []string{filepath.Join(*outDir, "weight-proof-seeded-latest.json"), filepath.Join(*outDir, "weight-proof-seeded-"+time.Now().UTC().Format("2006-01-02T15-04-05Z")+".json")} {
		if err := os.WriteFile(file, data, 0o644); err != nil {
			fatal("write "+file, err)
		}
	}
	fmt.Printf("seeded constraints=%d proof=%dB envelope=%dB setup=%.1fms prove=%.2fms/op verify=%.3fms/op\n", constraints, len(rawProof), len(warm.Bytes), setup.MeanMs, prove.MeanMs, verify.MeanMs)
	if len(report.Violations) > 0 {
		for _, v := range report.Violations {
			fmt.Fprintf(os.Stderr, "BUDGET VIOLATION: %s\n", v)
		}
		os.Exit(1)
	}
}

func fatal(label string, err error) {
	fmt.Fprintf(os.Stderr, "%s failed: %v\n", label, err)
	os.Exit(1)
}
