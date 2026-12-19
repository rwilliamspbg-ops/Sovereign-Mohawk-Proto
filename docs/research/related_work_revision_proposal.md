# Related-Work Revision Proposal — Narrowing the Novelty Claim

**Status:** proposal only. This file is not applied to any manuscript. It is written
for a reviewer to accept, edit, or reject before a separate change lands in
`docs/ACADEMIC_PAPER.md` and its LaTeX twin `docs/sovereign_mohawk_ieee.tex`.

**Scope:** the two blanket novelty sentences in Section 14 ("Related Work"),
§14.1 and §14.2, and the absence of hierarchical/committee Byzantine-robust prior
art. Nothing here changes a formal claim or a measured number.

**Access date for every source below:** 2026-12-18.

---

## 1. The problem

The manuscript currently states, in §14.1:

> However, all prior theoretical guarantees were derived under flat network
> assumptions.

and in §14.2:

> However, existing HFL systems rely exclusively on heuristic security
> assumptions or flat simulations. Sovereign-Mohawk formalizes hierarchical
> composition in an interactive theorem prover and publishes a machine-checked
> disproof of its deterministic variant.

Both sentences are overbroad. There is a body of *multi-level / hierarchical*
Byzantine-robustness literature with per-level or committee-tree theoretical
results — including at least one explicit *per-level tolerance theorem* — that
§14.1 and §14.2 do not mention. "All prior theoretical guarantees were derived
under flat network assumptions" is therefore false as written, and "rely
exclusively on heuristic security assumptions or flat simulations" is false for
the hierarchical systems below.

The defensible novelty is narrower and is stated in §3.

---

## 2. Verified prior art (each work read in full)

Every work below was read from its full text (PDF or publisher HTML), not from a
search snippet. One-line differentiations are deliberately conservative.

### 2.1 ABD-HFL — the closest prior art

**An, T., Fdida, S., Potop-Butucaru, M., Tixeuil, S.** *ABD-HFL: Byzantine-resistant
Decentralized Hierarchical Federated Learning.* SPAA '25 (37th ACM Symp. on
Parallelism in Algorithms and Architectures), 2025, pp. 62–74.
DOI 10.1145/3694906.3743352; HAL hal-04627430v2.
<https://hal.science/hal-04627430>

*What it does:* a fully decentralized multi-tier HFL paradigm (no central
server) whose contribution is a **generic algorithm for "layer-by-layer
filtering"** that lets each level use a different aggregation scheme (a
Byzantine-robust aggregator or a distributed consensus mechanism). Section 4
gives a Byzantine-tolerance model with per-level tolerances γ1 (top level) and
γ2 (each subsequent level), and **Theorem 4.6** states that for a γ1–γ2
structure of N levels the maximum proportion of Byzantine nodes tolerated at
level ℓ is `1 − (1 − γ1)(1 − γ2)^ℓ`.

*One-line differentiation:* proves a **per-level Byzantine-tolerance theorem**
for a hierarchical pipeline (so hierarchical *theoretical* guarantees already
exist), but the result is a human-checked mathematical analysis that assumes a
fixed per-level tolerance γ1/γ2 and partially-synchronous delivery; it neither
exhibits a counterexample to *deterministic composition* of per-tier guards nor
bounds the *probability* that a tier exceeds its threshold under random
committee sampling.

### 2.2 Giskard — hierarchical committee-tree BFT

**Touat, O., Sabater, C., Maouche, M., Ben Mokhtar, S.** *Giskard: Byzantine
Robust and Private Aggregation for Large-Scale Decentralized Learning.*
arXiv:2606.19129 (v2, 22 Oct 2026). <https://arxiv.org/abs/2606.19129>

*What it does:* organizes `n` parties into a **tree of committees of size
O(log n)** and computes a differentially-private coordinate-wise approximate
median through a committee-adapted secure quantile search using MPC within each
committee. It proves security against static malicious adversaries and DP
properties, tolerates up to **n/4 Byzantine** parties, and scales to `n = 10^6`.

*One-line differentiation:* a **hierarchical committee-tree aggregation with
proven robustness (n/4) and privacy**, but the bound is the *deterministic*
coordinate-wise-median guarantee (a bounded adversary fraction), the hierarchy
exists to make MPC scalable and confidential rather than to formalize
composition, and the security proof is a paper proof — not machine-checked in an
interactive theorem prover.

### 2.3 DETOX — hierarchical robust gradient aggregation

