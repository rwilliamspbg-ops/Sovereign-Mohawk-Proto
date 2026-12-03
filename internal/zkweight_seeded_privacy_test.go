package internal

import (
	"math/big"
	"testing"

	bn254mimc "github.com/consensys/gnark-crypto/ecc/bn254/fr/mimc"
)

// This file is the permanent regression for the seeded-mode length-extension
// break (see docs/ZK_SEEDED_PRIVACY_ADVISORY.md).
//
// The version-1 seeded derivation was:
//
//	SecretCommit = MiMC(ClientSecret)              // public
//	NoiseSeed    = MiMC(ClientSecret, RoundNonce)  // private witness
//
// MiMC (both the gnark in-circuit hasher and the gnark-crypto host hasher) is a
// Miyaguchi-Preneel construction over an explicitly chained state, so the
// digest of a prefix is exactly the chaining state of the next element. The
// public commitment was therefore the chaining state of the private seed
// derivation, and any observer holding the public proof envelope could resume
// the chain and reproduce the private NoiseSeed byte-exactly.
//
// The version-2 derivation is domain separated and absorbs the private secret
// last:
//
//	SecretCommit = MiMC(COMMIT_TAG, ClientSecret)
//	NoiseSeed    = MiMC(SEED_TAG, RoundNonce, ClientSecret)
//	component_i  = MiMC(COMPONENT_TAG, i, NoiseSeed)
//
// The tests below pin both halves of that fix: the old shape is demonstrably
// breakable (so the harness would catch a regression) and the new shape is
// demonstrably not resumable from any published value.

// seededResumeMiMC resumes a MiMC chain from a published digest and absorbs
// further field elements. It models an eavesdropper who sees the public proof
// envelope and tries to continue the hash chain from a published state.
func seededResumeMiMC(t *testing.T, digest *big.Int, elements ...*big.Int) *big.Int {
	t.Helper()
	h := bn254mimc.NewMiMC()
	var state [32]byte
	fieldElement(digest).FillBytes(state[:])
	if err := h.SetState(state[:]); err != nil {
		t.Fatalf("set MiMC state: %v", err)
	}
	for _, element := range elements {
		var block [32]byte
		fieldElement(element).FillBytes(block[:])
		if _, err := h.Write(block[:]); err != nil {
			t.Fatalf("MiMC write: %v", err)
		}
	}
	return new(big.Int).SetBytes(h.Sum(nil))
}

// seededPrivacySecret is the secret used by the seeded privacy regression.
// It is reduced into the field by the shared mimcFields helper, exactly like
// every other caller.
func seededPrivacySecret() *big.Int {
	secret, ok := new(big.Int).SetString("11111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111", 10)
	if !ok {
		panic("bad seeded privacy test secret")
	}
	return secret
}

// TestSeededLegacyDerivationWasLengthExtendable is the positive control: it
// reproduces the version-1 derivation and shows that the published
// commitment was a resumable chain state, so the private noise seed was
// recoverable from public inputs alone.
//
// It documents the historical weakness; the production code no longer uses
// this derivation.
func TestSeededLegacyDerivationWasLengthExtendable(t *testing.T) {
	secret := seededPrivacySecret()
	nonce := big.NewInt(0xDEADBEEF)

	legacyCommit, err := mimcFields(secret)
	if err != nil {
		t.Fatalf("legacy commitment: %v", err)
	}
	legacySeed, err := mimcFields(secret, nonce)
	if err != nil {
		t.Fatalf("legacy noise seed: %v", err)
	}
	resumed := seededResumeMiMC(t, legacyCommit, nonce)
	if resumed.Cmp(legacySeed) != 0 {
		t.Fatalf("positive control did not reproduce the legacy private seed:\n got %064x\nwant %064x", resumed, legacySeed)
	}
	t.Logf("legacy (vulnerable) construction confirmed breakable: commitment %064x, seed %064x", legacyCommit, legacySeed)
}

