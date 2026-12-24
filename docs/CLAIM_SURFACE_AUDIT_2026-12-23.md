# CI / Statistical / Claim-Surface Audit — 2026-12-23

Repo: `C:/Users/rwill/Sovereign-Mohawk-Proto`
Branch: `feat/lean-gap1a-multivariate-stdGaussian`
HEAD: `0683d2905` (`fix(lean): close P1 Fin n factorization proof obligations`, 2026-12-22)
Scope: CI gates, numerical claims, public claim surfaces vs `docs/CLAIM_BOUNDARY_V1.md` + `proofs/FORMAL_TRACEABILITY_MATRIX.md`, untracked-junk impact, CI registration for new Lean modules.
Excluded by instruction: matrix row 48 and `docs/CLAIM_BOUNDARY_MEASURED_HIERARCHICAL_BFT.md` row 48 (another agent owns them; this document records evidence and proposed text only, and makes **no edits**). `docs/CLAIM_BOUNDARY_V1.md` is frozen and was not edited. No README/SECURITY/paper/badges/CHANGELOG/COMPLIANCE/EVIDENCE_INDEX edits were made.

**Bottom line.** On the initial snapshot all 15 requested CI gates passed (exit 0). The working tree changed during the audit (other agents landed new test files and an in-flight Lean module, `proofs/Refinement/MultiKrumAlgorithm.lean`); on that current tree **14 of 15 gates still pass, but `check_compile_coverage.py` FAILS (exit 1)** on that untracked, unmanifested module — an in-flight registration gap for its owner, not a defect in the audited claims. Numerically, the documented claims reproduce, with two precision/clarity caveats: (a) the `5/21` vs `144/625` result is a **point mass at k=3**, not a tail, and the i.i.d. model *overstates* the hypergeometric **tail** at the same parameters; (b) the `200/10^1000` and `400/10^1000` bounds are valid but ~4,456 orders of magnitude looser than the same Chernoff expression evaluates to (~10^-5454). One **HIGH** claim-surface contradiction exists outside row 48: `docs/research-gaps-status.md` says the hypergeometric Chernoff bound is closed, while matrix row 48 / CLAIM_BOUNDARY_MEASURED row 48 say it is not — and the Lean code (#711/#712) proves it. Row 48 itself is left to its owner. One **MEDIUM** axiom-count contradiction exists in `docs/security/SECURITY.md` ("16 axioms" vs 0 declared / 11 allowlisted). No pre-existing user junk broke any gate; the one current failure is a new untracked Lean file from another agent.

---

## 1. Gate matrix (real CLIs, actual exit codes)

All commands run from the repository root. "Tail" is the relevant stdout tail; full output was not truncated except where noted. Every gate below exited **0**.

| # | Gate | Exact command | Result | Tail / evidence |
|---|---|---|---|---|
| 1 | unsafe placeholders | `python3 scripts/ci/check_no_unsafe_placeholders.py` | **PASS** | `info: sorry placeholders detected: 0` / `Placeholder scan passed: no admit, no sorry, no un-allowlisted axiom (0 allowlisted).` |
| 2 | native_decide trust | `python3 scripts/ci/check_native_decide_trust.py` | **PASS** | `native_decide source scan: 15 real occurrence(s) in 6 file(s)` (all allowlisted); `axiom probe: 588/657 cited symbols resolved (89%); 7 unresolved; 0 un-allowlisted trust-carrying declaration(s)`; `Native-decide trust check passed ...` |
| 3 | theorem claims vs matrix | `python3 scripts/ci/check_theorem_claims.py` | **PASS** | `theorem claims reconciliation passed: 51 matrix rows, 51 manifest entries, 7 claim records; all statuses in status_taxonomy.json` |
| 4 | claim transitions | `python3 scripts/ci/check_claim_transitions.py` | **PASS** | `No claim Status transitions in this diff.` (diff vs `origin/main`) |
| 5 | formal proof claim lint | `python3 scripts/ci/lint_formal_proof_claims.py` | **PASS** | `formal proof claim lint passed` — 114 Lean files, 7 protected docs |
| 6 | refinement alignment (`scripts/check_refinement.py`) | `python3 scripts/check_refinement.py --lean proofs/Specification/System.lean --go internal/` | **PASS** | `refinement check passed` |
| 7 | refinement coverage audit | `python3 scripts/ci/check_refinement_coverage.py --audit` | **PASS** | `covered surfaces: 20`, `non-refinement infrastructure: 85`, `ACKNOWLEDGED OPEN GAPS: 31`; `no unmapped internal Go files; declared evidence present.` |
| 8 | refinement coverage CI mode | `python3 scripts/ci/check_refinement_coverage.py --fail-on-unmapped` | **PASS** | `refinement coverage check passed: 34 changed files, 20 covered surfaces, 85 non-refinement file(s), 31 file(s) in acknowledged open-gap areas` |
| 9 | compile coverage | `python3 scripts/ci/check_compile_coverage.py` | **PASS at snapshot (114 files); FAIL on current tree (115 files)** — see §4.1 | Snapshot: `reachable: 113`, `quarantined: 4`, `runners: 1`, `unreachable under roots: 1` (`Ed25519Test.lean`, a declared runner); `OK: all 114 files ... reachable ... or covered by ... manifest.json`. Current tree: `files under roots: 115`, `reachable: 113`, `unreachable under roots: 2`, `violations (1): [unimported_file] proofs/Refinement/MultiKrumAlgorithm.lean`, `FAILED: compile coverage violated (1 issue(s))`, **exit 1**. |
| 10 | correspondence vectors | `python3 scripts/ci/check_correspondence_vectors.py --check` | **PASS** | `correspondence vector check passed: 15 vectors match .../proofs/correspondence_vectors.json` |
| 11 | committee-election vectors | `python3 scripts/ci/check_committee_vectors.py --check` | **PASS** | `committee-election vector check passed: 9 cases match .../proofs/committee_election_vectors.txt` |
| 12 | markdown links | `python3 scripts/ci/check_markdown_links.py` | **PASS** | `Markdown link check passed for 239 files.` |
| 13 | claim scope citations | `python3 scripts/ci/check_claim_scope_citations.py` | **PASS** | `claim scope citation check passed: 281 public markdown files, 8 with deployment-scale citations, all caveated` |
| 14 | claim counts | `python3 scripts/ci/check_claim_counts.py` | **PASS** | `claim count check passed: 51 matrix rows; 5 standing assumptions` |
| 15 | axiom-free wording | `python3 scripts/ci/check_axiom_free_wording.py` | **PASS** | `axiom-free wording check passed: 113 file(s) scanned, 0 allowlisted (none).` |

Additional gate exercised (not in the requested list, but the CI path for #6): `python3 scripts/ci/generate_formal_claim_boundary.py --check` was **not** run; the workflow runs it, and it is a generator-drift check, not requested here.

### 1.1 Snapshot vs current tree (important for interpretation)

The audit began with a clean-ish snapshot: 114 Lean files under the roots, no `MultiKrumAlgorithm.lean`. While the gates and numerics were running, other agents landed changes:

- `internal/federation/rpc_handler.go` modified (6 insertions, 4 deletions);
- new untracked Go tests: `internal/federation/aggregation_edge_test.go`, `internal/hbft/committee_election_edges_test.go`, `internal/multikrum_boundary_gap_test.go`, `internal/multikrum_reference_test.go`;
- new untracked Lean: `proofs/Refinement/MultiKrumAlgorithm.lean` (14,843 B, `namespace Refinement.MultiKrumAlgorithm`, not imported by any root and not in `proofs/quarantined/manifest.json`; it also fails to compile standalone at `MultiKrumAlgorithm.lean:133:32`, `rewrite` did not find `min ?m.68 ?m.69` in `(n - f - 2).min (n - f) = n - f - 2`), `proofs/ScratchProbe.lean` … `ScratchProbe5.lean`, `proofs/scratch_probe/probe.lean` … `probe6.lean`, `proofs/_native_decide_probe.lean`.

Re-running on the current tree: `check_compile_coverage.py` now exits 1 with exactly one violation, `[unimported_file] proofs/Refinement/MultiKrumAlgorithm.lean` ("file is not reachable from any entry module and is not covered by the manifest"). The other gates re-run clean: `check_claim_counts` (51 rows/5 assumptions), `check_theorem_claims` (51/51/7), `check_no_unsafe_placeholders` (0), `check_axiom_free_wording` (114 files), `lint_formal_proof_claims` (115 Lean files), `check_refinement_coverage --fail-on-unmapped` (34 changed files, 20 covered, 85 non-refinement, 31 open-gap), `check_claim_transitions` (no transitions). Both vector checks were re-run on the current tree and pass: correspondence `15 vectors match` (exit 0) and committee `9 cases match` (exit 0); the new module is not imported by either oracle.

### Path/naming notes for the parent

- `scripts/ci/check_refinement.py` **does not exist**. The refinement-alignment script used by `.github/workflows/full-validation-pr-gate.yml:98` and `verify-formal-proofs.yml:99` is `scripts/check_refinement.py` (one level up), and it **requires** `--lean` and `--go` (bare invocation exits 2 with `the following arguments are required: --lean, --go`). The `scripts/ci/` equivalent for coverage is `check_refinement_coverage.py`. No gate was failed by this; the invocation in row 6 uses the real workflow arguments.
- `scripts/ci/check_committee_vectors.py` is **untracked** (`git status --short` shows `?? scripts/ci/check_committee_vectors.py`) and is referenced by **no** workflow. It passes locally, but CI cannot run it unless it is committed and wired. The workflow's committee guard is the Go differential test `TestCommitteeSelection_LeanDifferentialFuzz` (`full-validation-pr-gate.yml:141-143`), plus the oracle axiom audit (:147-158).
- `check_claim_transitions.py` diffs against `origin/main`; it reported no transitions, so it is weak evidence on an uncommitted branch (no Status change is expected on this branch).

### Build state: incremental, not clean

- There is no `.lake` at the repo root; the Lean project is `proofs/` (`proofs/lakefile.lean`, `proofs/lean-toolchain` → Lean 4.30.0-rc2, Mathlib `v4.30.0-rc2`).
- `proofs/.lake/build/lib/lean/` already contained 480 files under `LeanFormalization/` plus interface files, i.e. an **incremental** build cache.
- `check_correspondence_vectors.py --check` and `check_committee_vectors.py --check` each took ~460 s wall clock (they regenerate via `lake env lean --run` and compare); both passed, which exercises the Lean oracles but **not** a from-scratch compile.
- **No clean build was run.** `lake clean` followed by a full Mathlib rebuild was not attempted (prohibitive; Mathlib is pinned and cached in `.lake/packages`). Therefore "Lean compiles" here means "the incremental build/oracles passed", not "a clean checkout compiles from zero". A clean-build claim should be made only after `cd proofs && lake clean && lake build` is run in a fresh worktree.

---

## 2. Independent numerical verification

Method: exact `fractions.Fraction` arithmetic for the toy triple; 80-digit `mpmath` for large-N tails and log10 Chernoff bounds. Scratch scripts were written outside the repo (`$TMPDIR/numcheck3.py`, `numcheck4.py`, `sortition_check.py`); no repository files were added for numerics.

### 2.1 Toy hypergeometric vs i.i.d. point mass — `5/21` vs `144/625` (CONFIRMED, with a precision caveat)

At `N=10, K=4, c=5, k=3`:

- Hypergeometric point mass `P(X=3) = C(4,3)C(6,2)/C(10,5) = 60/252 = 5/21 = 0.238095238095238095...`
- i.i.d. Bernoulli `p=K/N=0.4`, `P(X=3) = C(5,3)·0.4³·0.6² = 10·0.064·0.36 = 144/625 = 0.2304`
- Exact rational equality checks: `5/21 == True`, `144/625 == True`; i.i.d. understates the point mass (`0.2304 < 0.238095...`, ratio 1.0334).

This is exactly `LeanFormalization/HypergeometricCommittee.lean:146-154` (`hypergeometric_iid_understates` proves `hypergeometricProb 10 4 5 3 > iidCommitteeProb 5 3 (2/5)`).

**Caveat (material for how the claim is read).** The theorem is about the **point mass at k=3**, not the tail `P(X≥3)`. At the same parameters the tail comparison reverses:

| k | hypergeometric `P(X≥k)` | i.i.d. `P(X≥k)` | i.i.d. understates? |
|---|---|---|---|
| 1 | 0.9761904761904762 | 0.92224 | yes |
| 2 | 0.7380952380952381 | 0.66304 | yes |
| 3 | 0.2619047619047619 | 0.31744 | **no (overstates)** |
| 4 | 0.02380952380952381 | 0.08704 | **no** |
| 5 | 0.0 | 0.01024 | **no** |

So "the i.i.d. substitution is optimistic" is true for the point mass at k=3 and false for the tail at k=3 (and for tails k=4,5). Any generalization of the row-48 wording from "point mass" to "tail" would be wrong. See Finding F9.

### 2.2 Hypergeometric tails at a non-degenerate triple (proposed labeling)

No documented non-degenerate `N>c` instantiation exists (see Finding F6). For a **hypothetical, explicitly labeled** triple `N=50,000, K=5,000, c=5, k=3` (c = production default committee size, `docs/COMMITTEE_SECURITY_ASSUMPTIONS.md:337`):

- hypergeometric tail `P(X≥3) = 0.008556112071`
- i.i.d. tail with `p=0.1` `= 0.008560000000`
- i.i.d. **overstates** by ≈0.046% (ratio 1.000455), i.e. the substitution is conservative here, not optimistic.

Other non-degenerate triples computed: `(50000,5000,20,10)` hyper `7.105273784e-6` vs i.i.d. `7.150904021e-6` (i.i.d. overstates); `(50000,5000,100,100)` hyper `4.07559887e-101` vs i.i.d. `1.0e-100` (i.i.d. overstates).

**Degenerate case (the parent's caution, confirmed).** At `N=50000, c=50000, K=5000, k=25000` the without-replacement draw is the whole population, so `X=K=5000` deterministically and `P(X≥25000)=0` — the hypergeometric is degenerate and carries no information about the i.i.d. tail (`1.465959183e-11095`). The `50,000/50,000` binomial parameterization used by rows 1/17 is therefore **not** a hypergeometric instantiation, and no document presents it as one. This is a documentation-labeling gap, not a false claim (see F6).

### 2.3 Deployment-scale Chernoff bound — `200/10^1000` and `400/10^1000` (VALID, but ~4,456 orders of magnitude loose)

Model (as in the Lean statements): `T=200` committees, `c=50,000` nodes, i.i.d. Byzantine rate `p=1/10`, base `z=2`, per-committee binomial tail threshold `k=25,000` (row 1) or `guardThreshold 50000 = 24999` (row 17). Chernoff bound `chernoffBoundZ = (1-p+pz)^c / z^k`.

High-precision log10 values:

| Quantity | log10 value |
|---|---|
| `chernoffBoundZ(50000, 25000, 0.1, 2)` | `-5456.11563369` |
| `chernoffBoundZ(50000, 24999, 0.1, 2)` | `-5455.81460369` |
| `200 × b(25000)` | `-5453.81460369` |
| `200 × b(24999)` | `-5453.51357370` |
| documented `200/10^1000` | `-997.698970004` |
| documented `400/10^1000` | `-997.397940009` |

Verdicts:

- `200 × b(25000) ≤ 200/10^1000` — **TRUE**, margin `4456.1156` orders of magnitude.
- `200 × b(24999) ≤ 400/10^1000` — **TRUE**, margin `4456.1156` orders of magnitude.

So both documented numbers are valid upper bounds and are exactly what `Theorem1BFT.lean:607-620` (`chernoff_hierarchical_bound_deployment_scale`, 200/10^1000) and `ProtocolSafety.lean:167-200` (`multikrum_guard_failure_deployment_scale`, 400/10^1000) prove. The Lean proof of the 400 figure is explicit that it is "twice the 200/10^1000 ... because the guard threshold 24999 is one below the majority-breaking 25000". The gap is not a numerical error; it is deliberate coarseness (the Lean chain reduces to `11^50 ≤ 2^74·5^49`, a much weaker statement than the actual Chernoff value). If any document implies tightness or presents `10^-1000` as "the" failure probability, that would be misleading; the documents as written say "at most", which is correct. Recommended clarification (F10), not a correction of a false claim.

Note also: these are **binomial/i.i.d.** bounds, not hypergeometric. With `c=N=50,000` the hypergeometric model is degenerate (§2.2), so the 10^1000 figures must not be cited as hypergeometric tail bounds.

### 2.4 Sortition tripwire — reproduced end-to-end (CONFIRMED)

Ran the real deterministic Go test (not just the doc):

```
cd /c/Users/rwill/Sovereign-Mohawk-Proto
go test ./internal/hbft/ -run 'TestSortitionVsChernoffTripwire' -count=1 -v
```

Result: `PASS`, `ok github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/hbft 17.240s`. Observed, exactly matching the docs:

- 20 candidates, target 5, 2000 epochs, seed `407715774446`, p=0.25, expected 500, tolerance ±100.
- counts: node-03 `476` (−24), node-14 `477` (−23), node-06 `521` (+21), node-11 `519` (+19); min 476, max 521, max deviation 24 (0.0120 frequency), margin 4.17×.
- total selections 10000; 250-epoch determinism prefix roots match; selection digest `447790c58b18c6b9117726f9ad86d539a2542f25836614cba8f4f3172f40cc98`.
- bounds printed: Chernoff per candidate `0.000158`, union `0.00316`; Hoeffding per candidate `9.08e-05`, union `0.00182`; false-failure target `< 0.01`.

Independent recomputation in Python (80-digit) of the same formulas:

- Go's `chernoffBinomialTwoSidedBound` (upper `exp(-μγ²/(2+γ))`, lower `exp(-μγ²/2)`, `μ=500`, `γ=0.2`): per candidate `0.00015808551027`; union ×20 `0.00316171020541` → matches Go's `1.5809e-4` / `3.1617e-3`.
- Hoeffding two-sided `2·exp(-2γ²μ²/n)`: per candidate `9.0799859525e-5`; union ×20 `0.0018159971905` → matches Go's `9.0800e-5` / `0.00182`.
- Exact binomial tails at the same deviation: `P(X≥600)=2.33497840736e-7`, `P(X≤400)=7.183777008e-8`, sum `3.05335610816e-7` — the bounds are loose but valid, as expected for a tripwire.

Conclusion: the tripwire numbers, the determinism digest, and the bounds are all verified by execution, not just by document grep. The tripwire remains an empirical regression test, not a proof or deployment evidence (as the documents state).

---

## 3. Claim-surface findings

Severity: HIGH = contradicts a frozen/owner-controlled boundary or a proven Lean fact in a public doc; MEDIUM = public numeric/wording inconsistency or overbreadth; LOW = stale planning text; INFO = traceability limitation, not a failure.

### F1 (HIGH) — Hypergeometric Chernoff bound is claimed "not formalized" in row 48 / CLAIM_BOUNDARY_MEASURED row 48, but is proved and reported as closed in `docs/research-gaps-status.md`

Row 48 is owned by another agent, so no edit is made here. Evidence:

- `proofs/FORMAL_TRACEABILITY_MATRIX.md:85` (row 48, Notes) says: "**Still not formalized:** a Chernoff/Hoeffding *bound* on the hypergeometric tail (the `biased_union_bound` of this row still consumes a supplied per-committee tail bound)" and "No Chernoff/Hoeffding bound on the hypergeometric tail is added; `tail` remains a supplied input" and "the still-open hypergeometric tail bound".
- `docs/CLAIM_BOUNDARY_MEASURED_HIERARCHICAL_BFT.md:35` (row 48, Limit column) says: "No Chernoff/Hoeffding bound on the hypergeometric tail; `tail` remains a supplied input."
- Contrary, in-repo: `docs/research-gaps-status.md:23-25` ("**Closed in-repo** — MGF dominance ... `hypergeometricTail ≤ (1−p+pz)^c/z^k`, and `biased_union_bound` instantiated"), `:51` ("**Closed in-repo** ..."), `:172-212` (Gap 4 section: "`hypergeometricMGF_le` ... and `hypergeometricTail_le_chernoff` ... are now machine-checked"), `:265-268` ("Gap 4 — ... DONE").
- Lean evidence (tracked, clean working tree, no `sorry` in either file): `proofs/LeanFormalization/HypergeometricCommittee.lean:343` `theorem hypergeometricMGF_le`, `:396` `theorem hypergeometricTail_le_chernoff` with hypotheses `(hz : 1 ≤ z) (hK : K ≤ N) (hc : c ≤ N) (hN : 0 < N)`; `proofs/LeanFormalization/CommitteeSelection.lean:107-119` `theorem hypergeometric_biased_union_bound` instantiating `biased_union_bound` with `hypergeometricTail_le_chernoff`. Commits `#711` (`e9040c8e6`) and `#712` (`918946566`) added them.
- The row 48 declaration list at `FORMAL_TRACEABILITY_MATRIX.md:85` also omits the new declarations (`hypergeometricMGF_le`, `hypergeometricTail_le_chernoff`, `hypergeometric_biased_union_bound`), so the row is stale in prose and in its declaration inventory.

Supporting/related stale plan text: `docs/FORMAL_VERIFICATION_GAP_AUDIT_AND_ROADMAP.md:531` ("The missing piece is a **without-replacement (hypergeometric) formulation**") and `:781-801` (§4.6 presents the hypergeometric formulation as the missing piece / a sketch). Those are gap-tracking documents; they should be marked superseded by #711/#712, not read as current claims.

**Proposed text for row 48 (owner applies; not applied here):** replace the "Still not formalized" / "No Chernoff/Hoeffding bound ... remains a supplied input" sentences with: "Formalized (since #711/#712): `hypergeometricMGF_le` (MGF dominance), `hypergeometricTail_le_chernoff` (`hypergeometricTail N K c k ≤ (1−p+pz)^c / z^k` for `z≥1`, `K≤N`, `c≤N`, `0<N`), and `hypergeometric_biased_union_bound` (union bound over `T` committees instantiating the supplied-tail union with the hypergeometric tail). Still not formalized: adaptive corruption, grinding, a Byzantine orchestrator, a PMF-level adversary-vs-sampler game, and any instantiation of the model at the runtime's VRF assignment (row 51)." Add the three new declarations to the row's declaration column. Add the same correction to `docs/CLAIM_BOUNDARY_MEASURED_HIERARCHICAL_BFT.md` row 48 and to `docs/FORMAL_VERIFICATION_GAP_AUDIT_AND_ROADMAP.md` §4.6/§M-4 (mark superseded).

**Why this is HIGH despite row 48 being owned:** a reader of the matrix (the authoritative surface) is told a proved bound is open, while `docs/research-gaps-status.md` says it is closed; the contradiction is public and the Lean code is unambiguous. The owner should not need to re-derive it — the evidence is the two theorem statements and their commits.

### F2 (MEDIUM) — `docs/security/SECURITY.md:73` says "16 axioms"; the authoritative audit says 0 declared / 11 allowlisted

- `docs/security/SECURITY.md:73`: "Axiom inventory: `docs/EXTERNAL_AUDIT_SCOPE.md` section 6 (16 axioms, all documented; 0 `sorry`)."
- `docs/EXTERNAL_AUDIT_SCOPE.md:328`: "**Declared axioms: 0.** No `axiom` declaration is used anywhere in `proofs/`."
- `docs/EXTERNAL_AUDIT_SCOPE.md:346-351`: `#print axioms` over matrix-cited capstones reports only Mathlib foundation; "The development as a whole does carry the allowlisted negative-control trust ... (11 declarations / 15 syntactic occurrences across 6 files as of 2026-12-19); it is not zero."
- `docs/CLAIM_BOUNDARY_V1.md:76` and `README.md:140` use the 11-declaration figure.

"16 axioms" has no support in the current tree and contradicts §6. Proposed replacement: "Axiom inventory: `docs/EXTERNAL_AUDIT_SCOPE.md` section 6 (0 declared `axiom` declarations; 11 allowlisted `native_decide`/`Lean.ofReduceBool` negative-control declarations, 15 syntactic occurrences across 6 files, as of 2026-12-19; 0 `sorry`)."

### F3 (MEDIUM) — `CHANGELOG.md:403-421` claims the development is "free of `native_decide`", but 15 occurrences remain

- `CHANGELOG.md:403`: "### Changed - Lean: the last `native_decide` is removed (fully kernel-checked)"; `:406` narrowly says `chernoffBoundZ_deployment_scale_tiny` no longer closes with `native_decide` (true).
- `CHANGELOG.md:420-421`: "Net effect: the Lean development is axiom-free, sorry-free, and free of `native_decide`; the only remaining assumptions are the explicit `FloatOrderLaws` and `Fact (Nat.Prime dlL)` hypotheses."

The tree still has 15 tactic-level `native_decide` occurrences in 6 files (CanonicalGroupLaws 2, Ed25519GroupLawsBoundary 2, SHA512 1, FloatOrderBoundaryVectors 1, MultiKrum 6, SignedZeroFix 3), all allowlisted with written reasons, and `docs/EXTERNAL_AUDIT_SCOPE.md:346-351` says the development "is not zero" in this respect. The specific `chernoffBoundZ_deployment_scale_tiny` claim is true; the "Net effect" sentence is overbroad and conflicts with `docs/CLAIM_BOUNDARY_V1.md:76` and the v1.4 amendment. Proposed narrowing: "Net effect: the deployment-scale Chernoff exponent check (`chernoffBoundZ_deployment_scale_tiny`) no longer uses `native_decide`; the development has no `axiom` or `sorry` declarations, with 15 allowlisted negative-control `native_decide` occurrences in 6 files disclosed by `scripts/ci/check_native_decide_trust.py` (v1.4)."

Note: `CHANGELOG.md:31-36` still says "eight declarations" (the v1.3 figure). That is historically accurate for that entry but is stale relative to v1.4's 11; if the changelog is meant to be current, update to 11/15/6.

### F4 (MEDIUM) — No documented non-degenerate `N>c` hypergeometric instantiation; `c=N` is degenerate and must not be presented as one

- `docs/COMMITTEE_SECURITY_ASSUMPTIONS.md:337` documents the production default **target committee size = 5**.
- No document anywhere supplies a non-degenerate `(N,K,c,k)` for the hypergeometric model. The only concrete triple is the toy `N=10,K=4,c=5,k=3` (row 48 / `HypergeometricCommittee.lean:146`).
- The deployment-scale figures (`200 committees × 50,000 nodes`, `10% Byzantine`) are **binomial/i.i.d.** parameters (`Theorem1BFT.lean:607-620`, `ProtocolSafety.lean:167-200`), not hypergeometric ones. At `c=N=50,000` the without-replacement draw is the whole population: `X=K=5,000` deterministically, `P(X≥25,000)=0` (verified in §2.2). So the 50,000/50,000 parameterization is degenerate for hypergeometric and is not a hypergeometric instantiation.
- No document claims "the hypergeometric model matches the real assignment" — row 48 and `docs/CLAIM_BOUNDARY_MEASURED_HIERARCHICAL_BFT.md:35` explicitly deny it ("The runtime assignment is a VRF approximation, not a Lean instantiation of this model"). So this is a **missing-labeling** issue, not a false claim: a reader could still conflate the binomial 50,000 scale with the hypergeometric sampler.

Proposed addition (row 48 or a dedicated note, labeled hypothetical, not a deployment parameter): "Hypothetical non-degenerate triple (not a deployment parameter): `N=50,000, K=5,000, c=5, k=3` — hypergeometric tail `P(X≥3)=0.008556112071` vs i.i.d. `0.008560000000` (i.i.d. overstates by ≈0.046%). Production default committee size is 5 (`docs/COMMITTEE_SECURITY_ASSUMPTIONS.md:337`). `c=N=50,000` is degenerate (mass at `K=5,000`; tail 0 at k=25,000) and is not a hypergeometric instantiation; the `200×50,000` figures in rows 1/17 are binomial/i.i.d. bounds."

### F5 (LOW) — Gap-roadmap text is stale after #711/#712

`docs/FORMAL_VERIFICATION_GAP_AUDIT_AND_ROADMAP.md:531` and `:781-801` describe the hypergeometric formulation as the missing piece / a sketch. It is now delivered (`HypergeometricCommittee.lean:343,396`; `CommitteeSelection.lean:107`). Proposed: add "Superseded by #711/#712 (see `docs/research-gaps-status.md:172-212`)" at those points, or mark the section historical.

### F6 (INFO) — `check_native_decide_trust.py` resolves only 89% of cited symbols

Run output: `axiom probe: 588/657 cited symbols resolved (89%); 7 unresolved`. The 7 are `Chernoff.binomial`, `Chernoff.tail_bound`, `Chernoff.tailNat_bound`, `Composition.chernoff_probability_bound`, `Lorentz.lorentz_interval_aux`, `Lorentz.Q_apply_sub`, `Lorentz.sq_sub_eq_one`. The script treats these as non-errors ("the matrix may name a symbol in a module the probe does not open"). They are not failures (default `--min-resolved-fraction 0.5`), but 69 cited symbols (10.4%) are unverified by the probe. Recommended follow-up: determine whether each exists in a module the probe fails to open; if so, widen the probe; if not, correct the matrix citations. This is a traceability limitation, not a gate failure.

### F7 (LOW) — "i.i.d. understates" is a point-mass statement, not a tail statement

The matrix row 48 wording (`FORMAL_TRACEABILITY_MATRIX.md:85`) and `docs/CLAIM_BOUNDARY_MEASURED_HIERARCHICAL_BFT.md:35` present `5/21` vs `144/625` as "the i.i.d. substitution is optimistic". The Lean theorem `hypergeometric_iid_understates` is about `hypergeometricProb 10 4 5 3` vs `iidCommitteeProb 5 3 (2/5)` — the point mass at k=3. For the tail `P(X≥3)`, the i.i.d. value `0.31744` **exceeds** the hypergeometric `0.2619047619`, and for tails k=4,5 it also overstates; only tails k=1,2 understate. Proposed text: say "at the point mass `P(X=3)`" and add "the direction is not uniform for tails: i.i.d. understates at k=1,2 and overstates at k=3,4,5 for this triple". See §2.1.

### F8 (INFO) — 10^1000 bounds are valid but extremely loose

As quantified in §2.3: `200/10^1000` and `400/10^1000` hold with ~4,456 orders of magnitude of margin; the same Chernoff expression is ~10^-5454. The Lean statements are correct upper bounds ("at most"), so this is not a false claim. If any consumer treats the number as tight or as the actual failure probability, add "(deliberately coarse; the same expression evaluates to ~10^-5454 at these parameters)". No edit made.

### Not found

No in-scope public document was found that asserts a universal Byzantine bound, a 10 ms verifier, a 10M-node deployment, GA/production readiness, an independent audit, or EU AI Act conformity. `README.md:9` carries the scope banner; `SECURITY.md:5` scopes the Chernoff repair to i.i.d. Bernoulli and says `internal/hbft` is imported only by tests; `SECURITY.md:122-125` explicitly denies a global bound and labels the 10M-node figures model-level; `BLOG_POST_FORMAL_PROOFS.md:17,26,63,139` disclaims certification and model-only status; `COMPLIANCE.md:3,7` disclaims conformity/legal opinion; `EVIDENCE_INDEX.md:1-16` states it is a map of evidence, not a claim surface, and marks self-attested artifacts. These are consistent with `docs/CLAIM_BOUNDARY_V1.md` §3.

---

## 4. Untracked-junk assessment (no deletions performed)

`git status --short` at audit time:

```
?? nul
?? proofs/CheckTypes.lean
?? proofs/_native_decide_probe.lean
?? proofs/cache/
?? scratch/
?? scripts/ci/check_committee_vectors.py
?? zknetemprobe_linux
?? zknetemprobe_new.exe~
```

| Item | Size / nature | Breaks a gate? | Evidence | Recommendation |
|---|---|---|---|---|
| `proofs/CheckTypes.lean` | 37 lines; a `Fin 2` integral/prod experiment, imports `Mathlib` | **No** | Not under any compile-coverage root (`proofs/LeanFormalization`, `proofs/Specification`, `proofs/Refinement`); not imported by `proofs/LeanFormalization.lean`; `lakefile.lean` declares three explicit `lean_lib` targets, not a glob, so Lake's closure never sees it. `check_compile_coverage.py` reports 114 files under roots / 0 unreachable and passes. | Quarantine or delete after the owner confirms it is scratch. Proposed: `mkdir -p proofs/quarantined && git mv proofs/CheckTypes.lean proofs/quarantined/CheckTypes.lean` (or `rm`), then rerun `python3 scripts/ci/check_compile_coverage.py`. |
| `proofs/cache/scratch/CheckGaussianAxioms.lean` | `#print axioms` probe for three Renyi theorems | **No** | Outside all three roots; not imported. `check_compile_coverage.py` unaffected. | Delete (scratch probe). Proposed: `rm -f proofs/cache/scratch/CheckGaussianAxioms.lean && rmdir proofs/cache/scratch proofs/cache 2>/dev/null || true`. |
| `proofs/_native_decide_probe.lean` | probe (not in the task's list; seen in `git status`) | **No** | Outside roots; not imported. | Confirm purpose; likely delete/quarantine. |
| `scratch/` | working files incl. `bin/orchestrator.exe`, `coretest/T.lean`, CSVs/logs, `zkkeys/proving_key.bin` | **No** | Outside `proofs/` roots; no gate scans it. | Delete after confirming no required artifact. **Security note:** `scratch/zkkeys/proving_key.bin` is a proving key left in the working tree. It is untracked (not committed), but confirm it was never committed: `git log --all --full-history -- scratch/zkkeys/proving_key.bin`. If it ever was, treat as exposed and rotate. Proposed: `rm -rf scratch` (after the key check). |
| `zknetemprobe_linux` (20,451,085 B), `zknetemprobe_new.exe~` (20,606,976 B) | build/run binaries and a backup copy | **No** | Not referenced by any workflow, script, or manifest; not Lean sources; not under roots. | Delete. Proposed: `rm -f zknetemprobe_linux 'zknetemprobe_new.exe~'`. |
| `nul` | 0-byte file with a Windows reserved name | **No** | Not scanned by any gate (not Lean/markdown/Go). | Delete. Proposed (bash/MSYS): `rm -f nul`; on native cmd/PowerShell use `del nul`. |
| `scripts/ci/check_committee_vectors.py` | 17,053 B, functional drift gate (passes: 9 cases) | **No** (it passes); but **not CI-wired** | Untracked and absent from every workflow (`grep -rn check_committee_vectors .github/workflows` returns nothing). The workflow's committee guard is the Go differential test + oracle axiom audit. | Decide: (a) commit it and add a step after the correspondence check in `.github/workflows/full-validation-pr-gate.yml` (`python3 scripts/ci/check_committee_vectors.py --check`), or (b) leave untracked and do not reference it. If committed, note it is currently not in the required-check list, so CI would not run it without wiring. |
| `proofs/Refinement/MultiKrumAlgorithm.lean` (NEW, other agent, 14,843 B) | Lean module `namespace Refinement.MultiKrumAlgorithm`, not imported by any root, not in the quarantine manifest | **YES — this is the current compile-coverage failure** | `check_compile_coverage.py` on the current tree: `files under roots: 115`, `unreachable under roots: 2`, `violations (1): [unimported_file] proofs/Refinement/MultiKrumAlgorithm.lean`, exit 1. It is under the `proofs/Refinement` root, so the gate scans it. Standalone check: `cd proofs && lake env lean Refinement/MultiKrumAlgorithm.lean` exits 1 at `MultiKrumAlgorithm.lean:133:32` — `Tactic 'rewrite' failed: Did not find an occurrence of the pattern min ?m.68 ?m.69 in the target expression (n - f - 2).min (n - f) = n - f - 2`. So it is both unregistered and currently unbuildable; importing it would not make CI green until line 133 is fixed (or the file is quarantined). | **Do not delete.** It is another agent's in-flight module. The owner must either fix line 133 and add `import Refinement.MultiKrumAlgorithm` to `proofs/Refinement.lean` (or a root it imports), or fix it and add a `quarantined` manifest entry with a reason if it is intentionally deferred. Until then, `check_compile_coverage.py` legitimately fails. I made no change. |
| `proofs/ScratchProbe.lean` … `ScratchProbe5.lean`, `proofs/scratch_probe/probe.lean`…`probe6.lean`, `proofs/_native_decide_probe.lean` (NEW, other agents) | scratch probes | **No** | At `proofs/` root or in `proofs/scratch_probe/`, i.e. outside all three compile-coverage roots; not imported. `check_no_unsafe_placeholders` and `lint_formal_proof_claims` pass (115 Lean files). | Leave alone while in flight; if they are scratch after the agents finish, propose deletion/quarantine with the owner's confirmation. |
| `internal/federation/aggregation_edge_test.go`, `internal/hbft/committee_election_edges_test.go`, `internal/multikrum_boundary_gap_test.go`, `internal/multikrum_reference_test.go` (NEW, other agents), and modified `internal/federation/rpc_handler.go` | Go tests / a 6-line-4-delete implementation edit | **No** | `check_refinement_coverage --fail-on-unmapped` passes (34 changed files, 20 covered, 85 non-refinement, 31 open-gap); no gate scans `_test.go` as implementation. | Leave alone; they are in-flight work. Do not include in any user-junk cleanup. |

No pre-existing junk changed any gate: `check_compile_coverage.py` explicitly scopes to the three roots + manifest, and the other gates scope to tracked/specific paths (`check_claim_scope_citations.py` uses `git ls-files`, so untracked dirs cannot fail it — its docstring says so). The single current failure is the new in-flight `proofs/Refinement/MultiKrumAlgorithm.lean` (above), not user junk.

**Proposed bulk removal command (preview first; do not run without approval):**

```bash
cd /c/Users/rwill/Sovereign-Mohawk-Proto
git status --short                     # confirm the list
git log --all --full-history -- scratch/zkkeys/proving_key.bin   # key-exposure check
# after confirmation:
rm -f nul proofs/CheckTypes.lean proofs/_native_decide_probe.lean \
      proofs/cache/scratch/CheckGaussianAxioms.lean \
      zknetemprobe_linux 'zknetemprobe_new.exe~'
rm -rf proofs/cache scratch
python3 scripts/ci/check_compile_coverage.py     # expect PASS, 114/113/4/1
```

If `proofs/CheckTypes.lean` or the probe is wanted, quarantine instead of deleting:

```bash
mkdir -p proofs/quarantined
git mv proofs/CheckTypes.lean proofs/quarantined/CheckTypes.lean
# add a manifest entry with kind "quarantined" and a non-empty reason, or the
# compile-coverage gate will reject it as unreachable/unmanifested.
```

Note: `proofs/CheckTypes.lean` is outside the three roots, so moving it to `proofs/quarantined/` does **not** require a manifest entry (the gate only scans the roots); but if it is ever imported by a root, it must be added to the manifest or imported properly.

---

## 5. CI registration for new Lean modules (for the parent to apply)

When a new Lean module is added, the gates that matter are `check_compile_coverage.py` (every file under the three roots must be reachable from an entry module or listed in `proofs/quarantined/manifest.json` with a non-empty reason and kind `quarantined`/`runner`) and `check_refinement_coverage.py --fail-on-unmapped` (new Go implementation files need a refinement surface or an explicit non-refinement/acknowledged-gap classification).

Commands / rules:

1. Register the module by importing it from a library entry, e.g. add `import LeanFormalization.YourModule` to `proofs/LeanFormalization.lean` (or the relevant root), then:
   ```bash
   cd proofs && lake build && cd ..
   python3 scripts/ci/check_compile_coverage.py
   ```
   Expected on success: `OK: all 114 files under the roots are reachable ...` (the count increases by the new file).
2. If the module is intentionally not built (broken/experimental), quarantine it:
   ```bash
   # place under proofs/quarantined/ and add an entry to proofs/quarantined/manifest.json
   # with {"path": "...", "kind": "quarantined", "reason": "...", "added": "YYYY-MM-DD"}
   python3 scripts/ci/check_compile_coverage.py
   ```
   The manifest note (read in full at `proofs/quarantined/manifest.json`) requires a non-empty reason and a kind of `quarantined` or `runner`; a manifest entry that later becomes reachable fails the gate and must be un-quarantined in the same change.
3. For a runner (`#eval`/assertion-bearing file that must not be folded into the library), use `"kind": "runner"` with a `ci_command` (as `Ed25519Test.lean` does: `lake env lean --run LeanFormalization/Ed25519Test.lean`) and do not import it.
4. If the new module changes a documented theorem/claim, regenerate and check the derived surfaces:
   ```bash
   python3 scripts/ci/generate_formal_claim_boundary.py --check   # drift gate (workflow: full-validation-pr-gate.yml)
   python3 scripts/ci/check_theorem_claims.py
   python3 scripts/ci/check_claim_transitions.py
   ```
   The workflow comment at `full-validation-pr-gate.yml:155-165` records that `docs/FORMAL_CLAIM_BOUNDARY.md` is generated and that hand-editing it caused PR #508 drift; regenerate after any matrix edit.
5. If the new module adds a cited symbol to the matrix, re-run `python3 scripts/ci/check_native_decide_trust.py` (it probes 657 symbols; 89% currently resolve) and `python3 scripts/ci/lint_formal_proof_claims.py` (114 Lean files currently).
6. If the change touches Go implementation files under `internal/`, run `python3 scripts/ci/check_refinement_coverage.py --fail-on-unmapped` (and `--strict` if the change must also touch an evidence file).

**Matrix rows 1/17 note for the parent:** row 1's Notes (`FORMAL_TRACEABILITY_MATRIX.md:19`) contain the parenthetical "no hypergeometric Chernoff bound is proved (row 48)". Since row 48 now proves `hypergeometricTail_le_chernoff` and `hypergeometric_biased_union_bound`, that parenthetical is stale for row 1 as well. Proposed row 1 wording: "this row's i.i.d. model does not use the hypergeometric sampler; row 48 now proves `hypergeometricTail_le_chernoff` and `hypergeometric_biased_union_bound`". Row 1 is not in the other agent's ownership list, but the parent said fixes are applied centrally, so this is proposed text only.

---

## 6. What was not run / limitations

- **No clean Lean build** (`lake clean` + full rebuild) and no clean-checkout build; all Lean gates used the existing incremental `proofs/.lake` cache. The vector checks regenerated oracles (~460 s each) but did not recompile Mathlib from scratch.
- **No full Go test suite** was run; only the deterministic sortition tripwire (`go test ./internal/hbft/ -run TestSortitionVsChernoffTripwire`). The other gates that invoke Go/Lean (correspondence and committee vectors) passed, but the broader `go test ./...` was not executed.
- **No GitHub Actions run**; this is a local CLI matrix, not a CI run. "All gates pass" means the 15 commands above exited 0 on this working tree (with untracked junk present), not that a PR check is green.
- `check_claim_transitions.py` compares against `origin/main`; on this feature branch with no Status changes, its result is weakly informative.
- Row 48 and `docs/CLAIM_BOUNDARY_MEASURED_HIERARCHICAL_BFT.md` row 48 were **not** edited (owned elsewhere); F1/F7 record the evidence and proposed text. `docs/CLAIM_BOUNDARY_V1.md` was not edited. No README/SECURITY/paper/badges/CHANGELOG/COMPLIANCE/EVIDENCE_INDEX edits were made.

---

## 7. Summary of proposed fixes (parent applies)

1. **F1 (row 48 owner):** update row 48 prose and declaration list to include `hypergeometricMGF_le`, `hypergeometricTail_le_chernoff`, `hypergeometric_biased_union_bound`; delete the "no bound / supplied tail" sentences. Correct `docs/CLAIM_BOUNDARY_MEASURED_HIERARCHICAL_BFT.md` row 48 and mark `docs/FORMAL_VERIFICATION_GAP_AUDIT_AND_ROADMAP.md` §4.6/§M-4 superseded by #711/#712.
2. **F2:** `docs/security/SECURITY.md:73` — replace "16 axioms" with "0 declared axioms; 11 allowlisted native_decide/Lean.ofReduceBool negative-control declarations (15 occurrences, 6 files) as of 2026-12-19".
3. **F3:** `CHANGELOG.md:420-421` — narrow "free of native_decide" to the specific `chernoffBoundZ_deployment_scale_tiny` removal plus the disclosed 15 allowlisted occurrences; optionally update `:31-36` "eight" to 11.
4. **F4/F8:** add a labeled hypothetical non-degenerate triple (`N=50,000, K=5,000, c=5, k=3` → hyper `0.008556112071` vs i.i.d. `0.008560000000`) and the c=N degeneracy note to row 48 / the committee-security docs; add a "(deliberately coarse; ~10^-5454)" note where `10^1000` is quoted.
5. **F7:** make the `5/21` vs `144/625` wording explicitly "point mass P(X=3)" and note the tail direction flips.
6. **F6:** resolve or re-cite the 7 unresolved symbols; re-run `check_native_decide_trust.py`.
7. **Junk:** apply the preview/remove commands in §4 only after the key-exposure check; do not delete without approval. Decide on committing/wiring `scripts/ci/check_committee_vectors.py`.
8. **New modules:** use §5 registration steps (import into a root or quarantine with a manifest reason; rerun compile coverage; regenerate the claim boundary; re-run the trust/lint gates).


---

## 8. Post-integration verification (2026-12-23)

The audit snapshot was taken while `proofs/Refinement/MultiKrumAlgorithm.lean`
was untracked and unimported, so `check_compile_coverage.py` reported one
`unimported_file` violation. After integration that violation is resolved and
the full gate set passes on the committed tree:

| Gate | Result | Evidence |
|---|---|---|
| `check_compile_coverage.py` | PASS | 121 files under roots; 118 reachable; 4 quarantined; 3 runners; no violations |
| `check_refinement_coverage.py --fail-on-unmapped` | PASS | 22 covered surfaces; 85 non-refinement; 30 acknowledged open gaps |
| `check_theorem_claims.py` | PASS | 54 matrix rows / 54 manifest entries / 7 claim records; all statuses valid |
| `check_claim_transitions.py` | PASS | 1 status transition with a matching `CLAIM_TRANSITIONS.md` entry; 57 entries with numeric PR links |
| `check_claim_counts.py` | PASS | 54 matrix rows / 5 standing assumptions |
| `check_no_unsafe_placeholders.py` | PASS | 0 `sorry`/`admit`/unallowed axiom |
| `check_committee_vectors.py --check` | PASS | 9 cases match the checked-in corpus |
| `lake build LeanFormalization` | PASS | 8409 jobs (incremental; not a clean from-zero build) |
| new-theorem `#print axioms` | PASS | only `propext`, `Classical.choice`, `Quot.sound`; no `sorryAx`/`native_decide` |
| `go test ./internal/... ./test/...` | PASS | all packages, including the four new runtime edge-test files |

2026-12-24 update (PRs #741/#742/#744): matrix rows 53/54 are live (federation aggregation structural refinement; row 54 demoted toy model + empirical attack), the manifest is 54 entries, and the row 48 declaration list includes `hypergeometricMGF_le`, `hypergeometricTail_le_chernoff`, and `hypergeometric_biased_union_bound`. `check_compile_coverage` is 121/118/4/3; `check_refinement_coverage` remains 22/85/30; `lake build LeanFormalization` still completes in 8409 jobs; `check_native_decide_trust.py` resolves 605/691 (88%) with 24 unresolved (7 external CausalMohawkBridge symbols + row 53/54 symbols in modules the probe does not open) and 0 un-allowlisted trust-carrying declarations. F3/F4/F6/F8 are applied: CHANGELOG says eleven declarations; row 48/committee-security docs add the labeled hypothetical N=50,000/K=5,000/c=5/k=3 instantiation (0.008556112071 vs i.i.d. 0.008560000000) and the (~10^-5454) coarse-bound note; row 20 marks the seven external symbols explicitly.

Fixes applied from the audit: row 48 now states the point-mass (not tail)
direction for `5/21` vs `144/625`; `docs/CLAIM_BOUNDARY_MEASURED...` row 48
carries the same correction; `docs/security/SECURITY.md` cites the authoritative
0-declared / 11-allowlisted negative-control inventory; matrix rows 19 and 51
carry the runtime adversarial residual; `docs/FORMAL_CLAIM_BOUNDARY.md` was
regenerated and passes `--check`; `scripts/ci/check_committee_vectors.py` is
committed and wired into `full-validation-pr-gate.yml`.

Row 52 / VRF-to-Go refresh (2026-12-23, this increment): matrix row 52 is `structural_refinement` for the preimage/domain-separation and selection path, with a conditional `goPath_correspondence` under `hHash`/`hRoot`; `check_committee_path.py` reports 24 declarations and no `sorryAx`; the Go differential test has 326 subtests, 0 failures, and sensitivity overlays; `check_theorem_claims` is 52/52/7; `check_compile_coverage` is 119 files / 116 reachable / 4 quarantined / 3 runners (the new probe is a runner); the generated claim boundary passes `--check`. Residuals remain SHA-256/VRF/Go-byte/String/UTF-8/length, the permissive stub beacon, and adaptive/grinding/orchestrator models; row 51 remains empirical. No public claim of Go-binary equality or VRF security is made.

Remaining limitations: the Lean build is incremental, not clean from zero;
`check_native_decide_trust.py` resolves 88% of cited symbols (24 unresolved: 7 external
CausalMohawkBridge symbols plus row 53/54 symbols in modules the probe does not open),
with no gate failure; the labeled hypothetical N=50,000/K=5,000/c=5/k=3 instantiation
(0.008556112071 vs i.i.d. 0.008560000000) is a labeled hypothetical, not a production
instantiation, and no distinct documented production N>c is claimed; and the workflow's
new vector step is uncached and costs several minutes per run.

### Follow-up resolution (2026-12-23, commits 7153346f9 / 6516c46d9)

- F1: matrix row 1 and `docs/COMMITTEE_SELECTION_AUDIT.md` now point to row 48's
  proved static-model Chernoff bound; the stale "no hypergeometric ... proved"
  text is removed. `CLAIM_TRANSITIONS.md` has a row 1 clarification entry;
  leading status ids are unchanged.
- F3: the CHANGELOG net-effect line is narrowed to the capstone; 15 allowlisted
  tactic-level `native_decide` occurrences in 6 files remain, each with a written
  reason; no matrix-cited capstone carries the trust.
- F5: `FORMAL_VERIFICATION_GAP_AUDIT_AND_ROADMAP.md` M-4 and 4.6 are marked
  delivered (design record retained), with the adaptive/grinding/orchestrator/
  computational-bridge/parameter-gap residuals.
- F2: current `docs/security/SECURITY.md:73` states 0 declared axioms, 11
  allowlisted negative-control declarations / 15 occurrences across 6 files,
  consistent with `EXTERNAL_AUDIT_SCOPE.md` section 6; the audit's older
  "16 axioms" line is superseded.
- Float vectors: `neg_zero` and `smallest_subnormal` link to their dedicated Go
  tests; the checker scans the boundary test file (8/8 vectors backed, 0 exported
  without one). The self-consistency assertion in `multikrum_boundary_gap_test.go`
  was updated to match; a CI failure caused by the stale expectation was fixed.
- `CommitteeEvidence.LocalF`: documented as the effective tolerance on the
  aggregation attempt and the reduced diagnostic value on rejection, not a
  tolerance that was used.
- Gate delta: `check_claim_transitions.py` 2/2 transitions matched;
  `check_float_order_vectors.py` 8/8 backed; `go test ./internal/` PASS; final
  CI 43 success / 2 skipped / 0 failures.
### Follow-up resolution (2026-12-23, runtime preimage byte harness)

- F9: `scripts/check_committee_path.py` now runs `TestElectCommittee_PathBytes`
  and the Lean probe and requires six fixed-vector preimage names/bytes to
  agree (beacon include/exclude, beacon hash, alpha, root, score). Row 52
  status remains `structural_refinement`; this is runtime agreement, not a
  SHA-256/VRF proof or a Go-binary proof. `docs/VRF_TO_GO_REFINEMENT_2026-12-23.md`
  section 4.1 records the harness; the matrix row 52 notes and status manifest
  basis are updated; `docs/FORMAL_CLAIM_BOUNDARY.md` regenerated.