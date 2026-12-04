# Remaining findings: resolution plan

Status as of `main` after PRs #467, #474, #475, #476. Issues #468–#473 track
the six items that were confirmed but not fully resolved by the initial review.
This plan records the concrete fix design for each, the order of work, and what
"done" means. It is deliberately explicit about which items cannot be closed by
a local edit.

## Verification baseline

- `cd proofs && lake build LeanFormalization Specification Refinement` — 8390 jobs.
- `python3 scripts/ci/lint_formal_proof_claims.py --repo-root .`
- `python3 scripts/ci/check_claim_counts.py`
- `go test ./... -count=1` for anything touching the runtime (not needed for the
  pure-Lean items below).

## Sequence

Work in increasing order of risk: machine-checked negative controls first,
then domain restrictions, then model redesigns that change theorem statements.

---

## 1. #471 — Float order laws and signed zero (in progress)

**Verified state.** `Refinement/MultiKrum.lean:166` `FloatOrderLaws.le_antisymm`
concludes equality from mutual `≤` for non-NaN values. `#eval` shows
`+0.0 ≤ -0.0` and `-0.0 ≤ +0.0` both hold while `toBits` differs. The single
formal consumer is `IsMinIdx_unique` (`:216`), where scores are sums of squared
distances, i.e. non-negative finite values. The Float↔Real bridge was already
restricted to four finite scores in #474.

**Fix design.** Do not try to make `le_antisymm` a true IEEE-754 fact for all
non-NaN doubles. Instead:
1. Add a machine-checked control recording the observable signed-zero facts
   (mutual `≤`, distinct `toBits`).
2. Add a predicate `NonNegFiniteFloat` (non-NaN, non-negative, not negative
   zero) and restrict the `le_antisymm` field to it, or — if threading the
   predicate through `IsMinIdx_unique` proves too invasive — keep the field and
   record the domain restriction explicitly in the theorem's hypotheses and
   docstring.
3. Acceptance: a future attempt to apply `le_antisymm` to arbitrary floats
   must fail type checking or be visibly gated by the domain predicate.

**Progress.** `float_signed_zero_mutual_le` and `float_signed_zero_distinct_bits`
machine-check the observable facts. The law itself is still stated for all
non-NaN values and scoped by use-site domain. Threading the predicate remains
the open half of this item. `Refinement/SignedZeroFix.lean` goes further:
`old_le_antisymm_refuted` machine-checks that the original `FloatOrderLaws`
is **uninhabited** (signed zeros are mutually ordered with distinct bits), and
`FloatOrderLawsRestricted` supplies a domain predicate excluding negative zero
with a migrated `IsMinIdx_unique`. `MultiKrum.lean` now uses the restricted
law in place: `le_antisymm` requires `NonNegFiniteFloat`, `IsMinIdx_unique`
takes `NonNegFiniteList`, and the two top-level Multi-Krum theorems thread the
domain hypothesis (recovering `NoNaNList` internally where still needed).

## 2. #472 — Descent on the full information space

**Verified state.** `DescentInequalityFull.lean:47-50` conditions on the same
ambient `m` used by `μ`, so `hunbias` forces `g = grad(θ)` a.s. The library
already has the right abstraction: `ConditionalExpectationGradient.lean`
defines `ConditionalGradientModel` over a `MeasureTheory.Filtration ℕ m`, and
`Filtration.lean` defines `UnbiasedGradient`. What is missing is a bridge from
the concrete noisy update to `hstep`.

**Fix design.**
1. ~~Add a machine-checked finite counterexample~~ **done**:
   `FullInfoCounterexample.lean` machine-checks the two-point uniform model —
   `gsign = ±1` has unconditional mean `0`, `condExp ⊤ μ gsign =ᵐ gsign`, and
   any constant-value `hunbias` on the top sigma-algebra is contradicted. The
   full-σ-algebra hypothesis is therefore not a derivable fact.
