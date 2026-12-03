# Scoped Lean Formalization Plan — Private-Seed Circuit Relation (WeightUpdateCircuitSeeded)

**Scope document for: `docs/ZK_FINALIZATION_PLAN.md` §"Private-seed circuit migration" (open item: *"The seeded relation has no Lean theorem yet"*).**
**Branch:** `feat/zk-private-seed-migration` @ `c919620c9` ("feat(zk): migrate production proofs to private-seed circuit").
**Status:** scoped 2026-12-01. **Validation:** not executed here — Lean is not installed on this Windows host (no `lean`/`lake`; `proofs/.lake` is cached for CI/WSL only). All facts below are sourced from the repository tree, not from a compiled build.

---

## 0. What this plan does / does not claim

- **Covers:** the circuit relation of `internal/zkweight_seeded_circuit.go` (`WeightUpdateCircuitSeeded`), i.e. the constraints inside `Define`, the public statement (`WeightSeededStatement`), the private witness (ClientSecret, NoiseSeed + gradients/training steps), the versioned proof envelope (`zkweight_seeded_proof.go`), and the honest-prover derivation (`DeriveWeightSeededStatement`).
- **Does NOT cover:** Groth16 pairing arithmetic, q-SDH knowledge soundness, MiMC collision/preimage resistance, differential privacy of the noise, CSPRNG entropy, nonce uniqueness, trusted-setup ceremony, or cross-round model-hash provenance. Those are stated in §5.2 and §8 as out-of-scope for current Lean.
- **Claim position used here:** the Lean file proves the *circuit-relation* side only (soundness/completeness/binding of the constraint system), exactly like the legacy `WeightUpdateCircuit` section of `Theorem5Cryptography.lean` (matrix row 21/22a), with the external-soundness composition theorem carrying the Groth16 soundness as an **explicit hypothesis**, never as an axiom or a proved theorem.

---

## 1. Source facts used (verified by reading the tree)

| Artifact | What it fixes |
|---|---|
| `internal/zkweight_seeded_circuit.go` | Public fields (9 field elements): `ModelHashBefore, ModelHashAfter, DatasetCommitment, GradNormBound, DPEpsilon, NoiseNormBound, UpdateHash, SecretCommit, RoundNonce`; private fields `Gradients[8]`, `TrainingSteps`, `ClientSecret`, `NoiseSeed`; all constraints in `Define`. |
| `internal/zkweight_seeded_proof.go` | Envelope magic `SM...` (legacy-used magic `SMWD`?) — actual: `WeightSeededProofMagic = 'S','M','S','D'`; **version 2** (version 1 is the pre-domain-separation generation and is rejected); arity `WeightGradientCount` (2 bytes); **9 × 32-byte** field elements (`fr.Bytes`); header `4+1+2+9*fr.Bytes`. |
| `internal/zkweight_circuit.go` | Legacy pattern + constants: `WeightGradientCount = 8`, `WeightComponentBits = 64`, `WeightNormBoundBits = 63`, `weightSignOffset = 2^63`. |
| `docs/ZK_FINALIZATION_PLAN.md` | Seeded circuit: 18,341 constraints (re-measured for the domain-separated derivation; the tracked artifact `results/zk/weight-proof-seeded-latest.json` has been regenerated for it), 459-byte envelope, measured prove/verify (see the tracked artifact; one sample was 80.19 ms mean proving, 0.902 ms mean verification, 131.7 s setup); **dev-only in-process MPC setup** ("development key"); the seeded relation *does* have a Lean transcription, re-transcribed for the tagged, secret-last chains over the surrogate hash model (structural statements, no hardness assumption). |
| `proofs/LeanFormalization/Theorem5Cryptography.lean` | Legacy `WeightRelation`, `deriveWeightStatement`, `WeightHonestStatement`/`WeightLocusAccept`, and the completeness/binding/composition theorem family — the **pattern** for this plan. |
| `proofs/LeanFormalization/Theorem5MiMCFormalization.lean` | `bn254Prime`, `mimcExponent`, `mimcRound`, `mimcRound_injective`, `mimcRound_bn254_injective`, `mimcHashOneBlock`, `mimcModelConstants`, `mimcEncrypt`, `mimcEncrypt_injective` — the reusable MiMC helpers. |
| `proofs/LeanFormalization/Common.lean` | `global_scale`, `model_dimension`, `theorem_foundation`, `scale_is_large` (no cryptographic helpers). |

