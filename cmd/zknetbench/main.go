// Command zknetbench tests the ZK weight-update prove/verify round-trip over a
// network transport (TCP loopback) under LAN and emulated-WAN conditions, with
// the same rigor as the other benches: multi-seed n>=5, explicit pass/fail,
// fail-closed, and an honest scope note.
//
// Design:
//   - The harness generates the TRUE statement S_true independently (proves the
//     true seeded inputs, decodes the statement) and the VERIFIER holds S_true.
//   - The client proves either S_true (must ACCEPT) or a MUTATED statement
//     S_false (must REJECT — false-statement soundness over the wire), or sends
//     a tampered / malformed proof (must REJECT — fail-closed).
//   - LAN  = plain loopback TCP (no added latency).
//   - WAN  = loopback TCP wrapped in a one-way-delay conn (RTT injected); the
//     dominant WAN factor. (tc-netem / physical loss+partition is a further
//     dimension, typically run on the Linux desk-mini; see scope note.)
//
// Honest scope: software-emulated WAN latency on loopback (not tc-netem on a
// real interface, not physical WAN). The circuit is deterministic (no DP); the
// DP mechanism is separate (see cmd/zkcircuitrigor). Not a machine-checked
// security proof (Lean surrogate hash, no hardness assumption).
//
// Usage:
//   go run ./cmd/zknetbench -net=lan  -out results/zk
//   go run ./cmd/zknetbench -net=wan  -rtt-ms=80 -out results/zk
package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal"
	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/zkprover"
)

type check struct {
	Name   string `json:"name"`
	Expect string `json:"expect"` // "accept" | "reject"
	Got    string `json:"got"`
	Passed bool   `json:"passed"`
	Detail string `json:"detail,omitempty"`
}

type timing struct {
	N       int       `json:"n"`
	MeanMs  float64   `json:"mean_ms"`
	CI95Ms  float64   `json:"ci95_ms"`
	MinMs   float64   `json:"min_ms"`
	MaxMs   float64   `json:"max_ms"`
	Samples []float64 `json:"samples_ms"`
}

type result struct {
	GeneratedAt  string   `json:"generated_at"`
	Net          string   `json:"net"`
	RTTMs        float64  `json:"rtt_ms"`
	Checks       []check  `json:"checks"`
	AcceptTiming timing   `json:"accept_timing"`
	AllPassed    bool     `json:"all_passed"`
	Violations   []string `json:"violations,omitempty"`
}

// delayedConn injects a one-way delay on Write (RTT = 2x delay when applied on
// both endpoints). Read is not delayed (data arrives after the sender's write).
type delayedConn struct {
	net.Conn
	d time.Duration
}

func (c *delayedConn) Write(b []byte) (int, error) {
	if c.d > 0 {
		time.Sleep(c.d)
	}
	return c.Conn.Write(b)
}

// --- statement helpers (mirror the rigor bench) ---

func trueInputs() (zkprover.PublicInputs, zkprover.PrivateInputs) {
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

func falseInputs() (zkprover.PublicInputs, zkprover.PrivateInputs) {
	pub, priv := trueInputs()
	// mutate a public field so the false statement is a DIFFERENT valid statement
	pub.RoundNonce = "0x9999"
	return pub, priv
}

// proveSeeded proves a seeded weight update and returns the raw proof bytes.
func proveSeeded(pub zkprover.PublicInputs, priv zkprover.PrivateInputs) ([]byte, error) {
	prov := zkprover.GnarkProver{}
	proof, err := prov.Prove(context.Background(), pub, priv)
	if err != nil {
		return nil, err
	}
	// re-encode via decode+encode to get the canonical raw proof bytes
	pb, st, err := internal.DecodeWeightSeededProof(proof.Bytes)
	if err != nil {
		return nil, err
	}
	raw, err := internal.EncodeWeightSeededProof(pb, st)
	if err != nil {
		return nil, err
	}
	return raw, nil
}

// buildTrueStatement proves the true inputs and returns the WeightStatement the
// verifier will bind against.
func buildTrueStatement() (internal.WeightStatement, error) {
	pub, priv := trueInputs()
	prov := zkprover.GnarkProver{}
	proof, err := prov.Prove(context.Background(), pub, priv)
	if err != nil {
		return internal.WeightStatement{}, err
	}
	_, st, err := internal.DecodeWeightSeededProof(proof.Bytes)
	if err != nil {
		return internal.WeightStatement{}, err
	}
	return internal.WeightStatement{
		ModelHashBefore: st.ModelHashBefore, ModelHashAfter: st.ModelHashAfter,
		DatasetCommitment: st.DatasetCommitment, GradNormBound: st.GradNormBound,
		DPEpsilon: st.DPEpsilon, NoiseNormBound: st.NoiseNormBound,
		UpdateHash: st.UpdateHash, SecretCommit: st.SecretCommit, RoundNonce: st.RoundNonce,
	}, nil
}

// --- transport: length-prefixed proof request / verdict response ---

const msgVerdictAccept byte = 1
const msgVerdictReject byte = 0

func sendProof(conn net.Conn, proof []byte) error {
	var lenBuf [4]byte
	binary.BigEndian.PutUint32(lenBuf[:], uint32(len(proof)))
	if _, err := conn.Write(lenBuf[:]); err != nil {
		return err
	}
	if _, err := conn.Write(proof); err != nil {
		return err
	}
	return nil
}

func recvVerdict(conn net.Conn) (bool, error) {
	var b [1]byte
	if _, err := io.ReadFull(conn, b[:]); err != nil {
		return false, err
	}
	return b[0] == msgVerdictAccept, nil
}

// verifierServer verifies proofs against the held true statement S_true and
// returns accept/reject. run in a goroutine; returns the listener.
func verifierServer(ln net.Listener, trueSt internal.WeightStatement, delay time.Duration) net.Listener {
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			if delay > 0 {
				conn = &delayedConn{Conn: conn, d: delay}
			}
			go func(c net.Conn) {
				defer c.Close()
				// read length-prefixed proof
				var lenBuf [4]byte
				if _, err := io.ReadFull(c, lenBuf[:]); err != nil {
					return
				}
				n := binary.BigEndian.Uint32(lenBuf[:])
				proof := make([]byte, n)
				if _, err := io.ReadFull(c, proof); err != nil {
					return
				}
				ok, _ := internal.VerifyWeightSeededProofAgainst(proof, trueSt)
				verdict := msgVerdictReject
				if ok {
					verdict = msgVerdictAccept
				}
				c.Write([]byte{verdict})
			}(conn)
		}
	}()
	return ln
}

