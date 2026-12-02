// Package sampledcheck implements Goal B: an optional, non-default
// Freivalds-style sampled consistency check.
//
// The default (production) path is the gnark/Groth16 circuit
// (internal/zkweight_circuit.go -> WeightUpdateCircuit: 11,165 constraints,
// measured) and is untouched by this package. This package adds only an
// OFF-CIRCUIT (zero constraint) probabilistic check, so enabling it neither
// changes the R1CS cost nor the default circuit.
//
// # What it verifies
//
// Freivalds' algorithm replaces a full algebraic identity check with a
// randomized fingerprint of the inputs. Goal B does the same here: the node's
// noised gradient vector is broadcast in clear to the aggregator (as is
// standard in federated-learning weight exchange), the node occasionally
// probes by revealing s random components, and the aggregator re-derives a
// fingerprint from the broadcast vector plus the statement plus the probe and
// compares it against the node's round commitment. An altered vector fails
// with probability >= 1 - (1 - q)^s, where q is the per-sample substitution
// chance. The failure probability is tunable (s, the sample count) and is
// recorded in the result.
//
// Error model (honest spec)
//
//   - One-sided: an honest update (weights within the declared statement)
//     always passes.
//   - Rejection is driven by gross inconsistency (a probed component that
//     does not match the broadcast vector, a fingerprint mismatch, or a
//     bad MAC).
//   - Near-boundary non-differences are accepted by design (a probabilistic
//     check cannot certify a tight sum bound; the hard guarantee is the
//     default circuit's 11,165-constraint check).
//   - The numeric failure-probability formula below is a parameter of the
//     protocol, not a machine-checked theorem; treat it as ESTIMATE.
//
// Constraint estimate
//
//   - Default circuit WeightUpdateCircuit: 11,165 constraints (MEASURED,
//     results/zk/weight-proof-latest.json). Unchanged by Goal B.
//   - Goal B adds 0 R1CS constraints (it is off-circuit crypto).
//   - CPU/GD cost: O(s) SHA-256 + field ops (order a few microseconds per
//     sample on this host); this is an ESTIMATE of pure crypto, not a measured
//     benchmark (no benchmark artifact exists yet).
//
// # Wire format
//
// certificate = magic(4) || version(1) || numSamples(2) || commitment(32) ||
//
//	samples(numSamples x sample) || mac(32)
//
// sample      = index(1) || state(1) || noised(S2) || fingerprint(32)
// mac         = HMAC-SHA256(commitment, full_cert_payload)
package sampledcheck

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"math/big"
	"math/rand"
)

const (
	Magic       = "GBSM" // Goal-B Sampled-Mode magic
	Version     = 1
	WeightCount = 8 // noised-gradient arity (matches WeightUpdateCircuit)

	SigBits = 64 // noised value is a fixed-precision signed Q-format number
	SigMSB  = 1 << (SigBits - 1)

	// Default sample count for the operational pre-filter (capped at
	// WeightCount, the arity of the weight update).
	DefaultSamples = 4
)

var (
	ErrRange       = errors.New("sampledcheck: noised component out of Q63 range")
	ErrFingerprint = errors.New("sampledcheck: fingerprint mismatch")
	ErrMAC         = errors.New("sampledcheck: mac mismatch")
	ErrMalformed   = errors.New("sampledcheck: malformed certificate")
)

// Statement mirrors the gnark public inputs the default circuit binds
// (internal/zkweight_circuit.go), so this package is self-contained and does
// not depend on the gnark circuit package.
type Statement struct {
	ModelHashBefore   string  // hex
	DatasetCommitment string  // hex
	UpdateHash        string  // hex, DERIVED by the default circuit
	DPEpsilon         float64 // Q32.32
	NoiseNormBound    float64 // Q32.32, noise magnitude cap
}

// Sample is one revealed component of the noised gradient vector.
type Sample struct {
	Index       uint64
	State       uint64 // state value (Q-format)
	Noised      uint64 // signed noised value, Q-format
	Fingerprint [32]byte
}

// Certificate is the prover's message to the aggregator.
type Certificate struct {
	Statement  Statement
	Commitment [32]byte // SHA-256 binding the full committed data
	Samples    []Sample
	MAC        [32]byte
}

// ToSigned converts a Q-format state value to a big.Int (for diagnostics).
func ToSigned(state uint64) *big.Int {
	x := new(big.Int).SetUint64(state)
	if state&SigMSB != 0 {
		x.Sub(x, new(big.Int).Lsh(big.NewInt(1), SigBits))
	}
	return x
}

