package internal

import (
	"encoding/hex"
	"fmt"
	"math/big"
	"sync"
	"testing"

	"github.com/consensys/gnark-crypto/ecc"
	"github.com/consensys/gnark/constraint"
	"github.com/consensys/gnark/frontend"
	"github.com/consensys/gnark/frontend/cs/r1cs"
)

// This file pins the seeded derivation vectors and proves that the host-side
// helpers and the in-circuit derivations agree.
//
// The seeded mode has two independent implementations of the same relation:
//
//   - host side: internal/zkweight_seeded_derivation.go (SeededSecretCommit,
//     SeededNoiseSeed, SeededNoiseComponent), which hashes through the
//     gnark-crypto byte-oriented MiMC hasher;
//   - circuit side: internal/zkweight_seeded_circuit.go
//     (WeightUpdateCircuitSeeded.Define), which hashes through the gnark
//     in-circuit MiMC hasher.
//
// They agree only if the absorbed elements are identical and in the same
// order. The golden vectors below pin the element order, and the
// cross-path test proves the two implementations produce the same bytes for
// the same inputs.
//
// Nothing here proves: no Groth16 proof is produced, no knowledge-soundness
// argument is made, and no privacy claim is derived. This is a framing
// regression only.

// seededVectorSecretOnes is the historical attack fixture. It is wider than
// the BN254 scalar modulus, so the shared fieldElement helper reduces it;
// both the attack and the new derivation see the same reduced value.
func seededVectorSecretOnes() *big.Int {
	secret, ok := new(big.Int).SetString("11111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111", 10)
	if !ok {
		panic("bad seeded vector secret")
	}
	return secret
}

// seededVectorSecretCanonical is a canonical (below the modulus) secret.
func seededVectorSecretCanonical() *big.Int {
	return new(big.Int).Lsh(big.NewInt(1), 200)
}

func TestSeededDerivationGoldenVectors(t *testing.T) {
	nonce := big.NewInt(0xDEADBEEF)

	cases := []struct {
		name      string
		secret    *big.Int
		commit    string
		seed      string
		component string
	}{
		{
			name:      "historical attack fixture",
			secret:    seededVectorSecretOnes(),
			commit:    "237971c12a09fa9bb74af49b6b513f7d048f4ff13e084af1bdf030595a141099",
			seed:      "04127119b575dbeb8a00ef9ec5b148d81eebd4f8eee14e50a510ba2db65da715",
			component: "2d5fecc4efad77dd0bde4268fe726117ee206769075663bbc02762e9fb43f8b6",
		},
		{
			name:      "canonical secret",
			secret:    seededVectorSecretCanonical(),
			commit:    "2457bd457f3596f53587407fd55e86d327abb61af462fcd73793a85181131902",
			seed:      "0a06c60615af6a53ce4a8e32886570598e24ffb33efec256f14715219227b202",
			component: "2bd2c82128f96ec37ad666b4e0b3f566a646cacc8d7af4191d4508817aed046e",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			commit, err := SeededSecretCommit(tc.secret)
			if err != nil {
				t.Fatalf("derive secret commitment: %v", err)
			}
			seed, err := SeededNoiseSeed(tc.secret, nonce)
			if err != nil {
				t.Fatalf("derive noise seed: %v", err)
			}
			component, err := SeededNoiseComponent(seed, 3)
			if err != nil {
				t.Fatalf("derive noise component: %v", err)
			}
			if got := hex.EncodeToString(commit.Bytes()); got != tc.commit {
				t.Fatalf("secret commitment vector mismatch:\n got %s\nwant %s", got, tc.commit)
			}
			if got := hex.EncodeToString(seed.Bytes()); got != tc.seed {
				t.Fatalf("noise seed vector mismatch:\n got %s\nwant %s", got, tc.seed)
			}
			if got := hex.EncodeToString(component.Bytes()); got != tc.component {
				t.Fatalf("noise component vector mismatch:\n got %s\nwant %s", got, tc.component)
			}
		})
	}
}