Key constants from the Go code: `NoiseSeedBits = 16` (noise in `[-2^15, 2^15-1]`), `WeightSeededMinSecretBits = 128` (host-side minimum bit length check only), `WeightNormBoundBits = 63`, `fr.Modulus().BitLen() = 254` (BN254 scalar field), `MiMC(seed, index)` is derived inside the circuit as `MiMC(COMPONENT_TAG, i, MiMC(SEED_TAG, RoundNonce, ClientSecret))` and then `value = (low 16 bits) − 2^15` — matching host-side `DeriveWeightNoiseFromSeed`. The seeded derivations are domain-separated: `COMMIT_TAG = "MOHAWK_SECRET_COMMIT_V2"`, `SEED_TAG = "MOHAWK_NOISE_SEED_V2"`, `COMPONENT_TAG = "MOHAWK_NOISE_COMPONENT_V2"`, each absorbing its private value last.

---

## 2. The seeded relation (contract for the Lean file)

The Lean relation must be the constraint-by-constraint transcription of `WeightUpdateCircuitSeeded.Define`. The shape (names are proposals, not code):

```
SeededCircuitRelation (stmt : WeightSeededStatement) (w : WeightSeededWitness) : Prop :=
  // secret bind
  stmt.SecretCommit = MiMC(COMMIT_TAG, w.ClientSecret) ∧         // SecretCommit binding
  stmt.NoiseSeed = MiMC(SEED_TAG, stmt.RoundNonce, w.ClientSecret) ∧  // NoiseSeed, secret absorbed last
  // model hash chain
  stmt.ModelHashAfter = MiMC.chain ModelHashBefore / TrainingSteps / Gradients... ∧
  // update hash chain (noised gradients)
  stmt.UpdateHash = MiMC.chain DPEpsilon / TrainingSteps / (Gradients+Noise...) / DatasetCommitment ∧
  // noise: centered 16-bit truncated-PRF, deterministic in (ClientSecret, RoundNonce)
  (∀ i < 8, noise_i = Center16(MiMC(COMPONENT_TAG, i, stmt.NoiseSeed)) ∧ |noise_i| < 2^15) ∧
  // norm/range guards (63-bit checks, noise-magnitude cap, dataset nonzero)
  stmt.DatasetCommitment ≠ 0 ∧
  stmt.GradNormBound < 2^63 ∧ stmt.NoiseNormBound < 2^63 ∧
  (∑ gradients[i]^2) ≤ stmt.GradNormBound^2 ∧
  (∑ noise_i^2) ≤ stmt.NoiseNormBound^2
```

Notes:
- `NoiseSeed` is a **private witness component** constrained by the circuit to equal `MiMC(SEED_TAG, RoundNonce, ClientSecret)`; the proof envelope does not carry it (it is implied). The relation therefore includes it as a witness component, exactly as the legacy relation includes the gradient/noise vectors.
- The MiMC primitives are the 110-round keyed BN254 MiMC of `Theorem5MiMCFormalization.lean`; the block constants `cs` are a **parameter** of the relation (generic), because gnark-crypto's constants are derived by sha3 and not reproducible in Mathlib here. The theorems below are stated generically in `cs`; if a concrete constant list is ever needed, use `mimcModelConstants` (documented stand-in) rather than claiming it is gnark's.
- The hash-chain blocks for the seeded circuit are:
  - Model chain (10 blocks): `[ModelHashBefore, TrainingSteps] + Gradients...`
  - Update chain (11 blocks): `[DPEpsilon, TrainingSteps] + (Gradients+Noise)... + [DatasetCommitment]`