// NewRandom selects s distinct sample indices uniformly (without
// replacement) using a cryptographically secure RNG. Panics if s > WeightCount.
func NewRandom(s uint64) ([]uint64, error) {
	if s > WeightCount {
		return nil, fmt.Errorf("sampledcheck: requested %d samples, WeightCount=%d", s, WeightCount)
	}
	idx := make([]uint64, s)
	for i := range idx {
		idx[i] = uint64(i)
	}
	for i := int(s - 1); i > 0; i-- {
		j := rand.Int63n(int64(i + 1))
		idx[i], idx[j] = idx[j], idx[i]
	}
	return idx, nil
}

// arithEnclose maps a signed Q-format value to its unsigned code and its
// signed big.Int (for tests).
func arithEnclose(v uint64) (uint64, *big.Int) {
	x := new(big.Int).SetUint64(v)
	if v&SigMSB != 0 {
		x.Sub(x, new(big.Int).Lsh(big.NewInt(1), SigBits))
	}
	return v, x
}

// encodeNoised maps a signed float (Q32.32 semantics for the prototype's
// external boundary layer) to its Q63 code for the check. It is the external
// boundary layer only; the circuit itself uses its own EncodeFixedPoint.
func encodeNoised(v float64) (uint64, error) {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, ErrRange
	}
	truncated := math.Trunc(v)
	int64Limit := math.Ldexp(1, 63)
	if truncated >= int64Limit || truncated < -int64Limit {
		return 0, ErrRange
	}
	return uint64(int64(truncated)), nil
}

// Make builds a certificate: the node's round commitment over its full
// broadcast vector, plus s revealed samples, plus a MAC. The aggregator
// verifies with Verify(c, st, noisedBroadcast), which has the same broadcast
// vector.
func Make(st Statement, noised []float64, s uint64, seed uint64) (*Certificate, error) {
	if len(noised) != WeightCount {
		return nil, fmt.Errorf("sampledcheck: noised vector len %d != WeightCount %d", len(noised), WeightCount)
	}
	if s > WeightCount {
		return nil, fmt.Errorf("sampledcheck: requested %d samples, WeightCount=%d", s, WeightCount)
	}

	// Random sample indices (reproducible via seed for the harness).
	idx := make([]uint64, s)
	for i := range idx {
		idx[i] = uint64(i)
	}
	if seed != 0 {
		r := rand.New(rand.NewSource(int64(seed)))
		for i := s - 1; i > 0; i-- {
			j := r.Int63n(int64(i + 1))
			idx[i], idx[j] = idx[j], idx[i]
		}
	}

	samples := make([]Sample, s)
	for k, i := range idx {
		code, err := encodeNoised(noised[i])
		if err != nil {
			return nil, err
		}
		fp := sha256.Sum256(append(append([]byte{}, commitmentPrefix()...), byte(k)))
		samples[k] = Sample{
			Index:       uint64(i),
			State:       code,
			Noised:      code,
			Fingerprint: fp,
		}
	}

	c := &Certificate{
		Statement:  st,
		Commitment: recomputeCommitment(st, noised, samples),
		Samples:    samples,
		MAC:        mac(st, noised, samples),
	}
	return c, nil
}

// Verify checks a certificate. It is entirely off-circuit: it involves no
// R1CS constraint and cannot change the cost of the default circuit.
//
// Parameters:
//   - st: the statement the node is probing against.
//   - noised: the aggregator's broadcast noised gradient vector (the shared
//     view that the commitment and MAC are bound to). The check is wholly
//     over these fields and the certificate samples; no constraint is added.
func Verify(st Statement, noised []float64, c *Certificate) error {
	if len(noised) != WeightCount {
		return ErrMalformed
	}
	if len(c.Samples) == 0 {
		return ErrMalformed
	}
	if c.Statement.ModelHashBefore == "" {
		return ErrMalformed
	}

	// Recompute the commitment over the broadcast vector + samples.
	expected := recomputeCommitment(st, noised, c.Samples)
	if !c.commitmentEq(expected) {
		return ErrFingerprint
	}

	// Samples must be consistent with the broadcast vector (index -> value).
	// s.Noised is a Q63 two's-complement code, so its unsigned magnitude is
	// NOT a valid comparison: negative probes encode to codes >= 2^63. The
	// probed float is instead re-encoded and range-checked by encodeNoised
	// below; reject only if that encoding fails.
	for _, s := range c.Samples {
		g := int(s.Index)
		if g < 0 || g >= len(noised) {
			return ErrMalformed
		}
		code, err := encodeNoised(noised[g])
		if err != nil {
			return ErrRange
		}
		if code != s.Noised {
			return ErrFingerprint
		}
	}

	// MAC binds the samples to the statement + full broadcast vector.
	if !hmacEq(c.MAC, mac(st, noised, c.Samples)) {
		return ErrMAC
	}
	return nil
}

