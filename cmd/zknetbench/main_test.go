package main

import (
	"encoding/binary"
	"math"
	"net"
	"testing"
	"time"

	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal"
)

// countingConn records Write calls so the delay accounting can be pinned:
// delayedConn sleeps once per Write, so sendProof must issue exactly one.
type countingConn struct {
	net.Conn
	writes int
	buf    []byte
}

func (c *countingConn) Write(b []byte) (int, error) {
	c.writes++
	c.buf = append(c.buf, b...)
	return len(b), nil
}

func TestSendProofSingleWrite(t *testing.T) {
	// Regression (#696): length and proof were two Writes, so an 80ms-RTT
	// WAN run injected 120ms (2 client writes + 1 verdict write, 40ms each).
	c := &countingConn{}
	proof := []byte("proof-bytes")
	if err := sendProof(c, proof); err != nil {
		t.Fatalf("sendProof: %v", err)
	}
	if c.writes != 1 {
		t.Fatalf("sendProof issued %d Writes, want exactly 1 (delay is per-Write)", c.writes)
	}
	if got := binary.BigEndian.Uint32(c.buf[:4]); got != uint32(len(proof)) {
		t.Fatalf("length prefix = %d, want %d", got, len(proof))
	}
	if string(c.buf[4:]) != string(proof) {
		t.Fatalf("payload = %q, want %q", c.buf[4:], proof)
	}
}

func TestDelayedConnSleepsOncePerWrite(t *testing.T) {
	c := &countingConn{}
	d := &delayedConn{Conn: c, d: 20 * time.Millisecond}
	start := time.Now()
	if err := sendProof(d, []byte("x")); err != nil {
		t.Fatalf("sendProof: %v", err)
	}
	if elapsed := time.Since(start); elapsed < 20*time.Millisecond || elapsed >= 40*time.Millisecond {
		t.Fatalf("one message took %v, want one 20ms one-way delay (not two)", elapsed)
	}
}

func TestVerifierRejectsOversizedLengthPrefix(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	// Zero statement is fine: the cap must reject before verification.
	verifierServer(ln, internal.WeightStatement{}, 0)
	ok, err := sendOversizedHeader(ln.Addr().String(), 0)
	if err != nil {
		t.Fatalf("oversized header: transport error %v, want explicit reject verdict", err)
	}
	if ok {
		t.Fatal("oversized length prefix was accepted")
	}
}

func TestSummarizeSingleSample(t *testing.T) {
	// Regression: n=1 divided by (n-1) and produced a NaN CI.
	tm := summarize([]float64{1.6})
	if tm.N != 1 || tm.MeanMs != 1.6 || tm.CI95Ms != 0 || math.IsNaN(tm.CI95Ms) {
		t.Fatalf("summarize([1.6]) = %+v, want n=1 mean=1.6 ci=0", tm)
	}
}

func TestRunRejectsInvalidInputs(t *testing.T) {
	for _, tc := range []struct {
		netMode string
		rttMs   float64
		n       int
	}{
		{"satellite", 80, 7},
		{"lan", 0, 0},
		{"wan", 0, 7},
		{"wan", -5, 7},
	} {
		if _, err := run(tc.netMode, tc.rttMs, tc.n, t.TempDir()); err == nil {
			t.Errorf("run(%q, %v, %d) succeeded, want validation error", tc.netMode, tc.rttMs, tc.n)
		}
	}
}

func TestWriteArtifactFailureIsError(t *testing.T) {
	// Regression (#706 review): artifact-write failures were swallowed and
	// run() exited 0, so full_suite could assess a stale artifact as ok.
	// outDir as an existing file makes MkdirAll fail deterministically.
	dir := t.TempDir()
	blocker := dir + "/blocker"
	if err := writeArtifact(dir, "blocker", map[string]bool{"ok": true}); err != nil {
		t.Fatalf("seed write: %v", err)
	}
	if err := writeArtifact(blocker, "zk-net-lan-latest.json", map[string]bool{"ok": true}); err == nil {
		t.Fatal("writeArtifact under a file path returned nil error, want failure")
	}
	if err := writeArtifact(dir, "bad.json", math.NaN()); err == nil {
		t.Fatal("writeArtifact with NaN returned nil error, want marshal failure")
	}
}

func TestRunRejectsNonFiniteRTT(t *testing.T) {
	// NaN/+Inf passed validation, then marshal failed silently (#706 review).
	for _, rtt := range []float64{math.NaN(), math.Inf(1)} {
		if _, err := run("wan", rtt, 1, t.TempDir()); err == nil {
			t.Fatalf("run(wan, %v) returned nil error, want invalid -rtt-ms", rtt)
		}
	}
}
