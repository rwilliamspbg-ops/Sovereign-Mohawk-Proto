// Command zknetemprobe is the split prover/verifier harness for real
// tc-netem loss/partition experiments on a Linux host (desk-mini) against a
// verifier on another endpoint (e.g. the Windows bench host).
//
// It is the network-transport counterpart of cmd/zknetbench: the same seeded
// Groth16 statement, the same length-prefixed proof/verdict protocol, but with
// the prover and verifier in separate processes so a tc qdisc on the prover's
// egress interface sits in the proof direction.
//
// Modes:
//
//	zknetemprobe -mode=setup-dump -keys <dir>
//	    Generate the seeded Groth16 (pk, vk) and write proving_key.bin /
//	    verifying_key.bin into <dir>. Development single_party_dev setup.
//
//	zknetemprobe -mode=verifier -listen 0.0.0.0:54321 -keys <dir>
//	    Load the shared verifying key, derive the true seeded statement, and
//	    verify proofs sent over TCP. One verdict byte per connection.
//
//	zknetemprobe -mode=prover -addr <host>:<port> -keys <dir> [-n 7] [-timeout-ms 15000]
//	    Load the shared proving key, run n true round-trips (must accept) plus
//	    four reject cases (false statement, tampered, truncated, garbage; must
//	    reject), and write a JSON result with per-sample latencies.
//
//	zknetemprobe -mode=stmt
//	    Print the derived true statement as JSON (no keys needed; useful for
//	    preflight/cross-endpoint comparison).
//
// The seeded setup is per-process random by default; this harness therefore
// requires -mode=setup-dump on one endpoint and the same keys on both, or an
// explicit -mode=setup-dump export. See internal/zkweight_seeded_setup_export.go.
//
// Honest scope: this is a development single_party setup simulation, not a
// production ceremony. The proofs are real Groth16 proofs over the seeded
// WeightUpdateCircuitSeeded circuit; only the setup keys are shared.
package main

import (
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal"
)

const (
	msgVerdictAccept byte = 1
	msgVerdictReject byte = 0

	maxProofBytes     = 1 << 20 // 1 MiB sanity bound on a single proof envelope
	defaultN      int = 7
)

type rejectCase struct {
	Name   string  `json:"name"`
	Expect string  `json:"expect"` // "reject"
	Got    string  `json:"got"`    // "accept" | "reject" | "timeout" | "error"
	Passed bool    `json:"passed"`
	MS     float64 `json:"ms"`
	Detail string  `json:"detail,omitempty"`
}

type proverResult struct {
	Mode           string       `json:"mode"`
	N              int          `json:"n"`
	SamplesMS      []float64    `json:"samples_ms"`
	Accepted       int          `json:"accepted"`
	Total          int          `json:"total"`
	Timeouts       int          `json:"timeouts"`
	RejectCases    []rejectCase `json:"reject_cases"`
	AllAccepted    bool         `json:"all_accepted"`
	AllRejected    bool         `json:"all_rejected"`
	NoFalseAccepts bool         `json:"no_false_accepts"`
	Verdict        string       `json:"verdict"` // PASS | FAIL | INCOMPLETE
	GeneratedAt    string       `json:"generated_at"`
}

func main() {
	mode := flag.String("mode", "all", "setup-dump | prover | verifier | stmt")
	keys := flag.String("keys", "", "directory with proving_key.bin/verifying_key.bin (shared setup)")
	listen := flag.String("listen", "", "verifier listen address (mode=verifier), e.g. 0.0.0.0:54321")
	addr := flag.String("addr", "", "prover connect address (mode=prover), e.g. 10.0.0.87:54321")
	n := flag.Int("n", defaultN, "accept round-trips (mode=prover)")
	timeoutMS := flag.Int("timeout-ms", 15000, "per-round-trip timeout in ms (mode=prover)")
	out := flag.String("out", "", "artifact directory for the prover JSON (mode=prover)")
	flag.Parse()

	switch *mode {
	case "setup-dump":
		if err := runSetupDump(*keys); err != nil {
			fatalf("setup-dump: %v", err)
		}
	case "verifier":
		if err := runVerifier(*keys, *listen); err != nil {
			fatalf("verifier: %v", err)
		}
	case "prover":
		if err := runProver(*keys, *addr, *n, *timeoutMS, *out); err != nil {
			fatalf("prover: %v", err)
		}
	case "stmt":
		if err := runStmt(); err != nil {
			fatalf("stmt: %v", err)
		}
	default:
		fatalf("unknown mode %q (want setup-dump|prover|verifier|stmt)", *mode)
	}
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "zknetemprobe: "+format+"\n", args...)
	os.Exit(1)
}

