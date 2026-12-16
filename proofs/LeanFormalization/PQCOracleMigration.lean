import Mathlib
import LeanFormalization.Common
import LeanFormalization.Theorem7PQCMigrationContinuity
import LeanFormalization.UFCMAGame
import LeanFormalization.UFCMAMigrationSecurity

/-!
# Oracle-trace migration of the generic PQC migration consumers (issue #470)

`UFCMAGame.lean` / `UFCMAMigrationSecurity.lean` provide the bit-tape
`UFCMA` model and the migrated Theorem7/Theorem8 hardness consumers for a
concrete `SigScheme`.  This module supplies the missing bridge from the
repository's abstract `PQCSig` / `SignOracle` used by
`Theorem7PQCMigrationContinuity.lean` and
`Theorem8DualSignatureNonHijack.lean` to that bit-tape model.

The abstract verifier is `pqc.verify : List UInt8 → Nat → Bool`; the oracle is
`oracle.sign : List UInt8 → Nat`.  The induced scheme

```
oracleTraceScheme pqc oracle n m k
```

uses `pqc.verify` on the decoded message/signature and the oracle on the
decoded message.  Its `UFCMA scheme ε` hypothesis is exactly the migrated
security input: completeness (`verify m (oracle.sign m) = true`) plus the
exact rational bound `ε` on the adversary's forgery probability over the
game-generated transcript, with `ε < 1`.

The abstract query list, forgery message and signature are infinite-domain
objects (`List UInt8` and `Nat`), while the bit-tape scheme has fixed finite
widths `n` and `m`.  The hypotheses `hqueries`, `hmsg` and `hsig` place the
abstract objects in the encoded window (queries decode from bit tapes, the
forgery message decodes, and the signature is below `2^m`).  Outside that
window no total injective bridge exists; this is the same sound limitation
recorded for the Ed25519 bridge in `Ed25519BridgeC.lean`.  The theorem is a
migration of the consumer, not a claim that the finite scheme covers the
infinite legacy domains.

The legacy `pqcUnforgeable` definition and the original Theorem7/Theorem8
consumers that still mention it remain in the repository as superseded
compatibility definitions. They are not used by the migrated consumers
below; the new hypotheses are the meaningful `UFCMA` bound.

SCOPE ON THE GO ANALOGUE: the Go verifier behind this bridge verifies
ML-DSA-44/65/87 for real via github.com/cloudflare/circl v1.6.3
(sign/mldsa/mldsa44, mldsa65, mldsa87) against packed FIPS 204 public keys
and signatures, and Ed25519 only under the explicit classical label `ed25519`,
never as an ML-DSA label (Ed25519 material under an ML-DSA label is rejected
by the ML-DSA verifier itself). Generic `ml-dsa`/`mldsa` (no parameter set)
and the deprecated `mldsa-ed25519-compat` alias are still rejected with
`ErrMLDSANotImplemented`. This module nevertheless models an abstract
`PQCSig`/`SignOracle`: Lean cannot invoke Go's ML-DSA verifier, so it neither
implements nor claims ML-DSA, and none of the theorems below say anything
about ML-DSA specifically. They migrate the generic dual-signature consumer,
not a concrete post-quantum signature scheme. -/

namespace LeanFormalization.PQCOracleMigration

/-- Decode an `n`-bit message tape as a byte list (each bit becomes 0/1). -/
def pqcDecodeMsg {n : Nat} (mv : UFCMA.Msg n) : List UInt8 :=
  List.ofFn (fun i : Fin n => if mv i then (1 : UInt8) else 0)

/-- Encode a natural as an `m`-bit signature tape (low `m` bits). -/
def pqcEncodeSig (m sig : Nat) : UFCMA.Sig m :=
  fun i => sig.testBit (i : Nat)

/-- Decode an `m`-bit signature tape as a little-endian natural. -/
def pqcDecodeSig {m : Nat} (sv : UFCMA.Sig m) : Nat :=
  Nat.ofBits sv

lemma pqcDecodeSig_encodeSig (m sig : Nat) (h : sig < 2 ^ m) :
    pqcDecodeSig (pqcEncodeSig m sig) = sig := by
  unfold pqcDecodeSig pqcEncodeSig
  rw [Nat.ofBits_testBit]
  exact Nat.mod_eq_of_lt h

/-- The bit-tape scheme induced by the abstract PQC verifier and signing
    oracle.  The verifier is the abstract verifier on the encoded window; the
    signer is the oracle on the decoded message.  `UFCMA` for this scheme is
    the completeness + bounded-forgery hypothesis required for the migration. -/
def oracleTraceScheme (pqc : PQCSig) (oracle : SignOracle) (n m k : Nat) :
    UFCMA.SigScheme n m k where
  verify mv sv := pqc.verify (pqcDecodeMsg mv) (pqcDecodeSig sv)
  sign _ mv := pqcEncodeSig m (oracle.sign (pqcDecodeMsg mv))

