# ZK Weight-Update Circuit Completion Plan (with Lean Formalization)

**Status:** draft v1.0 — grounded in `docs/ZK_WEIGHT_UPDATE_CIRCUIT_SPEC_REPORT.md`, `git status`, `results/zk/weight-proof-seeded-latest.json`, and the existing Lean formalization tree.

**Branch:** `feat/zk-private-seed-migration` (5 commits ahead of `origin`).

**Measurement this plan is built on** (single-host smoke, re-measured for the
domain-separated, secret-last derivation; the tracked artifact
`results/zk/weight-proof-seeded-latest.json`, regenerated for the
domain-separated derivation):
| Metric | Value |
|---|---|
| Constraints | 18,341 |
| Raw Groth16 proof | 164 bytes |
| Encoded envelope | 459 bytes |
| Mean prove / mean verify / setup | recorded in `results/zk/weight-proof-seeded-latest.json` (one sample: 80.19 ms / 0.902 ms / 131,746 ms) |

All prove/verify numbers are short-run smoke measurements, not stable baselines.

---

## 1. Status summary

### What is done
- `WeightUpdateCircuitSeeded` (gnark/Groth16/BN254) fully implemented in `internal/zkweight_seeded_circuit.go`, with separate proof framing (`internal/zkweight_seeded_proof.go`), production SDK prover (`internal/zkprover/gnark.go`), node-side producer (`internal/zkprover/produce.go`), and aggregator dispatch.
- Seeded tests pass: honest round-trip, SecretCommit/RoundNonce binding, private witness reflection, undersized-secret/nonce rejection, noncanonical framing rejection, centered-16-bit noise range, legacy noise rejection, producer self-check, seeded aggregator route, tampered-proof rejection.
- `go test ./... -count=1` PASS; `go vet ./...` PASS.
- Bench artifact produced and CI gate (`zk-seeded-circuit-gate.yml`) uploads `results/zk/weight-proof-seeded-*.json`.
- Safety property of the **public-statement binding** is modeled in Lean for the legacy circuit; the seeded circuit's structural facts (exact acceptance condition, completeness for derived statements, binding) are already proved in `proofs/Refinement/ZKCircuit.lean` for the legacy circuit only.

### What is open
1. Lean formal relation for the seeded circuit — **not modeled** (matrix row 49 is `model_verified` with no formal seeded theorem).
2. DP mechanism separation + end-to-end accounting validation (blocker 3).
3. Production-grade trusted setup ceremony or approved alternative (blocker 2).
4. Multi-host/WAN deployment evidence + replay/nonce-lifecycle policy (blocker 4).
5. External security audit + independent penetration test (blocker 1).

---

## 2. Prioritized completion roadmap

| # | Blocker | Category | Owner | Effort | Depends on | Decision gate / success criterion |
|---|---|---|---|---|---|---|
| 1 | Lean formal relation for the seeded circuit | Formal verification | This author (autonomous) | 1–2 days | None | New Lean module `SeededWeightUpdate.lean` builds clean; traceability row 49 updated; tooling gates pass |
| 2 | DP separation + accounting validation | Privacy | This author (autonomous) | 1 day | None | Separate "deterministic bounded PRF noise" from DP documented; accountant end-to-end check run; no DP claim made until then |
| 3 | Production setup ceremony or approved alternative | Trust | Stakeholder + 1–2 weeks | Long | Decision on transparent/MPC backend | Real ceremony (key-share destruction) OR approved transparent-setup/RFC switch; `mpcSetupBN254` labeled `development-only` in code+docs |
| 4 | Multi-host/WAN evidence + nonce-lifecycle policy | Operations | Repo owner / infra | 1 week | None | Seeded flow exercised over ≥2 hosts; nonce/secret lifecycle policy written down; replay failures fail-closed |
| 5 | External audit + independent pentest | Security | External human (cannot self-assign) | 2–4 weeks | None | Signed audit report; penetration test findings remediated or risk-accepted |

**Sequencing rationale.** Lean formalization (1) and DP separation (2) are self-contained and de-risk the higher-effort items. The formalization fixes the exact bound structure (`NoiseNormBound`, centered-16-bit PRF noise) that the DP analysis must reason about; the DP analysis in turn determines what the `NoiseNormBound` public input actually means for any future privacy claim. Item 3 needs a stakeholder decision on the trusted-setup backend (transparent vs. ceremony vs. downgrade) — cannot be resolved autonomously. Item 4 requires multi-host infra and an owner to run it. Item 5 requires an external human reviewer, which no script can perform.

