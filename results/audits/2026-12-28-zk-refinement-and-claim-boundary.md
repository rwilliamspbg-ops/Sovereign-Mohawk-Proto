# Audit report: ZK circuit refinement (`Groth16KnowledgeSound` vacuity, `WeightRelation` correspondence) and Claim Boundary v1 surface check

- **Reviewer:** Junhao Chen (`@yisuanwang`), SIGS, Tsinghua University (`https://yisuanwang.github.io/`, independent external reviewer; no conflict of interest)
- **Date:** 2026-12-28
- **Commit reviewed:** `fc3d6189641935080684adc96c125ce3ea6087a0`
- **Scope:**
  1. `docs/EXTERNAL_AUDIT_SCOPE.md` §3 target 3 (ZK circuit ↔ Go verifier refinement): `proofs/Refinement/ZKCircuit.lean`, `proofs/LeanFormalization/Theorem5Cryptography.lean`, `internal/zkweight_circuit.go`, and traceability matrix rows 21 & 22 (`proofs/FORMAL_TRACEABILITY_MATRIX.md`).
  2. Quick claim-boundary & public-surface check per issue #786 / #788: `docs/CLAIM_BOUNDARY_V1.md`, `docs/AUDIT_ASSURANCE_STATUS.md`, `docs/AUDIT_RECRUITMENT.md`, `README.md`, `proofs/float_order_boundary_vectors.json`, and Python CI verification scripts under `scripts/ci/`.
- **Time spent:** ~90 minutes

## 1. Verdict

- [x] **Claims confirmed under stated scope** —
  - Static placeholder scan (`scripts/ci/check_no_unsafe_placeholders.py`) confirms 0 `sorry`, 0 `admit`, and 0 declared `axiom` statements across the project's Lean modules.
  - Pure-Python claim-hygiene gates pass at `fc3d6189641935080684adc96c125ce3ea6087a0`: `scripts/check_refinement.py`, `scripts/ci/check_theorem_runtime_consistency.py` (14 regex checks), `scripts/ci/check_claim_counts.py` (62 matrix rows, 5 standing assumptions), `scripts/ci/check_theorem_claims.py` (62 matrix rows / 62 manifest entries / 7 claim records), `scripts/ci/check_axiom_free_wording.py` (131 files scanned), `scripts/ci/check_claim_boundary_enforcement.py`, `scripts/ci/check_float_order_vectors.py` (8/8 vectors backed by Go tests), `scripts/ci/check_float_order_assumptions.py`, `scripts/ci/check_dp_epsilon_claims.py` (468 surfaces scanned), `scripts/ci/lint_formal_proof_claims.py` (129 Lean files, 7 protected docs), and `scripts/ci/check_markdown_links.py` (274 files).
  - `internal/zkweight_circuit.go` correctly enforces 7 public inputs, 64-bit signed offset range checks for gradients and noise, 63-bit range checks for `GradNormBound` and `NoiseNormBound`, L2 norm bounds for both gradients and noise, non-zero `DatasetCommitment`, canonical field-element decoding, and no-trailing-bytes checks in `verifyWeightProofBytesStrict`.
- [x] **Gaps found** — listed in §2 (F1–F4).
- [x] **Claims overstated** — listed in §2 (F1: `Groth16KnowledgeSound` is provably uninhabited so `weight_impl_knowledge_sound` is vacuous; F2: `WeightRelation` does not transcribe `WeightUpdateCircuit.Define` "exactly"; F3: stale counts and missing AG-01 / AG-05 visibility on `README.md`).

## 2. Findings

### F1 — `Refinement.Groth16KnowledgeSound` is provably uninhabited (`¬ Groth16KnowledgeSound`), making `weight_impl_knowledge_sound` vacuous

- **Claim under review:**
  - `proofs/Refinement/ZKCircuit.lean:346-359`: `Groth16KnowledgeSound` is presented as a standing AGM hypothesis ("the same move that made `Ed25519GroupLaws` (row 26) honest"), and `weight_impl_knowledge_sound` is claimed to state knowledge soundness conditional on it.
  - `README.md:202`: `- Groth16KnowledgeSound: Groth16 knowledge soundness in the algebraic group model.` (listed without a refuted/vacuous warning, directly underneath `Ed25519GroupLaws affineBase`, which *is* explicitly marked **refuted in unrestricted form**).
  - `docs/AUDIT_ASSURANCE_STATUS.md:274` and `docs/EXTERNAL_AUDIT_SCOPE.md:538-561` explicitly disclose that `SchnorrDLHard` is unsatisfiable and `Ed25519GroupLaws affineBase` is refuted, but do **not** disclose that `Groth16KnowledgeSound` is likewise uninhabited.