**Rajput, S., Wang, H., Charles, Z., Papailiopoulos, D.** *DETOX: A
Redundancy-based Framework for Faster and More Robust Gradient Aggregation.*
NeurIPS 2019. <https://papers.neurips.cc/paper_files/paper/2019/file/415185ea244ea2b2bedeb0449b926802-Paper.pdf>

*What it does:* combines redundancy filtering (a majority vote over groups of
`r` redundant gradient computations) with a **hierarchical robust aggregation
step (HIER-AGGR)** that composes with *any* robust aggregator (geometric median,
Bulyan, Multi-Krum, …), with a near-linear per-iteration runtime.

*One-line differentiation:* demonstrates **hierarchical composition of robust
aggregators** and so rules out "hierarchical robust aggregation" as novel, but it
is distributed *training* under a parameter server that owns the data (the paper
leaves a federated/private variant as future work), its robustness argument is
redundancy + majority rather than a disproof of composition, and it gives no
probabilistic tier-threshold bound and no machine-checked proof.

### 2.4 FedRACE — hierarchical statistical robustness in FL

**Yan, G., Yang, S., Du, W.** *FedRACE: A Hierarchical and Statistical Framework
for Robust Federated Learning.* NeurIPS 2025.
<https://proceedings.neurips.cc/paper_files/paper/2025/file/57fbe68cb318cad62c4ae4c91c83cba3-Paper-Conference.pdf>

*What it does:* combines **HStat-Net** (a *hierarchical* representation network
that refines frozen features into linearly separable representations) with
**DevGuard** (server-side detection of malicious clients by GLM deviance with an
adaptive threshold from a Chebyshev misclassification bound and randomized
majority voting), evaluated on FedScale with CIFAR-100 / Food-101 / Tiny
ImageNet.

*One-line differentiation:* a **hierarchical, statistically-grounded robustness
framework for FL** (so "hierarchical" + "statistical robustness" is already in
the literature), but its hierarchy is in the representation network rather than
the aggregation topology, its guarantee is a *client-detection* misclassification
bound rather than a Byzantine-composition theorem, and it is not machine-checked.

### 2.5 Unverified leads (NOT citations — read before use)

ABD-HFL's related work names further Byzantine-HFL systems (e.g. RoHFL, BHFL,
R-HFL, SHFL, MH-FL, Async-HFL). These were **not** read for this proposal and
must not be cited until their primary text is read. They are listed here only as
leads.

---

## 3. What is genuinely new (the narrowed claim)

After the four works above, the following is still novel and is what the paper
should claim:

1. **A machine-checked disproof that deterministic composition of per-tier robust
   aggregators fails.** A concrete counterexample, formalized in Lean 4, in which
   a 60% global Byzantine leaf fraction passes the local per-tier Multi-Krum
   filters under concentrated placement. None of the prior works above exhibits a
   *counterexample to composition*; they assume or prove per-level bounds.
2. **A machine-checked probabilistic repair under an explicit sampling model.**
   Under an explicit i.i.d. Bernoulli committee-sampling model, the probability
   that *any* tier exceeds its Byzantine filtering threshold is bounded by a
   rational Chernoff bound, kernel-checked for `T = 200` committees and
   `c = 50,000` leaves per committee with `p = 1/10`, `k = 25,000`
   (`P_fail ≤ 200 × 10⁻¹⁰⁰⁰ ≈ 2 × 10⁻⁹⁹⁸`), with no trusted reflection
   (`native_decide` is not used). Prior work bounds a *fixed* adversary fraction
   per level (ABD-HFL) or a committee-tree robustness bound (Giskard); none gives
   a machine-checked *probability* that a tier exceeds its threshold under
   sampling.

The claim to **drop**: "the first framework to formalize hierarchical
composition" and "all prior theoretical guarantees were derived under flat
network assumptions". The claim to **keep**: a machine-checked *disproof of
deterministic composition* plus a machine-checked *probabilistic repair under an
explicit sampling model*.

---

## 4. Proposed replacement text

The paragraphs below are concrete replacements for the two sentences flagged in
§1. `[ABD-HFL]`, `[Giskard]`, `[DETOX]`, `[FedRACE]` are placeholder keys; the
reviewer must add the corresponding entries to the bibliography (numbered
references in `docs/ACADEMIC_PAPER.md`; `\cite{}` keys in the `.tex`).

### §14.1 — Byzantine-Robust Federated Learning

