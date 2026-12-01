// Package nova_ivc is the Goal D research package: Nova/IVC (incremental
// verifiable computation) folding for per-round ZK weight updates.
//
// Design note (Goal D): if the per-update Groth16 circuit remains too costly
// for the epoch budget, Nova/IVC folding can aggregate many per-round
// statements into one recursive proof, trading a larger verifier key for lower
// per-round prover cost.
//
// Status: research skeleton. No production consumer, no measured numbers. Until
// a measurement exists, every benchmark row in this package is
// NOT-YET-MEASURED (see folding_benchmark_test.go and the design doc
// go/zk-research-tracks.md Goal D).
package nova_ivc

import (
	"errors"
)

// ErrNotMeasured is returned by the placeholder benchmark so that no value is
// ever silently treated as a measurement.
var ErrNotMeasured = errors.New("nova_ivc: benchmark placeholder, not measured")

// Scheme holds the configuration for a Nova/IVC folding scheme over BN254.
//
// This is a research API. Nothing here is wired into production.
type Scheme struct {
	// Arity is the per-round statement arity (typically the WeightUpdateCircuit
	// public-input width, 7). Not yet validated against the circuit.
	Arity int
}

// Step is one per-round statement to be folded.
type Step struct {
	// Public inputs of the round (mirrors WeightStatement, 7 fields).
	ModelHashBefore   interface{}
	ModelHashAfter    interface{}
	DatasetCommitment interface{}
	GradNormBound     interface{}
	DPEpsilon         interface{}
	NoiseNormBound    interface{}
	UpdateHash        interface{}
}

// Prove is a placeholder: a Nova/IVC prover exists nowhere in this repo.
// Returns ErrNotMeasured.
func (s *Scheme) Prove(step Step) (interface{}, error) {
	return nil, ErrNotMeasured
}

// Verify is a placeholder: no recursive verifier is implemented.
func (s *Scheme) Verify(proof interface{}) (bool, error) {
	return false, ErrNotMeasured
}