- **Where stated:**
  - `proofs/Refinement/ZKCircuit.lean:346-377`
  - `proofs/FORMAL_TRACEABILITY_MATRIX.md` (row 22)
  - `README.md:196-202`
  - `docs/AUDIT_ASSURANCE_STATUS.md:27-35, 274`
  - `docs/EXTERNAL_AUDIT_SCOPE.md:380-386, 538-561`
- **What I found:**
  `Groth16KnowledgeSound` (`proofs/Refinement/ZKCircuit.lean:346-349`) is defined directly over the structural stub predicate `weightImplVerify`:
  ```lean
  structure Groth16KnowledgeSound : Prop where
    extract : ∀ (stmt : WeightStatement) (proof : WeightProof),
      weightImplVerify stmt proof = true → ∃ w : WeightWitness, WeightRelation stmt w
  ```
  Seven lines later in the **same file** (`proofs/Refinement/ZKCircuit.lean:366-376`), `weight_impl_accepts_without_relation` proves:
  ```lean
  theorem weight_impl_accepts_without_relation :
      ∃ (stmt : WeightStatement) (proof : WeightProof),
        weightImplVerify stmt proof = true ∧ ¬ ∃ w : WeightWitness, WeightRelation stmt w
  ```
  By first-order logic, `weight_impl_accepts_without_relation` does not merely show that `Groth16KnowledgeSound` is "load-bearing" — **it directly refutes `Groth16KnowledgeSound`**:
  ```lean
  theorem groth16KnowledgeSound_uninhabited : ¬ Groth16KnowledgeSound := by
    intro h
    obtain ⟨stmt, proof, hacc, hno⟩ := weight_impl_accepts_without_relation
    exact hno (h.extract stmt proof hacc)
  ```
  Because `Groth16KnowledgeSound → False`, `weight_impl_knowledge_sound` (`proofs/Refinement/ZKCircuit.lean:354-358`) has an **unsatisfiable hypothesis** and is **vacuous** under `docs/EXTERNAL_AUDIT_SCOPE.md` §2's own criterion (*"A theorem is not vacuous if its hypotheses are satisfiable and its conclusion is not trivially `True`"*).

  Notably, the repository **already discovered and proved this exact inconsistency** for the definitionally identical `verifyWeight` predicate in `proofs/LeanFormalization/Theorem5Cryptography.lean:677-683` (`theorem_weight_agreement_unrestricted_inconsistent`), and worked around it there by restricting agreement to `WeightHonestStatement` (`Theorem5Cryptography.lean:631-641`) and an abstract `Accept` predicate. That fix was never propagated to `Refinement/ZKCircuit.lean`'s `Groth16KnowledgeSound`.
- **Evidence:**
  Direct inspection of `proofs/Refinement/ZKCircuit.lean:346-377` and `proofs/LeanFormalization/Theorem5Cryptography.lean:451-455, 677-683` at commit `fc3d6189641935080684adc96c125ce3ea6087a0`.
