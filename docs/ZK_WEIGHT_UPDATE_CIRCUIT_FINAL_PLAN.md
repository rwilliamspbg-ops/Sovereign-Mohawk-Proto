# ZK Weight-Update Circuit: Completion Plan (Lean Formalization)

**Status:** verified v2.0 — prepared against `docs/ZK_WEIGHT_UPDATE_CIRCUIT_SPEC_REPORT.md`,
`docs/ZK_WEIGHT_UPDATE_COMPLETION_PLAN.md`, `proofs/FORMAL_TRACEABILITY_MATRIX.md`, and the live
artifact `results/zk/weight-proof-seeded-latest.json` (2026-12-02T20:47:20Z).

**Branch:** `feat/zk-private-seed-migration` (5 commits ahead of `origin`).

**Circuit facts this plan relies on** (measured, single-host smoke). The
figures below are re-measured for the domain-separated, secret-last derivation;
the tracked artifact still holds the older pre-change sample:
- Constraints: **18,341**
- Raw Groth16 proof: **164 bytes**; encoded envelope **459 bytes**
- Mean prove / mean verify / setup: recorded in `results/zk/weight-proof-seeded-latest.json`
  (one sample was 80.19 ms / 0.902 ms / 131,746 ms; see the artifact for the
  current values)

**All prove/verify numbers are short-run, one-host smoke values — NOT stable baselines.**

---

## 1. Status summary

### 1.1 What is done
- `WeightUpdateCircuitSeeded` (gnark/Groth16/BN254) is fully implemented: `internal/zkweight_seeded_circuit.go`
  (constraints + host helpers), `internal/zkweight_seeded_proof.go` (framing/encoding/decoder),
  `internal/zkprover/gnark.go` (SDK prover `ProveWeightUpdateSeeded`/`ProduceWeightProof`),
  `internal/zkprover/produce.go` (node producer + self-verification), aggregator dispatch.
- Seeded tests pass: honest round-trip, `SecretCommit`/`RoundNonce` binding, private-witness
  reflection, undersized/noncanonical secret/nonce rejection, noncanonical framing rejection,
  centered-16-bit noise range, legacy free-form noise rejection, producer self-check, seeded
  aggregator route, tampered-proof rejection.
- `go test ./... -count=1` PASS; `go vet ./...` PASS; CI gate `zk-seeded-circuit-gate.yml` uploads
  `results/zk/weight-proof-seeded-*.json`.
- A **draft Lean formalization exists** in `proofs/LeanFormalization/SeededWeightUpdate.lean`
  (549 lines): a two-layer relation over `Int` canonical representatives, plus completeness,
  binding, noise-determinism, update-hash-determinism, six negative controls, host-precondition
  lemmas, and the verifier-implementation characterization (`seeded_impl_accept_iff` …).
- The **legacy circuit** remains formalized in `proofs/Refinement/ZKCircuit.lean` (unchanged).

### 1.2 What is open
| # | Item | Category | Status |
|---|---|---|---|
| 1 | **Finish Lean formalization** (module compiles clean, import wiring, traceability/claims files) | Formal verification | Done — module compiles, imports wired, 26+ theorems, 0 sorry/axiom; all five formal gates passing (`a98c73d26`, 2026-12-03) |
| 2 | DP separation + end-to-end accounting validation (blocker 3) | Privacy | In progress — mechanism PR: analysis, mechanism, prototype, and tests implemented; production wiring and independent audit remaining |
| 3 | Production-grade trusted setup ceremony or approved alternative (blocker 2) | Trust | Blocked on stakeholder decision |
| 4 | Multi-host/WAN evidence + nonce-lifecycle policy (blocker 4) | Operations | Not started |
| 5 | External security audit + independent pentest (blocker 1) | Security | Blocked on external reviewer |
| 6 | **Cross-epoch replay, aggregator-supplied statement, and production usability of the ZK path** | Security / Trust | Open — accepted gaps, not fixed by the current PRs; see §1.3 |

**Sequencing.** Lean formalization (1) and DP separation (2) are self-contained and de-risk the
higher-effort items. The formalization pins down the exact bound structure (`NoiseNormBound`,
centered-16-bit PRF noise) that the DP analysis must reason about; the DP analysis determines what
`NoiseNormBound` means for any future privacy claim. Item 3 needs a stakeholder decision on the
trusted-setup backend. Item 4 needs multi-host infra and an owner. Item 5 needs an external human.