- The **ModelHashBefore → previous ModelHashAfter** cross-round chaining is a protocol-level property: **not** inside this single-round relation.

---

## 3. (a) Proposed Lean theorem statements (2–4 statements, exact)

### S1 — Completeness for derived statements (honest locus)
Mirrors `theorem_weight_relation_of_derived` / `theorem_weight_completeness`. States that a statement honestly derived by `DeriveWeightSeededStatement` satisfies the relation whenever the public-side side conditions hold (dataset nonzero, 63-bit bounds, gradient 64-bit range, noise magnitude cap, minimum secret length). This is the part that is **provable by rfl/simp** from the relation definition plus the MiMC equations, once the MiMC-chain lemmas are in place.

```
theorem seeded_relation_of_derived
    (i : WeightSeededPublicInputs) (w : WeightSeededWitness)
    (hlen : w.gradients.length = 8)
    (hds : i.dataset_commitment ≠ 0)
    (hgrad : ∀ g ∈ w.gradients, g < 2^63)
    (hbn_g : gradNormBound i < 2^63)
    (hbn_n : noiseNormBound i < 2^63)
    (hnorm : ∑ g in w.gradients, g^2 ≤ gradNormBound i ^ 2)
    (hnoise_cap : ∀ i < 8, |noise(i, w)| < 2^15)
    (hnorm_n : ∑ (noise(i, w))^2 ≤ noiseNormBound i ^ 2)
    (hsecret : bitLen(w.client_secret) ≥ 128)          -- proxy for the runtime CSPRNG check
  : SeededCircuitRelation (deriveSeededStatement i w) w := by
  -- proof: unfold relation; rfl/simp on the MiMC equations (the derivation uses the same MiMC as the circuit)
```

### S2 — SecretCommit and NoiseSeed binding
States that the relation forces the public `SecretCommit` and the private `NoiseSeed` to be exactly the MiMC primitives of the witness. The first conjunct is `rfl`-close; the second is the `NoiseSeed = MiMC(SEED_TAG, RoundNonce, ClientSecret)` constraint. **Uniqueness direction** (a `SecretCommit` determines `ClientSecret` uniquely, and a `(ClientSecret, RoundNonce)` pair determines `NoiseSeed`) is **not** asserted here: it would need `MiMC.secret_injective` / `MiMC.seed_injective` lemmas for the one-block/110-round MiMC, which are **not yet in Mathlib** — recorded as an open subgoal in §7.

```
theorem seeded_secret_seed_binding
    (stmt : WeightSeededStatement) (w : WeightSeededWitness)
    (h : SeededCircuitRelation stmt w) :
    stmt.SecretCommit = MiMC.secret bn254Prime csS w.ClientSecret ∧
    stmt.NoiseSeed = MiMC.chain bn254Prime mimcExponent csS
      [w.ClientSecret, stmt.RoundNonce] := by
  -- proof: rfl from the two relation conjuncts (SecretCommit binding + NoiseSeed = MiMC(SEED_TAG, RoundNonce, ClientSecret))
```

### S3 — Centered 16-bit truncated-PRF noise and hereditary norm guards
Two parts: (i) every derived noise component satisfies the centered truncation predicate `|noise_i| < 2^15` (deterministic, by construction of the mask — the "truncated PRF" property); (ii) the noise-magnitude cap is a **real conjunct of the relation** (hereditary), mirroring `theorem_weight_norm_guard` and the legacy `weight_relation_range_checks` family. Range-check casts of the witness (gradients 64-bit, norm bounds 63-bit) are included here because they are the circuit's `ToBinary` guards and the relation's quantified side conditions.