2. Restate `descent_inequality_derived` over a filtration `f : Filtration ℕ m`
   with `condExp (f t) μ` in place of `condExp m μ`, requiring `f t ≤ m`, and
   reuse `ConditionalGradientModel.condExp`. Keep the existing abstract theorem
   as a specialization.
3. Acceptance: a theorem deriving the one-step recurrence from an explicit
   noise model (bounded zero-mean or unbiased under `f t`), or an explicit
   statement that the recurrence remains a hypothesis, with the counterexample
   attached.

**Resolved.** `descent_inequality_derived` was restated over `f : Filtration n m`
with `condExp (f t) μ` in place of `condExp m μ` (see
`LeanFormalization/DescentInequalityFiltered.lean`), requiring `f t ≤ m` (the
sub-σ-algebra condition, automatic from `Filtration.le' t`) and reusing
`ConditionalGradientModel.condExp`. The restated theorem is proved by
specializing the ambient `descent_inequality_derived_ambient` to `m := f t`
(deliverable 1). Deliverable 2 (concrete noise-model derivation) is provided
by `descent_inequality_concrete_noise`: a `ConcreteNoiseModel` with
unbiased-under-`f t` (`E[g | ℱ_t] = ∇f(θ)` a.e.) plus bounded conditional
second moment (`E[‖g‖² | ℱ_t] ≤ ‖∇f(θ)‖² + σ²` a.e.), and a theorem that
derives the one-step recurrence `E[‖θ' - θ*‖² | ℱ_t] ≤ (1 - ημ)‖θ - θ*‖² + η²σ²`
from the explicit noise model. Deliverable 3 (negative control)
`full_info_unbias_forces_gradient` is kept in `LeanFormalization/DescentInequalityFull.lean`
and machine-checks that ambient conditioning plus `hunbias` forces `g = grad(θ)`
a.s., so the finite `±1` witness and the filtration rewrite are attached as
required. `MultiKrumConvergence.lean` forwards to the ambient theorem
(`descent_inequality_derived_ambient`); the restated theorem is the new
`descent_inequality_derived`.

## 3. #473 — Rényi continuity at order one (RESOLVED)

**Resolution.** `RenyiDivergence_limit_KL_left` mirrors the right-limit proof
for `nhdsWithin 1 (Set.Iio 1)`; `RenyiDivergence_continuousAt_one` combines the
two one-sided limits with the value at 1 (punctured neighborhood plus `pure 1`).
Machine-checked with the pinned toolchain. The original design remains below
for the record.

**Verified state.** #475 set the `α = 1` branch to the proven right-hand limit
`KL(q‖p)` and added `RenyiDivergence_at_one_eq_kl`. Only the right limit
(`nhdsWithin 1 (Set.Ioi 1)`) is machine-checked.

**Fix design.** Mirror `RenyiDivergence_limit_KL` for `nhdsWithin 1 (Set.Iio 1)`
using the same derivative computation (the slope argument is orientation-independent
once the definition uses one formula for all `α ≠ 1`). Then combine right and
left limits into `Tendsto (fun order => RenyiDivergence p q order) (nhds 1) ...`.

**Complexity.** Moderate; derivative infrastructure already exists.

## 4. #468 — SchnorrDLHard hardness model