### 1.3 Runtime trust changes merged 2026-12-19 (PR #635)

The placeholder genesis path and the weight-envelope error handling changed at runtime; the plan's
scope is unchanged, but the following are now facts the roadmap must account for:

- **Default-deny placeholder.** `VerifyProof` refuses the retired content-free `genesisVK` identity
  with `ErrGenesisPlaceholderRejected` unless `MOHAWK_ALLOW_GENESIS_PLACEHOLDER=1` (development
  hatch, default off). Production mode (`MOHAWK_PRODUCTION_MODE=1` or the `production` build tag)
  always wins and rejects regardless of the hatch. Any document or operator runbook that implies
  the legacy genesis path works by default is out of date.
- **Typed envelope errors.** Malformed/truncated envelopes return `ErrWeightMalformedProof`
  (bad magic/version/arity, noncanonical field elements, truncation, trailing bytes),
  statement mismatch returns `ErrWeightStatementMismatch`, and a pairing failure returns
  `ErrWeightProofRejected`. The `(false, nil)` and remote-panic behaviour is gone; the header
  carries 7 public inputs (previously 6), which fixes the short-frame panic.
- **Seeded path parity.** The seeded verifier returns the same three sentinels; replay through the
  real nonce gate returns `zknonce.ErrReplay`, and an identical retry is still allowed (at-least-once).
- **Open gaps (not fixed by this PR):** cross-epoch replay is still accepted — the nonce ledger keys
  on `(client, epoch, nonce)` while the circuit binds only `RoundNonce` and `SecretCommit`, with no
  epoch, participant, or domain separation. The aggregator verifies against the caller-supplied
  `WeightStatement`, so a malicious aggregator can request verification of an arbitrary well-formed
  statement; the proof binds that statement but is not an attestation that it is the one the client
  intended. Setup provenance remains `single_party_dev` (in-process simulation), so production mode
  fails closed and the shipped ZK path is not production-usable yet.
- **Noir circuit is spec-only and divergent.** `circuits/src/main.nr` compiles in CI
  (`noir-circuit-check.yml`, `nargo compile` + `nargo test`) but has no Go binding and is not the
  shipped verifier. It uses Pedersen hashing where the Go/Groth16 port uses MiMC, declares 6 public
  inputs where the Go statement carries 7 core (9 with the seeded fields), has no noise-norm bound,
  and has no epoch/participant/domain separation. It is a specification artifact, not evidence that
  the shipped circuit matches it.

---

## 2. Prioritized completion roadmap

| # | Blocker | Category | Owner | Effort | Decision gate / success criterion |
|---|---|---|---|---|---|
| 1 | Finish Lean formal relation for the seeded circuit | Formal verification | This author (autonomous) | 1–2 days | `lake build LeanFormalization Specification Refinement` clean; no `sorry`/`axiom`/`admit`; traceability row 49 updated; `validate_formalization.py` green |
| 2 | DP separation + accounting validation | Privacy | This author (autonomous) | 1 day | `docs/ZK_CLARITY_DP_BOUNDARY.md` written; accountant end-to-end check run; **no DP claim made** until then |
| 3 | Production setup ceremony or approved alternative | Trust | Stakeholder (+1–2 weeks) | Long | Real ceremony (key-share destruction) OR approved transparent-setup/RFC switch; `mpcSetupBN254` labeled `development-only` in code+docs |
| 4 | Multi-host/WAN evidence + nonce-lifecycle policy | Operations | Repo owner / infra | 1 week | Seeded flow exercised over ≥2 hosts; nonce/secret lifecycle policy written; replay failures fail-closed |
| 5 | External audit + independent pentest | Security | External human (cannot self-assign) | 2–4 weeks | Signed audit report; findings remediated or risk-accepted |

---

## 3. Lean formalization plan

### 3.1 What is modeled (already drafted in `SeededWeightUpdate.lean`)

**Public statement** (9 values, same order as the Go envelope):
`ModelHashBefore`, `ModelHashAfter`, `DatasetCommitment`, `GradNormBound`, `DPEpsilon`,
`NoiseNormBound`, `UpdateHash`, `SecretCommit`, `RoundNonce`.

