// Command seeded_zk_bridge pins the seeded weight-update derivation vectors
// computed by the real Go code (internal/zkweight_seeded_derivation.go and
// internal/zkweight_seeded_circuit.go).
//
// Lean's side of the bridge is proofs/LeanFormalization/SeededWeightUpdate.lean:
// it proves the domain-separated MiMC chain relations, that the secret is
// absorbed last (so the legacy length-extension shape is not extendable), the
// centred-16-bit noise window, and the circuit's accept/binding/refinement
// statements. This program pins the concrete MiMC digests and the 8 concrete
// centred noise values that the Lean window theorem is instantiated with.
//
// The Lean window theorem is generic (`seededNoiseComponent_window : -32768 <= c <= 32767`
// for every Int seed and index); the Go check here is an instance check, not a
// proof. Groth16/q-SDH knowledge soundness and the real 110-round constants
// are out of scope for both sides (see README limits).
package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"os"

	smp "github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal"
)

type out struct {
	Inputs struct {
		SecretDecimal string `json:"secret_decimal"`
		SecretHex     string `json:"secret_hex"`
		NonceDecimal  string `json:"nonce_decimal"`
		NonceHex      string `json:"nonce_hex"`
	} `json:"inputs"`
	Golden struct {
		Commit             string `json:"secret_commit_hex"`
		NoiseSeed          string `json:"noise_seed_hex"`
		Component3Full     string `json:"component_3_full_hex"`
		Component3Centered int64  `json:"component_3_centered"`
	} `json:"golden"`
	NoiseVector    map[string]int64 `json:"centred_noise_components_0_to_7"`
	WindowOK       bool             `json:"all_centred_components_in_16_bit_window"`
	NonceSensitive bool             `json:"seed_changes_with_nonce"`
}

func hexStr(x *big.Int) string { return hex.EncodeToString(x.Bytes()) }

func main() {
	secret := new(big.Int).Lsh(big.NewInt(1), 200)
	nonce := new(big.Int).SetInt64(0xDEADBEEF)

	commit, err := smp.SeededSecretCommit(secret)
	if err != nil {
		fail(err)
	}
	seed, err := smp.SeededNoiseSeed(secret, nonce)
	if err != nil {
		fail(err)
	}
	comp3, err := smp.SeededNoiseComponent(seed, 3)
	if err != nil {
		fail(err)
	}
	noise3, err := smp.DeriveWeightNoiseFromSeed(secret, nonce, 3)
	if err != nil {
		fail(err)
	}

	o := out{}
	o.Inputs.SecretDecimal = secret.String()
	o.Inputs.SecretHex = "0x" + hexStr(secret)
	o.Inputs.NonceDecimal = nonce.String()
	o.Inputs.NonceHex = "0x" + hexStr(nonce)

	o.Golden.Commit = hexStr(commit)
	o.Golden.NoiseSeed = hexStr(seed)
	o.Golden.Component3Full = hexStr(comp3)
	o.Golden.Component3Centered = noise3.Int64()

	o.NoiseVector = map[string]int64{}
	ok := true
	for i := 0; i < 8; i++ {
		v, err := smp.DeriveWeightNoiseFromSeed(secret, nonce, i)
		if err != nil {
			fail(err)
		}
		o.NoiseVector[fmt.Sprintf("%d", i)] = v.Int64()
		if v.Int64() < -32768 || v.Int64() > 32767 {
			ok = false
		}
	}
	o.WindowOK = ok

	// The seed must depend on the round nonce: a different nonce gives a
	// different seed (the circuit binds the public RoundNonce).
	seed2, err := smp.SeededNoiseSeed(secret, new(big.Int).SetInt64(0xDEADBEE0))
	if err != nil {
		fail(err)
	}
	o.NonceSensitive = seed.Cmp(seed2) != 0

	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(o); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