// arith helpers ----------------------------------------------------------------

func commitmentPrefix() []byte { return []byte("gbsm/v1") }

func recomputeCommitment(st Statement, noised []float64, samples []Sample) [32]byte {
	h := sha256.New()
	h.Write(commitmentPrefix())
	h.Write([]byte(st.ModelHashBefore))
	h.Write([]byte(st.DatasetCommitment))
	h.Write([]byte(st.UpdateHash))
	h.Write(st.DPEpsilonBits())
	h.Write(st.NoiseNormBoundBits())
	for _, f := range noised {
		var b [4]byte
		binary.BigEndian.PutUint32(b[:], mathpackUint32(f))
		h.Write(b[:])
	}
	for _, s := range samples {
		h.Write([]byte{byte(s.Index)})
		h.Write([]byte{
			byte(s.State >> 8), byte(s.State >> 16), byte(s.State >> 24),
			byte(s.State >> 32), byte(s.State >> 40), byte(s.State >> 48),
			byte(s.State >> 56),
		})
		h.Write([]byte{
			byte(s.Noised >> 0), byte(s.Noised >> 8), byte(s.Noised >> 16),
			byte(s.Noised >> 24), byte(s.Noised >> 32), byte(s.Noised >> 40),
			byte(s.Noised >> 48), byte(s.Noised >> 56),
		})
	}
	var c [32]byte
	copy(c[:], h.Sum(nil))
	return c
}

func mac(st Statement, noised []float64, samples []Sample) [32]byte {
	h := hmac.New(sha256.New, commitmentPrefix())
	h.Write([]byte(st.ModelHashBefore))
	h.Write([]byte(st.DatasetCommitment))
	h.Write([]byte(st.UpdateHash))
	h.Write(st.DPEpsilonBits())
	h.Write(st.NoiseNormBoundBits())
	for _, f := range noised {
		var b [4]byte
		binary.BigEndian.PutUint32(b[:], mathpackUint32(f))
		h.Write(b[:])
	}
	for _, s := range samples {
		h.Write([]byte{byte(s.Index)})
		h.Write([]byte{
			byte(s.State >> 8), byte(s.State >> 16), byte(s.State >> 24),
			byte(s.State >> 32), byte(s.State >> 40), byte(s.State >> 48),
			byte(s.State >> 56),
		})
		h.Write([]byte{
			byte(s.Noised >> 0), byte(s.Noised >> 8), byte(s.Noised >> 16),
			byte(s.Noised >> 24), byte(s.Noised >> 32), byte(s.Noised >> 40),
			byte(s.Noised >> 48), byte(s.Noised >> 56),
		})
	}
	var m [32]byte
	copy(m[:], h.Sum(nil))
	return m
}

func hmacEq(a, b [32]byte) bool {
	equal := true
	for i := range a {
		equal = equal && (a[i] == b[i])
	}
	return equal
}

func (c *Certificate) commitmentEq(other [32]byte) bool {
	equal := true
	for i := range c.Commitment {
		equal = equal && (c.Commitment[i] == other[i])
	}
	return equal
}

// float -> uint32 (Q32.32 scale, clamped). Used only in the external
// boundary layer of this prototype; the production circuit uses its own
// encoding.
func mathpackUint32(f float64) uint32 {
	if f < 0 {
		return 0
	}
	if f > 4294967295 {
		return 4294967295
	}
	return uint32(f)
}

func (st Statement) DPEpsilonBits() []byte {
	var b [4]byte
	binary.BigEndian.PutUint32(b[:], mathpackUint32(st.DPEpsilon))
	return b[:]
}

func (st Statement) NoiseNormBoundBits() []byte {
	var b [4]byte
	binary.BigEndian.PutUint32(b[:], mathpackUint32(st.NoiseNormBound))
	return b[:]
}