**Private witness:** `ClientSecret` (canonical field element, ≥128 bits), `NoiseSeed`
(=`MiMC(SEED_TAG, RoundNonce, ClientSecret)`), `Gradients[8]` (offset-encoded, 64-bit range),
`TrainingSteps` (uint32).

**Constraint set**, one fact per circuit conjunct (thirteen conjuncts, flat so each is
destructurable):
1. `SecretCommit = MiMC(COMMIT_TAG, ClientSecret)`
2. `NoiseSeed = MiMC(SEED_TAG, RoundNonce, ClientSecret)`
3. `ModelHashAfter = MiMC(ModelHashBefore, TrainingSteps, g_0..g_7)`, `g_i = encoded_i - 2^63`
4. `sum(g_i^2) ≤ GradNormBound^2` and `0 ≤ GradNormBound < 2^63`
5. `raw_i = MiMC(COMPONENT_TAG, i, NoiseSeed)`; `noise_i = low16(raw_i) - 2^15 ∈ [-2^15, 2^15-1]`
6. `sum(noise_i^2) ≤ NoiseNormBound^2` and `0 ≤ NoiseNormBound < 2^63`
7. `UpdateHash = MiMC(DPEpsilon, TrainingSteps, g_0+noise_0, ..., g_7+noise_7, DatasetCommitment)`
8. `DatasetCommitment ≠ 0`
9. `RoundNonce ≠ 0` (and canonical field element)

This is modeled as a single relation:
`SeededWeightRelation (stmt : SeededWeightStatement) (w : SeededWeightWitness) : Prop`,
analogous to the legacy `WeightRelation` but with the two-layer witness and the domain-separated MiMC chains.

The three seeded derivations carry distinct protocol tags
(`MOHAWK_SECRET_COMMIT_V2`, `MOHAWK_NOISE_SEED_V2`, `MOHAWK_NOISE_COMPONENT_V2`)
and absorb the private secret last, so no public value is a chaining state of a
private derivation. The earlier untagged form was length-extendable from the
public commitment and was replaced; seeded proof version 1 -> 2, and
version-1 seeded proofs are rejected. See
`docs/ZK_SEEDED_PRIVACY_ADVISORY.md`.

### 3.2 File-level plan (execution)

| File | Change |
|---|---|
| `proofs/LeanFormalization/SeededWeightUpdate.lean` | Already drafted (relation + completeness + binding + noise-determinism + update-hash-determinism + six negative controls + host-precondition lemmas + `seeded_impl_accept_iff`). **Verify it compiles; fix any `sorry`/linter failures.** |
| `proofs/LeanFormalization.lean` | Add import of `SeededWeightUpdate` (route via `Refinement.lean`, parallel to `Refinement/ZKCircuit.lean`). |
| `proofs/Refinement.lean` | Add `Refinement/SeededWeightUpdate.lean` import (parallel to `Refinement/ZKCircuit.lean`). |
| `proofs/FORMAL_TRACEABILITY_MATRIX.md` | Row 49: `status` → `formalized (seeded relation)`; cite new module; keep bounded `blocking_gaps` (Groth16 soundness external; no DP guarantee). |
| `proofs/theorem_claims.json` | Add row for the seeded relation; `status: formalized`; `formal_scope` = deterministic centered-16-bit truncated-PRF noise; two-layer witness relation; `blocking_gaps` = Groth16 soundness external + no DP guarantee. |
| `docs/EXTERNAL_AUDIT_SCOPE.md` | Refresh §3.3/§6 to include the seeded circuit. |
| `docs/ZK_CLARITY_DP_BOUNDARY.md` | (**New**, blocker 2) state: seeded circuit proves deterministic centered-truncated-MiMC only; no Gaussian/Laplace; no DP guarantee. |

### 3.3 Lean theorem list (already present in the draft; must remain `sorry`-free)

**Completeness / relation correctness**
- `seededWeight_relation_of_derived` — side conditions ⇒ derived statement satisfies the relation.
- `seededWeight_completeness` — honest derived statement + witness accepts.
- `seededWeight_secret_commitment_determined`, `seededWeight_noise_seed_determined` — `SecretCommit`/`NoiseSeed` are forced functions of the witness.

