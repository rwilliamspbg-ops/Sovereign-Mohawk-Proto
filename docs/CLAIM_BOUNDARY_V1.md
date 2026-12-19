# Claim Boundary v1

> **Frozen 2026-12-04; corrected 2026-12-04 (v1.1 legacy ZK figure; v1.2 seeded circuit); amended 2026-12-13 (v1.3 toolchain-trust disclosure and v1.3 claim-surface corrections).** The v1.1 correction changed the legacy ZK cost citation/numbers to the current `weight-proof-latest.json` (11,165 constraints; 1.703 ms verify / 55.5 ms prove). v1.2 adds the optional seeded `WeightUpdateCircuitSeeded` from PR #496: 18,341 constraints; 0.902 ms verify / 80.19 ms prove / ~131.7 s development setup (`results/zk/weight-proof-seeded-latest.json`). The 11,165 figures are the legacy compatibility circuit, not the only current circuit. No claim was strengthened. This is the authoritative claim surface for Sovereign
> Mohawk Proto. If any public document (README, SECURITY.md, website, paper,
> badges, release notes, chat/attestation text) asserts something not supported
> here, the conflicting text is out of scope and must be narrowed or removed.
> v1 is frozen: amendments require a new version with an explicit diff and a
> consistency pass. Nothing in this document is strengthened by later work
> without a new version.

**One-sentence position.** Sovereign Mohawk Proto is a research prototype that
combines a Go federated-learning runtime with Lean 4 formalizations of stated
protocol models; it demonstrates model-checked properties and empirical
Go↔Lean correspondence, not a proven-secure or production-hardened system.

**How to use this page.** Read it before any other claim. Per-claim detail lives
in [docs/FORMAL_CLAIM_BOUNDARY.md](FORMAL_CLAIM_BOUNDARY.md) (generated from
`proofs/FORMAL_TRACEABILITY_MATRIX.md`, 49 rows) and
[proofs/FORMAL_TRACEABILITY_MATRIX.md](../proofs/FORMAL_TRACEABILITY_MATRIX.md).
This page governs what may be said; those pages govern how each claim was
obtained.

---

## 1. Machine-checked in Lean 4 — about stated models, not the Go binary

| Claim area | What is actually established | Explicit limits |
|---|---|---|
| Byzantine guard / hierarchical composition | Single-tier guard arithmetic (`n > 2f+2` style) for the stated integer/rational model. Deterministic hierarchical composition is **disproved** by a machine-checked counterexample (two-tier tree where local honest-majority guards hold while the global Byzantine leaf fraction is 60%). A Chernoff-style probabilistic repair is proved for **i.i.d. Bernoulli committee sampling** with `T=200`, `c=50,000` leaves. | No universal 55.5% / 80% / 2/3 Byzantine bound. The Chernoff repair is not a runtime liveness guarantee and assumes the stated sampling model, not a production committee-assignment policy. |
| RDP / privacy algebra | Gaussian completed-square integral, product-measure composition, diagonal multivariate Gaussian divergence, and an RDP→(ε,δ) conversion as an explicit rational bracket. | The conversion is a rational bracket, **not** an exact-equality proof. The model is a surrogate; it is not a proof about the Go accountant or about real DP deployment. |
| Convergence | Multi-Krum convergence without exact unbiasedness, and SGD descent with a real rate, are measure-theoretically or model-verified under stated hypotheses (descent lemma, unbiasedness/clustering-separation models). | Model-level. Not a proof of convergence for the Go runtime, non-IID deployment, or adversarial clusters outside the stated model. |
| Schnorr / Ed25519 identification and signatures | Special soundness, a combinatorial forking lemma, and a UF-CMA game in a **simplified random-oracle model** with an explicit discrete-log hardness hypothesis. Ed25519 field-arithmetic bridges and partial affine-law results (commutativity, identity, field-level compatibility). | Group laws and message encoding are partially formalized/assumed, not a proof about the production Ed25519 implementation. UF-CMA is not claimed for the production curve/library stack. |
| MiMC / ZK circuit relation | MiMC permutation model over BN254 with round constants parameterized; `WeightUpdateCircuit` relation modeled in Lean, including a seeded variant. | Groth16/q-SDH knowledge soundness, the real 110-round cipher's constants, and a real trusted setup are **not** formalized. Setup is an in-process simulated MPC ceremony in dev; production mode fails closed. |
| Multi-Krum clustering | Formal results for the stated clustering/separation model, including split-Byzantine cases under explicit assumptions. | Not unconditional; not a proof for arbitrary Byzantine placement or real data distributions. |

