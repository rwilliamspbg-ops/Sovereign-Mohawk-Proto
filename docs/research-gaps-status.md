# Research Gaps — Status, Outside Formalizations, and Close-vs-Proof Plan

**Date:** 2026-12-22
**Repo:** `Sovereign-Mohawk-Proto` — Lean 4.30.0-rc2 + Mathlib v4.30.0-rc2
**Source:** delegated research fan-out `deleg_6c831591` (5 subagents, gaps 1–5), all completed.
**Purpose:** current status of the five open research gaps — what the repo already proves, what
outside formalizations/literature exist, and for each gap whether it **closes via a translation
lemma into the repo's framework** or **requires an own proof**.

This is a living status document, not a claim surface. It tracks research findings and an
implementation plan; it does not assert that any gap is closed until a Lean theorem is added and
compiled (see §6).

---

## 0. Cross-cutting findings

- **Toolchain drift is the universal blocker.** Every external formalization is pinned at Lean
  v4.33+ (Bailey-Miller v4.33.0, lean-quorum v4.33.0-rc1, vltanh v4.35.0-rc3, PaperLib v4.36.0,
  cslib-frontier v4.38-rc1-era) vs your repo's **v4.30.0-rc2**. Direct import is never a drop-in;
  each needs a port or a separate toolchain-upgrade decision.
- **Two gaps the repo has substantially solved** (hard math in-repo): **Gap 1** (correlated
  multivariate Gaussian RDP) and **Gap 4** (exact hypergeometric mass/monotonicity **plus** the
  general MGF-dominance Chernoff tail bound — `hypergeometricMGF_le` and
  `hypergeometricTail_le_chernoff` in `HypergeometricCommittee.lean`). Remaining
  work there is framework bridges + exact conversion + mechanism wrappers — mostly short
  translation lemmas plus a few own proofs.
- **Three gaps need new proofs for the specific pieces**: **Gap 2** (general measure-theoretic
  adaptive multi-round composition; exact/optimal conversion), **Gap 3** (unconditional Groth16
  soundness + QAP/circuit correspondence + AGM extraction), **Gap 5** (adaptive-corruption BFT
  robustness/liveness). No machine-checked formalization exists for those specific pieces.
- **Verification status (what is/is not verified):**
  - The 5 subagents did **not** rebuild any external Lean library (`vltanh`, `cslib-frontier`,
    `PaperLib`, `formal-snarks-project`, …). Theorem statements are from source/docs, not re-run
    builds. Several items explicitly unverified: Symplex (no public repo), `argumentcomputer/ZKSnark.lean`
    (goals-only), AutoG&P (cannot express indexed q-SDH), some licenses unconfirmed.
  - The repo's axiom set for `RenyiDivergenceMultivariateCovariance.lean` was **not** independently
    re-verified (no `#print axioms`; a rebuild timed out). Confirmed only: no `sorry`/`admit` in the file.
  - The clean CIFAR-10 run and PR #709 are real (see §5); the research findings are source-level.
- **No blanket auto-merge.** PR #709 is open and **not merged** (awaiting a per-PR green/merge word).

---

## 1. Summary table