// --- seeded true statement (deterministic; identical on both endpoints) ---

func trueSeededInputs() (internal.WeightSeededPublicInputs, *big.Int, internal.WeightSeededWitness, error) {
	secret := new(big.Int).Lsh(big.NewInt(1), 200) // 201 bits, >= the 128-bit floor
	gradFloats := []float64{0.5, -0.25, 1, -1.5, 2, -0.75, 0.125, -0.5}
	grads := [internal.WeightGradientCount]*big.Int{}
	for i, v := range gradFloats {
		fp, err := internal.EncodeFixedPoint(v)
		if err != nil {
			return internal.WeightSeededPublicInputs{}, nil, internal.WeightSeededWitness{}, err
		}
		grads[i] = fp
	}
	fp := func(v float64) *big.Int {
		z, err := internal.EncodeFixedPoint(v)
		if err != nil {
			fatalf("encode fixed point %v: %v", v, err)
		}
		return z
	}
	pub := internal.WeightSeededPublicInputs{
		ModelHashBefore:   new(big.Int).SetBytes([]byte{0x12, 0x34, 0x56, 0x07}),
		DatasetCommitment: new(big.Int).SetBytes([]byte{0xde, 0xad, 0xbe, 0xef}),
		GradNormBound:     fp(3),
		DPEpsilon:         fp(3),
		NoiseNormBound:    fp(0.001),
		RoundNonce:        new(big.Int).SetBytes([]byte{0x71, 0x23}),
	}
	w := internal.WeightSeededWitness{Gradients: grads, TrainingSteps: 7}
	return pub, secret, w, nil
}

func deriveTrueStatement() (internal.WeightSeededStatement, error) {
	pub, secret, w, err := trueSeededInputs()
	if err != nil {
		return internal.WeightSeededStatement{}, err
	}
	return internal.DeriveWeightSeededStatement(pub, w, secret)
}

func stmtJSON(st internal.WeightSeededStatement) string {
	m := map[string]string{
		"model_hash_before":  hex.EncodeToString(fieldBytes(st.ModelHashBefore)),
		"model_hash_after":   hex.EncodeToString(fieldBytes(st.ModelHashAfter)),
		"dataset_commitment": hex.EncodeToString(fieldBytes(st.DatasetCommitment)),
		"grad_norm_bound":    hex.EncodeToString(fieldBytes(st.GradNormBound)),
		"dp_epsilon":         hex.EncodeToString(fieldBytes(st.DPEpsilon)),
		"noise_norm_bound":   hex.EncodeToString(fieldBytes(st.NoiseNormBound)),
		"update_hash":        hex.EncodeToString(fieldBytes(st.UpdateHash)),
		"secret_commit":      hex.EncodeToString(fieldBytes(st.SecretCommit)),
		"round_nonce":        hex.EncodeToString(fieldBytes(st.RoundNonce)),
	}
	b, _ := json.Marshal(m)
	return string(b)
}

func fieldBytes(v *big.Int) []byte {
	if v == nil {
		return nil
	}
	out := make([]byte, 32)
	v.FillBytes(out)
	return out
}

// --- modes ---

func runSetupDump(keysDir string) error {
	if keysDir == "" {
		return fmt.Errorf("-keys is required for setup-dump")
	}
	if err := internal.ExportWeightSeededSetup(keysDir); err != nil {
		return err
	}
	pk, err := os.Stat(filepath.Join(keysDir, "proving_key.bin"))
	if err != nil {
		return err
	}
	vk, err := os.Stat(filepath.Join(keysDir, "verifying_key.bin"))
	if err != nil {
		return err
	}
	fmt.Printf(`{"mode":"setup-dump","keys":%q,"proving_key_bytes":%d,"verifying_key_bytes":%d,"provenance":"single_party_dev","note":"development setup simulation; keys are sensitive toxic waste","generated_at":%q}`+"\n",
		keysDir, pk.Size(), vk.Size(), time.Now().UTC().Format(time.RFC3339))
	return nil
}

func runStmt() error {
	st, err := deriveTrueStatement()
	if err != nil {
		return err
	}
	fmt.Printf(`{"mode":"stmt","true_statement":%s,"generated_at":%q}`+"\n", stmtJSON(st), time.Now().UTC().Format(time.RFC3339))
	return nil
}

// --- verifier ---

