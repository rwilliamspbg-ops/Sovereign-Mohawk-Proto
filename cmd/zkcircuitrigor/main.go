// Command zkcircuitrigor is a scientific-rigor test of the ZK weight-update
// circuit and the gaussation (DP Gaussian) mechanism, mirroring the wire
// benchmark's rigor standard (multi-seed n>=5, explicit pass/fail, fail-closed).
//
// What it proves (empirically, in-process/loopback):
//   - COMPLETENESS: a valid seeded proof verifies against its true statement.
//   - SOUNDNESS (false statement): the SAME valid proof does NOT verify against a
//     mutated public statement (soundness: a proof for statement A must not
//     verify against statement B). Tested by mutating ModelHashAfter /
//     GradNormBound / DPEpsilon.
//   - SOUNDNESS (tamper): bit-flipped proof bytes are rejected.
//   - FAIL-CLOSED (fault injection): truncated / wrong-magic / wrong-version /
//     empty seeded proofs are rejected (no false accept).
//   - GAUSSATION (DP Gaussian mechanism): RDP(alpha) = alpha*S^2/(2*sigma^2)
//     calibration, and the accountant accumulates budget and fails CLOSED when
//     the epsilon budget is exceeded.
//
// Honest scope: the ZK circuit proves a DETERMINISTIC relation (not Gaussian
// sampling / not DP — the DP mechanism is a separate component, tested here);
// the Lean formalization is over a surrogate hash with no hardness assumption,
// so this is an empirical soundness/fail-closed test, not a machine-checked
// security proof of the real construction (see docs/ZK_WEIGHT_UPDATE_*).
//
// Usage: go run ./cmd/zkcircuitrigor -out results/zk
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"math/big"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal"
	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/dpmechanism"
	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/zkprover"
)

type check struct {
	Name   string `json:"name"`
	Expect string `json:"expect"` // "accept" | "reject"
	Got    string `json:"got"`    // "accept" | "reject" | "error"
	Passed bool   `json:"passed"`
	Detail string `json:"detail,omitempty"`
}

type timing struct {
	N       int       `json:"n"`
	MeanMs  float64   `json:"mean_ms"`
	CI95Ms  float64   `json:"ci95_ms"` // half-width
	MinMs   float64   `json:"min_ms"`
	MaxMs   float64   `json:"max_ms"`
	Samples []float64 `json:"samples_ms"`
}

type result struct {
	GeneratedAt string     `json:"generated_at"`
	Soundness   []check    `json:"soundness"`
	Prove       timing     `json:"prove"`
	Verify      timing     `json:"verify"`
	Gaussation  gaussation `json:"gaussation"`
	AllPassed   bool       `json:"all_passed"`
	Violations  []string   `json:"violations,omitempty"`
}

type gaussation struct {
	RDPCalibration []rdpPoint       `json:"rdp_calibration"`
	Accountant     accountantResult `json:"accountant"`
	Note           string           `json:"note"`
}

type rdpPoint struct {
	Alpha    float64 `json:"alpha"`
	RDP      float64 `json:"rdp"`
	Expected float64 `json:"expected"`
	Pass     bool    `json:"pass"`
}

type accountantResult struct {
	UnderBudgetEpsilon    float64 `json:"under_budget_epsilon"`
	UnderBudgetOK         bool    `json:"under_budget_ok"`
	OverBudgetEpsilon     float64 `json:"over_budget_epsilon"`
	OverBudgetFailsClosed bool    `json:"over_budget_fails_closed"`
	Steps                 int     `json:"steps"`
}