| Gap | Repo already proves | Outside machine-checked | Verdict |
|---|---|---|---|
| 1. Multivariate Gaussian | Correlated RDP α/2·μᵀS⁻¹μ for PD S, α≠1; diagonal; α=1 limit + KL wrapper | None for general different-covariance or exact (ε,δ); Sato Isabelle is 1-D only | **Core closes in-repo**; bridge + mechanism wrapper = translation lemmas; exact conversion + α=1 + Σ₀≠Σ₁ = own proofs |
| 2. Multi-round composition + exact conversion | Product-PMF sequential/adaptive composition; Mironov analytic rdpToApproxDP + rational log sandwich (α=10) | Sato Isabelle (general continuous/adaptive composition, via Giry/sub-probability) | **Partial template (translation lemma)**; optimal profile conv. (Riess), exact Gaussian conv. (Balle-Wang/Sommer), adaptive profile conv. (Chourasia) = **own proofs** |
| 3. Groth16/q-SDH | Route C: `Groth16KnowledgeSound` Prop+extract as hypothesis (not discharged) + negative control | Bailey-Miller Lean 4 v4.33 (scheme-level, generic QAP); Rothmann Isabelle (AGM+t-SDH+KZG) | **No adoptable proof** (needs v4.33 migration); Route C is the honest state; real theorem = own proof / Path B spike |
| 4. Hypergeometric tail | Exact mass + monotonicity (Vandermonde, mass=1, anti/zero, iid-understates) **+ general MGF dominance `hypergeometricMGF_le` + Chernoff tail bound `hypergeometricTail_le_chernoff` + union-bound instantiation `hypergeometric_biased_union_bound`** (all kernel-checked, no `native_decide`) | cslib-frontier (closest match), vltanh (easiest port), PaperLib (most complete), TauCeti (model) | **Closed in-repo** — MGF dominance `E[z^X] ≤ (1−p+pz)^c`, `hypergeometricTail ≤ (1−p+pz)^c/z^k`, and `biased_union_bound` instantiated; deeper adaptive-corruption model out of scope (§6) |
| 5. BFT/adaptive corruption | Static-only (5/9, Multi-Krum, n>2f+2, i.i.d. Chernoff) — **no adaptive-corruption theorem** | None adaptive-corruption; lean-quorum/lean-dag/Bythos/Shipwright/Zug are static | **Own proof required** (no formalization exists); route = monotone schedule + final-set/backdating + budget-shift lemmas |

---

## 2. Gap 1 — Multivariate / correlated Gaussian