// TestSeededLegacyDerivationVectors pins the superseded, vulnerable
// derivation so the historical break stays reproducible and documented.
//
// These values must NOT be reintroduced into the production path: they are
// the ones an eavesdropper could length-extend into the private noise seed.
func TestSeededLegacyDerivationVectors(t *testing.T) {
	secret := seededVectorSecretOnes()
	nonce := big.NewInt(0xDEADBEEF)

	commit, err := MiMCFields(secret)
	if err != nil {
		t.Fatalf("legacy commitment: %v", err)
	}
	seed, err := MiMCFields(secret, nonce)
	if err != nil {
		t.Fatalf("legacy noise seed: %v", err)
	}
	if got, want := hex.EncodeToString(commit.Bytes()), "22bcf65a3f571bdba693e3cb57ae4ed9ac3deb0b375d2925e067fca0c5d2d848"; got != want {
		t.Fatalf("legacy commitment vector mismatch:\n got %s\nwant %s", got, want)
	}
	if got, want := hex.EncodeToString(seed.Bytes()), "24adfc4be3be5998efc88975f1dfbd9d574a681002ba212da35fdfebfd29c897"; got != want {
		t.Fatalf("legacy noise seed vector mismatch:\n got %s\nwant %s", got, want)
	}
}

// seededTamperBig returns the given circuit variable incremented by one, so a
// derived public value no longer matches the value the circuit recomputes from
// the private witness.
func seededTamperBig(v frontend.Variable) frontend.Variable {
	b, ok := v.(*big.Int)
	if !ok {
		return v
	}
	return new(big.Int).Add(b, big.NewInt(1))
}

// seededVectorCCS compiles the seeded circuit once and caches the constraint
// system. The circuit is compiled (not proved), so no Groth16 setup, key
// generation or proof generation is involved.
var seededVectorCCSOnce sync.Once
var seededVectorCCS constraint.ConstraintSystem
var seededVectorCCSErr error

func seededVectorConstraintSystem(t *testing.T) constraint.ConstraintSystem {
	t.Helper()
	seededVectorCCSOnce.Do(func() {
		seededVectorCCS, seededVectorCCSErr = frontend.Compile(ecc.BN254.ScalarField(), r1cs.NewBuilder, &WeightUpdateCircuitSeeded{})
	})
	if seededVectorCCSErr != nil {
		t.Fatalf("compile seeded circuit: %v", seededVectorCCSErr)
	}
	return seededVectorCCS
}

// seededCircuitSolved reports whether the assignment satisfies the compiled
// seeded circuit. It builds a full witness and asks the constraint system to
// solve it, so an unsatisfiable assignment (tampered statement, wrong
// derivation) is reported as an error.
func seededCircuitSolved(t *testing.T, assignment *WeightUpdateCircuitSeeded) error {
	t.Helper()
	ccs := seededVectorConstraintSystem(t)
	full, err := frontend.NewWitness(assignment, ecc.BN254.ScalarField())
	if err != nil {
		return fmt.Errorf("build full witness: %w", err)
	}
	if _, err := ccs.Solve(full); err != nil {
		return err
	}
	return nil
}

