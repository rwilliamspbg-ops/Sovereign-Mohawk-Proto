# Claim-hygiene method: lint, transitions, and coverage gates

This is the reusable workflow this repository uses to keep what it *says*
aligned with what it actually *proved*. It exists because a claim's headline
can drift far from its matrix row: a vacuous existential was once written as a
theorem, a Gaussian RDP bound was described as an axiom when it was only an
existence witness, and a structural trace replay has to be prevented from being
read as a proof of a probabilistic tail bound. The three cases are detailed in
§3. Every factual claim below points to a gate script or to an evidence file.

## 1. Source of truth and why lint is not enough

The source of truth is [`proofs/FORMAL_TRACEABILITY_MATRIX.md`](../proofs/FORMAL_TRACEABILITY_MATRIX.md)
(one `Status` cell per row, plus a Notes column where caveats live). Reviewer
prose in [`docs/FORMAL_CLAIM_BOUNDARY.md`](FORMAL_CLAIM_BOUNDARY.md) is
generated from the matrix, so editing a row's Claim text changes downstream
wording too; word adjectives deliberately (matrix-editing guidance is recorded
in the `sovereign-mohawk-proto` skill and pinned by
[`scripts/ci/generate_formal_claim_boundary.py`](../scripts/ci/generate_formal_claim_boundary.py)
with `--check`).

The linter [`scripts/ci/lint_formal_proof_claims.py`](../scripts/ci/lint_formal_proof_claims.py)
rejects vacuous Lean shapes (`theorem … : True`, `Prop` definitions that reduce
to `True`, direct self-equalities), banned certification phrases in proof docs,
and non-allowlisted statuses or missing `blocking_gaps` in
[`proofs/theorem_claims.json`](../proofs/theorem_claims.json). **Its status
check is an allowlist, not a comparison against the tree**: a superseded label
can still pass it. That is precisely why the transition log in §2 exists.

## 2. The workflow

1. **Change the matrix row first.** Put the honest Status and the full caveat
   in the row's Notes cell. Do not edit a README, the paper, or the CITATION
   file to "improve" a claim without the row changing too.
2. **Lint locally before review.** Run the relevant gates from the repository
   root: `python3 scripts/ci/lint_formal_proof_claims.py`,
   `python3 scripts/ci/check_no_unsafe_placeholders.py`,
   `bash scripts/ci/validate_formal_traceability.sh`,
   `python3 scripts/ci/check_claim_counts.py`,
   `python3 scripts/ci/check_markdown_links.py`, and
   `python3 scripts/ci/check_claim_transitions.py`, and
   `python3 scripts/ci/check_claim_transition_log.py`,
   `python3 scripts/ci/check_refinement_coverage.py --base-ref origin/main --fail-on-unmapped`,
   and `python3 scripts/ci/check_claim_scope_citations.py`. The sources are
   [`lint_formal_proof_claims.py`](../scripts/ci/lint_formal_proof_claims.py),
   [`check_no_unsafe_placeholders.py`](../scripts/ci/check_no_unsafe_placeholders.py),
   [`validate_formal_traceability.sh`](../scripts/ci/validate_formal_traceability.sh),
   [`check_claim_counts.py`](../scripts/ci/check_claim_counts.py),
   [`check_markdown_links.py`](../scripts/ci/check_markdown_links.py),
   [`check_claim_transitions.py`](../scripts/ci/check_claim_transitions.py) and
   [`check_claim_transition_log.py`](../scripts/ci/check_claim_transition_log.py),
   [`check_refinement_coverage.py`](../scripts/ci/check_refinement_coverage.py) and
   [`check_claim_scope_citations.py`](../scripts/ci/check_claim_scope_citations.py).
   `check_claim_counts.py` recomputes the `matrix-rows` and
   `standing-assumptions` markers from the matrix and re-checks the assumption
   name sets; hand-written counts are not trusted.
   `python3 scripts/ci/check_claim_boundary_enforcement.py` checks the frozen
   Claim Boundary v1 (51 rows) against the live matrix and the generated
   boundary, the theorem-claim/count/citation gates, the toolchain-trust
   inventory, the matrix amendments, and the cited ZK/float artifacts; the
   live matrix may be ahead of v1 (currently 62 rows) without amending v1.
   `python3 tests/scripts/ci/test_check_claim_boundary_enforcement.py` pins
   that gate's 14 regression cases, including the frozen-v1/altered-v1
   negative. The gate is a composition guard, not a Lean/Go proof.