/-- Migrated Theorem7 consumer: under the oracle-trace `UFCMA` bound `ε < 1`
    for the induced scheme, a witnessed PQC acceptance bit for a message
    outside the generated query trace cannot be true.  The `hqueries`/`hmsg`/
    `hsig` hypotheses place the abstract query list, message and signature in
    the encoded window; the bit-tape theorem does the probability work. -/
theorem blocks_unwitnessed_acceptance
    (pqc : PQCSig) (oracle : SignOracle) (n m k : Nat)
    (ε : ℚ) (h_secure : UFCMA.UFCMA (oracleTraceScheme pqc oracle n m k) ε) (hε : ε < 1)
    (auth : MigrationAuth) (queries : List (List UInt8)) (msg : List UInt8) (sig : Nat)
    (hqueries : ∃ encQ : List (UFCMA.Msg n), encQ.map pqcDecodeMsg = queries)
    (hmsg : ∃ mv : UFCMA.Msg n, pqcDecodeMsg mv = msg)
    (hsig : ∃ sv : UFCMA.Sig m, pqcDecodeSig sv = sig)
    (h_witness : pqcSignedWitnessed pqc auth msg sig)
    (h_fresh : msg ∉ queries) :
    auth.pqcSigned = false := by
  rcases hqueries with ⟨encQ, hencQ⟩
  rcases hmsg with ⟨mv, hmv_eq⟩
  rcases hsig with ⟨sv, hsv_eq⟩
  have hfresh : mv ∉ encQ := by
    intro hmem
    apply h_fresh
    rw [← hencQ]
    exact List.mem_map.mpr ⟨mv, hmem, hmv_eq⟩
  have h_witness' : UFCMA.ufcmaSignedWitnessed (oracleTraceScheme pqc oracle n m k) auth mv sv := by
    change auth.pqcSigned = pqc.verify (pqcDecodeMsg mv) (pqcDecodeSig sv)
    rw [hmv_eq, hsv_eq]
    exact h_witness
  exact UFCMA.ufcma_blocks_unwitnessed_acceptance
    (oracleTraceScheme pqc oracle n m k) ε h_secure hε auth encQ mv sv h_witness' hfresh

/-- Migrated Theorem7 post-epoch consumer: the witnessed-unqueried forgery
    also cannot satisfy `postEpochAccepts`. -/
theorem blocks_unwitnessed_post_epoch_accept
    (pqc : PQCSig) (oracle : SignOracle) (n m k : Nat)
    (ε : ℚ) (h_secure : UFCMA.UFCMA (oracleTraceScheme pqc oracle n m k) ε) (hε : ε < 1)
    (auth : MigrationAuth) (queries : List (List UInt8)) (msg : List UInt8) (sig : Nat)
    (hqueries : ∃ encQ : List (UFCMA.Msg n), encQ.map pqcDecodeMsg = queries)
    (hmsg : ∃ mv : UFCMA.Msg n, pqcDecodeMsg mv = msg)
    (hsig : ∃ sv : UFCMA.Sig m, pqcDecodeSig sv = sig)
    (h_witness : pqcSignedWitnessed pqc auth msg sig)
    (h_fresh : msg ∉ queries) :
    ¬ postEpochAccepts auth := by
  intro h
  have hf := blocks_unwitnessed_acceptance pqc oracle n m k ε h_secure hε auth queries msg sig
    hqueries hmsg hsig h_witness h_fresh
  rw [postEpochAccepts] at h
  rw [hf] at h
  exact absurd h.2 (by decide)

/-- Migrated Theorem8 hijack-safety consumer: a witnessed unqueried forgery
    cannot make `hijackSafe` true. -/
theorem blocks_unwitnessed_hijack_safety
    (pqc : PQCSig) (oracle : SignOracle) (n m k : Nat)
    (ε : ℚ) (h_secure : UFCMA.UFCMA (oracleTraceScheme pqc oracle n m k) ε) (hε : ε < 1)
    (auth : MigrationAuth) (queries : List (List UInt8)) (msg : List UInt8) (sig : Nat)
    (hqueries : ∃ encQ : List (UFCMA.Msg n), encQ.map pqcDecodeMsg = queries)
    (hmsg : ∃ mv : UFCMA.Msg n, pqcDecodeMsg mv = msg)
    (hsig : ∃ sv : UFCMA.Sig m, pqcDecodeSig sv = sig)
    (h_witness : pqcSignedWitnessed pqc auth msg sig)
    (h_fresh : msg ∉ queries) :
    ¬ hijackSafe auth := by
  rw [hijackSafe]
  exact ne_true_of_eq_false
    (blocks_unwitnessed_acceptance pqc oracle n m k ε h_secure hε auth queries msg sig
      hqueries hmsg hsig h_witness h_fresh)


end LeanFormalization.PQCOracleMigration