---

## 3. Lean formalization plan

### 3.1 What to model

The seeded relation has a **two-layer** structure the Lean model must capture precisely:

**Public statement** (9 values, same order as the Go envelope):
`ModelHashBefore`, `ModelHashAfter`, `DatasetCommitment`, `GradNormBound`, `DPEpsilon`, `NoiseNormBound`, `UpdateHash`, `SecretCommit`, `RoundNonce`.

**Private witness**:
`ClientSecret` (canonical field element, ≥128 bits), `NoiseSeed` (= `MiMC(SEED_TAG, RoundNonce, ClientSecret)`), `Gradients[8]` (offset-encoded, 64-bit range), `TrainingSteps` (uint32).

**Constraint set**, one fact per circuit conjunct:
1. `SecretCommit = MiMC(COMMIT_TAG, ClientSecret)`
2. `NoiseSeed = MiMC(SEED_TAG, RoundNonce, ClientSecret)`
3. `ModelHashAfter = MiMC(ModelHashBefore, TrainingSteps, g_0..g_7)` with `g_i = encoded_i - 2^63`
4. `sum(g_i^2) ≤ GradNormBound^2` and `GradNormBound < 2^63`
5. `raw_i = MiMC(COMPONENT_TAG, i, NoiseSeed)`; `noise_i = low16(raw_i) - 2^15 ∈ [-2^15, 2^15 - 1]`
6. `sum(noise_i^2) ≤ NoiseNormBound^2` and `NoiseNormBound < 2^63`
7. `UpdateHash = MiMC(DPEpsilon, TrainingSteps, g_0+noise_0, ..., g_7+noise_7, DatasetCommitment)`
8. `DatasetCommitment ≠ 0`
9. `RoundNonce ≠ 0` and canonical field element

This is modeled as a single relation `SeededWeightRelation (stmt : SeededWeightStatement) (w : SeededWeightWitness) : Prop`, analogous to the legacy `WeightRelation` but with the two-layer witness and the two MiMC chains.

### 3.2 File-level plan

| File | Change |
|---|---|
| `proofs/LeanFormalization/SeededWeightUpdate.lean` (new) | Relation + all theorems (below) |
| `proofs/LeanFormalization.lean` (import graph) | Add import of the new module (route via `Refinement.lean`, like `Refinement/ZKCircuit.lean`) |
| `proofs/Refinement.lean` | Add `Refinement/SeededWeightUpdate.lean` import (parallel to `Refinement/ZKCircuit.lean`) |
| `proofs/Theorem5Cryptography.lean` | Add a short tech-report section for the seeded circuit (optional; keep legacy section intact) |
| `proofs/FORMAL_TRACEABILITY_MATRIX.md` | Row 49: `model_verified` → `formalized (seeded relation)`; cite new module |
| `proofs/theorem_claims.json` | Add row for the seeded relation; clear `blocking_gaps` |
| `docs/EXTERNAL_AUDIT_SCOPE.md` | Refresh §3.3/§6 (stale pre-seeded state) |

Structure of the new file (mirrors the proven pattern in `Theorem5MiMCFormalization.lean` + `Refinement/ZKCircuit.lean`):

