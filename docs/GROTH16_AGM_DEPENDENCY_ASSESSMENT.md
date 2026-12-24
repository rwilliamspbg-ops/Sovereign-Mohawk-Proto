# Groth16 / AGM Knowledge-Soundness: External-Framework Dependency Assessment

**Date:** 2026-12-13
**Author:** formal-verification gap assessment (research/reading task; no Lean build run)
**Scope:** Can the repository's open Groth16 knowledge-soundness obligation (gap-audit finding
**C-1**, roadmap item **P3.3**) be closed by *adopting an existing external Lean 4 framework*, or
not? This document is a working artifact, not a claim surface, and it edits nothing outside
itself.
**Method:** read the repository's own gap record and circuit formalisation; then read the actual
external repositories, their `lean-toolchain` / `lake-manifest.json` / `lakefile`, their READMEs,
and the Groth16 soundness sources and the two papers. Every external claim below carries the URL
it came from and the line that supports it. Anything I could not confirm is marked **UNVERIFIED**.

---

## 0. The one-paragraph answer

**A framework that mechanises Groth16 knowledge soundness in the algebraic group model exists and
is real** — Bolton Bailey & Andrew Miller's `formal-snarks-project`, whose `is_sound` lemma for
both the Type I and Type III Groth16 variants is a genuine tactic-proved Lean 4 theorem with no
`sorry`/`axiom` I could find. **But it is not compatible with this repository's Mathlib pin**, and
neither is any other candidate: the repo is on `v4.30.0-rc2`, a *pre-release*, while every external
AGM/Groth16 development pins a released Mathlib of `v4.33.0` or later. So the honest summary is the
three-way split the brief asks for:

| Claim | Verdict | Basis |
|---|---|---|
| (a) An AGM / Groth16 Lean 4 framework **exists** | **YES** | Bailey–Miller `formal-snarks-project`, Groth16 Type I & Type III soundness |
| (b) Any such framework is **compatible** with the repo's `v4.30.0-rc2` pin | **NO** | every candidate pins released Mathlib ≥ `v4.33.0` |
| (c) Groth16 knowledge soundness is **proved somewhere** | **YES, but for the scheme, not this repo's circuit** | `is_sound` is generic in the QAP; the `WeightUpdateCircuit` QAP encoding is not done |