**Verified state.** `SchnorrForking.lean:180-181` defines hardness as
`∀ adv pk, adv pk ≠ some pk`; `schnorrDLHard_unsat` (added in #476) proves it
unsatisfiable. The forking lemma `fork_recovers_key` is sound; only the wrapper
is vacuous.

**Fix design.** Replace the single `Prop` with an explicit finite-sample model:
- distinct types for the public key (group element) and secret exponent;
- an adversary consuming only the public key and a finite random tape;
- hardness as a bound on the average success probability over sampled keys and
  tapes, parameterized by `ε`;
- thread the new type through `success_card_le_of_dl_hard`,
  `successProbability_le_of_dl_hard`, `ufcma_security_of_dl_hard`, and
  `ed25519_ufcma_security`, so each theorem states an explicit probability bound
  instead of a universal failure condition.

**Acceptance.** No theorem in the chain takes an unsatisfiable premise; the
hardness assumption is visibly a resource/probability bound, and the final
theorem states `ε ≤ 1/N + ε_hard` rather than an absolute claim.

**Progress.** `proofs/LeanFormalization/ProbabilityBoundedDLHardness.lean`
implements the new model: `PublicKey q` is distinct from `SecretExponent q`, the
adversary sees only the key and a finite random tape, `DLPHardBound ε A` is a
rational bound on average success, and `forger_success_le_forking_plus_hardness`
proves the `1/N + ε` reduction from the repo's existing forking lemma.
`dlp_hardness_nonvacuous` shows the assumption is satisfiable. Axiom audit:
only `propext`, `Classical.choice`, `Quot.sound`. `SchnorrUF_CMA.successProbability_le_of_dl_hard` is now replaced in place:
it takes `DLPHardBoundAt` and concludes `1/N + ε`; the per-key helpers moved to
`ProbabilityBoundedDLHardness.lean`, and `SchnorrHardnessMigration` is a thin
alias. `ufcma_security_of_dl_hard` and `ed25519_ufcma_security` are now replaced in
place with per-key/per-prefix `DLPHardBoundAt` and `1/N + epsilon` conclusions.
`success_card_le_of_dl_hard` is now also migrated (moved to
`ProbabilityBoundedDLHardness` under its original name, taking
`DLPHardBoundAt` with `ε < 1`). No in-code consumer of `SchnorrDLHard` remains.

**Complexity.** Major: new model plus four theorem rewrites. Do not fake it by
changing `def` to `axiom`.

## 5. #470 — pqcUnforgeable adversary model

**Verified state.** `Common.lean:52-64` gives the adversary a free `queries`
list and ignores the oracle; `pqcUnforgeable_forces_reject_all` (#476) proves
only reject-all verifiers satisfy it.

**Fix design.** Replace the record with an oracle-interaction game:
- stateful oracle whose query list is generated by the game, not chosen freely;
- completeness condition `verify m (oracle.sign m) = true`;
- unforgeability as a probability bound over adversary randomness and a fresh
  message absent from the *generated* trace;
- update `Theorem7`/`Theorem8` consumers and the traceability matrix.

**Consumer migration (done).** `proofs/LeanFormalization/UFCMAMigrationSecurity.lean`
restates the Theorem7/8 consumers against `UFCMA s ε`: honest acceptance uses
completeness from the hypothesis, `ε < 1` is shown load-bearing, reject-all is
excluded, and the unwitnessed-acceptance/post-epoch/hijack conclusions are
preserved. `Ed25519BridgeC.lean` also bridges Nat-keyed `Ed25519Sig`/messages to bit-tape
`UFCMA.Msg`/`Sig` with injective decoders and proves a migrated
`Ed25519_uf_cma` from `UFCMA s ε`, plus reject-all exclusion. The legacy
`Common.pqcUnforgeable` consumers in the original files are still present and
are superseded by `Ed25519UFCMAMigration.lean` (explicit `UFCMA s ε` and
faithfulness hypotheses), though they remain in their original files.

**Progress.** `proofs/LeanFormalization/UFCMAGame.lean` implements the new
game: the query trace is generated by the oracle (`generatedTrace`), completeness
is explicit (`SigScheme.Complete`), and `UFCMA s ε` bounds the exact rational
probability over adversary tapes. `honest_sig_accepted`,
`honest_sig_not_forgery`, `reject_all_not_ufcma`, and a non-vacuity witness
`complete_implies_ufcma_one` are machine-checked. The bit-tape consumers are in
`UFCMAMigrationSecurity.lean`, and the generic bridge from the abstract
`PQCSig`/`SignOracle` is in `PQCOracleMigration.lean`
(`blocks_unwitnessed_acceptance`, `..._post_epoch_accept`,
`..._hijack_safety`), with the encoded-window hypotheses. The legacy
`Common.pqcUnforgeable` consumers in the original files remain as superseded
compatibility definitions; the migrated consumers are the new module. The
remaining follow-up is to remove/replace the legacy theorem statements in the
original files, not to add the model.

**Complexity.** Major: new game model plus consumer updates.

## 6. #469 — Ed25519 group laws

**Verified state.** #474 restricted `injective` to `[0, L)` and reduced exponents
mod `L` in `verificationEquation_iff_ModEq`. `addMul`/`mulMul`/`congMul` still
quantify all Nat; associativity/completeness of `affineAdd` is unproved.

**Fix design.** Two independent tracks:
1. Consistency: restrict all four fields to canonical exponents and reduce
   intermediate sums/products mod `L`, then prove the fold-level results from
   `Ed25519ScalarMulStructure.lean` discharge them on that domain.
2. Substance: prove twisted-Edwards completeness (denominators `1 ± d·x1·x2·y1·y2`
   nonzero on-curve) and inherit associativity through the Montgomery/Weierstrass
   bridge in `EdwardsWeierstrassBridge.lean` / `MontgomeryEdwardsAdditionCompat.lean`.

**Progress (track 1).** `proofs/LeanFormalization/CanonicalGroupLaws.lean`
defines all four laws on canonical exponents with sums/products reduced mod L,
and proves them for the finite model `ZMod 7`, establishing non-emptiness.
Machine-checked fixed-width counterexamples show why the unrestricted laws are
false. `CanonicalGroupLawMigration.lean` restates the verification-equation
transfer, the Ed25519↔Schnorr acceptance equivalence and the two-equation
nonce-reuse bridge against that bundle (with explicit canonical-range and
group-structure hypotheses). `Ed25519CanonicalCapstone.lean` extends this to the
rest of the chain (acceptance at, forgery equivalence, success-probability
equality, UF-CMA capstone, fork recovery, and a Refinement/DLP variant), all
citing the canonical bundle and bounded hardness. `CanonicalCapstoneInPlace.lean`
now restates the six legacy capstone theorems against the canonical bundle with
explicit bridge hypotheses; `Ed25519UFCMAMigration.lean` does the same for
`Ed25519_uf_cma` using oracle-trace `UFCMA`. Both are imported by
`LeanFormalization.lean`. The legacy chains remain in their original files for
traceability.

**Progress (track 2, Edwards completeness/associativity).** RESOLVED in
`proofs/LeanFormalization/AffinePointGroupLaws.lean`: the concrete `affineAdd`
is proved associative on the on-curve domain (`y ≠ 1`, `x ≠ 0`) by transporting
the field-level `edAddField_associative_of_complete` (from
`MontgomeryEdwardsAdditionCompat.lean`) through the `ZMod (2^255 - 19)` Nat-mod-p
bridge. The three concrete group laws for `affineAdd` (associativity on-curve,
commutativity on reduced reps, identity for consistent points) and the
four canonical-exponent laws (`mulMul`, `congMul`, `injective`, `addMul`) are
packaged into `CanonicalGroupLaws` via
`canonicalGroupLaws_of_AffinePointGroupLaws`. Non-vacuity and
standing-assumption controls are machine-checked; `edAddField_snd_eq_one_zmod11`
documents why the intermediate `1−y≠0` conditions cannot be discharged from
input admissibility alone. `AffinePointGroupLaws.lean` imports prove the full
concrete path from the Noetherian Edwards law up to the canonical-exponent
bundle, closing track 2 of issue #469.

**Complexity.** Track 1 moderate; track 2 is closed with `AffinePointGroupLaws.lean` — all gates (lake build, claim lint, count gate, placeholder gate) pass.

---

## Non-goals

- No change to Go runtime behavior is planned; the runtime findings were fixed
  in #467 and remain green.
- No claim that F1/F3/F5 are resolved by a docstring or a negative control.
  Those controls exist so the remaining gap is machine-visible, not hidden.
