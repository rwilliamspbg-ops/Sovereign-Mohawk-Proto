// Copyright 2026 Sovereign-Mohawk Core Team
//
// Licensed under the Apache License, Version 2.0.
//
// Domain-separated derivations for the optional seeded weight-update mode.
//
// # Why these derivations exist
//
// MiMC (both the gnark in-circuit hasher and the gnark-crypto host hasher used
// here) is a Miyaguchi-Preneel construction over an explicitly chained state.
// After absorbing elements e1..ek the internal state s_k is exactly the digest
// returned by the hasher, and the next element continues from that state:
//
//	digest [e1, e2] = mix (digest [e1]) e2
//
// That makes the digest of a prefix *extendable*. The previous seeded
// construction was:
//
//	SecretCommit = MiMC(ClientSecret)              // public
//	NoiseSeed    = MiMC(ClientSecret, RoundNonce)  // private
//
// Because "MiMC(ClientSecret)" is precisely the chaining state of the seed
// derivation, any observer holding the public SecretCommit could restore it as
// the MiMC state and absorb RoundNonce to reproduce the private NoiseSeed
// exactly (MiMC length extension). Both values are serialized in the public
// proof envelope, so this was an eavesdropper-level break, not merely an
// authorized-verifier issue.
//
// The constructions below fix that by:
//
//  1. Domain separation: each derivation absorbs a distinct protocol tag, so
//     the commitment chain and the seed chain are unrelated.
//  2. Secret-last ordering: the private ClientSecret is always the LAST
//     element absorbed by a derivation. No public value can then be a chaining
//     state of a private derivation, because the private element is what
//     produces the final state.
//
// The tags are protocol constants: changing them changes the public statement
// and invalidates previously issued proofs.
package internal

import (
	"fmt"
	"math/big"
)

// Protocol domain-separation tag labels for the seeded weight-update mode.
// The label is interpreted as a big-endian field element.
const (
	// SeededCommitmentTagLabel domain-separates the public secret commitment.
	SeededCommitmentTagLabel = "MOHAWK_SECRET_COMMIT_V2"
	// SeededNoiseSeedTagLabel domain-separates the private per-round noise seed.
	SeededNoiseSeedTagLabel = "MOHAWK_NOISE_SEED_V2"
	// SeededNoiseComponentTagLabel domain-separates per-component noise.
	SeededNoiseComponentTagLabel = "MOHAWK_NOISE_COMPONENT_V2"
)

// seededDomainTag interprets a protocol tag label as a canonical big-endian
// field element. The labels are ASCII and short enough to stay well below the
// BN254 scalar modulus, so no reduction occurs.
func seededDomainTag(label string) *big.Int {
	return new(big.Int).SetBytes([]byte(label))
}

// seededCommitmentTag returns the commitment domain-separation tag.
func seededCommitmentTag() *big.Int { return seededDomainTag(SeededCommitmentTagLabel) }

// seededNoiseSeedTag returns the noise-seed domain-separation tag.
func seededNoiseSeedTag() *big.Int { return seededDomainTag(SeededNoiseSeedTagLabel) }

// seededNoiseComponentTag returns the per-component noise domain-separation tag.
func seededNoiseComponentTag() *big.Int {
	return seededDomainTag(SeededNoiseComponentTagLabel)
}

// SeededSecretCommit derives the public secret commitment for the seeded mode.
//
//	SecretCommit = MiMC(COMMIT_TAG, ClientSecret)
//
// The domain tag separates this chain from every other seeded derivation, and
// the secret is absorbed last so that the public digest is a terminal state
// that carries no extendable prefix.
//
// This is a commitment, not a hiding commitment: an observer who can guess
// ClientSecret can confirm the guess by recomputing this value. Callers must
// therefore supply a high-entropy CSPRNG secret (at least
// WeightSeededMinSecretBits bits).
func SeededSecretCommit(clientSecret *big.Int) (*big.Int, error) {
	if clientSecret == nil {
		return nil, fmt.Errorf("client secret is required to derive the seeded secret commitment")
	}
	return mimcFields(seededCommitmentTag(), clientSecret)
}

// SeededNoiseSeed derives the private per-round noise seed for the seeded mode.
//
//	NoiseSeed = MiMC(SEED_TAG, RoundNonce, ClientSecret)
//
// The public nonce is absorbed before the private secret, so the only chaining
// state an observer can reach is the state before the secret element; the
// private secret is what produces the final state, and it is not recoverable
// from any public value.
func SeededNoiseSeed(clientSecret, roundNonce *big.Int) (*big.Int, error) {
	if clientSecret == nil {
		return nil, fmt.Errorf("client secret is required to derive the seeded noise seed")
	}
	if roundNonce == nil {
		return nil, fmt.Errorf("round nonce is required to derive the seeded noise seed")
	}
	return mimcFields(seededNoiseSeedTag(), roundNonce, clientSecret)
}

// SeededNoiseComponent derives one raw per-component noise value from the
// private noise seed:
//
//	component = MiMC(COMPONENT_TAG, index, NoiseSeed)
//
// The seed is the last element absorbed, so the component derivation cannot be
// extended from a public digest.
func SeededNoiseComponent(noiseSeed *big.Int, index int) (*big.Int, error) {
	if noiseSeed == nil {
		return nil, fmt.Errorf("noise seed is required to derive a seeded noise component")
	}
	if index < 0 || index >= WeightGradientCount {
		return nil, fmt.Errorf("noise index %d out of range", index)
	}
	return mimcFields(seededNoiseComponentTag(), big.NewInt(int64(index)), noiseSeed)
}