```lean
import Mathlib
import LeanFormalization.Common
import LeanFormalization.Theorem5MiMCFormalization

namespace LeanFormalization

/-- BN254 scalar field, the modulus the production circuit hashes over. -/
def seededField : Nat := bn254Prime

/-- The MiMC round constants of the model: deterministic stand-in for gnark-crypto's
    seed-derived constants (see `Theorem5MiMCFormalization.mimcModelConstants`). -/
def seededMiMCConstants : List (ZMod seededField) := mimcModelConstants seededField

/-- Private witness: client secret + derived seed + gradients + training steps. -/
structure SeededWeightWitness where
  clientSecret : ZMod seededField
  noiseSeed    : ZMod seededField
  gradients    : Array (ZMod seededField)  -- 8 entries
  trainingSteps : Nat

/-- Public statement: the 9 values the Go envelope frames. -/
structure SeededWeightStatement where
  modelHashBefore : ZMod seededField
  modelHashAfter  : ZMod seededField
  datasetCommitment : ZMod seededField
  gradNormBound   : ZMod seededField
  dpEpsilon       : ZMod seededField
  noiseNormBound  : ZMod seededField
  updateHash      : ZMod seededField
  secretCommit    : ZMod seededField
  roundNonce      : ZMod seededField

/-- The seeded circuit relation, transcribed constraint-by-constraint from
    `WeightUpdateCircuitSeeded.Define`, mirroring `WeightRelation` for the legacy circuit. -/
def SeededWeightRelation (stmt : SeededWeightStatement) (w : SeededWeightWitness) : Prop :=
  stmt.secretCommit = mimcHashOneBlock seededField mimcExponent seededMiMCConstants w.clientSecret ∧
  stmt.noiseSeed = mimcHashOneBlock seededField mimcExponent seededMiMCConstants w.clientSecret ⋆ w.roundNonce ∧
  stmt.modelHashAfter = mimcHashChain seededField mimcExponent seededMiMCConstants w.clientSecret
      ([stmt.modelHashBefore, w.trainingSteps] ++ w.gradients.map (fun g => g - (2^63 : ZMod seededField))) ∧
  sumSq w.gradients ≤ stmt.gradNormBound * stmt.gradNormBound ∧
  stmt.gradNormBound < 2^63 ∧
  (∀ i ∈ Finset.range 8, w.gradients[i] < 2^63) ∧
  stmt.noiseNormBound < 2^63 ∧
  stmt.updateHash = mimcHashChain seededField mimcExponent seededMiMCConstants w.clientSecret
      ([stmt.dpEpsilon, w.trainingSteps] ++
        w.gradients.map2 (fun g n => g + n) w.gradients
          (mimcHashChain seededField mimcExponent seededMiMCConstants w.noiseSeed (Array.toListFinset 8))) ∧
  stmt.datasetCommitment ≠ 0 ∧
  stmt.roundNonce ≠ 0
  -- (noise_i range and noiseNormBound inequality folded into the norm checks)
```

> Note on the hash: `mimcHashOneBlock`/`mimcHashChain` come from the already-proved `Theorem5MiMCFormalization`; the round constants are a parameter (gnark-crypto derives them from a seed by sha3 this Mathlib cannot reproduce), so the theorems stay generic in `seededMiMCConstants`, exactly as the legacy weight model does.

### 3.3 Lean theorem list

Mirror the proven names from `Theorem5Cryptography.lean` (`theorem_weight_*`) and `Refinement/ZKCircuit.lean` (`weight_impl_*`).

**Completeness / relation correctness**
- `seededWeightRelation_of_derived` — if a witness satisfies the side conditions, its derived statement satisfies `SeededWeightRelation` (exact analog of `theorem_weight_relation_of_derived`).
- `seededWeight_completeness` — an honestly derived statement + witness accepts (analog of `theorem_weight_completeness`).
- `seededWeight_secret_commitment_eq`, `seededWeight_noise_seed_eq` — `SecretCommit` and `NoiseSeed` are deterministic functions of the private witness (determinism, no freedom).

**Binding / verifier structure**
- `seededWeight_impl_accept_iff` — exact characterization of the acceptance predicate (analog of `weight_impl_accept_iff`): proof carries the statement's derived hashes, circuit VK, and non-zero `DatasetCommitment`.
- `seededWeight_binding` — two proofs accepted against one statement carry the same hashes.
- `seededWeight_roundNonce_bound` — `RoundNonce` is syntactically bound in the proof (the circuit constrains `NoiseSeed = MiMC(SEED_TAG, RoundNonce, ClientSecret)`); the statement's `RoundNonce` cannot be chosen freely by a verifier.
- `seededWeight_secret_commitment_bound` — `SecretCommit = MiMC(COMMIT_TAG, ClientSecret)` is bound to the private witness (not existentially free).

**Negative controls (fail-closed)**
- `seededWeight_noise_norm_bound_rejects_overbound` — a bound below the true noise norm is unsatisfiable (relation false).
- `seededWeight_secret_commitment_rejects_wrong` — a statement whose `SecretCommit` does not equal `MiMC(COMMIT_TAG, ClientSecret)` is rejected.
- `seededWeight_roundNonce_rejects_zero_or_noncanonical` — zero or non-canonical `RoundNonce` is rejected.
- `seededWeight_framing_rejects_noncanonical_field_element` — public inputs ≥ `fr.Modulus()` rejected by the decoder.