3. **A Status change requires a NEW dated entry** in
   [`proofs/CLAIM_TRANSITIONS.md`](../proofs/CLAIM_TRANSITIONS.md). Format:
   `### YYYY-MM-DD -- Row <id> (<name>): <description>`, then `` `<old>` -> `<new>` ``,
   a rationale, and `- **PR:** #<n>`. Entries append at the end. Requiring the
   entry to be *new* (not merely present) stops one generic entry from being
   reused to wave through later changes — this is enforced by
   [`scripts/ci/check_claim_transitions.py`](../scripts/ci/check_claim_transitions.py),
   part of the required `full-validation-fast` gate. The parser rejoins wrapped
   markdown rows so a long Notes cell cannot hide a Status change.

   The PR-link requirement is enforced for entries dated on/after
   2026-12-02; older entries predate the convention and are reported
   as warnings by `check_claim_transition_log.py`.
4. **Sync every inventory in the same commit:** the matrix Notes,
   [`proofs/theorem_claims.json`](../proofs/theorem_claims.json),
   [`proofs/FORMAL_VERIFICATION_GUIDE.md`](../proofs/FORMAL_VERIFICATION_GUIDE.md),
   the `README.md` prose and markers, the
   [`docs/EXTERNAL_AUDIT_SCOPE.md`](EXTERNAL_AUDIT_SCOPE.md) prose and markers,
   and the hard-coded counts in
   [`tests/scripts/ci/test_claim_transitions.py`](../tests/scripts/ci/test_claim_transitions.py).
   Regenerate `docs/FORMAL_CLAIM_BOUNDARY.md` with the generator rather than
   hand-editing it; run the v1 enforcement gate after regenerating it.
5. **Cite or mark.** If a reference or a number is not in the tree, write
   `TODO(citation)` rather than inventing it. Scope stale-claim greps to
   reviewer-facing files; historical `CHANGELOG.md` entries, `docs/archive/**`
   and `results/**` snapshots are period records, not live claims.

## 3. Three concrete cases the workflow caught

### Case 1 — Gaussian RDP bound described as an axiom, then the gate was found blind

[`proofs/CLAIM_TRANSITIONS.md`](../proofs/CLAIM_TRANSITIONS.md), entry
`2026-11-20 -- Row 2`, PR #363: the status and the theorem docstring described
`gaussianRDPBound` as an axiom / as the mechanism "satisfying
(alpha, alpha/(2σ²))-RDP", when the theorem only exhibited a nonnegative
`eps` witness. It was demoted to `surrogate_verified_gaussian_witness` so a
standing gap was no longer reported as a settled fact. The next entry,
`2026-11-21 -- Row 2`, PR #375, records the actual derivation
(`gaussian_rdp_derived`) and — more importantly — records that **this transition had been
invisible to the gate**: row 2 had been wrapped across physical lines since
#366, and `check_claim_transitions.py` parsed physical lines, so Status changes
on rows 2–34 required no log entry. The parser was fixed to rejoin logical rows
and the behaviour pinned in
[`tests/scripts/ci/test_claim_transitions.py`](../tests/scripts/ci/test_claim_transitions.py).
*Lesson:* a lint gate that silently stops at the first wrapped row is worse
than no gate; pin the parser against the real matrix.