func runVerifier(keysDir, listen string) error {
	if keysDir == "" || listen == "" {
		return fmt.Errorf("verifier requires -keys and -listen")
	}
	if err := internal.LoadWeightSeededSetup(keysDir); err != nil {
		return fmt.Errorf("load shared setup: %w", err)
	}
	st, err := deriveTrueStatement()
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", listen)
	if err != nil {
		return fmt.Errorf("listen %s: %w", listen, err)
	}
	defer ln.Close()
	fmt.Printf(`{"event":"listening","listen":%q,"true_statement":%s,"provenance":"single_party_dev"}`+"\n",
		listen, stmtJSON(st))
	for {
		conn, err := ln.Accept()
		if err != nil {
			if ne, ok := err.(net.Error); ok && ne.Temporary() {
				time.Sleep(10 * time.Millisecond)
				continue
			}
			return err
		}
		go handleVerdict(conn, st)
	}
}

var logMu sync.Mutex

func logEvent(m map[string]any) {
	logMu.Lock()
	defer logMu.Unlock()
	b, _ := json.Marshal(m)
	fmt.Println(string(b))
}

func handleVerdict(conn net.Conn, want internal.WeightSeededStatement) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(30 * time.Second))
	start := time.Now()
	proof, err := readProof(conn)
	if err != nil {
		logEvent(map[string]any{"event": "verdict", "got": "reject", "error": "read: " + err.Error(), "ms": float64(time.Since(start).Microseconds()) / 1000})
		_, _ = conn.Write([]byte{msgVerdictReject})
		return
	}
	ok, verr := internal.VerifyWeightUpdateSeeded(proof, want)
	got := "reject"
	verdict := msgVerdictReject
	if ok {
		got = "accept"
		verdict = msgVerdictAccept
	}
	_, _ = conn.Write([]byte{verdict})
	logEvent(map[string]any{
		"event":        "verdict",
		"got":          got,
		"ms":           float64(time.Since(start).Microseconds()) / 1000,
		"remote":       conn.RemoteAddr().String(),
		"verify_error": verrString(verr),
	})
}

func verrString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// --- prover ---

func runProver(keysDir, addr string, n, timeoutMS int, outDir string) error {
	if keysDir == "" || addr == "" {
		return fmt.Errorf("prover requires -keys and -addr")
	}
	if n <= 0 {
		return fmt.Errorf("-n must be positive")
	}
	if err := internal.LoadWeightSeededSetup(keysDir); err != nil {
		return fmt.Errorf("load shared setup: %w", err)
	}
	pub, secret, witness, err := trueSeededInputs()
	if err != nil {
		return err
	}
	trueProof, _, err := internal.ProveWeightUpdateSeeded(pub, witness, secret)
	if err != nil {
		return fmt.Errorf("prove true: %w", err)
	}
	falsePub := pub
	falsePub.RoundNonce = new(big.Int).SetInt64(0x9999)
	falseProof, _, err := internal.ProveWeightUpdateSeeded(falsePub, witness, secret)
	if err != nil {
		return fmt.Errorf("prove false: %w", err)
	}
	tampered := append([]byte(nil), trueProof...)
	if len(tampered) > 8 {
		tampered[len(tampered)-1] ^= 0xFF
	}
	truncated := trueProof[:len(trueProof)/2]
	garbage := append([]byte("XXXX"), make([]byte, 32)...)

	timeout := time.Duration(timeoutMS) * time.Millisecond
	res := proverResult{
		Mode:        "prover",
		N:           n,
		SamplesMS:   make([]float64, 0, n),
		Total:       n,
		RejectCases: make([]rejectCase, 0, 4),
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
	}

	accepted := 0
	timeouts := 0
	for i := 0; i < n; i++ {
		ok, ms, err := sendProof(addr, trueProof, timeout)
		if err != nil {
			timeouts++
			continue
		}
		res.SamplesMS = append(res.SamplesMS, ms)
		if ok {
			accepted++
		}
	}
	res.Accepted = accepted
	res.Timeouts = timeouts

	cases := []struct {
		name string
		data []byte
	}{
		{"false_statement", falseProof},
		{"tampered", tampered},
		{"truncated", truncated},
		{"garbage", garbage},
	}
	falseAccepts := 0
	allRejected := true
	for _, c := range cases {
		ok, ms, err := sendRaw(addr, c.data, timeout)
		rc := rejectCase{Name: c.name, Expect: "reject", MS: ms}
		switch {
		case err != nil:
			if isTimeout(err) {
				rc.Got = "timeout"
				rc.Detail = "no verdict before timeout"
			} else {
				rc.Got = "error"
				rc.Detail = err.Error()
			}
		case ok:
			rc.Got = "accept"
			falseAccepts++
			allRejected = false
			rc.Detail = "FALSE ACCEPT"
		default:
			rc.Got = "reject"
		}
		rc.Passed = rc.Got == "reject"
		res.RejectCases = append(res.RejectCases, rc)
	}
	res.AllAccepted = accepted == n
	// "all rejected" means every reject case produced a cryptographic reject
	// verdict. A timeout/no-verdict is NOT a rejection: it is an outage and
	// must not be reported as fail-closed evidence.
	allRejected = len(res.RejectCases) == len(cases)
	for _, rc := range res.RejectCases {
		if rc.Got != "reject" {
			allRejected = false
			break
		}
	}
	res.AllRejected = allRejected
	res.NoFalseAccepts = falseAccepts == 0

	switch {
	case res.AllAccepted && res.AllRejected:
		res.Verdict = "PASS"
	case accepted == 0 && timeouts == n && allNoVerdict(res.RejectCases):
		res.Verdict = "INCOMPLETE" // expected outage: proofs never reached the verifier
	default:
		res.Verdict = "FAIL"
	}

	if outDir != "" {
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return fmt.Errorf("create out dir: %w", err)
		}
		b, err := json.MarshalIndent(res, "", "  ")
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(outDir, "prover.json"), append(b, '\n'), 0o644); err != nil {
			return fmt.Errorf("write prover.json: %w", err)
		}
	}
	b, _ := json.Marshal(res)
	fmt.Printf("RESULT_JSON %s\n", string(b))
	switch res.Verdict {
	case "PASS":
		fmt.Printf("RESULT: PASS (completeness %d/%d + 4/4 reject cases rejected over the transport)\n", accepted, n)
	case "INCOMPLETE":
		fmt.Printf("RESULT: INCOMPLETE (0/%d accepted, %d timeouts, no false accepts; expected one-way partition outage)\n", n, timeouts)
	default:
		fmt.Printf("RESULT: FAIL (accepted %d/%d, false accepts %d, reject violations %d)\n",
			accepted, n, falseAccepts, countViolations(res.RejectCases))
	}
	if res.Verdict == "FAIL" {
		os.Exit(1)
	}
	return nil
}

