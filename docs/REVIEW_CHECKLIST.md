# External Review Checklist — Sovereign-Mohawk-Proto Formal Verification (Stream D)

**Commit:** `4fe2ca2fd1d37cd10d8ed2f4564c163017571c4c` (#595)
**Prepared:** 2026-12-17
**Companion document:** `docs/REVIEW_BRIEF.md`
**Claim-surface impact:** none. This checklist is a review instrument; it does not change any claim, status, matrix row, manifest, generated boundary, or gate.

> **Not a certification.** Completing this checklist does not certify the project, approve a release, or confirm that any claim is true in deployment. It records what a reviewer checked, what they did not check, and what they found. A checked box means "I performed this check and the result is recorded below" — not "the claim is correct."

---

## 0. How to use this checklist

1. Read `docs/REVIEW_BRIEF.md` §3–§5 first (claim boundary, how to read the 62-row matrix, known residuals).
2. Run `bash scripts/review_repro.sh` (or `--skip-build` for a fast smoke) and copy the step table into §7. The script exits 4 if the tracked tree is dirty (commit/stash first); pre-existing untracked files are allowed.
3. Do the negative-control mutants in a **scratch clone or throwaway worktree**. Never edit the matrix, manifest, taxonomy, boundary, transitions log, or generated files in the working tree to make a gate pass.
4. Fill the findings log (§8) for every result, including passes with the exact command and output tail.
5. Complete the attestation (§9) and state explicitly what was not verified.

Scope reminders: runtime/Go behaviour beyond cited correspondence symbols, cryptographic soundness reductions, ZK knowledge soundness, and deployment claims are out of scope. The seven external `CausalMohawkBridge` symbols on row 20 are non-gating.

---

## 1. Scope and routing

- [ ] I read `docs/REVIEW_BRIEF.md` and this checklist, and I know this is a diligence review, not a certification.
- [ ] I confirmed the working tree HEAD is `4fe2ca2fd1d37cd10d8ed2f4564c163017571c4c` (or recorded any difference and why it matters):
  ```bash
  git rev-parse HEAD
  git status --porcelain
  ```
- [ ] I listed the rows I intend to verify and why (at minimum rows 14, 28, 30, 37, 40, 43, 45, 47, 48, plus one proved and one tested row).
- [ ] I identified what is out of scope for my review and will not assert it: runtime behaviour, cryptographic reductions, ZK knowledge soundness, deployment/performance claims, CI/network work.
- [ ] I will use a scratch clone/worktree for any mutation testing and will not leave modified files in the review tree.

Notes / row list:

```
(rows reviewed, in/out, reason)
```

---

## 2. Claim-boundary accuracy

- [ ] I confirmed `docs/FORMAL_CLAIM_BOUNDARY.md` is generated and current:
  ```bash
  python3 scripts/ci/generate_formal_claim_boundary.py --check
  # expected: "formal claim boundary check passed"; rc=0
  ```
- [ ] I confirmed the boundary is generated from the 62-row matrix and `proofs/theorem_claims.json` (7 records), and that I did not hand-edit it.
- [ ] I checked the taxonomy in `proofs/status_taxonomy.json`: 20 ids, tiers 1–5, and that the ids I use exist.
- [ ] I reproduced the derived counts independently (or ran the generator's classifier) and recorded them: **51 proved / 39 assumed / 10 only-tested**, union 62, proved∩assumed 32, assumed∩tested 6, proved∩tested ∅, row 48 assumed-only.
  ```bash
  # reference check (read-only; prints counts, writes nothing)
  python3 - <<'PY'
  import importlib.util, pathlib
  spec = importlib.util.spec_from_file_location(
      "g", "scripts/ci/generate_formal_claim_boundary.py")
  g = importlib.util.module_from_spec(spec); spec.loader.exec_module(g)
  rows, _ = g.parse_main_table(pathlib.Path("proofs/FORMAL_TRACEABILITY_MATRIX.md").read_text(encoding="utf-8"))
  b = g.classify(rows)
  print(len(b["proved"]), len(b["assumed"]), len(b["only_tested"]))
  PY
  ```
- [ ] I checked that the buckets are not a score: I did not sum, average, or rank rows, and I did not present 51/62 as a pass rate.
- [ ] I checked the overlap explanation: 51 + 10 = 61 disjoint proved/tested rows; 39 rows carry assumption tags (32 also proved, 6 also tested, 1 assumed-only); 100 labels across 62 rows.
- [ ] I checked row 48: Status `arithmetic_bias_bounds_proved; ...` is not in the generator's proved-marker alternation, so it is counted only under "assumed". I recorded whether I consider that the right classification.
- [ ] I checked row 16's Notes cell for unescaped `|` characters and read the row by row number rather than by naive column split.
- [ ] I checked the residual rows in §5 of the brief against their Lean files:
  - [ ] Row 14 — `fixed_vacuous_stub; formula_level_correspondence_only` (`Refinement/Transport.lean`)
  - [ ] Row 28 — `refinement_rebuilt_from_vacuous_stub; the byte-level decode is NOT refined` (`Refinement/DLP.lean`)
  - [ ] Row 30 — `model_verified ... expectation bridge still open; NOT measure-theoretic machinery` (`Theorem6MeasureTheoreticConvergence.lean`)
  - [ ] Row 37 — `fully_formalized for **diagonal** Σ ...; the general correlated case is NOT covered` (`RenyiDivergenceMultivariate.lean`)
  - [ ] Row 40 — `group_law_partially_formalized ... associativity and the four consumed scalar-multiplication laws NOT proved` (`Ed25519CurveGroupLaw.lean`)
  - [ ] Row 43 — `measure_theoretic_verified ... **not** a statement about the deployed binary` (`MultiKrumConvergenceBias.lean`)
  - [ ] Row 45 — `group_law_partially_formalized ... generic fold laws remain conditional` (`Ed25519ScalarMulStructure.lean`)
  - [ ] Row 47 — `group_law_partially_formalized ... concrete affineAdd associativity proved conditionally` (`EdwardsWeierstrassBridge.lean`)
- [ ] I checked the row 43 correction: the Notes now cite #552/`StochasticLayer.lean` and close the limsup/`σ² > 0` wording, the Status cell is unchanged, and no `CLAIM_TRANSITIONS.md` entry was added (the gate is Status-only). If the stale sentence is still present, that is a finding.
- [ ] I verified that `stoch_neighbourhood_limsup` is stated with its hypotheses (a.s. convergence of the noise martingale, pathwise descent recursion, `c`, `μsc`, `t₀` positivity, `c * (μsc / 2) ≤ t₀`, `0 ≤ σ²`) and that its conclusion is `∀ᵐ ω, limsup_t V_t ω ≤ 4 * β ^ 2 / μsc ^ 2`, not an unconditional deployed-binary claim.
- [ ] I checked the #536 radius correction: the machine-checked fixed point is `4β²/μsc²` (`biasFloor_cancels`, `radius_is_four_not_two`), not the roadmap's `2β²/μsc²`.
- [ ] I checked the #592 classification-only changes: rows 30/34/45 Status prefixes, three `CLAIM_TRANSITIONS.md` entries, no claim or note change.
- [ ] I confirmed I did not modify `docs/FORMAL_CLAIM_BOUNDARY.md` or `proofs/status_manifest.json` (both read-only for this review).

Discrepancies found (row, expected, observed, evidence):

```
```

---

## 3. Axiom / sorry gates

- [ ] I ran the placeholder/axiom scan:
  ```bash
  python3 scripts/ci/check_no_unsafe_placeholders.py
  # expected: "info: sorry placeholders detected: 0" + "Placeholder scan passed ... (0 allowlisted)"; rc=0
  ```
- [ ] I confirmed the allowlist is empty and that the two documented assumptions (`FloatOrderLaws` in `Refinement/MultiKrum.lean`, `Fact (Nat.Prime dlL)` in `DiscreteLogReduction.lean`) are explicit hypotheses, not axioms.
- [ ] I checked `#print axioms` on a sample of key declarations (e.g. row 1's guard theorems, row 17's corrected composition, row 34's `gaussianRDP_integral`, row 37's diagonal theorem, row 43's `stoch_neighbourhood_limsup`) and recorded that only `propext`, `Classical.choice`, `Quot.sound` appear. If a declaration shows `sorryAx` or an unexpected axiom, that is a finding.
- [ ] I checked that no `sorry`/`admit` was introduced by the #552 stochastic layer or by #536/#539/#538 (the scan covers the tree, but I confirmed the specific files):
  - `proofs/LeanFormalization/StochasticLayer.lean`
  - `proofs/LeanFormalization/BiasedConvergenceRadius.lean`
  - `proofs/LeanFormalization/MultiKrumConvergenceBias.lean`
  - `proofs/LeanFormalization/Theorem6MeasureTheoreticConvergence.lean`
  - `proofs/LeanFormalization/RenyiDivergenceMultivariate.lean`
  - `proofs/LeanFormalization/Ed25519CurveGroupLaw.lean`
  - `proofs/LeanFormalization/Ed25519ScalarMulStructure.lean`
  - `proofs/LeanFormalization/EdwardsWeierstrassBridge.lean`
- [ ] I reviewed the #592 gate set and its scope:
  - [ ] `check_compile_coverage.py`: every `.lean` under the covered roots is reachable from an entry module or listed in `proofs/quarantined/manifest.json` with a non-empty reason and kind. At #592: 93 files, 92 reachable, 4 quarantined, 1 runner.
  - [ ] `check_status_trust.py`: 62-row manifest checked against the taxonomy and matrix Status cells; strict mode requires probe-required symbols to resolve with foundation-only axioms. At #592: 27/27 probe-required rows OK (26/26 after row 33 was demoted to bridge_partial).
  - [ ] `check_doc_provenance.py`: audited document carries a full 40-hex `Tree audited:` sha that exists and is an ancestor of HEAD, with a `Committed:` marker; the 2026-04-19 completion report carries a `SUPERSEDED` banner; an older audited commit is accepted only when the document declares itself historical (otherwise the gate fails), and `--require-head` is strict.
  - [ ] `check_native_decide_trust.py`: `native_decide` trust policy unchanged, with `--json` emitter.
  - [ ] I recorded that these were **not run** by the read-only script because they need the regenerated `results/proofs/axiom_probe.json` (or full history for provenance) and/or a clean tree; they belong to `make audit-ready-check`/CI.
- [ ] I checked `proofs/quarantined/manifest.json` (4 quarantined drafts with reasons plus 1 runner with `ci_command`) and confirmed I did not edit it.
- [ ] I ran the wider gates only if I had a clean tree and a regenerated probe, and I recorded which ones I ran:
  ```
  (gate, command, rc, output tail)
  ```

---

## 4. Theorem / runtime consistency

- [ ] I ran the traceability validator and recorded its numbers:
  ```bash
  bash scripts/ci/validate_formal_traceability.sh
  # expected: 50 Lean modules imported and present; 659 theorem symbols validated; 75 runtime test references validated; rc=0
  ```
- [ ] For each row I sampled, I confirmed the Lean module is imported by `proofs/LeanFormalization.lean` and each cited theorem symbol exists in one of the row's module files.
- [ ] For each row I sampled, I confirmed each cited runtime test symbol exists in the cited Go/Py file (the validator checks this statically; I did not execute the tests).
- [ ] I ran the Lean/Go refinement alignment check:
  ```bash
  python3 scripts/check_refinement.py --lean proofs/Specification/System.lean --go internal/
  # expected: "refinement check passed"; rc=0
  ```
- [ ] I checked row 12 specifically: the Lean spec matches `MultiKrumSelect`/`MultiKrumAggregate` under `k = neighbors = n - f - 2`, with the `n > 2f+2` envelope closed; the correspondence is empirical (six pinned vectors incl. `m=2`, `m=3`), and the Lean proof rests on the explicit `FloatOrderLaws` hypothesis for non-NaN values.
- [ ] I checked row 19/42: the selection/split-Byzantine results are `fully_formalized` under stated models, not unconditional; the clustering/separation model is an assumption.
- [ ] I checked row 21/22/49: Groth16 AGM knowledge soundness is an explicit, load-bearing assumption; row 22 is a structural refinement, not a deployed-binary proof.
- [ ] I checked row 26/33: `Ed25519GroupLaws` is assumed, not derived; the capstone composition depends on it.
- [ ] I checked row 30: the one-step descent bound is derived from smoothness/convexity (#539) and the arithmetic rate is recovered, but the expectation bridge to a measure-theoretic model is open.
- [ ] I checked row 37: the multivariate theorem is diagonal/independent-coordinates only; the general correlated case is not covered by that row.
- [ ] I checked row 43: the radius is quantified at `4β²/μsc²`; the limsup assembly is conditional on its hypotheses; the Notes correction is present and the Status cell is unchanged; the row is not a deployed-binary claim.
- [ ] I checked row 45/47: base cases/invariants and field-level compatibility are proved; associativity and the four consumed scalar-multiplication laws remain conditional/not proved, with row 47 supplying associativity only under `AffineAssocConditions`.
- [ ] I confirmed the runtime test evidence column is evidence of tests existing/passing at some point, not a claim that this review executed them.

Symbol-level discrepancies found:

```
```

---

## 5. Negative controls (scratch clone / throwaway worktree only)

For each mutant: record the mutant, the expected failure, the observed failure, and whether the gate named the right thing. A gate that fails for the wrong reason is a finding. Do not leave mutants in the review tree.

- [ ] **Placeholder:** add `sorry` (or an unlisted `axiom`) to a scratch Lean file; run `python3 scripts/ci/check_no_unsafe_placeholders.py`; expect failure naming the file/declaration.
  - Mutant: ____ / Expected: ____ / Observed: ____ / Right target? ____
- [ ] **Traceability — theorem:** rename a cited theorem symbol in a scratch matrix copy (or scratch clone); run `bash scripts/ci/validate_formal_traceability.sh`; expect failure naming the missing symbol.
  - Mutant: ____ / Expected: ____ / Observed: ____ / Right target? ____
- [ ] **Traceability — runtime test:** rename a cited Go/Py test function; expect failure naming the missing test symbol.
  - Mutant: ____ / Expected: ____ / Observed: ____ / Right target? ____
- [ ] **Traceability — import:** remove a Lean module import from `proofs/LeanFormalization.lean` in the scratch clone; expect failure naming the missing module.
  - Mutant: ____ / Expected: ____ / Observed: ____ / Right target? ____
- [ ] **Claim transition:** change a matrix Status cell without adding a `CLAIM_TRANSITIONS.md` entry; run `python3 scripts/ci/check_claim_transitions.py --base-ref origin/main`; expect failure requiring a transition.
  - Mutant: ____ / Expected: ____ / Observed: ____ / Right target? ____
- [ ] **Claim transition — generic entry:** add only a generic/pre-seeded transition entry; expect rejection because the entry is not newly added for that row.
  - Mutant: ____ / Expected: ____ / Observed: ____ / Right target? ____
- [ ] **Compile coverage:** add an unimported `.lean` file under a covered root; run `python3 scripts/ci/check_compile_coverage.py`; expect it to be flagged unless listed in `proofs/quarantined/manifest.json` with a reason and kind.
  - Mutant: ____ / Expected: ____ / Observed: ____ / Right target? ____
- [ ] **Status/trust (with regenerated probe):** change a probe-required symbol to an extra axiom; run `python3 scripts/ci/check_status_trust.py --axiom-probe results/proofs/axiom_probe.json` in strict mode; expect failure. Confirm the allowlist remains empty.
  - Mutant: ____ / Expected: ____ / Observed: ____ / Right target? ____
- [ ] **Boundary currency:** edit `docs/FORMAL_CLAIM_BOUNDARY.md`; run `python3 scripts/ci/generate_formal_claim_boundary.py --check`; expect failure. Confirm regeneration reproduces the original content (no claim change).
  - Mutant: ____ / Expected: ____ / Observed: ____ / Right target? ____
- [ ] **Refinement alignment:** change a Lean/Go symbol pairing in the scratch clone; run `python3 scripts/check_refinement.py --lean proofs/Specification/System.lean --go internal/`; expect failure.
  - Mutant: ____ / Expected: ____ / Observed: ____ / Right target? ____
- [ ] **False-positive check (gate should pass):** on the clean tree at the reviewed SHA, re-run each gate above and expect `rc=0` with the expected success lines. Record any unexpected failure as a finding (it may be environmental, e.g. shallow clone or missing probe).
  - Gate / rc / output tail:

Gate results table:

```
| Gate | Mutant | Expected | Observed | Right target? | Notes |
```

---

## 6. Reproduction with exact commands

Run from the repository root. Record `rc`, the success line, and the last ~40 lines of output for each.

### 6.1 Fast smoke (no build)

```bash
python3 scripts/ci/lint_formal_proof_claims.py
python3 scripts/ci/check_no_unsafe_placeholders.py
python3 scripts/ci/check_claim_transitions.py --base-ref origin/main
python3 scripts/check_refinement.py --lean proofs/Specification/System.lean --go internal/
bash scripts/ci/validate_formal_traceability.sh
python3 scripts/ci/generate_formal_claim_boundary.py --check
```

Expected: each `rc=0` with the success lines listed in `docs/REVIEW_BRIEF.md` §6.2. `check_claim_transitions.py` prints "No claim Status transitions in this diff." when `origin/main` equals HEAD.

### 6.2 Full reproduction (includes build)

```bash
bash scripts/review_repro.sh
```

Expected: a step table with all steps `PASS`, then `REVIEW REPRO: PASS`. The script prints tool versions, HEAD, manifest/taxonomy counts, runs the static gates, then `cd proofs && lake build LeanFormalization`. It exits nonzero on the first failing step, printing the command, `rc`, and output tail. It verifies the working tree is unchanged on exit.

Fast variant:

```bash
bash scripts/review_repro.sh --skip-build
```

### 6.3 Isolated module builds

```bash
cd proofs
lake build LeanFormalization
lake build LeanFormalization.StochasticLayer
lake build LeanFormalization.MultiKrumConvergenceBias
lake build LeanFormalization.BiasedConvergenceRadius
lake build LeanFormalization.Theorem6StochasticConvergence
lake build LeanFormalization.RenyiDivergenceMeasure
lake build LeanFormalization.RenyiDivergenceCompose
lake build LeanFormalization.GaussianMechanism
lake build LeanFormalization.KrumSelectionAdversarial
lake build Refinement.MultiKrum
lake build Refinement.DLP
lake build Refinement.Transport
lake build Refinement.ZKCircuit
```

Expected: each `Build completed successfully` and `rc=0`. The umbrella build is authoritative; per-module builds rebuild dependencies as needed. At the reviewed SHA, the umbrella (8388 jobs) and the three smoke-tested modules (`LeanFormalization.StochasticLayer`, `Refinement.MultiKrum`, `LeanFormalization.RenyiDivergenceMeasure`) returned `rc=0`.

### 6.4 Steps that need a clean build, CI, or network — not part of the read-only reproduction

- [ ] I know these were not run and will not claim they passed:
  - [ ] Cold `lake build` with an empty `proofs/.lake` and package fetching (network).
  - [ ] GitHub Actions / CI jobs (`.github/workflows/verify-proofs.yml`, `verify-formal-proofs.yml`, `full-validation-pr-gate.yml`).
  - [ ] `make audit-ready-check` (regenerates `results/proofs/axiom_probe.json`; runs provenance, coverage, status/trust, consistency, counts gates; expects a clean tree).
  - [ ] `check_status_trust.py --axiom-probe results/proofs/axiom_probe.json` with a regenerated probe.
  - [ ] `check_doc_provenance.py` (needs audited commit `e6f6ce6eb0af893ea01ef33ec2cb21da08fd1c27` in a full clone).
  - [ ] `check_theorem_runtime_consistency.py`, `check_claim_transition_log.py`, `check_refinement_coverage.py`, `check_claim_scope_citations.py`, `check_claim_counts.py` (CI/Makefile gates).
  - [ ] Runtime Go tests, benchmarks, and live measurements.
  - [ ] `#print axioms` per theorem / a fresh axiom probe (the text scan is not an axiom probe).

### 6.5 Non-modification and idempotency checks

- [ ] I ran the script twice and confirmed the same step results and no working-tree changes:
  ```bash
  bash scripts/review_repro.sh --skip-build
  git status --porcelain
  bash scripts/review_repro.sh --skip-build
  git status --porcelain
  ```
- [ ] I confirmed the script does not run generation/regeneration commands that write repository files, and that its only writes are build artifacts under the gitignored `proofs/.lake` (or none with `--skip-build`).
- [ ] I confirmed the script exits nonzero and reports the first failing step if a gate fails (tested with a deliberate scratch-clone mutation, not in the review tree).

Script output record:

```
(paste step table / summary here)
```

---

## 7. Reproduction record

| Step | Command | rc | Success line / output tail | Notes |
| --- | --- | --- | --- | --- |
| Claim lint | `python3 scripts/ci/lint_formal_proof_claims.py` | | | |
| Placeholder scan | `python3 scripts/ci/check_no_unsafe_placeholders.py` | | | |
| Claim transitions | `python3 scripts/ci/check_claim_transitions.py --base-ref origin/main` | | | |
| Refinement alignment | `python3 scripts/check_refinement.py --lean proofs/Specification/System.lean --go internal/` | | | |
| Traceability | `bash scripts/ci/validate_formal_traceability.sh` | | | |
| Boundary currency | `python3 scripts/ci/generate_formal_claim_boundary.py --check` | | | |
| Lean umbrella build | `cd proofs && lake build LeanFormalization` | | | |
| Script (full) | `bash scripts/review_repro.sh` | | | |
| Script (skip-build) | `bash scripts/review_repro.sh --skip-build` | | | |

Toolchain at review time:

```
(lake/lean, go, git, python3, bash versions; HEAD sha)
```

---

## 8. Findings log

One row per finding. Include severity, row/claim, exact command, observed output, expected behaviour, and whether the gate named the right thing. Do not edit claims or generated files to resolve a finding; propose the change.

| ID | Severity | Row / claim / gate | Finding | Evidence (command, output) | Proposed action | Owner / status |
| --- | --- | --- | --- | --- | --- | --- |
| F1 | | | | | | |
| F2 | | | | | | |

Severity guide: blocker = a gate is unsound or a Status cell materially misstates the code; high = a documented residual is stale or a claim is broader than its proof; medium = ambiguity/parser/generator coverage issue; low = wording.

Known items to check (not pre-scored): row 43 note staleness vs #552; row 48 generator marker coverage; row 16 unescaped pipes; #536 radius correction; #592 classification-only changes.

---

## 9. Attestation

- [ ] I performed the checks above and recorded the commands and outputs.
- [ ] I did not modify the matrix, manifest, taxonomy, generated boundary, transitions log, or gate scripts to obtain a pass.
- [ ] I did not certify the project, approve a release, or confirm any over-claim.
- [ ] I state what was **not** verified: cold builds/network, CI, runtime tests, `make audit-ready-check`, regenerated-probe status/trust, provenance, consistency/counts gates, axiom probes per theorem, external `CausalMohawkBridge` symbols.
- [ ] Any finding is recorded in §8 with reproduction steps.

Reviewer name:

```
```

Date:

```
```

Scope reviewed (rows / modules):

```
```

Explicit statement:

```
This review is a diligence record. It is not a certification, audit opinion, or endorsement, and it does not establish that any claim is true in deployment.
```

---

## 10. Over-claim guardrails

- Do not write "proved", "verified", "sound", or "secure" about a system without naming the row, the Lean declarations, the hypotheses, and what is not claimed.
- Do not treat a green build, a passing gate, or the 41/50 count as evidence that a claim is true in deployment.
- Do not convert a partial row (14, 28, 30, 37, 40, 43, 45, 47, 48) into a stronger statement in a report, summary, or communication.
- Do not use the boundary's "Reviewer evidence index" as a live measurement; those artifacts are point-in-time captures.
- If you find an over-claim, report it and propose a status/note change with a `CLAIM_TRANSITIONS.md` entry; do not make the change yourself during review.