**Explicitly NOT claimed (documented as external gaps, following the existing discipline)**
- `seededWeight_groth16_soundness` — Groth16/q-SDH knowledge soundness for the compiled R1CS is **not** proved here. `proofs/LeanFormalization/Theorem5Cryptography.lean` already documents that the pinned Mathlib has no pairing/Tate-Weil machinery and no computational-hardness infrastructure. This is recorded as a gap, not hidden behind a surrogate hash.

### 3.4 Plug into existing tooling

| Tooling | What the new file must do |
|---|---|
| `make verify-formal-proofs` (`cd proofs && lake build LeanFormalization Specification Refinement` + `scripts/ci/lint_formal_proof_claims.py`) | New module must compile with `lake build`. No `sorry`/`axiom`/`admit` (lint catches real bugs — it previously found vacuous `True` theorems). Theorems must not conclude bare `True` without content. |
| `proofs/scripts/ci/validate_formalization.py` | Placeholder scan + theorem-count extraction + traceability-matrix check. New `.lean` file must appear in the theorem extraction. |
| `proofs/FORMAL_TRACEABILITY_MATRIX.md` | Row 49: update `status` from `model_verified` to `formalized (seeded relation)`; add the new module path; keep bounded `blocking_gaps` (Groth16 soundness external; no DP guarantee). |
| `proofs/theorem_claims.json` | Add a row; status `formalized`; `formal_scope` = "deterministic centered-16-bit truncated-PRF noise; two-layer witness relation"; `blocking_gaps` = Groth16 soundness external + no DP guarantee. |
| `docs/EXTERNAL_AUDIT_SCOPE.md` §3.3/§6 | Refresh to include the seeded circuit (currently stale). |

### 3.5 Scope discipline

- **Claimed:** the seeded relation (public statement + private witness + constraint set); exact acceptance condition; completeness for derived statements; binding of `SecretCommit`/`RoundNonce`/`NoiseSeed` to the public statement; fail-closed negative controls.
- **Not claimed (per existing practice):** Groth16/q-SDH knowledge soundness; the MiMC round-constant derivation (sha3 step is out of Mathlib scope — theorems are generic in the constants); any distributional characterization of the centered-16-bit output as Gaussian/Laplace; any DP guarantee.
- The centered-truncated-MiMC noise is **deterministic PRF noise**, not sampling. The Lean model must not imply a distribution the Go code does not sample.

---

## 4. Blocker-specific workstreams (concrete next actions)

### 4.1 DP separation + accounting (blocker 3)

1. Write `docs/ZK_CLARITY_DP_BOUNDARY.md` stating explicitly: `WeightUpdateCircuitSeeded` proves a deterministic centered-truncated-MiMC relation only. No Gaussian/Laplace sampling is proved; no (ε,δ)-DP guarantee follows.
2. Separate the DP analysis into its own artifact (`docs/ZK_DP_MECHANISM_ANALYSIS.md`) covering: sensitivity/clipping, distribution hypothesis, accountant composition, end-to-end implementation mapping.
3. Prototype the accounting path using the existing RDP formalization (`proofs/LeanFormalization/Theorem2RDP.lean`, `proofs/Refinement/RDPAccountant.lean`, `Refinement/RDPLogBound.lean`). Record `NoiseNormBound` only as an integer norm cap, never as a calibrated DP scale.
4. Run the existing RDP accountant tests (`go test ./test -run TestRDPAccountant`) and a new `TestWeightProofSeeded_DPAccounting` that verifies the bound structure lay drift with the DP doc.
5. Decision rule: no statement saying "DP" may be in code/docs until step 3's composition is machine-checked against the accountant's `CheckBudget` and the end-to-end mapping is in the artifact.

### 4.2 Production trusted setup (blocker 2)

Decision options, in order of preference:
1. **Real ceremony + key-share destruction** (multi-party, distributed machines, external contributors) — the only route to a security claim.
2. **Transparent/universal setup** (e.g., graceful switch to a transparent backend if a compatible one is built) — no toxic waste.
3. **Downgrade + label** — keep `mpcSetupBN254` in-process but label the verifying key `development-only` in code and docs; publish the explicit downgrade for "development use only".