The gap therefore **cannot be closed by adopting a dependency without first migrating the
toolchain**, and even after a migration the work is "encode the circuit as a QAP and instantiate
the generic theorem", not "import a theorem". The cheapest honest closure is to make the AGM
assumption an explicit structure at the theorem (the repo's own established pattern) and cite the
Bailey–Miller mechanisation as its external justification.

---

## 1. What the repository says is missing (repo-side evidence)

Read from `docs/FORMAL_VERIFICATION_GAP_AUDIT_AND_ROADMAP.md` (the audit), `proofs/theorem_claims.json`,
`proofs/FORMAL_TRACEABILITY_MATRIX.md`, and `docs/MAJOR_WIN_PLAN.md`.

**Finding C-1 (§3.2 of the audit).** Header: *"Groth16 / q-SDH knowledge soundness is not
formalized (rows 21, 22, 49)."* The audit records the repo's feasibility verdict as correct *"as a
statement about Mathlib"* but not as a statement about feasibility, and says the gap *"should be
re-classified from 'intractable without upstream Mathlib work' to 'requires adopting an external
Lean dependency and restating the circuit relation inside its framework'."* It names three leads:
`github.com/BoltonBailey/formal-snarks-project`, `Verified-zkEVM/VCVio`, `Verified-zkEVM/ArkLib`.

**The proposed formulation (§4.3).** *"Bailey–Miller linear-PCP SNARK framework
(`github.com/BoltonBailey/formal-snarks-project`) — mechanized soundness for Groth16 and five other
linear-PCP SNARKs in the **algebraic group model** … express `WeightUpdateCircuit` as a linear PCP,
take the AGM as the model assumption, and obtain knowledge soundness from the framework's decision
procedure. If the dependency cannot be adopted, the honest fallback is to state the AGM as an
explicit **structure** passed at the theorem (the same move that made `Ed25519GroupLaws` honest)
rather than leaving the row's Notes saying 'not formalized'."*

**Roadmap item P3.3 (§6, Phase 3).** *"Express the circuit as a linear PCP and adopt the
Bailey–Miller AGM framework; if adoption fails, state the AGM as an explicit structure at the
theorem."* Acceptance test: *"Either a knowledge-soundness theorem in the AGM, or a row whose Notes
say 'AGM is an explicit structure, listed as a standing assumption' — never 'not formalized' while
the framework exists."* The Phase-3 risk line already flags the decisive issue: *"`VCVio`/`ArkLib`
pin their own Mathlib revisions, which may conflict with `v4.30.0-rc2`. Budget a version-negotiation
spike before committing to P3.1/P3.2."*

**The repo's own plan (`docs/MAJOR_WIN_PLAN.md`, Appendix A.2).** *"Status: not formalized, not
attempted … the pinned Mathlib has real elliptic-curve group law but **zero pairing/Tate–Weil
machinery and zero computational-hardness formalization**."* Concrete plan step 3: *"Until then,
cite Groth16's published security proof and record the assumption in `docs/EXTERNAL_AUDIT_SCOPE.md`."*

**`theorem_claims.json` (`theorem5_cryptography`).** Status `model_verified`; the blocking gap
states a repo-local grep of the pinned Mathlib found *"zero pairing/Tate-Weil machinery … and zero
computational-hardness formalization"*, and records that the one Mathlib-groundable extension — an
explicit-extractor restatement — *"was assessed and rejected: it would reduce to a near-verbatim
restatement of the already-proven `theorem5_verifier_soundness` … adding a differently-named theorem
with no new content."*

**Matrix rows.** Row 21 Status: `circuit_relation_modeled; Groth16/q-SDH soundness NOT formalized`.
Row 22 Status: `structural_refinement; cryptographic soundness NOT claimed`. Row 49 (seeded
circuit): same scope limit recorded in `proofs/LeanFormalization/SeededWeightUpdate.lean`.

**The exact Mathlib pin (the decisive fact).** `proofs/lakefile.lean`:
`require mathlib … @ "v4.30.0-rc2"`. `proofs/lake-manifest.json`: `"inputRev": "v4.30.0-rc2"`,
`"rev": "5450b53e5ddc75d46418fabb605edbf36bd0beb6"`. The repo's other Lean deps (`aesop`,
`batteries`, `Qq`, `proofwidgets`) are all pinned to `v4.30.0-rc2` as well. **This is a pre-release
("rc") Mathlib.** Everything below turns on this.

---

## 2. What the repo's circuit formalisation *does* cover

Read from `proofs/Refinement/ZKCircuit.lean`, `proofs/LeanFormalization/Theorem5Cryptography.lean`,
and `proofs/LeanFormalization/SeededWeightUpdate.lean`.

Covered (structural, no cryptographic assumption):

- `zk_impl_accept_iff` / `weight_impl_accept_iff` / `seeded_impl_accept_iff` — the *exact*
  characterisation of the verifier's acceptance predicate (hash equality, circuit VK binding,
  non-zero dataset commitment).
- `weight_impl_complete` / `seeded_impl_complete` / `zk_impl_complete` — completeness on the honest
  locus.
- `weight_impl_binding` / `seeded_impl_binding` / `zk_impl_binding` — two accepted proofs against one
  statement carry the same hashes.
- Negative controls (`weight_impl_rejects_*`, `seeded_impl_rejects_*`, `zk_impl_rejects_*`).
- `SeededWeightRelation` — the thirteen-conjunct constraint set of the compiled
  `WeightUpdateCircuitSeeded` R1CS, transcribed constraint-by-constraint, plus the seeded-derivation
  structural theorems (domain separation, secret-absorbed-last).