```
theorem seeded_noise_truncation_and_cap
    (stmt : WeightSeededStatement) (w : WeightSeededWitness)
    (h : SeededCircuitRelation stmt w) :
    (∀ i < 8, |MiMC.noiseComponent w.NoiseSeed i| ≤ 2^15 - 1) ∧
    (∑ i in range 8, (MiMC.noiseComponent w.NoiseSeed i)^2 ≤ stmt.NoiseNormBound^2) := by
  -- part (i): rfl from the mask construction (deterministic truncated-PRF)
  -- part (ii): rfl from the noise-cap relation conjunct (hereditary, not circuit-enforced)

theorem seeded_relation_range_checks
    (stmt : WeightSeededStatement) (w : WeightSeededWitness)
    (h : SeededCircuitRelation stmt w) :
    (∀ g ∈ w.gradients, g < 2^63) ∧ (∀ n ∈ w.noise, n < 2^63) ∧
    stmt.grad_norm_bound < 2^63 ∧ stmt.noise_norm_bound < 2^63 := by
  -- rfl from the range-check relation conjuncts
```

### S4 — External-soundness composition + negative controls
Mirrors `theorem_weight_external_soundness_composition` and its negative controls. **This is the soundness direction** and it carries an **explicit hypothesis** for the external verifier's knowledge soundness (Groth16/q-SDH): it is **not** proved here, and the Lean file must not claim it. The negative controls (zero dataset commitment, out-of-range grad/noise norms, no-witness accepted statements) mirror the legacy family and keep the composition hypothesis honest.

```
theorem seeded_external_soundness_composition
    (Accept : WeightSeededStatement → WeightSeededProof → Prop)
    (hSound : ∀ stmt p, Accept stmt p → ∃ w : WeightSeededWitness, SeededCircuitRelation stmt w)
    (hAgree : ∀ stmt p, SeededHonestStatement stmt →
      (Accept stmt p ↔ verifySeeded stmt p = true))
    (stmt : WeightSeededStatement) (p : WeightSeededProof)
    (hHonest : SeededHonestStatement stmt)
    (hVerify : verifySeeded stmt p = true) :
    ∃ w : WeightSeededWitness, SeededCircuitRelation stmt w := by
  -- proof: hSound stmt p (hAgree stmt p hHonest .2 hVerify)
  -- NOTE: hSound is an EXPLICIT hypothesis (Groth16 knowledge soundness supplied externally);
  -- it is NOT proved in this Lean file.

theorem seeded_neg_zero_dataset_rejected
    (stmt : WeightSeededStatement) (w : WeightSeededWitness)
    (hrel : SeededCircuitRelation stmt w) (hzero : stmt.dataset_commitment = 0) : False := by
  -- rfl from the dataset≠0 relation conjunct (negative control)

theorem seeded_neg_noise_cap_rejected
    (stmt : WeightSeededStatement) (w : WeightSeededWitness)
    (hrel : SeededCircuitRelation stmt w)
    (hbig : stmt.noise_norm_bound ^ 2 < ∑ i in range 8, (MiMC.noiseComponent w.NoiseSeed i)^2) :
    False := by
  -- rfl from the noise-cap relation conjunct (negative control)

theorem seeded_neg_out_of_range_rejected
    (stmt : WeightSeededStatement) (w : WeightSeededWitness)
    (hrel : SeededCircuitRelation stmt w)
    (hbig : 2^63 ≤ stmt.grad_norm_bound ∨ 2^63 ≤ stmt.noise_norm_bound) :
    False := by
  -- rfl from the 63-bit range-check relation conjuncts (negative control)
```

Matrix references to add: **row 22a** (private-seed circuit, already present in the matrix) → new Lean module row with the theorem names above (`seeded_relation_of_derived`, `seeded_secret_seed_binding`, `seeded_noise_truncation_and_cap`, `seeded_relation_range_checks`, `seeded_external_soundness_composition`, plus the three negative controls).

---

## 4. (b) Reusable helpers / theorems and out-of-scope items

### 4.1 Reusable from the existing tree (with module + name)