// seededVectorCircuitAssignment builds a complete circuit assignment from the
// host-side derivation, exactly like ProveWeightUpdateSeeded does.
func seededVectorCircuitAssignment(t *testing.T) (*WeightUpdateCircuitSeeded, WeightSeededStatement) {
	t.Helper()
	secret := seededVectorSecretCanonical()
	in := WeightSeededPublicInputs{
		ModelHashBefore:   big.NewInt(101),
		DatasetCommitment: big.NewInt(202),
		GradNormBound:     big.NewInt(1 << 34),
		DPEpsilon:         big.NewInt(3),
		NoiseNormBound:    big.NewInt(1 << 17),
		RoundNonce:        big.NewInt(303),
	}
	var witness WeightSeededWitness
	values := []float64{0.5, -0.25, 1, -1.5, 2, -0.75, 0.125, -0.5}
	for i, value := range values {
		encoded, err := EncodeFixedPoint(value)
		if err != nil {
			t.Fatalf("encode gradient %d: %v", i, err)
		}
		witness.Gradients[i] = encoded
	}
	witness.TrainingSteps = 7

	statement, err := DeriveWeightSeededStatement(in, witness, secret)
	if err != nil {
		t.Fatalf("derive seeded statement: %v", err)
	}
	seed, err := SeededNoiseSeed(secret, statement.RoundNonce)
	if err != nil {
		t.Fatalf("derive noise seed: %v", err)
	}
	var gradients [WeightGradientCount]frontend.Variable
	for i := range witness.Gradients {
		gradients[i] = seededSignedComponentEncoding(witness.Gradients[i])
	}
	assignment := &WeightUpdateCircuitSeeded{
		ModelHashBefore: statement.ModelHashBefore, ModelHashAfter: statement.ModelHashAfter,
		DatasetCommitment: statement.DatasetCommitment, GradNormBound: statement.GradNormBound,
		DPEpsilon: statement.DPEpsilon, NoiseNormBound: statement.NoiseNormBound,
		UpdateHash: statement.UpdateHash, SecretCommit: statement.SecretCommit,
		RoundNonce: statement.RoundNonce, Gradients: gradients,
		TrainingSteps: witness.TrainingSteps, ClientSecret: fieldElement(secret),
		NoiseSeed: fieldElement(seed),
	}
	return assignment, statement
}

// TestSeededCircuitMatchesHostDerivation proves that the in-circuit MiMC
// derivations and the host-side helpers agree.
//
// The circuit recomputes SecretCommit and NoiseSeed from the private secret
// and asserts them against the public statement, and it recomputes the
// per-component noise that feeds UpdateHash. If the host and circuit framings
// ever diverge, the assertion fails and this test fails.
//
// The circuit is evaluated directly with the gnark test engine, so no Groth16
// setup or proof generation is involved.
func TestSeededCircuitMatchesHostDerivation(t *testing.T) {
	assignment, _ := seededVectorCircuitAssignment(t)
	if err := seededCircuitSolved(t, assignment); err != nil {
		t.Fatalf("seeded circuit is not satisfied by the host-derived statement: %v", err)
	}
}

// TestSeededCircuitRejectsTamperedDerivation is the negative control for the
// cross-path test above: it proves the circuit really constrains the tagged
// derivations instead of accepting any statement.
//
// If the tampered statement were accepted, the cross-path test would be
// vacuous.
func TestSeededCircuitRejectsTamperedDerivation(t *testing.T) {
	cases := []struct {
		name   string
		tamper func(a *WeightUpdateCircuitSeeded)
	}{
		{"secret commitment", func(a *WeightUpdateCircuitSeeded) {
			a.SecretCommit = seededTamperBig(a.SecretCommit)
		}},
		{"noise seed", func(a *WeightUpdateCircuitSeeded) {
			a.NoiseSeed = seededTamperBig(a.NoiseSeed)
		}},
		{"round nonce", func(a *WeightUpdateCircuitSeeded) {
			a.RoundNonce = seededTamperBig(a.RoundNonce)
		}},
		{"client secret", func(a *WeightUpdateCircuitSeeded) {
			a.ClientSecret = seededTamperBig(a.ClientSecret)
		}},
		{"update hash", func(a *WeightUpdateCircuitSeeded) {
			a.UpdateHash = seededTamperBig(a.UpdateHash)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assignment, _ := seededVectorCircuitAssignment(t)
			tc.tamper(assignment)
			if err := seededCircuitSolved(t, assignment); err == nil {
				t.Fatalf("circuit accepted a tampered %s", tc.name)
			}
		})
	}
}