func allNoVerdict(cases []rejectCase) bool {
	for _, c := range cases {
		if c.Got == "accept" || c.Got == "reject" {
			return false
		}
	}
	return true
}

func countViolations(cases []rejectCase) int {
	n := 0
	for _, c := range cases {
		if !c.Passed {
			n++
		}
	}
	return n
}

func isTimeout(err error) bool {
	if err == nil {
		return false
	}
	type timeoutError interface{ Timeout() bool }
	if as, ok := err.(timeoutError); ok {
		return as.Timeout()
	}
	return os.IsTimeout(err)
}

// --- transport: length-prefixed proof / verdict byte (same as zknetbench) ---

func sendProofMsg(conn net.Conn, proof []byte) error {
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

func readProof(conn net.Conn) ([]byte, error) {
	var lenBuf [4]byte
	if _, err := io.ReadFull(conn, lenBuf[:]); err != nil {
		return nil, err
	}
	n := binary.BigEndian.Uint32(lenBuf[:])
	if n == 0 || n > maxProofBytes {
		return nil, fmt.Errorf("invalid proof length %d", n)
	}
	proof := make([]byte, n)
	if _, err := io.ReadFull(conn, proof); err != nil {
		return nil, err
	}
	return proof, nil
}

func sendProof(addr string, proof []byte, timeout time.Duration) (bool, float64, error) {
	start := time.Now()
	conn, err := net.DialTimeout("tcp", addr, timeout)
	if err != nil {
		return false, 0, err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))
	if err := sendProofMsg(conn, proof); err != nil {
		return false, 0, err
	}
	var b [1]byte
	if _, err := io.ReadFull(conn, b[:]); err != nil {
		return false, 0, err
	}
	return b[0] == msgVerdictAccept, float64(time.Since(start).Microseconds()) / 1000, nil
}

func sendRaw(addr string, proof []byte, timeout time.Duration) (bool, float64, error) {
	start := time.Now()
	conn, err := net.DialTimeout("tcp", addr, timeout)
	if err != nil {
		return false, 0, err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))
	if err := sendProofMsg(conn, proof); err != nil {
		return false, 0, err
	}
	var b [1]byte
	if _, err := io.ReadFull(conn, b[:]); err != nil {
		return false, 0, err
	}
	return b[0] == msgVerdictAccept, float64(time.Since(start).Microseconds()) / 1000, nil
}