**Reading rule:** "proved" in this repository always means *proved in Lean 4
about the row's stated model and hypotheses*. It does not mean proved about the
Go binary, and it does not mean independent of the formalization assumptions.

## 2. Empirically tested — evidence, not a proof

| Evidence | What it shows | What it does not show |
|---|---|---|
| Go↔Lean correspondence checks (pinned vectors, replayed traces; Multi-Krum, RDP accountant, ZK circuit constraints) | The Go implementation agrees with the Lean model on the exercised inputs. | A machine-checked cross-language equality; Lean cannot invoke Go. Coverage is bounded by the pinned cases. |
| 500-node TPM-gated FL scale test (2026-02-23; 100/250/500 tiers, 5 rounds, 15% Byzantine injection; 217 ms/round at 500) | A large single-host-style scale test of the TPM-gated FL path completed. | A production deployment, a WAN, or a general scaling law. The manifest is a commit record with captured results; see the artifact. |
| 500-pod single-host Kind cluster; 1,500-node CI swarm profile; 1,000-node local simulator; 10k synthetic smoke | Runtime profiles and smoke paths work at those sizes in the tested environment. | No 10k deployment, no 10M-node deployment, no multi-host or WAN inference. CI "pass" is not assurance. |
| ZK cost artifacts: legacy compatibility `WeightUpdateCircuit` 1.703 ms verify / 55.5 ms prove (11,165 constraints; 2026-12-01); optional seeded `WeightUpdateCircuitSeeded` 0.902 ms verify / 80.19 ms prove / ~131.7 s development setup (18,341 constraints; 2026-12-03, PR #496) | Point-in-time measurements on the stated circuit and machine; the seeded mode is optional, not the default, and its setup is an in-process development ceremony. | Production verifier latency, hardware-independent cost, a real trusted setup, or knowledge soundness. No 10 ms verifier is claimed. |
| Transport, partition, and congestion probes | Single-host impairment simulation shows the probe paths work. | Real network partition behaviour, WAN latency, or attacker resistance. |

## 3. Explicit non-claims

This repository does **not** claim:

1. An independent external security audit, certification, or completion of any
   audit engagement. The CertiK package is a **handoff**: the audit summary
   records final external findings and remediation sign-off as **PENDING**.
2. Production readiness, general availability, mainnet, or a GA release. v1.0.0
   GA closure means the evidence bundle and gate artifacts are complete, not
   that a release was approved or cut.
3. Multi-host, WAN, or production-scale operation. The largest reproducible
   Kubernetes figure is a **500-pod single-host** cluster; the 1,500-node and
   10k figures are CI/synthetic runtime profiles, not deployments.
4. Groth16/q-SDH knowledge soundness, a real trusted-setup ceremony, or
   universal post-quantum security of the classical components.
5. End-to-end theorem-proved security of the Go binary, or security of the
   production Ed25519/ZK libraries by virtue of the Lean models.
6. EU AI Act conformity, CE marking, or legal compliance. The compliance
   matrix is an engineering mapping, not a legal assessment.
7. A 10 ms verifier, a 10M-node deployment, or a universal Byzantine-resilience
   guarantee.
8. That CI greenness, a passing go-live gate, or a self-attested attestation
   constitutes independent review.

## 4. Standing assumptions (explicit hypotheses, not axioms)

The Lean development declares **no** `axiom`, uses **no** `sorry`/`admit`, and carries **no** un-allowlisted `axiom` declaration; `scripts/ci/check_no_unsafe_placeholders.py` enforces all three and reports a clean scan. One narrower qualification is required for accuracy, because a **compiler-generated** axiom is invisible to that gate (see the v1.3 note below): eight declarations in the checked build transitively depend on `Lean.ofReduceBool` via `native_decide` -- `fixedWidth_addMul_false` and `fixedWidth_mulMul_false` (`CanonicalGroupLaws.lean`), `sha512Pad_112_bytes` (`SHA512.lean`, a module no claim cites), `unrestricted_lt_iff_uninhabited`, `float_signed_zero_mutual_le` and `float_signed_zero_distinct_bits` (`Refinement/MultiKrum.lean`), and `Refinement.SignedZeroFix.negZero_bits` with `Refinement.SignedZeroFix.old_le_antisymm_refuted` (`Refinement/SignedZeroFix.lean`). All eight are **negative controls or IEEE-754 testbed lemmas**; every matrix-cited capstone was probed with `#print axioms` and reports only `propext`, `Classical.choice` and `Quot.sound`. `scripts/ci/check_native_decide_trust.py` enforces that boundary. Its source scan reports **12** syntactic `native_decide` occurrences across those 4 files (`LeanFormalization/CanonicalGroupLaws.lean`, `LeanFormalization/SHA512.lean`, `Refinement/MultiKrum.lean`, `Refinement/SignedZeroFix.lean`) -- several declarations use it more than once -- while **8** is the number of *declarations* whose transitive `#print axioms` set carries `Lean.ofReduceBool`; the two counts measure different things and do not disagree. The following are explicit hypotheses at their use sites: `FloatOrderLaws` (non-NaN total order),
`Fact (Nat.Prime q)`, `SchnorrDLHard`, and `Ed25519GroupLaws`. Model-level
assumptions include i.i.d. Bernoulli committee assignment, clustering/separation
models, a uniform-challenge random oracle, and the descent-lemma hypotheses.
Full per-row status is in the traceability matrix; the assumptions are not
silently discharged.

## 5. Evidence rules for every public surface

1. Every public number or status must point to a regenerable artifact (path or
   command), not to narrative alone.
2. "Self-attested" is not "independently reviewed". Dated point-in-time captures
   are not current measurements.
3. A CI workflow badge reports only the named job's status. It is not an audit,
   certification, or production-readiness proof.
4. Claims stronger than this boundary are prohibited; when in doubt, demote or
   narrow. Never strengthen a claim to fill a gap.
5. Any public claim about scale, security, privacy, or production status must
   resolve to an [Assurance Status](AUDIT_ASSURANCE_STATUS.md) row and, where a
   number is involved, an evidence index entry.

## 6. Change control

- v1 is frozen for this review cycle. Subagents may propose demotions, deletions,
  and pointers to this document; they may not edit this file.
- Amendments require a versioned diff, an explicit rationale, and a re-run of the
  consistency pass over README, SECURITY.md, website, paper, and badges.
- No document may reintroduce a vacuous, superseded, or stronger claim by
  omission. If a claim is retired, the retirement must be visible (superseded
  marker or deletion), not silently replaced.

### v1.3 (2026-12-13) — toolchain-trust disclosure and claim-surface corrections

Amendments in this version, all demotions or corrections; **no claim was strengthened**:

1. §4: the unqualified sentence "the Lean development is axiom-free and sorry-free" is replaced by the precise statement, including the eight `native_decide`/`Lean.ofReduceBool` declarations (all negative controls or testbed lemmas). The old sentence was true of every matrix-cited capstone and false as written; the gate that should have caught the difference (`check_no_unsafe_placeholders.py`) greps for the `axiom` keyword and structurally cannot see a compiler-generated axiom. `scripts/ci/check_native_decide_trust.py` closes that hole. Its source scan reports **12** syntactic `native_decide` occurrences across the 4 files that carry the trust (`LeanFormalization/CanonicalGroupLaws.lean`, `LeanFormalization/SHA512.lean`, `Refinement/MultiKrum.lean`, `Refinement/SignedZeroFix.lean`), while **8** is the number of *declarations* whose transitive axiom set carries `Lean.ofReduceBool` (several declarations use `native_decide` more than once); the two counts measure different things and do not disagree.
2. Matrix row 15 Notes: the cell previously described two machine-checked `decide` counterexamples (`transferSpec_absent_account_drops_value`, `transferSpec_permits_insufficient_balance`) that **do not exist as declarations** and whose statements are false against the current `transferSpec`. Replaced with the four machine-checked witnesses of the current guards.
3. Matrix row 7 Status: `Verified` (outside the status taxonomy, so unclassifiable and un-gated) becomes `empirically_verified_integration`, which is what the row's evidence supports.
4. Matrix "Quarantined Modules": two further files (`AffinePointGroupLaws.lean`, `DescentInequalityFiltered.lean`) were quarantined — both **never compiled** and both broken. The section's stated mechanism ("the default `lean_lib` glob covers every `.lean` file under the directory regardless of the import graph") was wrong and is corrected: Lake resolves the default glob through the root module's import closure.