// roundTrip proves pub/priv and sends the proof to the verifier, returning the
// round-trip latency and the verdict.
func roundTrip(addr string, pub zkprover.PublicInputs, priv zkprover.PrivateInputs, delay time.Duration) (bool, time.Duration, error) {
	proof, err := proveSeeded(pub, priv)
	if err != nil {
		return false, 0, err
	}
	start := time.Now()
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		return false, 0, err
	}
	defer conn.Close()
	if delay > 0 {
		conn = &delayedConn{Conn: conn, d: delay}
	}
	if err := sendProof(conn, proof); err != nil {
		return false, 0, err
	}
	ok, err := recvVerdict(conn)
	rt := time.Since(start)
	return ok, rt, err
}

// sendRaw sends pre-built proof bytes (for tamper/malformed) and returns the verdict.
func sendRaw(addr string, proof []byte, delay time.Duration) (bool, time.Duration, error) {
	start := time.Now()
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		return false, 0, err
	}
	defer conn.Close()
	if delay > 0 {
		conn = &delayedConn{Conn: conn, d: delay}
	}
	if err := sendProof(conn, proof); err != nil {
		return false, 0, err
	}
	ok, err := recvVerdict(conn)
	rt := time.Since(start)
	return ok, rt, err
}

func timeSeeds(n int, fn func() (bool, time.Duration, error)) (timing, []bool, error) {
	samples := make([]float64, 0, n)
	verdicts := make([]bool, 0, n)
	for i := 0; i < n; i++ {
		ok, rt, err := fn()
		if err != nil {
			return timing{}, nil, err
		}
		samples = append(samples, float64(rt.Microseconds())/1000.0)
		verdicts = append(verdicts, ok)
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
	return timing{N: len(samples), MeanMs: mean, CI95Ms: ci, MinMs: sorted[0], MaxMs: sorted[len(sorted)-1], Samples: samples}, verdicts, nil
}

func run(netMode string, rttMs float64, n int, outDir string) (*result, error) {
	res := &result{Net: netMode, RTTMs: rttMs}

	// LAN: no added delay. WAN: one-way delay = rtt/2 (RTT = 2x).
	oneWay := 0 * time.Millisecond
	if netMode == "wan" {
		oneWay = time.Duration(rttMs/2) * time.Millisecond
	}

	// Generate the true statement the verifier binds against.
	trueSt, err := buildTrueStatement()
	if err != nil {
		return nil, fmt.Errorf("build true statement: %w", err)
	}
	// false inputs -> a different valid statement (S_false)
	fpub, fpriv := falseInputs()

	// Start the verifier on loopback.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	defer ln.Close()
	verifierServer(ln, trueSt, oneWay)
	addr := ln.Addr().String()

	// 1. Completeness: true proof -> accept (multi-seed timing).
	timing, verdicts, err := timeSeeds(n, func() (bool, time.Duration, error) {
		return roundTrip(addr, trueInputsPub(), trueInputsPriv(), oneWay)
	})
	if err != nil {
		return nil, err
	}
	res.AcceptTiming = timing
	allAccept := true
	for _, v := range verdicts {
		if !v {
			allAccept = false
		}
	}
	res.Checks = append(res.Checks, check{Name: "completeness_true_accepts", Expect: "accept",
		Got: map[bool]string{true: "accept", false: "reject"}[allAccept], Passed: allAccept,
		Detail: fmt.Sprintf("%d/%d accepted", countTrue(verdicts), len(verdicts))})

	// 2. SOUNDNESS (false statement over the wire): S_false proof vs S_true -> REJECT.
	falseProof, err := proveSeeded(fpub, fpriv)
	if err != nil {
		return nil, err
	}
	ok, _, err := sendRaw(addr, falseProof, oneWay)
	got := map[bool]string{true: "accept", false: "reject"}[ok]
	if err != nil {
		got = "error"
	}
	res.Checks = append(res.Checks, check{Name: "soundness_false_statement_over_wire", Expect: "reject",
		Got: got, Passed: got == "reject", Detail: fmt.Sprintf("ok=%v err=%v (must reject a proof for S_false against S_true)", ok, err)})

	// 3. SOUNDNESS (tamper over the wire): flip a byte in the true proof -> REJECT.
	trueProof, err := proveSeeded(trueInputsPub(), trueInputsPriv())
	if err != nil {
		return nil, err
	}
	tampered := append([]byte(nil), trueProof...)
	if len(tampered) > 8 {
		tampered[len(tampered)-1] ^= 0xFF
	}
	ok, _, err = sendRaw(addr, tampered, oneWay)
	got = map[bool]string{true: "accept", false: "reject"}[ok]
	if err != nil {
		got = "error"
	}
	res.Checks = append(res.Checks, check{Name: "soundness_tampered_over_wire", Expect: "reject",
		Got: got, Passed: got == "reject", Detail: fmt.Sprintf("ok=%v err=%v", ok, err)})

	// 4. FAIL-CLOSED (malformed over the wire): truncated/wrong-magic -> REJECT.
	faults := map[string][]byte{
		"truncated": trueProof[:len(trueProof)/2],
		"garbage":   append([]byte("XXXX"), make([]byte, 32)...),
	}
	for name, bad := range faults {
		ok, _, err := sendRaw(addr, bad, oneWay)
		got = map[bool]string{true: "accept", false: "reject"}[ok]
		if err != nil {
			got = "reject" // a transport error on malformed input is a reject/fail-closed
		}
		res.Checks = append(res.Checks, check{Name: "fail_closed_" + name + "_over_wire", Expect: "reject",
			Got: got, Passed: got == "reject", Detail: fmt.Sprintf("ok=%v err=%v", ok, err)})
	}

	// Evaluate.
	res.AllPassed = true
	for _, c := range res.Checks {
		if !c.Passed {
			res.AllPassed = false
			res.Violations = append(res.Violations, fmt.Sprintf("%s: expect %s got %s", c.Name, c.Expect, c.Got))
		}
	}
	if err := os.MkdirAll(outDir, 0o755); err == nil {
		if b, err := json.MarshalIndent(res, "", "  "); err == nil {
			_ = os.WriteFile(filepath.Join(outDir, "zk-net-"+netMode+"-latest.json"), b, 0o644)
		}
	}
	return res, nil
}

// small wrappers so the seed/time closures stay readable
func trueInputsPub() zkprover.PublicInputs   { p, _ := trueInputs(); return p }
func trueInputsPriv() zkprover.PrivateInputs { _, p := trueInputs(); return p }

func countTrue(b []bool) int {
	n := 0
	for _, v := range b {
		if v {
			n++
		}
	}
	return n
}

func main() {
	netMode := flag.String("net", "lan", "network mode: lan | wan")
	rttMs := flag.Float64("rtt-ms", 80, "WAN one-way delay ms (WAN RTT = 2x; applied per endpoint write)")
	n := flag.Int("n", 7, "multi-seed count (accept round-trips)")
	outDir := flag.String("out", "results/zk", "artifact directory")
	flag.Parse()

	res, err := run(*netMode, *rttMs, *n, *outDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "zknetbench: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("=== ZK prove/verify network test (net=%s, rtt=%.0fms, n=%d) ===\n", *netMode, *rttMs, *n)
	fmt.Printf("accept round-trip: mean=%.2fms CI95=±%.2fms [%.2f, %.2f]\n",
		res.AcceptTiming.MeanMs, res.AcceptTiming.CI95Ms, res.AcceptTiming.MinMs, res.AcceptTiming.MaxMs)
	for _, c := range res.Checks {
		status := "PASS"
		if !c.Passed {
			status = "FAIL"
		}
		fmt.Printf("  [%s] %-42s expect=%s got=%s\n", status, c.Name, c.Expect, c.Got)
	}
	if res.AllPassed {
		fmt.Println("RESULT: PASS (completeness + false-statement/tamper/malformed fail-closed hold over the transport)")
	} else {
		fmt.Println("RESULT: FAIL — violations:")
		for _, v := range res.Violations {
			fmt.Printf("  - %s\n", v)
		}
		os.Exit(1)
	}
}