**Explicitly not covered.** `Refinement/ZKCircuit.lean` docstring: *"The fourth property an audit
would ask for — `weightImplVerify stmt p = true -> exists w, WeightRelation stmt w` — is **Groth16
knowledge soundness** for the compiled R1CS. It is NOT proved here, and it is not provable in this
Mathlib (no pairing or hardness machinery)."* `SeededWeightUpdate.lean`: *"**Groth16 / q-SDH
knowledge soundness is NOT formalized.** … the soundness direction 'an accepted proof implies the
statement satisfies the relation' is Groth16 knowledge soundness for that R1CS."*

So the repo proves **constraint satisfaction and refinement**, and deliberately declines the
**extractability / knowledge-soundness** direction of the proof system. That is exactly the
obligation this assessment is about.

---

## 3. Candidate-by-candidate external evidence

### 3.1 `BoltonBailey/formal-snarks-project` — Groth16 knowledge soundness, AGM (the only candidate that covers Groth16)

- Repo: <https://github.com/BoltonBailey/formal-snarks-project>
- Paper: Bailey & Miller, *Formalizing Soundness Proofs of Linear PCP SNARKs*, USENIX Security 2024 —
  <https://www.usenix.org/system/files/usenixsecurity24-bailey.pdf>; earlier version ePrint 2023/656 —
  <https://eprint.iacr.org/2023/656>.

**What it proves.** The USENIX PDF: *"we formalize the soundness proof of several different SNARK
constructions, including the well-known Groth '16"*; *"We carry out our formalization in the Lean 4
Theorem Prover."* The soundness is in the **AGM**: *"we formalize the soundness of our chosen SNARKs
with the Algebraic Group Model assumption … the AGM assumes that the prover can only carry out
algebraic operations on group elements."* Table 5 of the paper lists Groth '16 (proof elements 3,
SRS components 8, check time 13741.86 s).

**The actual Lean 4 sources** (fetched raw):

- `FormalSnarksProject/SNARKs/Groth16TypeIII/Soundness.lean` —
  <https://raw.githubusercontent.com/BoltonBailey/formal-snarks-project/master/FormalSnarksProject/SNARKs/Groth16TypeIII/Soundness.lean>
  Contains `lemma is_sound`, whose statement is
  `(soundness F (Groth16TypeIII …) (Fin n_wit → F) (fun stmt wit => … .modByMonic t = 0) (fun prover i => prover.fst Proof_G1_Idx.C (SRS_Elements_G1_Idx.q i)))`.
  The last argument **is the straight-line extractor**: it reads the witness off `C`'s coefficients
  on the `q` SRS elements. The proof is real tactic code: `unfold soundness verify check_poly …`,
  coefficient extraction (`congr_arg (coeff …) eqn`), then `integral_domain_tactic` and
  `polyrith`-generated `linear_combination` certificates.
- `FormalSnarksProject/SNARKs/Groth16TypeI/Soundness.lean` —
  <https://raw.githubusercontent.com/BoltonBailey/formal-snarks-project/master/FormalSnarksProject/SNARKs/Groth16TypeI/Soundness.lean>
  Same shape for the symmetric-pairing variant; extractor `fun prover i => prover Proof_Idx.C (SRS_Elements_Idx.q i)`.
  Its docstring: *"The `linear_combination` certificates below were derived and verified
  symbolically."*
- Full file list (`Groth16TypeI/`, `Groth16TypeIII/` each with `Defs`, `Soundness`, `Symbolic`,
  `SMTExport`; plus `Models/AGMProofSystemInstantiation*.lean`, `Models/SymbolicAGMScheme.lean`):
  <https://api.github.com/repos/BoltonBailey/formal-snarks-project/git/trees/master?recursive=1>

**Sorry/axiom check.** I grepped the full `Groth16TypeI/Soundness.lean` text for `sorry`, `admit`,
`axiom`: **0 matches**. (I did not exhaustively grep every file in the repo; see §7.) The `soundness`
predicate itself is in the shared framework; the AGM is encoded by the *representation* (the prover
returns field coefficients over SRS elements), not by an axiom.