**Repo (PR #543).** `gaussianRDPMeasure_correlated_of_posDef`
(`proofs/LeanFormalization/RenyiDivergenceMultivariateCovariance.lean:960`) proves
`D_α(N(μ,S)||N(0,S)) = α/2·μᵀS⁻¹μ` for any `Matrix.PosDef S`, α≠1, plus the `S=B*B` form,
diagonal recovery (`RenyiDivergenceMultivariate.lean:100`), α=1 refutation/punctured limit, and a
separate `renyiDivergenceMeasureKL` wrapper (since `RenyiDivergenceMeasure` is 0 at α=1 by total
division). **Stale docstrings** in `RenyiDivergenceMultivariate.lean`/`GaussianMechanism.lean`
still say "correlated open" — PR #543 supersedes that wording.

**Outside:** Bun–Steinke Lemma 16 (scalar)/17 (isotropic) + Prop 6 (zCDP) / Prop 3 (zCDP→DP) —
paper only. Pillutla et al. 2025 (vector/matrix-valued L2 sensitivity, 1/σ-GDP, correlated-noise
`CG+Z`) — survey. Sato 2026 Isabelle — 1-D Gaussian (Lemma 3.9), multi-D "n applications" remark,
no arbitrary covariance. SampCert — discrete. No machine-checked general different-covariance
(Σ₀≠Σ₁) or exact (ε,δ) conversion outside the repo.

**Verdict:** The core formula **closes in-repo**. Remaining, in priority:
- (a) **Translation lemma — 1-D DONE** (this work): `gaussianDensity_eq_gaussianPDFReal`,
  `gaussianDensity_ae_eq_rnDeriv_gaussianReal` and `gaussianRDPMeasure_eq_rnDeriv_gaussianReal`
  show the repo's scalar `gaussianDensity` is exactly Mathlib's `gaussianPDFReal`, i.e. (a.e.) the
  Radon–Nikodym derivative of Mathlib's `gaussianReal` measure w.r.t. `volume`, so the
  density-vs-`volume` divergence and the measure-theoretic divergence agree. **The multivariate
  case remains blocked**: Mathlib has `multivariateGaussian` but no density/`rnDeriv` for it (or
  for `stdGaussian`), so the bridge there would need the multivariate Gaussian density proved from
  scratch (change of variables).
- (b) **Vector/matrix-valued mechanism wrapper — DONE** (this work):
  `gaussianRDPMeasure_mechanism_le` bounds `D_α(N(μ,S)‖N(0,S)) ≤ (α/2)·‖μ‖²/λ` for a
  positive-definite `S` with `S ⪰ λ·1` (quadratic-form form `λ‖v‖² ≤ vᵀSv`), derived from
  `gaussianRDPMeasure_correlated_of_posDef` and the Rayleigh-quotient lemma
  `dotProduct_inv_mulVec_le_of_quadraticForm` (`μᵀS⁻¹μ ≤ ‖μ‖²/λ`, proved via the CFC square root).
  The `λ_min(S)` form is stated as the equivalent quadratic-form hypothesis `S ⪰ λ·1` rather than
  via eigenvalues (Mathlib has no smallest-eigenvalue API at this pin). **Isotropic
  specialization (`S = σ²·1`) not added.**
- (c) **Exact (ε,δ) conversion** — repo has a two-sided rational bracket at α=10, not exact;
  own proof (Balle-Wang/Sommer exact Gaussian, or Hölder + change-of-measure).
- (d) **α=1 cleanup** — definitional artifact; repo has the KL wrapper but hasn't integrated it.
- (e) **General different-covariance RDP** (Σ₀≠Σ₁) — not in repo or outside; own proof.

**Next:** (a) 1-D and (b) are done. Remaining: the multivariate case of (a) (needs the
multivariate Gaussian density from scratch); the isotropic specialization of (b); then exact
conversion, α=1 integration, different-covariance as separate items. Update stale docstrings.

---

## 3. Gap 2 — Measure-theoretic multi-round composition + exact conversion

**Repo.** Product-PMF sequential/adaptive composition (`Theorem2RDP.lean`), Mironov analytic
`rdpToApproxDP` (`RDPAccountant.lean`), `rdpLog_sandwich` two-sided rational log bound
(`RDPLogBound.lean`), and the α=10 Gaussian bracket (`GaussianApproxDP.lean`) — which
**explicitly leaves the general measure-theoretic (ε,δ) theorem, correlated multivariate, and
adaptive composition open**.

**Outside.** Sato 2026 Isabelle — the only machine-checked general continuous/adaptive composition
(Giry monad, sub-probability algebras, f-divergence approximability, composition/conversion/moment
accountants); **not** the tight Abadi subsampling lemma, SGD explicitly rough. Riess et al. 2026 —
optimal profile-level conversion `f_ρ(α)=sup_{τ≥0.5} f_{τ,ρ(τ)}` (Prop 2.4 Bernoulli/2-cut,
Thm 4.4 optimality); **original proof, no formalization**. Chourasia et al. 2025 — exactly tight
adaptive composition of privacy profiles under conditional domination (Thm 13/14; naive PLD
convolution fails under adaptivity); **original proof**. Balle-Wang 2018 — exact Gaussian conversion
(Thm 5/8), analytic. Sommer et al. 2020 — exact n-fold Gauss/PLD + CLT for ADP (Thm 5), analytic.
Also: Luccioli/Degenne (f-divergence/DPI only), Mathlib `renyiDiv` (foundation; caveat: for
α∈(0,1) the composition-product and integral definitions of Rényi divergence **do not coincide** —
Degenne arXiv:2510.04070).

**Verdict:** Sato Isabelle is a **partial template** (needs a translation lemma to Mathlib
`ProbabilityTheory.Kernel`/sub-probability; Giry/measure API ≠ Mathlib). The **optimal profile
conversion (Riess)**, **exact Gaussian conversion (Balle-Wang/Sommer)**, and **adaptive profile
composition under conditional domination (Chourasia)** all need **own proofs**. The repo's
composition is product-PMF only (doesn't cover general dependent/adaptive rounds), and its
conversion is analytic single-point + rational bracket — **not optimal, not exact**.

**Next:** (1) port/prove a Mathlib Kernel-level adaptive composition (check the α<1 definitional
issue first); (2) formalize Riess's optimal boundary (or a sufficient version); (3) Balle-Wang/Sommer
exact Gaussian + n-fold PLD; (4) Chourasia adaptive profile composition under conditional domination.
Keep `RDPLogBound` as a computational eval lemma — **do not present it as the exact/optimal
conversion**. Correlated/non-independent rounds remain a joint-PLD original proof, not sum-of-RDP.

---

## 4. Gap 3 — Groth16 / q-SDH

**Repo (Route C).** `Groth16KnowledgeSound` is a `Prop` with field `extract`, used as a hypothesis
at `weight_impl_knowledge_sound` (not discharged) + negative control
`weight_impl_accepts_without_relation`. **Missing:** unconditional Groth16 knowledge soundness for
the compiled circuit; any q-SDH/t-SDH assumption; QAP encoding of the 13 conjuncts
(`u/v/w`, `t=∏(X−r_i)`); Go/gnark→Lean correspondence; pairing/Tate-Weil machinery at the pin
(v4.30.0-rc2 has **no** Weil/Tate pairing, no `Mathlib/Crypto`).

**Outside.** Bailey-Miller `formal-snarks-project` (Lean 4 **v4.33.0**, Groth16 Type I/III
`is_sound`, generic in QAP, AGM; only 2 of 6 proofs in Lean 4; needs v4.33+ migration; not built
here). Rothmann Isabelle AFP — **AGM + t-SDH + KZG knowledge soundness** (t-SDH not q-SDH, KZG not
Groth16, relaxed AGM; best AGM/extraction template). ArkLib/VCVio/agm-lean — IOP protocols, AGM
design-note/planned, **no Groth16 theorem**. Symplex (Lean 4 per abstract, different scheme, GGM
not AGM, no repo — **unverified**). Shirzad `groth-lower-bound-lean` (different scheme, GGM not
AGM). `argumentcomputer/ZKSnark.lean` (goals only). Palak & Haines EasyCrypt KZG (binding/eval-
binding/hiding, **no** knowledge soundness). AutoG&P (q-SDH game but no indexed variables).

**Trusted setup / circuit:** toxic waste & MPC ceremony not modeled; the Lean toy `weightImplVerify`
is **not** Groth16's verifier (real verifier is in Go/gnark); ZK is separate from soundness; AGM is
a modeling assumption (Zhang–Zhou–Katz: AGM doesn't auto-transfer to GGM as formally stated).

**Verdict:** Route C is the **honest current state** (assumption named + load-bearing, not
discharged) — satisfies "never not formalized while the framework exists" but is **not an in-repo
Groth16 theorem**. **No existing formalization is adoptable into v4.30.0-rc2 without migration.**
If a real Groth16 theorem is needed: run a **version-negotiation spike (Path B — separate v4.33.0
project, QAP encoding, instantiate Bailey-Miller `is_sound`, cite) before Path A (from scratch,
multi-month, very high risk, no pairing/hardness at the pin)**. The key missing lemma is **QAP/circuit
correspondence + AGM representation/extraction — not a measure-theoretic transfer** (the repo is
discrete Mathlib algebra). Phrase as "in the AGM, AGM as explicit assumption."

**Next:** record traceability (scheme-level external = Bailey-Miller; AGM/t-SDH/extractability
external = Rothmann; neither adoptable without migration). Optionally run the Path B spike if a real
theorem is needed. Do **not** claim end-to-end Go/gnark soundness without the separate correspondence.

---

## 5. Gap 4 — Hypergeometric tail (sampling without replacement)

**Repo.** `HypergeometricCommittee.lean` proves exact mass/monotonicity (Vandermonde
`sum_hypergeometricCount`, `sum_hypergeometricProb`, `hypergeometricTail_le_one/_anti/_zero`, and an
`iid_understates` witness 5/21 vs 144/625 at N=10,K=4,c=5,k=3). **The tail bound is now proved
too** (this work): `hypergeometricMGF_le` (the hypergeometric MGF is dominated by the binomial MGF
with the same mean, `∑_i z^i·hypergeometricProb N K c i ≤ (1−p+pz)^c`, `p=K/N`, `z≥1`) and
`hypergeometricTail_le_chernoff` (`hypergeometricTail N K c k ≤ (1−p+pz)^c / z^k`). The proof is
kernel-checked (`lake build`, no `native_decide`): a Vandermonde reindex in the `t = z−1` basis
(`sum_choose_mul_choose`, `hypergeometric_mgf_expand`), the falling-factorial inequality
`descFactorial_mul_pow_le`/`choose_term_le`, term-wise comparison, then the weighted extension
`z^k ≤ z^i` and division by `z^k`. What remains is only the `biased_union_bound`
(`CommitteeSelection.lean`) instantiation — it still consumes a **named** tail — and
`chernoffBoundZ` (`Theorem1BFT.lean:493`) is the Binomial-model analogue.

**Outside.** **cslib-frontier** `Cslib.Hypergeometric` — closest statement match (count-based
upper-tail Chernoff δ²/(2+δ), MGF dominance `hypergeometric_mgf_le_binomial`, additive
`exp(-2η²|A|)`); v4.38-era, port needed. **vltanh** Graham — self-contained, additive Hoeffding
lower tail + quarter-tail constants (`e^{-k/32}`, `e^{-k/24}`), axiom-clean (only
propext/Classical.choice/Quot.sound), v4.35-rc3, **closest to the repo's cardinality style**,
port + 2 small corollaries. **PaperLib** — most complete (Serfling upper/two-sided, Hoeffding
MGF/two-sided, Chvátal KL upper/lower, two-sided `2e^{-2ε²s}`); measure-theoretic, v4.36, heaviest
port, **AI-generated — verify every statement**. TauCeti — measure/model + Hoeffding convex-order.
No formalization for original Serfling/Hoeffding/Chvátal or modern refinements; Isabelle AFP
"Concentration Inequalities" has **no** hypergeometric-specific tail; Coq ITP 2025 is Bernoulli-only;
Agda/HOL4 none.

**Verdict:** **Core closed in-repo (own proof, no port needed).** The MGF dominance
`E[z^X] ≤ (1−p+pz)^c` (p=K/N) and the derived `hypergeometricTail ≤ (1−p+pz)^c/z^k` are now
machine-checked in `HypergeometricCommittee.lean` via a Vandermonde reindex (`t = z−1` basis) plus a
falling-factorial term-wise inequality — no external port and no toolchain upgrade required (the
in-repo proof sidesteps the v4.30.0-rc2 vs v4.35/v4.36/v4.38 drift entirely). cslib-frontier =
closest external statement match; vltanh = easiest port template; PaperLib = best completeness
reference (all now moot for the core inequality). **Not sufficient alone** for the full
adaptive-corruption model (repo excludes adaptive corruption, grinding, a Byzantine orchestrator,
and a PMF-level adversary-vs-sampler game).

**Next:** none for the core — `biased_union_bound` is now instantiated
(`CommitteeSelection.hypergeometric_biased_union_bound`), supplying the per-committee tail from the
without-replacement model (`hypergeometricTail`) and discharging `hb` with
`hypergeometricTail_le_chernoff`. A polynomial Chebyshev bound is easier but **not** the exponential
Chernoff and likely insufficient for the liveness argument; the adaptive-corruption model of §6
remains out of scope.

---

## 6. Gap 5 — BFT / adaptive corruption

**Repo.** Static-Byzantine results only (5/9 guard, hierarchical composition counterexample,
Multi-Krum selection safety under a clustering/separation model, n>2f+2 guard, Chernoff for i.i.d.
Bernoulli committee labels). **No** theorem for a corrupt set that changes over rounds; the residual
list names "adaptive corruption" unformalized.

**Outside.** **No machine-checked BFT/consensus formalization with a changing corrupt set exists** —
every one uses a fixed/static Byzantine set (Bythos `isByz: Address→bool`, lean-quorum `F:Finset |F|≤f`,
Shipwright Byzantine participants, Zug n>3f static, lean-dag static + `Adaptive/` is **leader
schedules not corruption**, Veil no Byzantine case study, leanda/Thomsen static). Closest frameworks:
lean-quorum (61 theorems, quorum/threshold, `F:Finset |F|≤f` — applies per round to `C r`;
partial_component), Shipwright (PBFT safety+liveness Lean impl, static Byzantine participants, best
template but no adaptive theorem), lean-dag (hybrid `fb`/`fc` + necessary bound, Adaptive/ leader
schedules), Bythos (Coq compositional, `isByz` static parameterizable), Veil (framework, no Byzantine
case study), Zug (clean small Lean BFT, n>3f static). Background/theory: ePrint 2025/510 survey
(Krum/Trimmed Mean insufficient vs adaptive — motivates the gap, **no theorem**), arXiv 2607.14413
(precise adaptive schedule `C_r` monotone budget `t`, round-complexity lower bound
`Ω(t²/(n log(n+1)))` — best precise model definition, **no proof**).

**Verdict:** **Own proof required** (no formalization exists). Best route: add a round-indexed
monotone schedule `C r` to an existing static framework (lean-quorum/lean-dag), prove a
**final-set/backdating lemma for safety** (reuse repo static theorems), and a **budget-shift lemma
for the committee-sampling Chernoff** (threshold shift by `f`; global budget needs a weak-composition
union bound factor `C(f+T−1,T−1)`, polynomial in T for fixed f). Template:
`RenyiDivergenceAdaptiveRO.lean` (prefix-dependent function on a finite sample space). **Liveness
under temporary corruption is NOT implied by static liveness** (needs delayed/mildly-adaptive or
fairness). Risks: strong adaptivity/after-the-fact removal breaks backdating (need
erasure/commit-reveal or a weaker theorem); global budget changes the Chernoff factor; toolchain
drift; repo 5/9 and n>2f+2 are aggregation/committee-specific and don't auto-transfer to adaptive
n/3 or n/2.

**Next:** first lemma `schedule_budget_shift` / `final_set_abstraction` (bridge to reuse repo static
theorems), then `committee_budget_shift` for the probabilistic layer.

---

## 7. Implementation / testing plan (follow-up)

Highest-value, most tractable items first. Each is implemented as a new/updated Lean file and built
with `lake build`; results recorded here.

1. **Gap 1 — mechanism wrapper (b) DONE** (`gaussianRDPMeasure_mechanism_le` +
   `dotProduct_inv_mulVec_le_of_quadraticForm`: `D_α(N(μ,S)‖N(0,S)) ≤ (α/2)·‖μ‖²/λ` for `S ⪰ λ·1`);
   **translation lemma (a) 1-D DONE** (`gaussianDensity_eq_gaussianPDFReal`,
   `gaussianDensity_ae_eq_rnDeriv_gaussianReal`, `gaussianRDPMeasure_eq_rnDeriv_gaussianReal`).
   **Remaining:** multivariate (a), isotropic specialization `S = σ²·1`.
2. **Gap 4 — MGF dominance + hypergeometric Chernoff + union bound — DONE**
   (`hypergeometricMGF_le`, `hypergeometricTail_le_chernoff`: `hypergeometricTail N K c k ≤
   (1−p+pz)^c/z^k` for z≥1; `hypergeometric_biased_union_bound` instantiates `biased_union_bound`
   with the hypergeometric tail). Kernel-checked; the `iid_understates` negative control stands.
3. **Gap 2 — Mathlib Kernel-level adaptive composition** (port/prove; check α<1 definitional issue
   first) and the exact Gaussian conversion (Balle-Wang) as separate mechanism-specific theorems.
4. **Gap 3 —** keep Route C; optionally the Path B version-negotiation spike (separate v4.33.0
   project). No in-repo Groth16 theorem at the pin without migration.
5. **Gap 5 —** original proof; `schedule_budget_shift`/`final_set_abstraction` first, then
   `committee_budget_shift`; liveness needs delayed/mildly-adaptive or fairness.

Build/test method: edit the relevant `proofs/LeanFormalization/*.lean`, run `lake build` in
`proofs/`, and record pass/fail + any `#print axioms` here. External libraries are not rebuilt; only
in-repo proofs are compiled and tested.