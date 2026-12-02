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
	secretCommit, err := internal.MiMCFields(secret)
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
	report := report{
		GeneratedAt: time.Now().UTC().Format(time.RFC3339), GitSHA: os.Getenv("GITHUB_SHA"),
		Mode:        "WeightUpdateCircuitSeeded (development setup; deterministic centered 16-bit truncated PRF noise)",
		Constraints: constraints, ProofBytes: len(rawProof), EnvelopeBytes: len(warm.Bytes),
		Prove: prove, Verify: verify, Setup: setup,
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
}

func fatal(label string, err error) {
	fmt.Fprintf(os.Stderr, "%s failed: %v\n", label, err)
	os.Exit(1)
}
