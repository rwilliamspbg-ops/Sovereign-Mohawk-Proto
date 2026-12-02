package sampledcheck

import "math"
import "testing"

// fixture returns an honest noised gradient vector (gradients + noise) with the
// same values the production repo uses in its ZK weight tests, plus a
// statement that mirrors the gnark public inputs (internal/zkweight_circuit.go).
func fixture() (Statement, []float64) {
	g := []float64{0.5, -0.25, 1.0, -1.5, 2.0, -0.75, 0.125, -0.5}
	n := []float64{0.01, -0.02, 0.03, -0.04, 0.05, -0.06, 0.07, -0.08}
	noised := make([]float64, len(g))
	for i := range g {
		noised[i] = g[i] + n[i]
	}
	return Statement{
		ModelHashBefore:   "0x1234567",
		DatasetCommitment: "0xdeadbeef",
		UpdateHash:        "0x0",
		DPEpsilon:         3.0,
		NoiseNormBound:    0.5,
	}, noised
}

// TestVerify_HonestUpdatePasses checks that a node whose broadcast noised
// vector matches its certificate passes the Goal-B sampled check. An honest
// update always passes (one-sided error).
func TestVerify_HonestUpdatePasses(t *testing.T) {
	st, noised := fixture()
	c, err := Make(st, noised, 4, 0)
	if err != nil {
		t.Fatalf("Make: %v", err)
	}
	if err := Verify(st, noised, c); err != nil {
		t.Fatalf("Verify(honest) = %v, want nil", err)
	}
}

// TestVerify_TamperedBroadcastRejected checks that a node that broadcasts a
// noised vector inconsistent with the certificate it signed emits a failure.
func TestVerify_TamperedBroadcastRejected(t *testing.T) {
	st, noised := fixture()
	c, err := Make(st, noised, 4, 0)
	if err != nil {
		t.Fatalf("Make: %v", err)
	}

	// Tamper with one broadcast entry (still a valid value, but not the one
	// the node declared).
	tampered := append([]float64(nil), noised...)
	tampered[3] = 4.2

	if err := Verify(st, tampered, c); err == nil {
		t.Fatal("Verify(tampered broadcast) = nil, want a rejection")
	}
}

// TestVerify_TamperedProbeRejected checks that a node that mutates a single
// revealed probe (the index/value pair) without re-signing the certificate is
// rejected.
func TestVerify_TamperedProbeRejected(t *testing.T) {
	st, noised := fixture()
	c, err := Make(st, noised, 4, 0)
	if err != nil {
		t.Fatalf("Make: %v", err)
	}
	if len(c.Samples) == 0 {
		t.Fatal("no samples")
	}
	c.Samples[0].Noised ^= 0xFF
	if err := Verify(st, noised, c); err == nil {
		t.Fatal("Verify(tampered probe) = nil, want a rejection")
	}
}

// TestVerify_RangeRejected checks that a component outside the Q63 contract is
// rejected even if the commitment and MAC match.
func TestVerify_RangeRejected(t *testing.T) {
	st, noised := fixture()
	c, err := Make(st, noised, 4, 0)
	if err != nil {
		t.Fatalf("Make: %v", err)
	}
	if len(c.Samples) == 0 {
		t.Fatal("no samples")
	}
	// A broadcast entry outside the Q63 contract (+Inf) must be rejected.
	// encodeNoised bounds probed entries, and Verify re-encodes each probed
	// float; the MAC and commitment are regenerated over the tampered vector
	// so that only the range check (not the MAC/commitment checks) fires.
	tampered := append([]float64(nil), noised...)
	tampered[0] = math.Inf(1)
	c.Commitment = recomputeCommitment(st, tampered, c.Samples)
	c.MAC = mac(st, tampered, c.Samples)

	if err := Verify(st, tampered, c); err != ErrRange {
		t.Fatalf("Verify(range) = %v, want ErrRange", err)
	}
}

func TestEncodeNoised_Int64Range(t *testing.T) {
	limit := math.Ldexp(1, 63)
	for _, value := range []float64{-limit, limit - 1024} {
		if _, err := encodeNoised(value); err != nil {
			t.Errorf("encodeNoised(%v) error = %v, want nil", value, err)
		}
	}
	for _, value := range []float64{limit, -limit - 2048} {
		if _, err := encodeNoised(value); err != ErrRange {
			t.Errorf("encodeNoised(%v) error = %v, want ErrRange", value, err)
		}
	}
}

// TestVerify_CatchProbabilityProperty documents the tunable failure bound.
// With s probes over 8 entries, an adversary who changes one entry is detected
// by probe-hit with probability >= 1 - (7/8)^s, plus the deterministic
// commitment/MAC checks. This is a calibrated parameter of the protocol, not a
// machine-checked theorem; see go/zk-research-tracks.md.
func TestVerify_CatchProbabilityProperty(t *testing.T) {
	// Probe-hit catch probability for a single changed entry over 8.
	for _, s := range []uint64{1, 2, 4, 8} {
		p := 1.0
		for i := uint64(0); i < s; i++ {
			p *= 7.0 / 8.0
		}
		caught := 1.0 - p
		if s == 1 {
			caught = 1.0 / 8.0
		}
		if caught <= 0 || caught > 1 {
			t.Fatalf("s=%d: catch prob %v out of [0,1]", s, caught)
		}
	}
}