**Crucial scope nuance — it is generic in the circuit.** `is_sound` takes `u_stmt u_wit v_stmt
v_wit w_stmt w_wit r` as **arbitrary parameters** and proves soundness for every instance. That means
the *Groth16 extraction argument itself* is inherited; what a downstream user supplies is the QAP
encoding of their relation. This is good news for feasibility and bad news for "just import it": the
repo still has to encode `WeightUpdateCircuit` as a QAP.

**Pin / dependencies (decisive).**

- `lean-toolchain` — <https://raw.githubusercontent.com/BoltonBailey/formal-snarks-project/master/lean-toolchain>
  → `leanprover/lean4:v4.33.0`.
- `lakefile.toml` — <https://raw.githubusercontent.com/BoltonBailey/formal-snarks-project/master/lakefile.toml>
  → `[[require]] name = "mathlib" scope = "leanprover-community" rev = "v4.33.0"`; plus
  `smt` (`ufmg-smite`, *"main: on v4.33.0, mathlib v4.33.0"*) and `CompPoly`
  (`github.com/BoltonBailey/CompPoly`, a fork, *"branch cordmvpolynomial-sparse-core"*).
- `lake-manifest.json` — <https://raw.githubusercontent.com/BoltonBailey/formal-snarks-project/master/lake-manifest.json>
  → `mathlib … "inputRev": "v4.33.0"`, `rev "db584cd6d46c92f209a44c0f1c829460d327499d"`; also `smt`/`cvc5`/`auto`.

**Status / maintainer note.** README (current):
*"This is an old repository associated with this paper. This project didn't fully make the transition
to Lean 4 at the time the rest of the ecosystem did. With Claude Fable available again, I've used it
to restore the project to a building state."* Open TODO: *"Add VCVio/ArkLib to deps. Express the
SNARKs in the AGM model from those libraries (partial work in `arklib-models`)."* CI runs
`leanprover/lean-action@v1` with `use-mathlib-cache: true`
(<https://raw.githubusercontent.com/BoltonBailey/formal-snarks-project/master/.github/workflows/ci.yml>),
so the tree is intended to build. The paper text itself says *"Currently we have only translated two
of our six soundness proofs to Lean 4"* — the current tree is further along (both Groth16 variants
are in Lean 4 module syntax), but the Lean 3→4 provenance is a real caveat.

### 3.2 `Verified-zkEVM/VCVio` — cryptographic-games framework, **no Groth16**

- Repo: <https://github.com/Verified-zkEVM/VCVio>. README: *"a Lean library for machine-checked
  proofs about cryptographic games, primitives, protocols, and implementations."*
- **The decisive quote** is in VCVio's own design note
  <https://github.com/verified-zkevm/vcvio/blob/main/docs/design/group-models.md> (a 1466-line
  "Generic and algebraic group models for VCVio" note, status *"design note against VCVio `main` at
  `e3d105040`"*). Its results table has the row:

  > `| Groth16 knowledge soundness | algebraic, from q-DLog; then generic by T5 | no Groth16 in ArkLib yet | Groth; Fuchsbauer, Kiltz, Loss |`

  The third cell is the **Status**, and it says **"no Groth16 in ArkLib yet"**. Groth16 knowledge
  soundness is a *theorem target*, not a proved result, and the group-model library is *planned*
  (*"The group-model library is planned; Sections 4–6 describe its definitions and theorem targets"*).
- Pin: `lean-toolchain` — <https://raw.githubusercontent.com/Verified-zkEVM/VCVio/main/lean-toolchain>
  → `leanprover/lean4:v4.36.0` (the design note also states *"VCVio uses Lean and Mathlib v4.35.0"*
  at the commit it targets).

### 3.3 `Verified-zkEVM/ArkLib` — IOR/SNARK framework, **no Groth16**

- Repo: <https://github.com/Verified-zkEVM/ArkLib>. README: *"a Lean 4 library for formally
  verifying succinct non-interactive arguments of knowledge (SNARKs). It specifies interactive
  (oracle) reductions and proves their completeness and security properties … from generic theorems
  about composition and lifting."* It holds `ArkLib/AGM/` (algebraic group model representations),
  including `ArkLib/AGM/Basic.lean`.