| Reusable | Module | Use in this plan |
|---|---|---|
| `bn254Prime`, `mimcExponent`, `bn254Exponent_coprime`, `mimcRound`, `mimcRound_injective`, `mimcRound_bn254_injective` | `Theorem5MiMCFormalization.lean` | Field arithmetic for MiMC over `ZMod bn254Prime`; round injectivity (permutation facts) — prerequisite for any MiMC preimage-uniqueness lemmas. |
| `mimcHashOneBlock`, `mimcModelConstants`, `mimcEncrypt`, `mimcEncrypt_injective` | `Theorem5MiMCFormalization.lean` | One-block MiMC semantics; **block-cipher injectivity/bijectivity** (not claimed for the hash). |
| `mimcHashChain`, `mimcBlockRound`, `mimcCompress` | `Theorem5MiMCFormalization.lean` | Chain model for ModelHashAfter / UpdateHash (the seeded circuit hashes multi-block Merkle–Damgård chains). |
| `WeightRelation`, `WeightPublicInputs`, `WeightWitness`, `WeightStatement`, `WeightProof`, `deriveWeightStatement`, `WeightHonestStatement`, `WeightLocusAccept`, `circuitVK_ne_weightCircuitVK`, `weightCircuitDescription`, all `theorem_weight_*` | `Theorem5Cryptography.lean` | The entire legacy compat/shape stack: **the scaffold for the seeded file** (relation shape, honest-locus structure, composition theorem, negative controls, matrix row). |
| `global_scale`, `model_dimension`, `theorem_foundation`, `scale_is_large` | `Common.lean` | Scale constants if the seeded circuit's guards are restated at 10M-node scale; not needed for the relation itself. |

### 4.2 NOT formalizable in current Lean (and the reason)

1. **Groth16 pairing arithmetic / q-SDH knowledge soundness.** Mathlib has no pairing or hardness machinery (explicitly disclaimed in matrix rows 5, 21, 22a). `seeded_external_soundness_composition` supplies this as an explicit hypothesis; it is never proved.
2. **MiMC collision/preimage resistance.** Only injectivity/bijectivity of the *round* and the *block cipher* are proved (`mimcRound_injective`, `mimcEncrypt_injective/bijective/preimage_unique`). The Merkle–Damgård *hash* collision resistance, and injectivity of the one-block hash in the message, are **not proved** (and the multi-block chain is not injective in the input at all — a hash is not a permutation). The "binding" theorems therefore prove relation-forced equalities, never uniqueness, unless new MiMC injectivity lemmas are added.
3. **Differential privacy of the noise.** The seed noise is deterministic centered truncated-PRF (`[-2^15, 2^15-1]`), not Gaussian/Laplace. The repo's measure-theoretic RDP machinery (`RenyiDivergenceMeasure`, `GaussianApproxDP`) exists but is **not connected** to the seeded circuit; DP requires sensitivity, clipping, composition, and end-to-end analysis — out of scope.
4. **Entropy and nonce uniqueness.** `WeightSeededMinSecretBits = 128` and nonzero-unique-round-nonce checks are runtime checks only; no entropy is measurable in Lean here.
5. **Cross-round model-hash provenance.** `ModelHashBefore` is bound to the current round's gradients/model state inside the relation; its link to the previous round's `ModelHashAfter` is a protocol-level property.
6. **Compiled constraint counts.** 18,341 (and the setup duration) are measured Go artifacts for the domain-separated derivation, recorded in `results/zk/weight-proof-seeded-latest.json`; Lean cannot recompute R1CS counts.
7. **Trusted setup.** In-process MPC simulation ("development key"); no ceremony claim.
8. **WeightSignOffset encoding asymmetry** (open modeling item — see §7 item 2). Not a "not formalizable" item but a source of open subgoals.

---

## 5. (c) Minimal Lean patch skeleton

### File layout