> Blanchard et al. [2] pioneered Byzantine-tolerant gradient descent with Krum and
> Multi-Krum for flat master-worker topologies. Subsequent works introduced
> Bulyan [22], coordinate-wise median, trimmed mean [7], geometric medians [6],
> and Zeno [32]. These single-tier bounds are derived for a flat topology, but
> hierarchical and committee-based systems do carry robustness results: DETOX
> [DETOX] composes redundancy filtering with a hierarchical robust aggregation
> step, and ABD-HFL [ABD-HFL] proves a per-level Byzantine-tolerance theorem
> (Theorem 4.6: a level-ℓ tolerated fraction of `1 − (1 − γ1)(1 − γ2)^ℓ` for
> per-level tolerances γ1, γ2). What these analyses assume, however, is a fixed
> per-level tolerance; none shows whether per-tier robust guards *compose
> deterministically*. Our counterexample demonstrates that they do not — a 60%
> global Byzantine leaf fraction passes the local per-tier filters under
> concentrated placement — and our machine-checked probabilistic repair bounds
> the tier-threshold exceedance under explicit i.i.d. Bernoulli committee
> sampling.

### §14.2 — Hierarchical Federated Learning Topologies

> To resolve bandwidth saturation in cellular and IoT networks, hierarchical FL
> (HFL) architectures cluster edge devices under intermediate gateways [8], [9].
> Robustness in hierarchical settings is an active area: ABD-HFL [ABD-HFL] gives
> a generic layer-by-layer filtering algorithm with a per-level tolerance
> theorem, Giskard [Giskard] proves a hierarchical committee-tree aggregation
> that is Byzantine-robust up to n/4 and differentially private, DETOX [DETOX]
> composes hierarchical robust aggregation, and FedRACE [FedRACE] provides
> hierarchical statistical client detection. These establish hierarchical
> Byzantine robustness heuristically or analytically, but none machine-checks the
> *composition* of per-tier guards or the *probability* that a tier exceeds its
> filtering threshold. Sovereign-Mohawk formalizes hierarchical composition in an
> interactive theorem prover: it publishes a machine-checked disproof of the
> deterministic composition of per-tier guards and a machine-checked Chernoff
> bound on tier-threshold exceedance under an explicit i.i.d. Bernoulli
> committee-sampling model.

**Note for the reviewer:** the LaTeX twin (`docs/sovereign_mohawk_ieee.tex`,
Section XIII, "Related Work") carries the same two sentences and must receive the
equivalent edit when this proposal is applied. That file is owned by the
manuscript-integrity change and is deliberately not edited here.

---

## 5. Verification log

| Work | Source read (full text) | Accessed |
| --- | --- | --- |
| ABD-HFL | PDF at <https://cnrs.hal.science/hal-04627430v2/file/TengFei_3694906.3743352.pdf> (abstract, §1, §2, §3, §4 incl. Definition 4.3 / Theorem 4.6 / Corollaries 4.7–4.8, §5) | 2026-12-18 |
| Giskard | arXiv abstract page <https://arxiv.org/abs/2606.19129> and full HTML v2 <https://arxiv.org/html/2606.19129v2> (§I Introduction, §II Background, §V Theoretical Analysis incl. Theorem 6) | 2026-12-18 |
| DETOX | PDF at <https://papers.neurips.cc/paper_files/paper/2019/file/415185ea244ea2b2bedeb0449b926802-Paper.pdf> (abstract, §1 Introduction, §2 Problem Setup, references) | 2026-12-18 |
| FedRACE | PDF at <https://proceedings.neurips.cc/paper_files/paper/2025/file/57fbe68cb318cad62c4ae4c91c83cba3-Paper-Conference.pdf> (abstract, §1 Introduction, §2 Background, §3 Design, Appendix A incl. Theorem 1 proof) | 2026-12-18 |

---

## 6. Residual risk

* **Mis-citation is worse than omission.** Every differentiation above is
  conservative: where a work's guarantee is deterministic (Giskard n/4, ABD-HFL
  per-level γ) it is described as deterministic, not as a probability bound.
* **Placeholder citation keys** must be resolved against the bibliography before
  the text lands; the numbered references in `docs/ACADEMIC_PAPER.md` will shift.
* **Scope of the counterexample.** The 60%-leaf counterexample is a statement
  about *deterministic* composition under concentrated placement; the proposed
  text says so and does not generalise it.
* **Preprint re-deposit.** The paper has a public preprint; changing §14.1/§14.2
  may require a versioned re-deposit (out of scope for this proposal).