// seededFixture mirrors the seeded bench: zkprover strings/float64 inputs that
// GnarkProver.Prove converts to *big.Int internally.
func seededFixture() (zkprover.PublicInputs, zkprover.PrivateInputs) {
	secret := new(big.Int).Lsh(big.NewInt(1), 200)
	secretCommit, err := internal.SeededSecretCommit(secret)
	if err != nil {
		panic(err)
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
	return pub, priv
}

// decodeSeeded proves, decodes the seeded statement, re-encodes the raw proof
// with that statement, and builds the true WeightStatement (same 9 *big.Int
// fields) for the false-statement soundness test.
func decodeSeeded(pub zkprover.PublicInputs, priv zkprover.PrivateInputs) (raw []byte, trueSt internal.WeightStatement, err error) {
	prov := zkprover.GnarkProver{}
	proof, err := prov.Prove(context.Background(), pub, priv)
	if err != nil {
		return nil, internal.WeightStatement{}, fmt.Errorf("prove: %w", err)
	}
	pb, st, err := internal.DecodeWeightSeededProof(proof.Bytes)
	if err != nil {
		return nil, internal.WeightStatement{}, fmt.Errorf("decode: %w", err)
	}
	raw, err = internal.EncodeWeightSeededProof(pb, st)
	if err != nil {
		return nil, internal.WeightStatement{}, fmt.Errorf("encode: %w", err)
	}
	// trueSt = seeded statement copied into the legacy WeightStatement (same
	// 9 field names/types; mirrors the unexported weightStatementFromSeeded).
	trueSt = internal.WeightStatement(st)
	return raw, trueSt, nil
}

// mutate returns a copy of s with one public field changed by +1 (a false
// statement the same proof must not verify against).
func mutate(s internal.WeightStatement, field string) internal.WeightStatement {
	m := internal.WeightStatement{
		ModelHashBefore: s.ModelHashBefore, ModelHashAfter: s.ModelHashAfter,
		DatasetCommitment: s.DatasetCommitment, GradNormBound: s.GradNormBound,
		DPEpsilon: s.DPEpsilon, NoiseNormBound: s.NoiseNormBound,
		UpdateHash: s.UpdateHash, SecretCommit: s.SecretCommit, RoundNonce: s.RoundNonce,
	}
	switch field {
	case "ModelHashAfter":
		m.ModelHashAfter = new(big.Int).Add(s.ModelHashAfter, big.NewInt(1))
	case "GradNormBound":
		m.GradNormBound = new(big.Int).Add(s.GradNormBound, big.NewInt(1))
	case "DPEpsilon":
		m.DPEpsilon = new(big.Int).Add(s.DPEpsilon, big.NewInt(1))
	}
	return m
}

func verifyAgainst(raw []byte, expected internal.WeightStatement) (bool, error) {
	return internal.VerifyWeightSeededProofAgainst(raw, expected)
}

func verdict(ok bool, err error) string {
	if err != nil {
		return "reject" // a rejection with an error is still a reject for soundness/fail-closed
	}
	if ok {
		return "accept"
	}
	return "reject"
}

func soundnessTests(pub zkprover.PublicInputs, priv zkprover.PrivateInputs) []check {
	raw, trueSt, err := decodeSeeded(pub, priv)
	if err != nil {
		fmt.Fprintf(os.Stderr, "seeded decode failed: %v\n", err)
		os.Exit(1)
	}
	out := make([]check, 0, 3+3+4)

	// 1. Completeness: valid seeded proof verifies against its TRUE statement.
	ok, err := verifyAgainst(raw, trueSt)
	out = append(out, check{Name: "completeness_valid_proof_true_statement",
		Expect: "accept", Got: verdict(ok, err), Passed: ok && err == nil,
		Detail: fmt.Sprintf("ok=%v err=%v", ok, err)})

	// 2. SOUNDNESS (false statement): same proof vs MUTATED statements must REJECT.
	for _, field := range []string{"ModelHashAfter", "GradNormBound", "DPEpsilon"} {
		ok, err := verifyAgainst(raw, mutate(trueSt, field))
		got := verdict(ok, err)
		out = append(out, check{Name: "soundness_false_statement_" + field,
			Expect: "reject", Got: got, Passed: got == "reject",
			Detail: fmt.Sprintf("ok=%v err=%v (must reject a proof against a false statement)", ok, err)})
	}

	// 3. SOUNDNESS (tamper): bit-flip a proof byte -> must REJECT.
	tampered := append([]byte(nil), raw...)
	if len(tampered) > 8 {
		tampered[len(tampered)-1] ^= 0xFF
	}
	ok, err = verifyAgainst(tampered, trueSt)
	got := verdict(ok, err)
	out = append(out, check{Name: "soundness_tampered_proof",
		Expect: "reject", Got: got, Passed: got == "reject",
		Detail: fmt.Sprintf("ok=%v err=%v", ok, err)})

	// 4. FAIL-CLOSED (fault injection): malformed/truncated/wrong-magic/wrong-version/empty -> REJECT.
	faults := map[string][]byte{
		"truncated_proof": raw[:len(raw)/2],
		"wrong_magic":     append([]byte("XXXX"), raw[4:]...),
		"wrong_version":   func() []byte { b := append([]byte(nil), raw...); b[4] = 0xFF; return b }(),
		"empty":           {},
	}
	for name, bad := range faults {
		ok, err := verifyAgainst(bad, trueSt)
		got := verdict(ok, err)
		out = append(out, check{Name: "fail_closed_" + name,
			Expect: "reject", Got: got, Passed: got == "reject",
			Detail: fmt.Sprintf("ok=%v err=%v", ok, err)})
	}
	return out
}

func timeSeeds(n int, fn func() error) (timing, error) {
	samples := make([]float64, 0, n)
	for i := 0; i < n; i++ {
		start := time.Now()
		if err := fn(); err != nil {
			return timing{}, err
		}
		samples = append(samples, float64(time.Since(start).Microseconds())/1000.0)
	}
	sorted := append([]float64(nil), samples...)
	sort.Float64s(sorted)
	mean := 0.0
	for _, s := range samples {
		mean += s
	}
	mean /= float64(len(samples))
	var sd float64
	for _, s := range samples {
		sd += (s - mean) * (s - mean)
	}
	sd = math.Sqrt(sd / float64(len(samples)-1))
	ci := 1.96 * sd / math.Sqrt(float64(len(samples)))
	return timing{N: len(samples), MeanMs: mean, CI95Ms: ci, MinMs: sorted[0], MaxMs: sorted[len(sorted)-1], Samples: samples}, nil
}

func gaussationTests() gaussation {
	g := gaussation{Note: "DP Gaussian mechanism is a SEPARATE component from the deterministic ZK circuit (circuit proves the relation, not the noise sampling). Validating the mechanism layer here."}

	const sensitivity, sigma, delta = 1.0, 2.0, 1e-5
	gm, err := dpmechanism.NewGaussian(sensitivity, sigma, delta)
	if err != nil {
		g.RDPCalibration = []rdpPoint{{Alpha: 0, Pass: false}}
		return g
	}
	for _, alpha := range []float64{2, 4, 8, 16, 32} {
		rdp, err := gm.RDP(alpha)
		expected := alpha * sensitivity * sensitivity / (2 * sigma * sigma)
		pass := err == nil && math.Abs(rdp-expected) < 1e-9
		g.RDPCalibration = append(g.RDPCalibration, rdpPoint{Alpha: alpha, RDP: rdp, Expected: expected, Pass: pass})
	}

	// Accountant: accumulates budget, passes under budget, FAILS CLOSED when the
	// budget would be exceeded (RecordGaussian refuses with "budget exhausted",
	// mirroring internal/dpmechanism/accountant_test.go: maxEpsilon=20 fits 14
	// steps at RDP/step=1.25, the 15th is rejected).
	ac, err := dpmechanism.NewAccountant(20, 1e-5, 10) // maxEpsilon=20, alpha=10
	if err == nil {
		// under budget: 3 steps, sensitivity=1, sigma=2 -> RDP/step=1.25, well under 20
		underOK := true
		for i := 0; i < 3; i++ {
			if err := ac.RecordGaussian(1.0, 2.0); err != nil {
				underOK = false
			}
		}
		g.Accountant.UnderBudgetEpsilon = ac.Epsilon()
		g.Accountant.UnderBudgetOK = underOK && ac.Check() == nil
		g.Accountant.Steps = ac.Steps()

		// over budget: record until the accountant refuses (fail closed).
		exhausted := false
		for i := 0; i < 1000; i++ {
			if err := ac.RecordGaussian(1.0, 2.0); err != nil {
				if strings.Contains(err.Error(), "budget exhausted") {
					exhausted = true
				}
				break
			}
		}
		g.Accountant.OverBudgetEpsilon = ac.Epsilon()
		g.Accountant.OverBudgetFailsClosed = exhausted
	}
	return g
}

// writeArtifact marshals and writes the JSON artifact, returning any error.
func writeArtifact(outDir, name string, v any) error {
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return fmt.Errorf("create artifact dir: %w", err)
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal artifact: %w", err)
	}
	if err := os.WriteFile(filepath.Join(outDir, name), b, 0o644); err != nil {
		return fmt.Errorf("write artifact: %w", err)
	}
	return nil
}