`TODO(citation)`: full bibliographic entry for the RDP composition result that
the repo's transition log refers to as "Mironov 2017, Prop. 1" (entry
`2026-08-04 -- Row 2` in `proofs/CLAIM_TRANSITIONS.md`).

### Case 2 — Chernoff tail bound at risk of being conflated with structural replay

[`proofs/CLAIM_TRANSITIONS.md`](../proofs/CLAIM_TRANSITIONS.md), entries
`2026-08-07 -- Row 1` (PRs #158/#160 and #159): a trace validator was added
that replays a real multi-tier Multi-Krum execution. Its status text was
deliberately appended as
`hierarchical_bookkeeping_and_selection_replay_validated_via_trace (structural only; does not confirm the Chernoff tail bound, see Notes)`
— not as closure of the probabilistic result — and a second entry added an
empirical sanity check labelled an "empirical regression tripwire at
CI-feasible scale, NOT machine-checked verification of the deployment-scale
bound". The log records that #159 landed on a stacked branch and never reached
`main`, so #160 re-targeted the same commit directly. *Lesson:* log the exact
*tier of guarantee* (machine-checked, structural, empirical tripwire), not just
"validated"; otherwise a structural check gets cited as a probability theorem.
The underlying disproof and repair are matrix rows 1 and 17 in
[`proofs/FORMAL_TRACEABILITY_MATRIX.md`](../proofs/FORMAL_TRACEABILITY_MATRIX.md),
walked through in [`docs/NEGATIVE_RESULT_HIERARCHICAL_KRUM.md`](NEGATIVE_RESULT_HIERARCHICAL_KRUM.md).

### Case 3 — eight global Float axioms in the MultiKrum refinement

[`proofs/CLAIM_TRANSITIONS.md`](../proofs/CLAIM_TRANSITIONS.md), entry
`2026-08-07 -- Row 12`, PR #162 (with the entry's inline PR #316 update):
while closing the `m=1`-only gap, the work surfaced that Lean's `Float` carries
no order axioms at all and Mathlib defines no order instance for it. Eight
global `axiom` declarations were first introduced for IEEE-754 comparisons;
PR #316 removed them in favour of a `FloatOrderLaws` structure passed as an
explicit hypothesis, restoring the axiom-free proof tree (no `native_decide`/`Lean.ofReduceBool` trust in it). The non-NaN
restriction is load-bearing — an unconditional reflexivity law would be
observably false because `NaN <= NaN` evaluates to `false`. See the row 12
Notes in [`proofs/FORMAL_TRACEABILITY_MATRIX.md`](../proofs/FORMAL_TRACEABILITY_MATRIX.md)
and the assumption list in the root [`README.md`](../README.md). *Lesson:* a
new assumption must be scoped to its use site and recorded as a hypothesis;
the placeholder scan in
[`scripts/ci/check_no_unsafe_placeholders.py`](../scripts/ci/check_no_unsafe_placeholders.py)
plus the transition log are what keep that boundary visible.

## 4. Reviewer checklist (copy into a PR)

- [ ] Matrix row changed first; Notes column carries the caveat.
- [ ] `lint_formal_proof_claims.py`, placeholder scan, traceability validator,
      claim-count, link and transition gates run locally and pass.
- [ ] Status change has a new dated entry in `proofs/CLAIM_TRANSITIONS.md`.
- [ ] `theorem_claims.json`, `FORMAL_VERIFICATION_GUIDE.md`, README and scope
      doc updated in the same commit; generated boundary doc regenerated.
- [ ] Every transition entry cites a numeric PR; no `#TBD`/`#TODO`
      placeholders.
- [ ] Refinement coverage gate passes: every touched internal implementation is
      classified, covered evidence is present, and no internal Go file is
      unmapped.
- [ ] Any deployment-scale committee citation carries an explicit scope caveat
      (i.i.d./idealized model, not a runtime/deployment guarantee).
- [ ] No invented number or citation; every external reference is `TODO(citation)`.
- [ ] Negative-result docs linked from README and the docs index.
