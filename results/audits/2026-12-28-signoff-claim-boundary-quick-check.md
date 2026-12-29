# Recorded sign-off — quick claim-boundary check (2026-12-28)

**Status:** recorded 2026-12-29 by the maintainer. The signed block below is the
reviewer's attestation, quoted **verbatim and unedited** from
[issue #786, comment 1](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/issues/786).
Findings are not rewritten here; the maintainer's remediation status follows the
quote, outside it.

**Reviewer:** Junhao Chen ([@yisuanwang](https://github.com/yisuanwang)), SIGS,
Tsinghua University — independent external reviewer, no conflict of interest.
**Scope:** Claim Boundary v1 quick surface check (#786 / #788) plus a focused ZK
circuit refinement review.
**Commit reviewed:** `fc3d6189641935080684adc96c125ce3ea6087a0`.
**Signed:** typed-name attestation (not a cryptographic signature) — the
reviewer says which they used, per the sign-off template.

## Sign-off (verbatim)

```text
Audit sign-off
Reviewer: Junhao Chen (@yisuanwang)
Affiliation / independence: SIGS, Tsinghua University (https://yisuanwang.github.io/); independent external reviewer, no conflict of interest
Date (UTC): 2026-12-28
Scope: Claim Boundary v1 quick surface check (#786/#788) + focused ZK circuit refinement review (`docs/EXTERNAL_AUDIT_SCOPE.md` §3 target 3: `proofs/Refinement/ZKCircuit.lean`, `proofs/LeanFormalization/Theorem5Cryptography.lean`, `internal/zkweight_circuit.go`, traceability matrix rows 21 & 22). Full report submitted in PR #791 (`results/audits/2026-12-28-zk-refinement-and-claim-boundary.md`).
Out of scope: Local `lake build` / `#print axioms` probes (no local Lean 4 toolchain on this host), local `go test ./...`, `smp-zk-proofs` Rust/arkworks repo (#787), targets 1/2/4 of §3, and live multi-host/TPM hardware deployments.
Commit(s) reviewed: `fc3d6189641935080684adc96c125ce3ea6087a0` (`rwilliamspbg-ops/Sovereign-Mohawk-Proto`)
Artifacts/hashes: `docs/CLAIM_BOUNDARY_V1.md`, `docs/AUDIT_ASSURANCE_STATUS.md`, `docs/AUDIT_RECRUITMENT.md`, `README.md`, `proofs/FORMAL_TRACEABILITY_MATRIX.md`, `proofs/Refinement/ZKCircuit.lean`, `proofs/LeanFormalization/Theorem5Cryptography.lean`, `proofs/float_order_boundary_vectors.json`, `internal/zkweight_circuit.go`
CI state at reviewed SHA: 5 of 6 recent main workflow runs green (`Byzantine Forensics Weekly`, `Weekly Readiness Digest`, `Hierarchical BFT Statistical Sanity Check`, `Update Go Coverage Badge`, `Update Release Performance Badge`); `Full Validation Scheduled Deep` (2026-12-28T06:01:00Z) concluded `failure`.
Commands/tests run:
- `python3.11 scripts/ci/check_no_unsafe_placeholders.py`
- `python3.11 scripts/check_refinement.py --lean proofs/Specification/System.lean --go internal/`
- `python3.11 scripts/ci/check_theorem_runtime_consistency.py`
- `python3.11 scripts/ci/check_claim_counts.py`
- `python3.11 scripts/ci/check_theorem_claims.py --repo-root .`
- `python3.11 scripts/ci/check_axiom_free_wording.py`
- `python3.11 scripts/ci/check_claim_boundary_enforcement.py`
- `python3.11 scripts/ci/check_float_order_vectors.py`
- `python3.11 scripts/ci/check_float_order_assumptions.py`
- `python3.11 scripts/ci/check_dp_epsilon_claims.py`
- `python3.11 scripts/ci/lint_formal_proof_claims.py`
- `python3.11 scripts/ci/check_refinement_coverage.py`
- `python3.11 scripts/ci/check_markdown_links.py`
Results: 13/13 pure-Python claim-hygiene & link-check scripts PASS (0 `sorry`/`admit`/`axiom`, 62 matrix rows, 5 standing assumptions, 8/8 float boundary vectors backed by Go tests, 468 DP surfaces clean, 274 markdown files clean).
Findings by severity: Critical 0 / High 1 / Medium 2 / Low 1 / Info 0
  - [F1 — High/Blocking] `proofs/Refinement/ZKCircuit.lean:346-377`: `Refinement.Groth16KnowledgeSound` is provably uninhabited (`¬ Groth16KnowledgeSound`) via `weight_impl_accepts_without_relation` on lines 366-376, making `weight_impl_knowledge_sound` vacuously true from `False`. Unlike `Ed25519GroupLaws affineBase` and `SchnorrDLHard`, this refutation is not disclosed in `README.md:202`, `docs/AUDIT_ASSURANCE_STATUS.md:274`, `docs/EXTERNAL_AUDIT_SCOPE.md`, or matrix row 22. Fix: parameterize over an abstract verifier predicate / honest locus (mirroring `Theorem5Cryptography.lean:631-702`) or disclose the refutation explicitly.
  - [F2 — Medium] `proofs/LeanFormalization/Theorem5Cryptography.lean:358-361, 431-442` vs `internal/zkweight_circuit.go:29, 88-96, 128-132, 163-191, 502`: `WeightRelation` omits fixed arity (`WeightGradientCount = 8`), signed Q32.32 component cancellation (`List Nat` vs `[-2^63, 2^63)`), and `TrainingSteps < 2^32`; two Go doc comments still say 6 public inputs instead of 7.
  - [F3 — Medium] Claim-surface drift: `docs/AUDIT_ASSURANCE_STATUS.md:274` and `docs/AUDIT_RECRUITMENT.md:12, 48` still state "eight" `native_decide` declarations (actual: 11 / 15 occurrences across 6 files); `docs/CLAIM_BOUNDARY_V1.md:18, 95-96, 103-105` still cites "51 rows" (actual: 62) and "no Go test yet" for rows 2-3 (now backed by Go tests); AG-01 and AG-05 default-off limits are not mentioned in `README.md` (0 grep hits).
  - [F4 — Low] `scripts/ci/check_native_decide_trust.py:273` uses `Path.write_text(..., newline="\n")` (Python >=3.10 only; fails on Python 3.9); `Full Validation Scheduled Deep` failed on HEAD.
Claims confirmed: Static 0 `sorry`/0 `admit`/0 declared `axiom` scan; 62-row matrix/manifest reconciliation; 8/8 float boundary Go tests; `internal/zkweight_circuit.go` 7-input framing, canonical Fr check, and trailing-byte rejection.
Claims NOT confirmed / limits: AG-01 coherent-bias guard defaults OFF; AG-05 orchestrator aggregate output binding is behind a default-off flag; DP accounting is approximate; Groth16 knowledge soundness is not proved in-tree; no `lake build`, `#print axioms`, `go test`, or production/external-soundness claim beyond this scope.
Verdict: pass with findings (for this scope only; full report in PR #791)
Signature: Typed name attestation — Junhao Chen (@yisuanwang), 2026-12-28 (not a cryptographic signature)
```

## Maintainer note — remediation status (not part of the attestation)

The sign-off's `CI state at reviewed SHA` recorded `Full Validation Scheduled
Deep` as failing. That is the state at `fc3d6189` and is left as written; the
workflow is green as of 2026-12-29 ([run 52559447927](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/actions/runs/52559447927)).

| Finding | Severity | Issue | Fix | State |
| --- | --- | --- | --- | --- |
| F1 `Groth16KnowledgeSound` uninhabited / vacuous soundness | High (blocking) | [#792](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/issues/792) | [#797](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/pull/797) | closed |
| F2 `WeightRelation` omits arity / signed range / `TrainingSteps` | Medium | [#793](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/issues/793) | [#798](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/pull/798) | closed |
| F3 claim-surface drift (stale counts, 51-row pointers, missing AG-01/AG-05 limits) | Medium | [#794](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/issues/794) | [#799](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/pull/799) | closed |
| F4 `check_native_decide_trust.py` newline handling; deep CI red | Low | [#795](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/issues/795) | [#800](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/pull/800) | closed |

**What this sign-off does and does not cover.** It covers the reviewer's stated
scope at `fc3d6189` and nothing else. It is **not** a security audit, not
production readiness, not a Byzantine bound, not exact DP, and not external
soundness — the reviewer's own `Claims NOT confirmed / limits` list says so. The
remediation above changed the tree after that SHA, so the sign-off does not
transfer to it automatically; a post-remediation sign-off is a separate review.
The maintainer has not performed one and is not an independent reviewer of their
own repository.