**Binding / verifier structure**
- `seededWeight_noise_determined`, `seededWeight_update_hash_determined` — noise and update hash are functions of the secret+nonce, not free.
- `seededNoiseComponent_window`, `seededNoiseVector_window` — centered-16-bit window held by construction.
- `seeded_impl_accept_iff`, `seeded_impl_complete`, `seeded_impl_binding` — exact acceptance characterization.
- `seeded_impl_rejects_wrong_secret_commit`, `seeded_impl_rejects_wrong_round_nonce`, `seeded_impl_rejects_legacy_vk`, `seededCircuitVK_ne_weightCircuitVK` — fail-closed.

**Negative controls (fail-closed)**
- `seededWeight_zero_dataset_rejected`, `seededWeight_zero_nonce_rejected`, `seededWeight_noise_norm_violation_rejected`, `seededWeight_grad_norm_violation_rejected`, `seededWeight_gradient_out_of_range_rejected`, `seededWeight_grad_norm_bound_out_of_range_rejected`, `seededWeight_noise_norm_bound_out_of_range_rejected`, `seededWeight_length_mismatch_rejected`, `seededHost_zero_nonce_rejected`, `seededHost_low_entropy_secret_rejected`.

**Explicitly NOT claimed** (per existing practice):
- Groth16/q-SDH knowledge soundness for the compiled R1CS — external; **not** hidden behind a surrogate hash.
- Any distributional characterization of centered-truncated-MiMC noise as Gaussian/Laplace.
- Any DP guarantee.
- Round-constant derivation (sha3 step out of Mathlib scope; theorems generic in constants).

### 3.4 Plug into existing tooling

| Tooling | Requirement |
|---|---|
| `make verify-formal-proofs` (`lake build LeanFormalization Specification Refinement` + `scripts/ci/lint_formal_proof_claims.py`) | New module compiles; no `sorry`/`axiom`/`admit`. Lint catches vacuous `True` theorems. |
| `proofs/scripts/ci/validate_formalization.py` | New `.lean` must appear in theorem extraction. |
| `proofs/FORMAL_TRACEABILITY_MATRIX.md` | Row 49: update `status` and cite module; `blocking_gaps` bounded. |
| `proofs/theorem_claims.json` | Row `formalized`; `formal_scope` = deterministic PRF noise; `blocking_gaps` = Groth16 soundness + no DP. |

---

## 4. Blocker-specific workstreams

### 4.1 DP separation + accounting (blocker 3)

**Status (2026-12-03):** steps 1–4 are implemented and tested in the DP mechanism worktree (`docs/ZK_DP_MECHANISM_ANALYSIS.md`, `internal/dpmechanism`, the sensitivity-aware `internal/rdp_accountant.go`, and `internal/federation.DPTierTracker`). Step 5's decision rule is updated in `docs/ZK_CLARITY_DP_BOUNDARY.md` §5. Remaining before this is a production DP claim: wiring the mechanism into the actual training/aggregation path, independent audit, and multi-host evidence.

1. **Done:** `docs/ZK_CLARITY_DP_BOUNDARY.md` (v1.1) records the deterministic centered-truncated-MiMC relation only; no sampling; no DP.
2. **Done:** `docs/ZK_DP_MECHANISM_ANALYSIS.md` covers sensitivity/clipping, distribution hypothesis, accountant composition, and the end-to-end mapping to the Go mechanism and tier accounting.
3. **Done:** prototype accounting passes against the existing RDP accountant (`TestPrototypeEndToEndAccounting`; plan and accountant epsilon equal at `1.999999999997224` for 50 steps).
4. **Done:** `NoiseNormBound` is documented only as an integer norm cap, never as a calibrated DP scale (see the boundary doc §2 and the mechanism doc §3).
5. **Done (rule updated):** the no-DP decision rule in `docs/ZK_CLARITY_DP_BOUNDARY.md` §5 now marks the mechanism-layer criteria met and keeps the circuit's non-DP zone of truth. Production wiring and audit remain open.

### 4.2 Production trusted setup (blocker 2)
Decision options, in order of preference:
1. **Real ceremony + key-share destruction** (multi-party, distributed machines) — the only route to a security claim.
2. **Transparent/universal setup** (switch to a transparent backend if compatible) — no toxic waste.
3. **Downgrade + label** — keep `mpcSetupBN254` in-process but label verifying key `development-only` in code+docs; publish explicit downgrade for "development use only".