func main() {
	outDir := flag.String("out", "results/zk", "directory for the JSON artifact")
	flag.Parse()

	pub, priv := seededFixture()
	sc := soundnessTests(pub, priv)

	prov := zkprover.GnarkProver{}
	ctx := context.Background()
	proveT, err := timeSeeds(7, func() error { _, err := prov.Prove(ctx, pub, priv); return err })
	if err != nil {
		fmt.Fprintf(os.Stderr, "prove timing failed: %v\n", err)
		os.Exit(1)
	}
	warm, err := prov.Prove(ctx, pub, priv)
	if err != nil {
		fmt.Fprintf(os.Stderr, "warm prove failed: %v\n", err)
		os.Exit(1)
	}
	verifyT, err := timeSeeds(7, func() error {
		ok, err := prov.Verify(ctx, pub, warm)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("seeded proof did not verify")
		}
		return nil
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "verify timing failed: %v\n", err)
		os.Exit(1)
	}

	g := gaussationTests()

	res := result{
		Soundness:  sc,
		Prove:      proveT,
		Verify:     verifyT,
		Gaussation: g,
	}

	allPassed := true
	for _, c := range sc {
		if !c.Passed {
			allPassed = false
			res.Violations = append(res.Violations, fmt.Sprintf("soundness check failed: %s (expect %s, got %s)", c.Name, c.Expect, c.Got))
		}
	}
	for _, p := range g.RDPCalibration {
		if !p.Pass {
			allPassed = false
			res.Violations = append(res.Violations, fmt.Sprintf("RDP calibration failed at alpha=%g (got %g want %g)", p.Alpha, p.RDP, p.Expected))
		}
	}
	if !g.Accountant.UnderBudgetOK {
		allPassed = false
		res.Violations = append(res.Violations, "accountant did not pass under budget")
	}
	if !g.Accountant.OverBudgetFailsClosed {
		allPassed = false
		res.Violations = append(res.Violations, "accountant did NOT fail closed when budget exceeded")
	}
	res.AllPassed = allPassed

	// Artifact write failure is fatal (nonzero exit): exiting 0 without a
	// fresh artifact lets full_suite read a stale artifact and call it ok.
	if err := writeArtifact(*outDir, "zk-circuit-rigor-latest.json", res); err != nil {
		fmt.Fprintf(os.Stderr, "zkcircuitrigor: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("=== ZK circuit + gaussation scientific-rigor test ===")
	fmt.Printf("soundness/fail-closed checks: %d/%d passed\n", countPassed(sc), len(sc))
	for _, c := range sc {
		status := "PASS"
		if !c.Passed {
			status = "FAIL"
		}
		fmt.Printf("  [%s] %-45s expect=%s got=%s\n", status, c.Name, c.Expect, c.Got)
	}
	fmt.Printf("seeded prove multi-seed (n=%d): mean=%.2fms CI95=±%.2fms [%.2f, %.2f]\n",
		proveT.N, proveT.MeanMs, proveT.CI95Ms, proveT.MinMs, proveT.MaxMs)
	fmt.Printf("seeded verify multi-seed (n=%d): mean=%.2fms CI95=±%.2fms [%.2f, %.2f]\n",
		verifyT.N, verifyT.MeanMs, verifyT.CI95Ms, verifyT.MinMs, verifyT.MaxMs)
	fmt.Printf("gaussation: RDP calibration %d/%d pass; accountant under-budget ok=%v (eps=%.4g), over-budget fails-closed=%v (eps=%.4g)\n",
		countTrue(g.RDPCalibration), len(g.RDPCalibration), g.Accountant.UnderBudgetOK, g.Accountant.UnderBudgetEpsilon, g.Accountant.OverBudgetFailsClosed, g.Accountant.OverBudgetEpsilon)
	if allPassed {
		fmt.Println("RESULT: PASS (soundness/fail-closed hold; gaussation mechanism consistent)")
	} else {
		fmt.Println("RESULT: FAIL — violations:")
		for _, v := range res.Violations {
			fmt.Printf("  - %s\n", v)
		}
		os.Exit(1)
	}
}

func countPassed(cs []check) int {
	n := 0
	for _, c := range cs {
		if c.Passed {
			n++
		}
	}
	return n
}

func countTrue(ps []rdpPoint) int {
	n := 0
	for _, p := range ps {
		if p.Pass {
			n++
		}
	}
	return n
}