| Change | File | Action |
|---|---|---|
| New module | `proofs/LeanFormalization/Theorem5SeededCircuit.lean` | Relation + the 4 statement families (S1–S4) + documentations. Imports: `Mathlib`, `LeanFormalization.Common`, `LeanFormalization.Theorem5Cryptography`, `LeanFormalization.Theorem5MiMCFormalization`. |
| Import | `proofs/LeanFormalization.lean` | Add `import LeanFormalization.Theorem5SeededCircuit` to the main entry. |
| Matrix / boundary | `proofs/FORMAL_TRACEABILITY_MATRIX.md` (row 22a), `docs/FORMAL_CLAIM_BOUNDARY.md` | New row for the seeded file; status `circuit_relation_modeled`, Groth16/q-SDH soundness NOT formalized. |
| Docs | `docs/ZK_FINALIZATION_PLAN.md` (M4) | Add the row to the formal-link work package; point at the new file. |
| CI | `proofs/lakefile.lean` | The default lib glob already covers `proofs/LeanFormalization/**/*.lean`; confirm the new file is picked up and `lake build LeanFormalization` is green on CI (this host has no `lean`/`lake` — local validation only via CI/WSL). |

### The relation sketch (to be added to the new file)

```
namespace LeanFormalization

structure WeightSeededStatement where
  ModelHashBefore   : ZMod bn254Prime
  ModelHashAfter    : ZMod bn254Prime
  DatasetCommitment : ZMod bn254Prime
  GradNormBound     : ZMod bn254Prime
  DPEpsilon         : ZMod bn254Prime
  NoiseNormBound    : ZMod bn254Prime
  UpdateHash        : ZMod bn254Prime
  SecretCommit      : ZMod bn254Prime
  RoundNonce        : ZMod bn254Prime

structure WeightSeededWitness where
  gradients     : List (ZMod bn254Prime)          -- 8 components
  TrainingSteps : ZMod bn254Prime
  ClientSecret  : ZMod bn254Prime
  NoiseSeed     : ZMod bn254Prime                 -- derived, not chosen: = MiMC(SEED_TAG, RoundNonce, ClientSecret)

def SeededCircuitRelation (stmt : WeightSeededStatement) (w : WeightSeededWitness) : Prop :=
  stmt.SecretCommit = MiMC.secret ... w.ClientSecret ∧
  stmt.NoiseSeed = MiMC.chain ... [SEED_TAG, stmt.RoundNonce, w.ClientSecret] ∧
  stmt.ModelHashAfter = MiMC.chain ... [stmt.ModelHashBefore, w.TrainingSteps] ++ w.gradients ∧
  stmt.UpdateHash = MiMC.chain ... [stmt.DPEpsilon, w.TrainingSteps] ++
    w.gradients.zipWith (·+·) (w.gradients.map noise) ++ [stmt.DatasetCommitment] ∧
  (∀ i < 8, |MiMC.noiseComponent w.NoiseSeed i| < 2^15) ∧
  stmt.DatasetCommitment ≠ 0 ∧
  stmt.GradNormBound < 2^63 ∧ stmt.NoiseNormBound < 2^63 ∧
  (∑ g in w.gradients, g^2) ≤ stmt.GradNormBound^2 ∧
  (∑ i in range 8, (MiMC.noiseComponent w.NoiseSeed i)^2) ≤ stmt.NoiseNormBound^2

end LeanFormalization
```

### Theorem skeleton (statements only — proofs follow the MiMC lemmas)

The plan's four statement families from §3, in the repo's theorem-name style (`seeded_<property>_<bind>`), with `sorry`/empty proof bodies to be filled after §7 open items are resolved. No `sorry` is expected to survive into the final CI-passed file.

---

## 6. Open subgoals checklist (work to do before the theorem is machine-checked)

