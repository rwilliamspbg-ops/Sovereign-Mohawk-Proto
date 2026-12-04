import LeanFormalization.PQCOracleMigration

/-!
# PQC oracle-trace migration bridge: theorem reference and encoding checks

Lean half of `results/refinement/pqc-oracle-trace/`. Go pins the concrete
dual-signature migration gate (`internal/token`) for a fixed migration:
canonical digest, complete bundle accepted, mutated PQC leg rejected,
incomplete bundle rejected.

The Lean theorem `PQCOracleMigration.blocks_unwitnessed_acceptance` is stated
over an abstract `PQCSig` / `SignOracle` and an induced bit-tape
`oracleTraceScheme`, with the abstract query list/message/signature placed in
the encoded window by `hqueries` / `hmsg` / `hsig`. It says that a witnessed
acceptance bit for a message outside the generated query trace is impossible
under `UFCMA ... ε` with `ε < 1`.

This file pins:

* the three migrated consumers and their hypotheses (`#check`),
* the encoding-window lemma instantiated at a concrete value
  (`pqcDecodeSig (pqcEncodeSig 8 42) = 42`), i.e. the low-`m`-bit encoding
  is a left inverse on the window the theorem requires,
* the axiom provenance (including a theorem with no axioms at all).

It does NOT instantiate the security theorem: the UFCMA hypothesis and the
window witnesses are exactly the inputs Go cannot produce here (the Go "PQC"
leg is an Ed25519 compat signature under an ML-DSA label, and no UF-CMA game
is run). The Go program pins the gate and encoding, not a security reduction.
-/

open LeanFormalization

/- Encoding window: 42 fits in 8 bits, so the bit-tape encoding decodes back
   to the same natural number. This is the `hmsg`/`hsig` window condition at a
   concrete value. -/
example : PQCOracleMigration.pqcDecodeSig (PQCOracleMigration.pqcEncodeSig 8 42) = 42 := by
  exact PQCOracleMigration.pqcDecodeSig_encodeSig 8 42 (by norm_num)

/- The three migrated consumers. -/
#check PQCOracleMigration.blocks_unwitnessed_acceptance
#print axioms PQCOracleMigration.blocks_unwitnessed_acceptance

#check PQCOracleMigration.blocks_unwitnessed_post_epoch_accept
#print axioms PQCOracleMigration.blocks_unwitnessed_post_epoch_accept

#check PQCOracleMigration.blocks_unwitnessed_hijack_safety
#print axioms PQCOracleMigration.blocks_unwitnessed_hijack_safety

/- The induced scheme and the window lemma. -/
#check PQCOracleMigration.oracleTraceScheme
#print axioms PQCOracleMigration.oracleTraceScheme

#check PQCOracleMigration.pqcDecodeSig_encodeSig
#print axioms PQCOracleMigration.pqcDecodeSig_encodeSig
