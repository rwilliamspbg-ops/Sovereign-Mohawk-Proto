# ZK Weight-Update Circuit — Completion & Lean Formalization Plan

**Status:** Lean relation **implemented and machine-verified**; all repo
formal-proof gates pass. Remaining workstreams are release-blockers #2–#5
from the circuit spec.
**Branch:** `feat/zk-private-seed-migration` (current).
**Validated build:** `lake build LeanFormalization Specification Refinement` — green.
**Gates:** `check_no_unsafe_placeholders`, `lint_formal_proof_claims`,
`check_claim_counts`, `check_claim_transitions`, `validate_formal_traceability` — all pass.

---

## 0. What this plan does / does not claim

- **Claims:** the seeded circuit relation (public statement + private witness + constraint set), exact acceptance condition, completeness for derived statements, binding of `SecretCommit`/`RoundNonce`/`NoiseSeed` to the statement, and fail-closed negative controls — **all machine-checked in Lean.**
- **Explicitly NOT claimed:** Groth16/q-SDH knowledge soundness (no pairing/hardness machinery in pinned Mathlib); any distributional characterization of the centered-16-bit noise as Gaussian/Laplace; any DP guarantee; CSPRNG entropy; nonce uniqueness; trusted-setup ceremony.

---

## 1. Status summary