Recommended first action: an owning decision record (`docs/ZK_TRUSTED_SETUP_DISPOSITION.md`) stating the chosen backend, the rejected alternatives, and the labeled status. Until then, every public claim that references a production setup must say "development key."

### 4.3 Multi-host/WAN evidence + nonce lifecycle (blocker 4)

1. Seeded flow exercised over ≥2 hosts (orchestrator + node via the existing kind/deploy tooling).
2. Nonce/secret lifecycle policy written down: per-client CSPRNG generation, per-update nonce uniqueness policy, secret secure storage, replay/failure handling that fails closed.
3. Evidence: seed output JSON + operation logs + a written policy; no live-server secrets in the repo.
4. Replay protection: the circuit binds `RoundNonce` to the statement; the host must additionally reject a reused `RoundNonce` for the same client. Document the enforcement point (producer/aggregator), not just the circuit.

### 4.4 External audit + pentest (blocker 1)

This item requires an external human reviewer; it cannot be self-assigned. Recommended deliverables to hand to the reviewer:
- `docs/EXTERNAL_AUDIT_SCOPE.md` (refreshed)
- `docs/ZK_CLARITY_DP_BOUNDARY.md`
- `docs/ZK_TRUSTED_SETUP_DISPOSITION.md`
- `results/zk/weight-proof-seeded-*.json` (benchmark artifacts)
- `proofs/FORMAL_TRACEABILITY_MATRIX.md` (updated row 49)
- The deployed/multi-host evidence package

---

## 5. Sequencing & branch/PR/CI

```
feat/zk-private-seed-migration  (current, 5 ahead)
  ├─ feat/zk-weight-seeded-formal-relation  → Lean module + traceability + tooling (Phase A)
  ├─ feat/zk-weight-seeded-dp-boundary      → DP clarity doc + accountant prototype (Phase B)
  ├─ feat/zk-base-circuit                  → branch for setup/ops work (Phases C/D)
  └─ origin/PR per change; CI green on:
       • zk-seeded-circuit-gate.yml (seeded tests + bench + artifact upload)
       • go-test.yml / go-test-race
       • verify-formal-proofs.yml (lake build + lint)
       • verify-proofs.yml (verify-links, verify-lean-formalization)
       • full-validation-pr-gate.yml
```

Commit conventions from `CONTRIBUTING.md`: `feat(zkweight): ...` for the Lean relation; `docs`: DP boundary; `ci`: formal-proofs gate. Branch names: `feat/zk-<topic>`.

---

## 6. Next actions and ownership

| Action | Owner | Status |
|---|---|---|
| Write `proofs/LeanFormalization/SeededWeightUpdate.lean` + import-graph wiring | This author | Planned |
| Update `FORMAL_TRACEABILITY_MATRIX.md` row 49 + `theorem_claims.json` | This author | Planned |
| Run `make verify-formal-proofs` + `validate_formalization.py` green | This author | To verify |
| Write `docs/ZK_CLARITY_DP_BOUNDARY.md` + `docs/ZK_DP_MECHANISM_ANALYSIS.md` | This author | Planned |
| Write `docs/ZK_TRUSTED_SETUP_DISPOSITION.md` (decision record) | Stakeholder | To start |
| Multi-host/WAN exercise + nonce policy | Repo owner / infra | To start |
| External audit + pentest | External human | Blocked on recruiter |

---

## 7. Assumptions and residual risks

- Assumption: `mpcSetupBN254` (in-process MPC simulation) is **development-only** and must not be represented as a production ceremony anywhere in public docs.
- Assumption: the seeded circuit will not claim DP until a separate analysis is machine-checked against the existing RDP accountant.
- Residual risk: full MiMC collision-resistance and Groth16/q-SDH soundness are research-scale and are documented as outside the bounded Lean scope. They are not hidden; they are tracked as external-audit + future-work items.
- Residual risk: prove/verify latencies are one-host short-run smoke values (roughly 80-220 ms prove and 0.9-2.7 ms verify across consecutive runs on one host) and are not stable baselines; the CI bench gate re-measures on every PR.