- Pin: `lean-toolchain` — <https://raw.githubusercontent.com/Verified-zkEVM/ArkLib/main/lean-toolchain>
  → `leanprover/lean4:v4.36.0`.
- **No Groth16**, per VCVio's note (§3.2) and per ArkLib's own README/library structure.

### 3.4 `zksecurity/agm-lean` — AGM interaction layer, **no Groth16, no pairing**

- Repo: <https://github.com/zksecurity/agm-lean>. README: *"A representation-based algebraic group
  model layer for Lean 4 and VCVio."* It supplies `Interaction.Adversary` and an "Explanation Rule"
  (every outgoing group element must come with coefficients over previously received inputs).
- **Scope, quoted:** *"No hash/signing oracle, pairing, group-operation machine, or signature game is
  prescribed."* and *"Explaining outputs of a pairing needs additional machinery. This library does
  not bound running time."* It is the AGM *interface*, not a SNARK proof.
- Pin: `lake-manifest.json` — <https://raw.githubusercontent.com/zksecurity/agm-lean/main/lake-manifest.json>
  → VCVio `f5119c64…`, `mathlib … "inputRev": "v4.34.0"`.

### 3.5 `zksecurity/signature-security-lean` — signatures in the AGM, **not Groth16**

- Repo: <https://github.com/zksecurity/signature-security-lean>. Covers BLS, OOPS, Proximity and
  Schnorr in the AGM/ROM. Build pins: *"VCVio `f5119c64`, agm-lean `c207f29d`, Caliper `b62f7c8b`
  (vendored with a minimal Lean 4.34 port)."* Not a SNARK, not Groth16.

### 3.6 Other leads (checked, lower relevance)

- **`zcash/ironwood`** — listed by the VCVio design note at **Lean `v4.30.0`**, with
  *"`Zcash/Common/DiscreteLogRelation.lean` and AGM soundness tree"*. This is the only candidate near
  the repo's version line, but it is a Zcash project (a discrete-log-relation AGM tree), **not
  Groth16** and not a general-purpose library. **UNVERIFIED** whether it is dependency-able or
  whether its `v4.30.0` (release) resolves against `v4.30.0-rc2` (pre-release).
