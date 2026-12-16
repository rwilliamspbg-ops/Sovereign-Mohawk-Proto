// Command pqc_oracle_bridge pins the dual-signature migration gate that the
// Lean oracle-trace migration abstracts over.
//
// Lean's LeanFormalization/PQCOracleMigration.lean proves that, under an
// oracle-trace UFCMA bound on an induced scheme, a *witnessed* PQC
// acceptance bit for a message outside the generated query trace is false
// (blocks_unwitnessed_acceptance / _post_epoch_accept / _hijack_safety),
// with the abstract verifier `pqc.verify` and signer `oracle.sign`.
//
// Go's production analogue is internal/token's
// verifyMigrationSignatureBundle, reached through the exported
// Ledger.MigrateWithDualSignatureCryptographic: it requires a complete
// legacy+PQC bundle and re-verifies both signatures over the canonical
// token.MigrationSigningDigest. This program pins:
//
//   - the canonical digest for a fixed migration (domain separation + schema),
//   - that a complete, correctly signed bundle is accepted,
//   - that a mutated PQC leg is rejected by the PQC check,
//   - that an incomplete bundle is rejected before any crypto.
//
// What this does NOT do: it does not run a UF-CMA game, and the Go "PQC" leg is
// Ed25519 under the explicit classical `ed25519` label, not ML-DSA. There is no
// ML-DSA implementation in this repository: every ML-DSA label (ml-dsa,
// ml-dsa-44/65/87, mldsa, mldsa-ed25519-compat) is rejected with
// ErrMLDSANotImplemented, so no ML-DSA-labelled bundle is produced as a positive
// case; the ml_dsa_label_rejected case pins the rejection. The Lean theorem
// quantifies over an abstract PQCSig/SignOracle; the Go program pins the concrete
// encoding and gate, not a security reduction.
package main

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"time"

	smp "github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/token"
)

type result struct {
	Name        string `json:"name"`
	Accepted    bool   `json:"accepted"`
	Error       string `json:"error,omitempty"`
	DigestHex   string `json:"digest_hex"`
	Complete    bool   `json:"bundle_complete"`
	Enabled     bool   `json:"bundle_enabled"`
	PQCPubHex   string `json:"pqc_public_key_hex"`
	PQCSigHex   string `json:"pqc_signature_hex"`
	AmountUnits int64  `json:"amount_units"`
}

// fixedReader feeds a repeated fixed byte stream, so key generation is
// reproducible without hardcoding key material.
type fixedReader struct {
	seed []byte
	off  int
}

func (r *fixedReader) Read(p []byte) (int, error) {
	n := 0
	for n < len(p) {
		chunk := r.seed[r.off%len(r.seed):]
		if len(chunk) == 0 {
			chunk = r.seed
		}
		take := copy(p[n:], chunk)
		n += take
		r.off += take
	}
	return n, nil
}

var pqcSeed = make([]byte, 32) // fixed: Ed25519 is deterministic, so the PQC leg is reproducible