1. **MiMC injectivity lemmas (needed if S2's uniqueness is claimed).** `mimcHashOneBlock_injective` (one-block hash injective in the message) and, for the seed binding, injectivity of the 110-round MiMC in `ClientSecret`. Not in Mathlib; small but requires careful `ZMod` arguments. Either add these lemmas or drop the uniqueness direction from S2 and keep the `rfl`-style equality only.
2. **Encoding reconciliation (active open item).** In-circuit gradient values are the offset encoding (`G − weightSignOffset`, 64-bit range-checked via `ToBinary`), while host-side `DeriveWeightSeededStatement` hashes the raw `G` and the seed noise is computed from `MiMC(SEED_TAG, RoundNonce, ClientSecret)` with the low-16-bit mask. The relation's hash conjuncts mirror the **host-side** chains; before the relation is connected to `VerifyWeightUpdateSeeded` (Groth16), the relation must be proved equivalent to circuit satisfaction **or** re-based to the circuit's internal values. The 64-bit range conjunct is the only currently visible binding contract; the exact offset convention is an open modeling decision.
3. **Round constants.** The MiMC block constants `cs` are a parameter of the relation (generic in `cs`), but the hash-equation proofs must match the constants the circuit actually uses. Decide between: (a) keep the relation generic in `cs` (theorems are conditional on the concrete constants the Go circuit uses), or (b) import a concrete constant list (with an explicit "not gnark's constants" disclaimer, as `mimcModelConstants` does).
4. **Honest-locus companion.** Define `SeededHonestStatement` / `SeededLocusAccept` (mirroring the legacy `WeightHonestStatement`/`WeightLocusAccept`) so `seeded_external_soundness_composition` is well-scoped; its statement is a required dependency for the composition theorem.
5. **Traceability / docs.** Add the new row to the traceability matrix (mapping to `Theorem5SeededCircuit.lean`); update `FORMAL_CLAIM_BOUNDARY.md`; record the M4 formal-link step in `ZK_FINALIZATION_PLAN.md`. No Go change is required for this Lean plan (the Go side is already wired: gnark prover, `ProduceWeightProof`, versioned envelope).
6. **Validation.** `lake build LeanFormalization` green on CI; `check_no_unsafe_placeholders.py` green (no `sorry`/axioms in the final file). This host cannot compile Lean (`no lean`/`lake`); local validation is only possible via WSL/CI.

---

## 7. Out-of-scope items (deliberately excluded)

- Groth16 pairing arithmetic, BN254 scalar-field hardness, q-SDH knowledge soundness (external, explicit hypothesis only).
- MiMC collision resistance / preimage resistance / uniqueness of the seed preimage.
- Differential privacy of the deterministic truncated-PRF noise (no sampling distribution, sensitivity, composition, or RDP link).
- CSPRNG entropy bounds; global round-nonce uniqueness (runtime checks only).
- Cross-round model-hash provenance (`ModelHashBefore` ↔ previous `ModelHashAfter`).
- Real R1CS constraint counts and the MPC setup ceremony (dev-only simulation).
- The legacy `weightHash` `Nat`-fold surrogate (`Theorem5Cryptography.lean`) is **not** used for the seeded hashes — the seeded circuit hashes field elements with MiMC; the legacy surrogate is a reduced model of the legacy circuit only.

---

## 8. Verification report (what I could / could not do)

- **Read and extracted:** `Theorem5Cryptography.lean` (724 lines), `Theorem5MiMCFormalization.lean` (235), `Common.lean` (94), `zkweight_seeded_circuit.go` (349), `zkweight_seeded_proof.go` (124), `zkweight_circuit.go` (584), `docs/ZK_FINALIZATION_PLAN.md` (314), the traceability matrix rows 21/22a, and the `LeanFormalization.lean` import graph; root commit `c919620c9` confirmed via `git` (`feat/zk-private-seed-migration`).
- **Verified locally:** branch, HEAD, all constants above, the relation's conjunct shape, the proof-envelope layout (9 field elements, versioned), and the measurement figures recorded in `results/zk/weight-proof-seeded-latest.json` (18,341 constraints, 459-byte envelope, and the artifact's prove/verify/setup means).
- **Could NOT verify:** Lean compilation — the host has no `lean`/`lake` (Lean toolchain v4.30.0-rc2 + Mathlib cached in `proofs/.lake`, CI-validated only). No Lean file was compiled, and no theorem was type-checked; the statements in §3 are proposed **scopes**, not checked Lean code. CI (`lake build` + placeholder linter) is the required validation path.