- **Severity:** blocking (formal-verification soundness / vacuity of a cited standing assumption and theorem in row 22)
- **Suggested fix:**
  Either:
  1. Refactor `Groth16KnowledgeSound` in `proofs/Refinement/ZKCircuit.lean` to take an abstract cryptographic verifier predicate `Accept : WeightStatement → WeightProof → Prop` (or restrict extractability to an honest-verifier locus distinct from the structural stub `weightImplVerify`, mirroring `Theorem5Cryptography.lean:631-702`'s `WeightHonestStatement` / `WeightLocusAccept` pattern so the assumption bundle is proved consistent); **or**
  2. Prove `groth16KnowledgeSound_uninhabited : ¬ Groth16KnowledgeSound` explicitly and disclose the refutation/vacuity across `README.md:202`, `docs/AUDIT_ASSURANCE_STATUS.md:274`, `docs/EXTERNAL_AUDIT_SCOPE.md` §6, `docs/CLAIM_BOUNDARY_V1.md` (via amendment), and `proofs/FORMAL_TRACEABILITY_MATRIX.md` row 22, matching the disclosure already given for `Ed25519GroupLaws affineBase` and `SchnorrDLHard`.

---

### F2 — `WeightRelation` in `Theorem5Cryptography.lean` omits fixed vector arity, signed Q32.32 cancellation, and `TrainingSteps` width present in `internal/zkweight_circuit.go`

- **Claim under review:**
  - `proofs/FORMAL_TRACEABILITY_MATRIX.md` row 21 Notes: *"`WeightRelation` transcribes the gnark `WeightUpdateCircuit.Define` constraint list exactly, including the 64-bit per-component range checks (`ToBinary(component + 2^63, 64)`, i.e. `component < 2^63`)"*.
  - `internal/zkweight_circuit.go:29, 502`: comments state *"the six-element WeightStatement"* and *"6 × 32-byte big-endian public inputs"*.
- **Where stated:**
  - `proofs/FORMAL_TRACEABILITY_MATRIX.md` (row 21 Notes)
  - `proofs/LeanFormalization/Theorem5Cryptography.lean:358-361, 412-442`
  - `internal/zkweight_circuit.go:29, 88-96, 128-132, 163-191, 502`
- **What I found:**
  Comparing `WeightUpdateCircuit.Define` (`internal/zkweight_circuit.go:150-196`) line-by-line against `WeightRelation` (`Theorem5Cryptography.lean:431-442`) shows three structural divergences and two stale Go comments:
  1. **Fixed arity not enforced in `WeightRelation`:** Go fixes `WeightGradientCount = 8` (`[8]frontend.Variable`), whereas `WeightRelation` (`Theorem5Cryptography.lean:432`) checks only `w.gradients.length = w.noise.length`, admitting length-0 (`[]`) or arbitrary-length witnesses.
  2. **Signed vs. unsigned arithmetic:** Go range-checks signed Q32.32 components in `[-2^63, 2^63 - 1]` via `ToBinary(c.Gradients[i] + 2^63, 64)` over BN254 `Fr` (`internal/zkweight_circuit.go:165, 187`), where negative gradients/noise are valid and `Gradients[i] + Noise[i]` can cancel across signs. `WeightRelation` uses `List Nat` with `< 2^63` (`Theorem5Cryptography.lean:358-361, 439-440`), which excludes negative components and cross-sign cancellation (`+g + (-n)`).
  3. **`TrainingSteps` width omitted:** `WeightWitness.TrainingSteps` is `uint32` (`internal/zkweight_circuit.go:131`), whereas Lean models `training_steps : Nat` with no `< 2^32` bound.
  4. **Stale public-input count in Go doc comments:** `internal/zkweight_circuit.go:29` ("six-element WeightStatement") and `:502` ("6 × 32-byte big-endian public inputs") were not updated when `NoiseNormBound` was added as the 7th public input (`weightProofHeader = 4 + 1 + 2 + 7*fr.Bytes` at line 465; `EncodeWeightProof` writes 7 field elements at lines 513–516).
- **Evidence:**
  Direct comparison of `internal/zkweight_circuit.go` lines 29, 88–96, 128–132, 163–191, 465, 502–516 against `proofs/LeanFormalization/Theorem5Cryptography.lean` lines 358–361 and 431–442.
- **Severity:** material
- **Suggested fix:**
  Narrow row 21 Notes to say "transcribes the non-negative magnitude projection of `WeightUpdateCircuit.Define`" (or add `w.gradients.length = 8`, `w.training_steps < 2 ^ 32`, and signed `Int` components in `[-2^63, 2^63)`), and update the two stale "six-element" / "6 × 32-byte" doc comments in `internal/zkweight_circuit.go:29, 502` to 7.

---

### F3 — Claim-boundary and public-surface documentation drift at HEAD (`fc3d6189641935080684adc96c125ce3ea6087a0`)

- **Claim under review:**
  Public claim-boundary consistency (`docs/CLAIM_BOUNDARY_V1.md`, `docs/AUDIT_ASSURANCE_STATUS.md`, `docs/AUDIT_RECRUITMENT.md`, `README.md`) and issue #786 Step 5 visibility requirements.
- **Where stated:**
  - `docs/AUDIT_ASSURANCE_STATUS.md:274`
  - `docs/AUDIT_RECRUITMENT.md:12, 48`
  - `docs/CLAIM_BOUNDARY_V1.md:18, 95-96, 103-105`
  - `README.md` (entire file, checked for AG-01 / AG-05 limits per issue #786 Step 5)
- **What I found:**
  1. **Stale `native_decide` declaration count (8 vs 11):** `docs/AUDIT_ASSURANCE_STATUS.md:274` and `docs/AUDIT_RECRUITMENT.md:12, 48` still state **eight** `native_decide`/`Lean.ofReduceBool` declarations, contradicting `README.md:175`, `docs/CLAIM_BOUNDARY_V1.md` §4 (v1.4), and `scripts/ci/check_native_decide_trust.py`, which all report **11 declarations / 15 syntactic occurrences across 6 files**.
  2. **Stale matrix-row count and float-test status in `docs/CLAIM_BOUNDARY_V1.md`:**
     - Line 18 cites `proofs/FORMAL_TRACEABILITY_MATRIX.md, 51 rows` while the matrix has **62 rows** (`scripts/ci/check_claim_counts.py`: `62 matrix rows`).
     - Lines 95–96 and 103–105 state that rows 2 (`neg_zero`) and 3 (`smallest_subnormal`) have `**no Go test yet**`, whereas `proofs/float_order_boundary_vectors.json` and `scripts/ci/check_float_order_vectors.py` confirm both are now covered (`TestMultiKrumSelect_FloatBoundaryNegZeroAccepted`, `TestMultiKrumSelect_FloatBoundarySmallestSubnormalAccepted`; `OK: 8 vectors, 8 backed by a Go test, 0 exported without one`).
  3. **AG-01 and AG-05 default-off limits absent from `README.md` (issue #786 Step 5):** `grep -niE "AG-01|AG-05|coherent.bias|output.binding|defaults off" README.md` returns **0 matches**. Per issue #786 Step 5, a reader landing on `README.md` cannot see that the AG-01 coherent-bias guard defaults OFF pending live validation and that AG-05 orchestrator aggregate output binding is behind a default-off flag.
- **Evidence:**
  - `grep -niE "AG-01|AG-05|coherent.bias|output.binding|defaults off" README.md` → 0 hits.
  - `python3.11 scripts/ci/check_claim_counts.py` → `claim count check passed: 62 matrix rows; 5 standing assumptions`.
  - `python3.11 scripts/ci/check_float_order_vectors.py` → `OK: 8 vectors, 8 backed by a Go test, 0 exported without one`.
  - `python3.11 scripts/ci/check_native_decide_trust.py` source scan → `15 real occurrence(s) in 6 file(s)`.
- **Severity:** material (F3.1 and F3.3 affect reviewer/reader trust on public claim surfaces; F3.2 is a benign under-claim / stale freeze note)
- **Suggested fix:**
  1. Update `docs/AUDIT_ASSURANCE_STATUS.md:274` and `docs/AUDIT_RECRUITMENT.md:12, 48` from "eight" to "eleven" (and consider extending `scripts/ci/check_claim_counts.py` to check `native_decide` counts across `docs/`).
  2. Add a concise "Current runtime limits" note to `README.md` stating plainly that the AG-01 coherent-bias guard defaults OFF and AG-05 aggregate output binding is behind a default-off flag (`MOHAWK_AGGREGATE_OUTPUT_BINDING`).
  3. In the next versioned amendment of `CLAIM_BOUNDARY_V1.md`, refresh the 51→62 row pointer and the float boundary Go-test column.

---

### F4 — Reproducibility / CI observations (`check_native_decide_trust.py` Python <3.10 crash; scheduled deep CI run failed at HEAD)

- **Claim under review:**
  Local reproducibility with `python3` (`docs/EXTERNAL_AUDIT_SCOPE.md` §1) and CI status at HEAD (issue #786 Step 4).
- **Where stated:**
  - `scripts/ci/check_native_decide_trust.py:273`
  - GitHub Actions runs on `main` at `fc3d6189641935080684adc96c125ce3ea6087a0`
- **What I found:**
  1. `scripts/ci/check_native_decide_trust.py:273` invokes `probe.write_text(..., encoding="utf-8", newline="\n")`. The `newline` keyword on `Path.write_text` was introduced in Python 3.10, so running with macOS system `python3` (3.9.6) fails with `TypeError: write_text() got an unexpected keyword argument 'newline'`. Running with Python 3.11 succeeds past that line.
  2. At commit `fc3d6189641935080684adc96c125ce3ea6087a0`, `Full Validation Scheduled Deep` (2026-12-28T06:01:00Z) concluded `failure`, while `Byzantine Forensics Weekly`, `Weekly Readiness Digest`, `Hierarchical BFT Statistical Sanity Check`, `Update Go Coverage Badge`, and `Update Release Performance Badge` all concluded `success`.
- **Evidence:**
  - `python3 scripts/ci/check_native_decide_trust.py` (Python 3.9.6) → `TypeError: write_text() got an unexpected keyword argument 'newline'`.
  - `gh run list -R rwilliamspbg-ops/Sovereign-Mohawk-Proto --branch main --limit 8` → `Full Validation Scheduled Deep`: `failure` at `fc3d6189641935080684adc96c125ce3ea6087a0`.
- **Severity:** low
- **Suggested fix:**
  Document Python ≥3.10 as required for `scripts/ci/` (or use `with probe.open("w", encoding="utf-8", newline="\n")`), and triage or note the waiver/fix for `Full Validation Scheduled Deep` on `fc3d6189641935080684adc96c125ce3ea6087a0`.

## 3. Checks performed

- `cd proofs && lake build` — **not run locally** (no local Lean 4 / `lake` binary on this host; Lean findings F1 and F2 were verified by direct source inspection of `proofs/Refinement/ZKCircuit.lean` and `proofs/LeanFormalization/Theorem5Cryptography.lean`).
- `#print axioms` spot-checks — **not run locally** (requires `lake`).
- `python3.11 scripts/ci/check_no_unsafe_placeholders.py` — **PASS** (`sorry placeholders detected: 0`; no `admit`, no `sorry`, no un-allowlisted `axiom`).
- `python3.11 scripts/check_refinement.py --lean proofs/Specification/System.lean --go internal/` — **PASS**.
- `python3.11 scripts/ci/check_theorem_runtime_consistency.py` — **PASS** (14 regex checks).
- `python3.11 scripts/ci/check_claim_counts.py` — **PASS** (62 matrix rows, 5 standing assumptions).
- `python3.11 scripts/ci/check_theorem_claims.py` — **PASS** (62 matrix rows, 62 manifest entries, 7 claim records).
- `python3.11 scripts/ci/check_axiom_free_wording.py` — **PASS** (131 files scanned, 0 allowlisted).
- `python3.11 scripts/ci/check_claim_boundary_enforcement.py` — **PASS**.
- `python3.11 scripts/ci/check_float_order_vectors.py` — **PASS** (8/8 vectors backed by Go tests).
- `python3.11 scripts/ci/check_float_order_assumptions.py` — **PASS**.
- `python3.11 scripts/ci/check_dp_epsilon_claims.py` — **PASS** (468 surfaces scanned).
- `python3.11 scripts/ci/lint_formal_proof_claims.py` — **PASS** (129 Lean files, 7 protected docs).
- `python3.11 scripts/ci/check_refinement_coverage.py` — **PASS** (22 covered surfaces).
- `python3.11 scripts/ci/check_markdown_links.py` — **PASS** (274 files).
- `scripts/ci/check_native_decide_trust.py` source scan — confirmed 15 syntactic `native_decide` occurrences across 6 allowlisted files (probe phase skipped due to missing local `lake`).
- Refinement bridge checked by hand — rows 21 and 22 (`internal/zkweight_circuit.go` ↔ `proofs/LeanFormalization/Theorem5Cryptography.lean` ↔ `proofs/Refinement/ZKCircuit.lean`).
- Runtime Go tests — **not run locally** (no local Go compiler on this host).

## 4. Claims I could NOT verify

- Full `lake build` compilation and `#print axioms` kernel probes (no local Lean 4 toolchain installed on this machine).
- Go unit/adversarial test execution (`go test ./...`) and `smp-zk-proofs` external Rust/Groth16 repository (issue #787).
- `Full Validation Scheduled Deep` failure root cause beyond confirming its `failure` conclusion via GitHub Actions metadata.
- Targets 1, 2, and 4 of `docs/EXTERNAL_AUDIT_SCOPE.md` §3 (discrete-log/Schnorr forking, Ed25519 UF-CMA, convergence/straggler bridges) and live multi-host / TPM hardware paths.

## 5. Notes for the maintainer

- The repository's claim-hygiene discipline (`CLAIM_BOUNDARY_V1.md`, `check_claim_counts.py`, `check_axiom_free_wording.py`, `theorem_weight_agreement_unrestricted_inconsistent`) made this audit unusually fast and clear — F1 was immediately visible specifically because the repo insists on writing load-bearing negative controls right next to conditional theorems.
- Extending `scripts/ci/check_claim_counts.py` to verify the `native_decide` declaration count (currently 11) across `docs/AUDIT_ASSURANCE_STATUS.md`, `docs/AUDIT_RECRUITMENT.md`, and `README.md`, and adding a lightweight vacuity check verifying that no standing assumption `structure` is contradicted by a negative control in the same module, would prevent F1 and F3.1 from recurring.
- **Attestation:** Typed-name attestation by Junhao Chen (`@yisuanwang`), SIGS, Tsinghua University, 2026-12-28 (not a cryptographic signature; covers only the stated scope and commit `fc3d6189641935080684adc96c125ce3ea6087a0`).