- **Symplex** (Jutla & Roy, ePrint 2026/1886; IACR news
  <https://iacr.org/news/index.php?next=29500&channel=10>): *"The uniform algebraic extraction
  argument, perfect completeness, and perfect zero-knowledge are machine-checked in Lean 4 … Symplex
  keeps Groth16's proof shape and standard R1CS arithmetization, and is proved knowledge-sound in the
  standard Generic Group Model."* This is a **different scheme** with Groth16 syntax, proved in the
  **GGM** (not the AGM). I found **no public repository** — **UNVERIFIED** as adoptable.
- **`argumentcomputer/ZKSnark.lean`** — <https://github.com/argumentcomputer/ZKSnark.lean>: goal to
  *"Port the verification for knowledge soundness of the BabySNARK protocol"* and *"Do the same for
  the Groth16 protocol"*. Goal, not necessarily delivered — **UNVERIFIED** whether Groth16 soundness
  is complete there.
- **`psivesely/praxis-lean`** — <https://github.com/psivesely/praxis-lean>. Its assumptions table
  says Groth16 knowledge soundness is *"Outside Lean. … neither Groth16's knowledge soundness nor the
  encoding of its verifier as such a system is checked here."* Useful as evidence that a project that
  *needs* Groth16 still leaves it as an assumption.

### 3.7 Compatibility table (the decisive comparison)

| Development | Lean/Mathlib pin | Groth16? | AGM? | Source |
|---|---|---|---|---|
| **This repo** (`proofs/`) | **`v4.30.0-rc2`** (pre-release) | relation only, soundness **not** proved | n/a | `proofs/lakefile.lean`, `proofs/lake-manifest.json` |
| `BoltonBailey/formal-snarks-project` | `v4.33.0` | **yes** (Type I & III), `is_sound` | **yes** | `lean-toolchain`, `lakefile.toml`, `lake-manifest.json` |
| `Verified-zkEVM/VCVio` | `v4.36.0` | no | planned | `lean-toolchain`; `group-models.md` |
| `Verified-zkEVM/ArkLib` | `v4.36.0` | no ("no Groth16 in ArkLib yet") | `ArkLib/AGM/` only | `lean-toolchain`; `group-models.md` |
| `zksecurity/agm-lean` | Mathlib `v4.34.0` | no | interface only | `lake-manifest.json` |
| `zksecurity/signature-security-lean` | VCVio `f5119c64` (Lean 4.34) | no | yes (signatures) | README |
| `zcash/ironwood` | `v4.30.0` | no | discrete-log relation | VCVio `group-models.md` |

**No candidate pins ≤ `v4.30.0-rc2`.** The nearest is `v4.33.0` (Bailey–Miller) and `v4.30.0`
(ironwood, a release, not the repo's rc).

---

## 4. What integration would actually require

### 4.1 Is it a Lean library one can `require`, or a standalone development?

The Bailey–Miller project *is* a Lake library (`[[lean_lib]] name = "FormalSnarksProject"` in
`lakefile.toml`), so in principle it can be pulled in with a `require`. **In practice it cannot be
pulled into this tree**, because:

1. **Toolchain/Mathlib mismatch.** It pins `v4.33.0`; the repo pins `v4.30.0-rc2`. Lake resolves a
   single Mathlib; a dependency at `v4.33.0` will not resolve against a `v4.30.0-rc2` root. Adopting
   it forces *either* a Mathlib bump of the whole 102-file, ~38k-line development *or* a second Lean
   project with its own toolchain (which then cannot share types with the main tree).
2. **Extra transitive deps.** It needs `CompPoly` (a `BoltonBailey` fork at a named branch), `smt`
   (`ufmg-smite`, itself on `v4.33.0`), and `cvc5`. None of these is on the repo's pin; `CompPoly`'s
   availability at `v4.30.0-rc2` is **UNVERIFIED** (likely absent — the branch is "sparse-core" recent
   work).
3. **Proof style.** The Groth16 proofs lean on `integral_domain_tactic` (`SoundnessTactic/SoundnessProver`),
   `polyrith`, and computable-polynomial machinery in `CompPoly`. Vendoring the sources means porting
   that machinery across Mathlib versions, not copying two files.

### 4.2 Is Groth16 itself covered, or only a generic framework to instantiate?

**Groth16 itself is covered** — `is_sound` is *about Groth16*, for both pairing types, and it is
*generic in the QAP* (`u_*, v_*, w_*, r` are parameters). So the extraction argument is inherited.
But the repo's obligation is not "Groth16 is sound"; it is "**`WeightUpdateCircuit`'s** accepted
proof implies a witness satisfying `SeededWeightRelation`". Closing that still requires:

1. encoding `WeightUpdateCircuit` / `WeightUpdateCircuitSeeded` as a QAP (the `u/v/w` polynomials and
   the vanishing polynomial `t`), and
2. instantiating `is_sound` at that encoding to get the circuit-specific knowledge-soundness theorem,
   and
3. relating the modelled R1CS to the actual gnark/BN254 circuit (the repo already flags, in
   `theorem5_cryptography`, that the MPC setup is an in-process simulation and the round constants are
   a stand-in).

Steps 1–2 are the "restate the circuit relation inside its framework" the audit anticipated. Step 3
is a separate, pre-existing gap.

### 4.3 Cost estimate

| Route | Work | Est. | Risk |
|---|---|---|---|
| **A. Direct Lake dependency on `formal-snarks-project`** | Bump repo Mathlib `v4.30.0-rc2 → v4.33.0+`, fix breakage across 102 files, add `CompPoly`/`smt`/`cvc5`; then QAP-encode the circuit and instantiate `is_sound` | **weeks for the bump alone, then weeks for the encoding** (≥ 6–10 wks total) | high — the bump touches every existing proof, the removed `doc-gen4` pin, `aesop`/`batteries`, and the traceability tooling |
| **B. Second Lean project on `v4.33.0` depending on the framework; encode the circuit there; cite the resulting theorem** | Stand up a separate Lake project, QAP-encode the circuit, instantiate `is_sound`, wire it into docs/evidence | **~2–4 wks** (no repo bump) | medium — the theorem lives outside the main tree and cannot share types; the "correspondence to the deployed circuit" gap remains |
| **C. Explicit-structure fallback (recommended first step)** | State Groth16 AGM knowledge soundness as a named `structure`/`Prop` (`Groth16KnowledgeSound`) carried at the `WeightUpdateCircuit` theorem, cite the Bailey–Miller mechanisation, add a load-bearing negative control | **days** | low — matches the repo's existing `Ed25519GroupLaws` pattern; produces no new machine-checked Groth16 theorem in-repo |

### 4.4 Recommendation

1. **Now (days):** take **Route C**. Add a named `Groth16KnowledgeSound` structure/`Prop` at the
   `WeightUpdateCircuit` soundness theorem (mirroring `Ed25519GroupLaws`), record in the row Notes
   that *"the AGM knowledge-soundness of Groth16 is mechanised in `formal-snarks-project`; here it is
   an explicit standing assumption, not a re-formalisation"*, and add a machine-checked negative
   control so the assumption is load-bearing. This satisfies P3.3's acceptance test ("never 'not
   formalized' while the framework exists") without a toolchain migration.
2. **Later (if a real in-repo Groth16 theorem is wanted):** take **Route B** — a separate Lean
   project pinned to `v4.33.0` that depends on `formal-snarks-project`, encodes the circuit as a QAP,
   and instantiates `is_sound`. Do **not** attempt Route A's full-toolchain bump as a prerequisite for
   the ZK gap; it is the single largest, riskiest change available and is not required to make the
   claim honest.

### 4.5 The single biggest risk

**The Mathlib version gap.** The repo pins a *pre-release* (`v4.30.0-rc2`); every AGM/Groth16
candidate pins a *released* Mathlib of `v4.33.0` or later. Because Lake resolves one Mathlib, the
Bailey–Miller framework — the only candidate that actually proves Groth16 knowledge soundness —
**cannot be adopted as a dependency of this tree without first migrating the entire development's
toolchain.** "Adopting the framework" is therefore not a small wiring task; it is a toolchain
migration, and that migration is the dominant cost and the dominant failure mode. The audit's
re-classification of C-1 from *"intractable without upstream Mathlib work"* to *"requires adopting an
external Lean dependency"* is correct about *existence*, but needs a third clause: **adoption requires
a Mathlib migration, not just a dependency line.**

---

## 5. Bottom line for the audit

- The framework **exists** and covers Groth16 in the AGM: `BoltonBailey/formal-snarks-project`,
  `is_sound` for Groth16 Type I and Type III, free of `sorry`/`axiom` placeholders in the file I inspected.
- It is **not compatible** with the repo's `v4.30.0-rc2` pin; neither is VCVio, ArkLib, agm-lean, or
  signature-security-lean (all ≥ `v4.33.0`).
- Groth16 knowledge soundness is **proved somewhere** — for the *scheme*, generically in the QAP — but
  **not for this repo's `WeightUpdateCircuit` relation**, which would still need a QAP encoding.
- The gap **cannot be closed by adopting a dependency alone.** The honest, cheap closure is the
  explicit-structure fallback; the full closure is a separate project plus a QAP encoding.

---

## 6. What I could NOT verify

- **That the whole `formal-snarks-project` builds without `sorry` today.** I read two `Soundness.lean`
  files and grepped one for `sorry`/`axiom` (0 hits); I did not build the repo (no Lean build on this
  host, per instructions) and did not exhaustively grep every file. The README's *"restore the project
  to a building state"* is the maintainer's claim, and CI is configured, but I did not observe a green
  run.
- **`CompPoly`'s availability at `v4.30.0-rc2`.** Not checked; it is a recent fork branch and almost
  certainly absent, but this is inference, not evidence.
- **`zcash/ironwood`'s scope and whether its `v4.30.0` resolves against `v4.30.0-rc2`.** Only the
  VCVio design note's one-line description was read.
- **Whether `argumentcomputer/ZKSnark.lean` has completed Groth16 soundness.** Only the README goals
  were read.
- **Whether Symplex has a public Lean repository.** The IACR abstract claims Lean 4 mechanisation of
  its extraction argument; no repo was located.
- **VCVio's exact Mathlib commit** (I read `lean-toolchain` = `v4.36.0`; I did not fetch its
  `lake-manifest.json` for the Mathlib revision hash).
- **The `v4.30.0-rc2 → v4.33.0` migration's real breakage surface.** Estimated, not measured; no
  build was attempted.

---

## 7. Sources (URLs relied on)

Repository (local, read):
- `docs/FORMAL_VERIFICATION_GAP_AUDIT_AND_ROADMAP.md` (§3.2 C-1, §4.3, §5, Phase 3 P3.3)
- `docs/MAJOR_WIN_PLAN.md` (Appendix A.2; W2/W3)
- `proofs/lakefile.lean`, `proofs/lake-manifest.json`
- `proofs/Refinement/ZKCircuit.lean`
- `proofs/LeanFormalization/SeededWeightUpdate.lean`, `proofs/LeanFormalization/Theorem5Cryptography.lean`
- `proofs/FORMAL_TRACEABILITY_MATRIX.md` (rows 21, 22, 49)
- `proofs/theorem_claims.json` (`theorem5_cryptography`, `theorem6_seeded_weight`)

External:
- <https://www.usenix.org/system/files/usenixsecurity24-bailey.pdf>
- <https://eprint.iacr.org/2023/656>
- <https://github.com/BoltonBailey/formal-snarks-project>
- <https://raw.githubusercontent.com/BoltonBailey/formal-snarks-project/master/lean-toolchain>
- <https://raw.githubusercontent.com/BoltonBailey/formal-snarks-project/master/lakefile.toml>
- <https://raw.githubusercontent.com/BoltonBailey/formal-snarks-project/master/lake-manifest.json>
- <https://raw.githubusercontent.com/BoltonBailey/formal-snarks-project/master/.github/workflows/ci.yml>
- <https://raw.githubusercontent.com/BoltonBailey/formal-snarks-project/master/FormalSnarksProject/SNARKs/Groth16TypeI/Soundness.lean>
- <https://raw.githubusercontent.com/BoltonBailey/formal-snarks-project/master/FormalSnarksProject/SNARKs/Groth16TypeIII/Soundness.lean>
- <https://api.github.com/repos/BoltonBailey/formal-snarks-project/git/trees/master?recursive=1>
- <https://github.com/Verified-zkEVM/VCVio>
- <https://github.com/verified-zkevm/vcvio/blob/main/docs/design/group-models.md>
- <https://raw.githubusercontent.com/Verified-zkEVM/VCVio/main/lean-toolchain>
- <https://github.com/Verified-zkEVM/ArkLib>
- <https://raw.githubusercontent.com/Verified-zkEVM/ArkLib/main/lean-toolchain>
- <https://github.com/zksecurity/agm-lean>
- <https://raw.githubusercontent.com/zksecurity/agm-lean/main/lake-manifest.json>
- <https://github.com/zksecurity/signature-security-lean>
- <https://github.com/argumentcomputer/ZKSnark.lean>
- <https://github.com/psivesely/praxis-lean>
- <https://github.com/Verified-zkEVM/Overview>
- <https://iacr.org/news/index.php?next=29500&channel=10> (Symplex, ePrint 2026/1886)
- <https://mlcrypto.mit.edu/course/scribe-notes/lec14_scribe.pdf> (secondary; corroborates Groth16 Lean verification)