// TestSeededDerivationIsNotLengthExtendable asserts that the version-2
// derivation cannot be resumed from any published value to reproduce the
// private noise seed.
func TestSeededDerivationIsNotLengthExtendable(t *testing.T) {
	secret := seededPrivacySecret()
	nonce := big.NewInt(0xDEADBEEF)

	commit, err := SeededSecretCommit(secret)
	if err != nil {
		t.Fatalf("derive secret commitment: %v", err)
	}
	seed, err := SeededNoiseSeed(secret, nonce)
	if err != nil {
		t.Fatalf("derive noise seed: %v", err)
	}

	// The public prefix state of the seed chain: SEED_TAG is a protocol
	// constant and RoundNonce is published in the envelope, so an observer can
	// compute it. It stops one element short of the seed because the secret is
	// absorbed last.
	prefix, err := mimcFields(seededNoiseSeedTag(), nonce)
	if err != nil {
		t.Fatalf("derive public prefix state: %v", err)
	}

	if commit.Cmp(prefix) == 0 {
		t.Fatal("public commitment is a chaining state of the private seed derivation")
	}
	if commit.Cmp(seed) == 0 {
		t.Fatal("public commitment equals the private noise seed")
	}

	attempts := []struct {
		name     string
		digest   *big.Int
		elements []*big.Int
	}{
		{"commitment then nonce", commit, []*big.Int{nonce}},
		{"commitment then seed tag and nonce", commit, []*big.Int{seededNoiseSeedTag(), nonce}},
		{"commitment then commit tag", commit, []*big.Int{seededCommitmentTag()}},
		{"public prefix then commitment", prefix, []*big.Int{commit}},
		{"public prefix then nonce", prefix, []*big.Int{nonce}},
		{"public prefix then commit tag and commitment", prefix, []*big.Int{seededCommitmentTag(), commit}},
	}
	for _, attempt := range attempts {
		resumed := seededResumeMiMC(t, attempt.digest, attempt.elements...)
		if resumed.Cmp(seed) == 0 {
			t.Fatalf("resume via %s reproduced the private noise seed %064x", attempt.name, seed)
		}
	}
}

// TestSeededDerivationIsDomainSeparated asserts that the tagged derivations
// differ from the raw, untagged MiMC chains, and that the three derivations
// are pairwise unrelated.
func TestSeededDerivationIsDomainSeparated(t *testing.T) {
	secret := seededPrivacySecret()
	nonce := big.NewInt(0xDEADBEEF)

	commit, err := SeededSecretCommit(secret)
	if err != nil {
		t.Fatalf("derive secret commitment: %v", err)
	}
	seed, err := SeededNoiseSeed(secret, nonce)
	if err != nil {
		t.Fatalf("derive noise seed: %v", err)
	}
	component, err := SeededNoiseComponent(seed, 3)
	if err != nil {
		t.Fatalf("derive noise component: %v", err)
	}

	rawCommit, err := mimcFields(secret)
	if err != nil {
		t.Fatalf("raw commitment: %v", err)
	}
	rawSeed, err := mimcFields(secret, nonce)
	if err != nil {
		t.Fatalf("raw noise seed: %v", err)
	}
	rawComponent, err := mimcFields(big.NewInt(3), seed)
	if err != nil {
		t.Fatalf("raw noise component: %v", err)
	}

	if commit.Cmp(rawCommit) == 0 {
		t.Fatal("tagged commitment equals the untagged MiMC chain: domain separation is not applied")
	}
	if seed.Cmp(rawSeed) == 0 {
		t.Fatal("tagged noise seed equals the untagged MiMC chain: domain separation is not applied")
	}
	if component.Cmp(rawComponent) == 0 {
		t.Fatal("tagged noise component equals the untagged MiMC chain: domain separation is not applied")
	}
	if commit.Cmp(seed) == 0 || commit.Cmp(component) == 0 || seed.Cmp(component) == 0 {
		t.Fatal("seeded derivations are not pairwise domain separated")
	}
}

// TestSeededDerivationBindsSecretAndNonce asserts that the private noise seed
// changes when either the secret or the nonce changes, so a seed cannot be
// reused across rounds or across clients.
func TestSeededDerivationBindsSecretAndNonce(t *testing.T) {
	secret := seededPrivacySecret()
	otherSecret := new(big.Int).Add(secret, big.NewInt(1))
	nonce := big.NewInt(0xDEADBEEF)
	otherNonce := big.NewInt(0xDEADBEE0)

	base, err := SeededNoiseSeed(secret, nonce)
	if err != nil {
		t.Fatalf("derive noise seed: %v", err)
	}
	changedSecret, err := SeededNoiseSeed(otherSecret, nonce)
	if err != nil {
		t.Fatalf("derive noise seed: %v", err)
	}
	changedNonce, err := SeededNoiseSeed(secret, otherNonce)
	if err != nil {
		t.Fatalf("derive noise seed: %v", err)
	}
	if base.Cmp(changedSecret) == 0 {
		t.Fatal("noise seed is not bound to the client secret")
	}
	if base.Cmp(changedNonce) == 0 {
		t.Fatal("noise seed is not bound to the round nonce")
	}

	baseCommit, err := SeededSecretCommit(secret)
	if err != nil {
		t.Fatalf("derive secret commitment: %v", err)
	}
	changedCommit, err := SeededSecretCommit(otherSecret)
	if err != nil {
		t.Fatalf("derive secret commitment: %v", err)
	}
	if baseCommit.Cmp(changedCommit) == 0 {
		t.Fatal("secret commitment is not bound to the client secret")
	}
}