**Recommended first action:** an owning decision record `docs/ZK_TRUSTED_SETUP_DISPOSITION.md` stating chosen backend, rejected alternatives, and labeled status. Until then, every public claim referencing a production setup must say "development key."

### 4.3 Multi-host/WAN evidence + nonce lifecycle (blocker 4)
1. Seeded flow exercised over ≥2 hosts (orchestrator + node via existing kind/deploy tooling).
2. Nonce/secret lifecycle policy: per-client CSPRNG generation, per-update nonce uniqueness, secret secure storage, replay/failure handling that fails closed.
3. Evidence: seed output JSON + operation logs + written policy; no live-server secrets in the repo.
4. Replay protection: the circuit binds `RoundNonce` to the statement; the host must additionally reject a reused `RoundNonce` for the same client. Document the enforcement point (producer/aggregator), not just the circuit.

### 4.4 External audit + pentest (blocker 1)
Requires an external human reviewer; cannot be self-assigned. Hand the reviewer:
- `docs/EXTERNAL_AUDIT_SCOPE.md` (refreshed)
- `docs/ZK_CLARITY_DP_BOUNDARY.md`
- `docs/ZK_TRUSTED_SETUP_DISPOSITION.md`
- `results/zk/weight-proof-seeded-*.json`
- `proofs/FORMAL_TRACEABILITY_MATRIX.md` (updated row 49)
- The deployed/multi-host evidence package

---

## 5. Sequencing & branch/PR/CI

```text
feat/zk-private-seed-migration  (current, 5 ahead)
  ├─ feat/zk-weight-seeded-formal-relation   → Lean module + traceability + tooling (Phase A)
  ├─ feat/zk-weight-seeded-dp-boundary       → DP clarity doc + accountant prototype (Phase B)
  ├─ feat/zk-base-circuit                    → branch for setup/ops work (Phases C/D)
  └─ origin/PR per change; CI green on:
       • zk-seeded-circuit-gate.yml (seeded tests + bench + artifact upload)
       • go-test.yml / go-test-race
       • verify-formal-proofs.yml (lake build + lint)
       • verify-proofs.yml (verify-links, verify-lean-formalization)
       • full-validation-pr-gate.yml
```

**Commit conventions from `CONTRIBUTING.md`:** `feat(zkweight): ...` for the Lean relation; `docs`: DP
boundary; `ci`: formal-proofs gate. Branch names: `feat/zk-<topic>`.

---

## 6. Next actions and ownership

| Action | Owner | Status |
|---|---|---|
| Verify `SeededWeightUpdate.lean` compiles clean (`lake build LeanFormalization Specification Refinement`) | This author | In progress (build running) |
| Wire imports in `LeanFormalization.lean` + `Refinement.lean` | This author | Planned |
| Update `FORMAL_TRACEABILITY_MATRIX.md` row 49 + `theorem_claims.json` | This author | Planned |
| Run `make verify-formal-proofs` + `validate_formalization.py` green | This author | To verify |
| Write `docs/ZK_CLARITY_DP_BOUNDARY.md` | This author | Planned |
| Write `docs/ZK_TRUSTED_SETUP_DISPOSITION.md` (decision record) | Stakeholder | To start |
| Multi-host/WAN exercise + nonce policy | Repo owner / infra | To start |
| External audit + pentest | External human | Blocked on recruiter |

---

## 7. Assumptions and residual risks

- Assumption: `mpcSetupBN254` (in-process MPC simulation) is **development-only** and must not be
  represented as a production ceremony anywhere in public docs.
- Assumption: the seeded circuit will not claim DP until a separate analysis is machine-checked
  against the existing RDP accountant.
- Assumption: the Lean model of the seeded circuit is over the surrogate `Int` canonical
  representatives (same discipline as the legacy `weightHash` surrogate); the real BN254 MiMC
  semantics live in `Theorem5MiMCFormalization` and are *not* formalized here.
- Residual risk: full MiMC collision-resistance and Groth16/q-SDH soundness are research-scale and
  remain documented as outside the bounded Lean scope (external audit + future-work items).
- Residual risk: prove/verify latencies are one-host short-run smoke values whose
  spread across consecutive runs on the same host was roughly 80-220 ms prove and
  0.9-2.7 ms verify; the CI bench gate re-measures on every PR.