func main() {
	pqcPriv := ed25519.NewKeyFromSeed(pqcSeed)
	pqcPub := pqcPriv.Public().(ed25519.PublicKey)

	// Deterministic legacy key so the public key (pinned in the output) is
	// reproducible; only the ECDSA signature is randomized and is not pinned.
	legacyPriv, err := ecdsa.GenerateKey(elliptic.P256(), &fixedReader{seed: bytes.Repeat([]byte{0x42}, 32)})
	if err != nil {
		fail(err)
	}
	legacyPubDER, err := x509.MarshalPKIXPublicKey(&legacyPriv.PublicKey)
	if err != nil {
		fail(err)
	}
	_ = legacyPubDER
	const (
		symbol   = "MHC"
		legacyAc = "legacy-edge"
		pqcAc    = "mldsa-edge"
		memo     = "refinement-pqc-oracle-trace"
		idem     = "pqc-bridge-2026-12-04"
		nonce    = uint64(424242)
		amount   = 1.0
	)

	// One ledger per case: the migration consumes the idempotency key.
	type fixture struct {
		l      *smp.Ledger
		units  int64
		digest []byte
		build  func(mutatePQC bool) smp.MigrationSignatureBundle
	}
	mk := func() fixture {
		l := smp.NewLedger(symbol, "protocol")
		if _, err := l.Mint("protocol", legacyAc, 10_000, "bridge seed"); err != nil {
			fail(err)
		}
		l.EnablePQCMigration(true, time.Now().Add(24*time.Hour))
		units, err := l.AmountToUnits(amount)
		if err != nil {
			fail(err)
		}
		digest, err := smp.MigrationSigningDigest(symbol, legacyAc, pqcAc, units, memo, idem, nonce)
		if err != nil {
			fail(err)
		}
		build := func(mutatePQC bool) smp.MigrationSignatureBundle {
			legacySig, err := ecdsa.SignASN1(rand.Reader, legacyPriv, digest)
			if err != nil {
				fail(err)
			}
			pqcSig := ed25519.Sign(pqcPriv, digest)
			if mutatePQC && len(pqcSig) > 0 {
				pqcSig[0] ^= 0x01
			}
			// Ed25519 is classical; ML-DSA labels are rejected (no implementation).
			return smp.MigrationSignatureBundle{
				LegacyAlgorithm: "ecdsa-p256-sha256",
				LegacyPublicKey: base64.StdEncoding.EncodeToString(legacyPubDER),
				LegacySignature: base64.StdEncoding.EncodeToString(legacySig),
				PQCAlgorithm:    "ed25519",
				PQCPublicKey:    base64.StdEncoding.EncodeToString(pqcPub),
				PQCSignature:    base64.StdEncoding.EncodeToString(pqcSig),
			}
		}
		return fixture{l: l, units: units, digest: digest, build: build}
	}

	run := func(name string, f fixture, bundle smp.MigrationSignatureBundle) result {
		_, err := f.l.MigrateWithDualSignatureCryptographic(
			legacyAc, pqcAc, amount, memo, bundle, idem, nonce)
		pqcSigHex := ""
		if sig, derr := base64.StdEncoding.DecodeString(bundle.PQCSignature); derr == nil {
			pqcSigHex = hex.EncodeToString(sig)
		}
		r := result{
			Name:        name,
			DigestHex:   hex.EncodeToString(f.digest),
			Complete:    bundle.Complete(),
			Enabled:     bundle.Enabled(),
			PQCPubHex:   hex.EncodeToString(pqcPub),
			PQCSigHex:   pqcSigHex,
			AmountUnits: f.units,
		}
		if err != nil {
			r.Error = err.Error()
		} else {
			r.Accepted = true
		}
		return r
	}

	valid := mk()
	tampered := mk()
	validBundle := valid.build(false)
	// Incomplete by construction: no PQC public key or signature, so it must be
	// rejected before any crypto; its label does not affect that rejection.
	incomplete := smp.MigrationSignatureBundle{
		LegacyAlgorithm: "ecdsa-p256-sha256",
		PQCAlgorithm:    "ed25519",
	}

	// Negative control for the ML-DSA label rejection: identical Ed25519 key and
	// signature, relabelled ml-dsa-65. The verifier must reject the label, not
	// the signature.
	mlDSALabelRejected := validBundle
	mlDSALabelRejected.PQCAlgorithm = "ml-dsa-65"

	out := map[string]interface{}{
		"cases": []result{
			run("valid_dual_signature_bundle", valid, validBundle),
			run("tampered_pqc_leg_rejected", tampered, tampered.build(true)),
			run("incomplete_bundle_rejected", valid, incomplete),
			// Negative control: same Ed25519 material under an ML-DSA label must be
			// rejected, not satisfied by the Ed25519 verifier.
			run("ml_dsa_label_rejected", valid, mlDSALabelRejected),
		},
		"pqc_compat": map[string]string{
			"algorithm_label":  "ed25519",
			"actual_algorithm": "ed25519",
			"note":             "no ML-DSA implementation exists: ml-dsa, ml-dsa-44/65/87, mldsa and mldsa-ed25519-compat labels are rejected with ErrMLDSANotImplemented; Ed25519 is accepted only under the explicit classical label",
		},
	}

	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(out); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