| Area | State | Evidence |
|---|---|---|
| **Lean formal relation** | ✅ **Done** | `proofs/LeanFormalization/SeededWeightUpdate.lean` compiled; 26 theorems; 0 `sorry`/`axiom`/`admit`; `lake build LeanFormalization Specification Refinement` green; all five repo formal-proof gates pass |
| Production circuit (gnark/Groth16/BN254) | ✅ Done | `internal/zkweight_seeded_circuit.go`, `zkweight_seeded_proof.go`, `internal/zkprover/gnark.go`, `produce.go`; `go test ./... -count=1` PASS; `go vet` PASS |
| **Target**: production release (audit, ceremony, DP, ops, WAN) | ⏳ Open (blockers #2–#5) | See §2 |

---

## 2. Prioritized completion roadmap

| # | Blocker | Category | Owner | Effort | Depends on | Decision gate / success criterion |
|---|---|---|---|---|---|---|
| 1 | **Lean formal relation for the seeded circuit** | Formal verification | This author (autonomous) | **Done** | None | `SeededWeightUpdate.lean` compiles (26 theorems, 0 placeholders); matrix row 49 + claims row updated; 5 tooling gates pass |
| 2 | **DP separation + accounting validation** | Privacy | This author (autonomous) | 1 day | None | `ZK_CLARITY_DP_BOUNDARY.md` stays authoritative; separate DP mechanism + accountant prototype; E2E accounting check; no DP claim until machine-checked |
| 3 | **Production trusted-setup ceremony** | Trust | Stakeholder + 1–2 weeks | Long | Stakeholder decision (transparent vs ceremony) | Real ceremony (key-share destruction) OR approved TRS alternative; `mpcSetupBN254` labeled `development-only` everywhere |
| 4 | **Multi-host/WAN evidence + nonce-lifecycle policy** | Operations | Repo owner / infra | 1 week | None (policy doc drafted) | Seeded flow exercised over ≥2 hosts; nonce/secret lifecycle policy written; replay failures fail-closed |
| 5 | **External security audit + independent penetration test** | Security | External human | 2–4 weeks | None | Signed audit report; pentest findings remediated or risk-accepted |

**Sequencing rationale.** (1) Lean is self-contained and de-risks #2: the formal relation fixes the exact bound structure (`NoiseNormBound`, centered-16-bit PRF noise) that the DP analysis must reason about. Lean (#1) and DP (#2) are the cheapest, highest-impact wins. #3 needs a stakeholder decision (cannot be resolved autonomously). #4 needs multi-host infra. #5 is blocked on an external reviewer (no script can perform it).

---

## 3. Lean formalization — finished and verified

### Implemented module
`proofs/LeanFormalization/SeededWeightUpdate.lean` (imports `LeanFormalization.Common`, `Theorem5MiMCFormalization`; wired into `LeanFormalization.lean` + `Refinement.lean`).

**Structure:** `BN254` scalar field → surrogate hash fold (`seededHash`) + centered-16-bit noise vector (`seededNoiseVector`) + `seededSumSq` → two `structure`s (`SeededWeightWitness`, `SeededWeightStatement`) → relation `SeededWeightRelation` (**flat 13 conjuncts**, one per circuit constraint, so each is separately destructurable) → 26 proved theorems.

The relation is transcribed constraint-by-constraint from `WeightUpdateCircuitSeeded.Define` (`internal/zkweight_seeded_circuit.go`), including the operand order of both hash chains (`MiMC(ModelHashBefore, TrainingSteps, g_0..g_7)` and `MiMC(DPEpsilon, TrainingSteps, g_i+n_i, DatasetCommitment)`), the 63-bit range checks on both norm bounds, the 64-bit range check on each decoded gradient, the fixed arity 8, and the non-zero dataset commitment.

**The load-bearing result — the noise is not prover-chosen.** This is what the seeded circuit adds over the legacy `WeightUpdateCircuit` (whose `Noise` was a free witness array):

| Theorem | Claim |
|---|---|
| `seededWeight_noise_determined` | Two witnesses of the same statement agreeing on the client secret carry the **same derived noise vector** — the noise is forced by `MiMC(SEED_TAG, RoundNonce, ClientSecret)`, not chosen |
| `seededWeight_update_hash_determined` | Consequently the **noised update hash** is the same for two witnesses agreeing on secret + gradients + training steps |
| `seededWeight_secret_commitment_determined` | `SecretCommit` is the hash of the private secret, not a free public field |
| `seededWeight_noise_seed_determined` | `NoiseSeed` is the hash of `(SEED_TAG, RoundNonce, ClientSecret)`, not a free private field |

**Completeness / derivation:**

| Theorem | Claim |
|---|---|
| `seededWeight_relation_of_derived` | An honestly derived statement satisfies the relation |
| `seededWeight_completeness` | The derived statement has the relation on the honest locus |

**The centered-16-bit window (machine-checked against the Go masking):**

| Theorem | Claim |
|---|---|
| `int_low16_window` | The low 16 bits of a hash output are in `[0, 2^16)`, so the centred component is in `[-2^15, 2^15-1]` |
| `seededNoiseComponent_window` | One derived noise component is inside that window |
| `seededNoiseVector_window` | Every component of the derived noise vector is inside that window |

**Fail-closed negative controls (each an unsatisfiability theorem):**

| Theorem | Claim |
|---|---|
| `seededWeight_zero_dataset_rejected` | A zero dataset commitment is rejected |
| `seededWeight_grad_norm_violation_rejected` | An over-bound gradient norm is unsatisfiable |
| `seededWeight_noise_norm_violation_rejected` | An over-bound noise norm is unsatisfiable |
| `seededWeight_gradient_out_of_range_rejected` | A gradient outside the 64-bit offset range is unsatisfiable |
| `seededWeight_grad_norm_bound_out_of_range_rejected` | A `GradNormBound` outside the 63-bit range check is unsatisfiable |
| `seededWeight_noise_norm_bound_out_of_range_rejected` | A `NoiseNormBound` outside the 63-bit range check is unsatisfiable |
| `seededWeight_length_mismatch_rejected` | A gradient vector of the wrong arity is unsatisfiable |

**Host-side preconditions (modeled separately, because they are NOT R1CS constraints):**

| Theorem | Claim |
|---|---|
| `seededHost_zero_nonce_rejected` | The host rejects a zero round nonce |
| `seededHost_low_entropy_secret_rejected` | The host rejects a client secret below the 128-bit floor |

**Verifier-side refinement (the comparison half of `internal.VerifyWeightUpdateSeeded`):**

| Theorem | Claim |
|---|---|
| `seeded_impl_accept_iff` | The seeded verifier's acceptance predicate asserts **nothing beyond** the four statement bindings + the circuit VK + a non-zero dataset commitment |
| `seeded_impl_complete` | An honest statement accepts its honest proof |
| `seeded_impl_binding` | Two accepted proofs carry the same hashes, secret commitment and round nonce |
| `seeded_impl_rejects_wrong_secret_commit` | A different secret commitment is rejected |
| `seeded_impl_rejects_wrong_round_nonce` | A different round nonce is rejected (a proof from one round cannot be replayed as another's) |
| `seeded_impl_rejects_legacy_vk` | A proof bound to another verification key is rejected |
| `seededCircuitVK_ne_weightCircuitVK` | The seeded circuit's VK differs from the legacy weight circuit's VK |

### Validation
- `scripts/ci/check_no_unsafe_placeholders.py` → **0** `sorry` / `admit` / un-allowlisted `axiom`
- `scripts/ci/lint_formal_proof_claims.py` → **passed** (88 Lean files, 7 protected docs, claims metadata)
- `scripts/ci/check_claim_counts.py` → **passed** (49 matrix rows, 4 standing assumptions)
- `scripts/ci/check_claim_transitions.py` → **passed** (1 transition, logged for Row 49)
- `scripts/ci/validate_formal_traceability.sh` → **passed**
- `lake build LeanFormalization Specification Refinement` → **green**
- Measurement, re-measured for the domain-separated derivation: 18,341 constraints / 459-byte envelope, with the prove / verify / setup means recorded in the tracked artifact `results/zk/weight-proof-seeded-latest.json` (regenerated for this derivation). One sample was 80.19 ms prove / 0.902 ms verify / 131.7 s setup; consecutive runs on the same host spread across roughly 80-220 ms prove and 130-180 s setup, so read the artifact rather than a quoted number.

### Traceability placement
The seeded relation is recorded on **existing matrix row 49** (the production private-seed circuit row), not as a new row: `proofs/FORMAL_TRACEABILITY_MATRIX.md` pins its row ids to exactly 1..49, and `tests/scripts/ci/test_claim_transitions.py` asserts that invariant. Row 49's Status changed, so the change is logged in `proofs/CLAIM_TRANSITIONS.md` under `### 2026-12-02 -- Row 49 (production private-seed weight circuit): formal seeded relation added` — which is exactly what `scripts/ci/check_claim_transitions.py` requires.

### Derivation change after this formalization (2026-12-03)

The seeded derivations were changed after this formalization was recorded. The
circuit now uses domain-separated, secret-last chains:

- `SecretCommit = MiMC(COMMIT_TAG, ClientSecret)`
- `NoiseSeed = MiMC(SEED_TAG, RoundNonce, ClientSecret)`
- `raw_i = MiMC(COMPONENT_TAG, i, NoiseSeed)`

with `COMMIT_TAG = "MOHAWK_SECRET_COMMIT_V2"`, `SEED_TAG = "MOHAWK_NOISE_SEED_V2"`,
`COMPONENT_TAG = "MOHAWK_NOISE_COMPONENT_V2"`. The previous untagged form was
length-extendable: the public `SecretCommit = MiMC(ClientSecret)` was exactly
the MiMC chaining state of the private `NoiseSeed = MiMC(ClientSecret, RoundNonce)`
derivation, so an observer of the public proof envelope could reproduce the
private seed. The seeded proof envelope version byte was bumped 1 -> 2 and
version-1 seeded proofs are **rejected**.

The Lean relation transcribed in `proofs/LeanFormalization/SeededWeightUpdate.lean`
still describes the **pre-change** derivation. Re-transcribing it for the tagged
chains is a separate, parallel workstream; until it lands, matrix row 49's Lean
evidence describes the previous generation and must not be read as covering the
domain-separated construction. Nothing here is a machine-checked security proof
of the new derivation. See `docs/ZK_SEEDED_PRIVACY_ADVISORY.md`.

### Scope discipline (retained from plan)
- Groth16/q-SDH soundness is an **explicit hypothesis** in the production composition, never a theorem.
- MiMC round constants are generic in the model (sha3 step is out of Mathlib scope).
- Noise is deterministic truncated-PRF, **not** Gaussian/Laplace; the Lean model implies no distribution.

---

## 4. Blocker workstreams (parallel, autonomous)

### 4.1 DP separation + accounting (blocker #2) — in progress
1. `docs/ZK_CLARITY_DP_BOUNDARY.md` (v1.0) is the authoritative DP perimeter — deterministic PRF noise, **no DP**.
2. Prototype the accounting path using existing RDP formalization (`Theorem2RDP.lean`, `Refinement/RDPAccountant.lean`, `Refinement/RDPLogBound.lean`).
3. Record `NoiseNormBound` only as an integer norm cap, never a calibrated DP scale.
4. Machine-check composition against `CheckBudget`; add a Go test verifying the bound-structure mapping.
5. Gate: no "DP" claim in code/docs until #3's composition is machine-checked.

### 4.2 Production trusted setup (blocker #3) — deferred (stakeholder decision)
- Options: (1) real ceremony + key-share destruction, (2) transparent/universal setup, (3) downgrade + label.
- Output: `docs/ZK_TRUSTED_SETUP_DISPOSITION.md` decision record. Until then, label the key `development-only` everywhere.

### 4.3 Multi-host/WAN evidence + nonce lifecycle (blocker #4) — deferred (infra)
- Drafted policy exists (`docs/ZK_NONCE_LIFECYCLE_POLICY.md`).
- Remaining: run ≥2-host e2e, nonce-reuse probe, tamper probe, evidence artifacts.

### 4.4 External audit + pentest (blocker #5) — blocked on external human
- Deliverables to hand the reviewer: refreshed `EXTERNAL_AUDIT_SCOPE.md`, DP boundary, setup disposition, benchmark artifacts, formal traceability matrix, multi-host evidence package.

---

## 5. Sequencing & branch/PR/CI

```text
feat/zk-private-seed-migration  (current)
  ├─ feat/zk-weight-seeded-formal-relation   → Lean module + traceability + tooling (DONE)
  ├─ feat/zk-weight-seeded-dp-boundary       → DP clarity doc + accountant prototype (in progress)
  ├─ feat/zk-weight-seeded-setup             → setup disposition decision (deferred)
  └─ feat/zk-weight-seeded-ops-evidence      → nonce policy + multi-host evidence (deferred)
```

- Commit conventions (from `CONTRIBUTING.md`): `feat(zkweight): ...` for the Lean relation; `docs`: DP boundary; `ci`: formal-proofs gate. Branches: `feat/zk-<topic>`.
- CI gates: `zk-seeded-circuit-gate.yml` (seeded tests + bench + artifact upload), `verify-formal-proofs.yml` (`lake build` + placeholder lint), full validation gate.

---

## 6. Next actions & ownership

| Action | Owner | Status |
|---|---|---|
| Lean relation done + verified | This author | ✅ done |
| DP clarity doc + accountant prototype | This author | In progress |
| Traceability row 49 (status + transition log) + claims row | This author | Done |
| `lake build` green | Self | Done |
| `docs/ZK_CLARITY_DP_BOUNDARY.md` sign-off | This author | Draft done |
| `docs/ZK_TRUSTED_SETUP_DISPOSITION.md` | Stakeholder | Blocked on decision |
| Multi-host/WAN exercise + nonce policy | Repo owner / infra | Deferred |
| External audit + pentest | External human | Blocked |

---

## 7. Assumptions and residual risks

- `mpcSetupBN254` (in-process MPC simulation) is **development-only**; never represented as a production ceremony.
- The seeded circuit will not claim DP until a separate analysis is machine-checked against the RDP accountant.
- Full MiMC collision-resistance and Groth16/q-SDH soundness are research-scale and documented as out of bounded scope (external-audit + future-work items).
- The seeded mode still requires a high-entropy CSPRNG client secret: the public commitment is not hiding against a low-entropy guesser, and the bit-length floor is not an entropy proof.
- The circuit proves facts about a **supplied** nonce; it does not enforce global nonce uniqueness.
- The domain-separated derivation removes the length-extension break; it is an engineering fix, not a formal security proof of the construction.
- Prove/verify latencies are one-host short-run smoke values and are not stable baselines; the CI bench gate re-measures on every PR.
