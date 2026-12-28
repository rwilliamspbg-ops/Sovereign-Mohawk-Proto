# Sovereign-Mohawk: Machine-Checked Hierarchical Byzantine Resilience and Probabilistic Composition for Federated Learning

**Ryan Williams**  
*Sovereign Mohawk Proto LLC, Seattle, WA, USA*  
Email: `contact@sovereign-mohawk.org`  
Repository: [https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto)

**IEEE Transactions on Dependable and Secure Computing (TDSC)** / **IEEE Symposium on Security and Privacy (S&P)** Standards Manuscript  
*Target Length: 12--14 Pages (IEEE Double-Column Equivalent)*

---

### Abstract
Federated learning (FL) at scale requires aggregating model updates across multi-tier topologies while tolerating adversarial participants. A pervasive foundational assumption in hierarchical FL design is compositional safety: if every local aggregation tier enforces an honest-majority guard (e.g., Multi-Krum), the overall network inherits global Byzantine fault tolerance. In this paper, we present **Sovereign-Mohawk**, an FL architecture and Lean 4 formal development that refutes and repairs this assumption.

First, we present a machine-checked negative result: a concrete counterexample in Lean 4 showing that naive deterministic composition of per-tier Multi-Krum guards fails, allowing a 60% global Byzantine leaf fraction to pass local filters under concentrated placement. Second, we formalize a probabilistic repair proving that under explicit i.i.d. Bernoulli committee sampling, the probability of any tier exceeding its Byzantine filtering threshold is strictly bounded by a Chernoff bound over rationals, verified in Lean 4 for $T = 200$ committees and $c = 50,000$ leaves per committee ($P_{\text{fail}} \le 200 \times 10^{-1000} \approx 2 \times 10^{-998}$). Third, we formalize eight core theoretical developments, including Rényi Differential Privacy (RDP) with constructivist rational logarithmic bounds, logarithmic path-depth routing, MiMC permutation polynomials over BN254 scalar fields, Robbins-Siegmund supermartingale convergence, and post-quantum cryptographic (PQC) dual-signature migration non-hijack guarantees. We further machine-check the Edwards–Montgomery–Weierstrass addition-law bridge (including the $x_3=0$ torsion case and twisted-Edwards completeness), and prove associativity of the concrete Ed25519 affine law **conditionally**, with every remaining hypothesis stated explicitly. Fourth, we couple these formal artifacts with a Go runtime exercised in local and single-host testbeds and evaluate the system across multi-node Kubernetes-in-Docker (Kind) clusters (up to 500 pods), CI swarm matrices (500–1,500 nodes), and a 1,000-node simulator target under safe (10% Byzantine) and edge (35% Byzantine) adversarial regimes. We additionally report a measured CIFAR-10 Byzantine ablation at the reduced scale recorded in its evidence artifact — 20 simulated clients on a single host, 30 rounds, 35% Byzantine — in which Multi-Krum recovers to the clean-baseline accuracy (39.60% vs. 39.55%) while unfiltered FedAvg under attack collapses to chance (9.25%), and a Gaussian-mechanism DP ablation at $\epsilon = 2.0$, $\delta = 10^{-5}$ also collapses to chance (9.65% and 10.00%), a negative result at this model scale (§13.2–13.3). Containerized round-latency figures are modeled, not measured (§13.4). **Scope caveat:** the Lean development is sorry-free apart from eleven `native_decide`/`Lean.ofReduceBool` declarations (all negative controls or IEEE-754 testbed lemmas; see [Claim Boundary v1 §4](CLAIM_BOUNDARY_V1.md)), with explicit hypotheses, but its results are machine-checked *about stated models and hypotheses*; the Go↔Lean correspondence is checked empirically (pinned `#eval` vectors, replayed traces), never by a machine-checked cross-language equality, because Lean cannot invoke Go source. Per-claim status is recorded in `proofs/FORMAL_TRACEABILITY_MATRIX.md` and
defined by the claim-status taxonomy of §3, which separates results proved
about a model from results measured against the runtime. Those statuses are
enforced by machine-checked CI gates -- compile coverage (no unimported Lean
file), status/trust (manifest vs taxonomy vs matrix, with an axiom probe),
document provenance (audited commit, no uncommitted self-description,
superseded-report banner) and native-decide trust (a six-file allowlist) --
so the published surface, not just the prose, is checked.

**Index Terms:** Federated Learning, Byzantine Fault Tolerance, Formal Verification, Interactive Theorem Proving, Lean 4, Hierarchical Aggregation, Differential Privacy, Zero-Knowledge Proofs, Post-Quantum Cryptography.

---

## 1. Introduction

Federated Learning (FL) enables distributed entities to collaboratively train shared machine learning models without centralizing proprietary training datasets [1]. As FL scales to global deployment environments encompassing millions of heterogeneous devices, system architects encounter what we term the **Trust-Scale Paradox**: larger node populations geometrically increase the probability of encountering Byzantine faults, intentional model poisoning attacks, and network partitioning, while the processing and cryptographic verification overhead of aggregation must remain strictly sub-linear in total participant count.

To mitigate network congestion and distributed communication bottlenecks, modern large-scale FL architectures organize participants into multi-tier topological hierarchies (e.g., Device Edge $\to$ Regional Aggregator $\to$ Continental Gateway $\to$ Global Orchestrator) [8], [9]. A ubiquitous assumption in the hierarchical FL literature is *compositional safety*: if every individual aggregation node enforces a localized Byzantine filter (such as Multi-Krum [2]), the entire network structure is assumed to inherit global Byzantine fault tolerance up to the per-tier tolerance threshold.

```
+--------------------------------------------------------------------------------------------------+
|                                     THE TRUST-SCALE PARADOX                                      |
|                                                                                                  |
|   Scale: Millions of Edge Nodes ------> Geometric Explosion of Byzantine Failure Risk           |
|                                         & Strategic Adversarial Collusion                        |
|                                                                                                  |
|   Resource Constraints -----------> Aggregation, Cryptographic Attestation, and Privacy          |
|                                     Accounting MUST Remain Strictly Sub-Linear: O(d log n)       |
+--------------------------------------------------------------------------------------------------+
```

### 1.1 The Compositional Fallacy in Hierarchical FL
In this work, we demonstrate that this pervasive assumption is fundamentally flawed. In a hierarchical aggregation tree, parent nodes only observe the aggregated vector summaries emitted by child nodes; they cannot directly audit the inner constituent gradients of individual edge devices. If an adversary strategically concentrates corrupt workers into specific sub-clusters, intermediate aggregation tiers can satisfy their local honest-majority filters while the global fraction of Byzantine workers drastically exceeds the theoretical safety threshold. Consequently, deterministic localized filtering guarantees do *not* compose inductively across tiers.

To establish this result beyond mathematical doubt, we leverage interactive theorem proving in Lean 4 [19]. We construct a machine-checked counterexample demonstrating that a two-tier hierarchy enforcing strict per-tier weighted majority guards allows a 60% global Byzantine leaf population to subvert the system. This negative result disproves deterministic hierarchical composition for the credited-weight guard the system actually uses; no per-tier threshold fixes the gap, because it is structural.

### 1.2 Probabilistic Repair and Multi-Faceted Verification
To restore provable system-wide security, we formalize a machine-checked *probabilistic repair*. Rather than permitting static or adversarial participant placement, nodes are assigned to aggregation committees via an explicit independently and identically distributed (i.i.d.) Bernoulli process. Under this random assignment model, we prove that the probability of any aggregation committee violating its local Byzantine threshold decays exponentially. While standard pen-and-paper proofs invoke continuous moment-generating functions and Kullback-Leibler (KL) divergences, such transcendental machinery introduces non-computability and floating-point soundless hazards in formal logic. We solve this by formalizing an exact rational Chernoff bound at arbitrary rational base $z \ge 1$ entirely over $\mathbb{Q}$. Reducing the goal modulo its common $1000$th power and deciding the remaining $11^{50} \le 2^{74} \cdot 5^{49}$ by exact rational arithmetic, we certify that for a global system of 10 million nodes divided into $T = 200$ committees of $c = 50,000$ leaves under a 10% global Byzantine adversary, the failure probability across the entire hierarchy is strictly upper-bounded by $200 \times 10^{-1000} \approx 2 \times 10^{-998}$.

We embody these mathematical insights within **Sovereign-Mohawk**, an industrial-grade federated learning architecture that pairs a scope-labelled Lean 4 formal development with a high-performance Go runtime; the runtime has been exercised in local and single-host research testbeds, not a production-hardened deployment. The system integrates multi-tier Rényi Differential Privacy (RDP) accounting with verified rational logarithm bounds, flat Groth16 zero-knowledge proofs over MiMC hash commitments, Robbins-Siegmund supermartingale convergence lemmas, and post-quantum cryptographic (PQC) dual-signature migration non-hijack invariants.

### 1.3 Core Contributions
This paper makes eight core contributions spanning formal verification, cryptographic architecture, and empirical systems evaluation:
1. **Machine-Checked Disproof of Composition (Theorem 1):** We formalize an inductive tree structure (`HTree`) and construct a machine-checked counterexample in Lean 4 proving that *weighted* per-tier honest-majority guards do not compose deterministically (the counterexample uses the actual `HTree.safe` credited-weight predicate; it does not refute every conceivable per-tier rule), permitting a 60% Byzantine leaf fraction.
2. **Exact Rational Chernoff Repair (Theorem 1):** We prove the binomial mean from first principles in Lean 4 and establish an exponential rational Chernoff tail bound. We formally prove why polynomial Markov bounds fail at scale ($40 > 1$) and certify that the Chernoff bound bounds hierarchical failure probability below $200 \times 10^{-1000}$ **under the explicit i.i.d. Bernoulli committee-assignment model** — the scope of the result, not a guarantee about adversarial placement. We additionally attach that bound to the runtime's actual precondition: `guardThreshold c = (c-1)/2` is proved to be exactly the failure point of `n > 2f + 2`, giving a protocol-level bound on the probability that any committee refuses to run Multi-Krum.
3. **Constructivist RDP Accounting (Theorem 2):** We formalize Rényi Differential Privacy tensorization over independent mechanisms and solve the constructive non-computability of $\ln(z)$ by proving a two-sided rational sandwich bound in Lean 4, enabling exact $(\epsilon, \delta)$-DP verification.
4. **Wire-Format Refinement and Communication Depth (Theorem 3):** We prove an $O(d \log n)$ path-depth complexity bound and check a **formula-level** correspondence between the Lean 4 transport model and Go's IEEE-754 gradient serialization in CI — there is no machine-checked cross-language equivalence, because Lean cannot invoke Go source.
5. **MiMC Permutation and zk-SNARK Verifiability (Theorem 5):** We prove that the MiMC round polynomial $x \mapsto (x + k + c)^5$ is injective under explicit `Nat.Prime` / `Nat.Coprime` hypotheses (instantiated at the BN254 scalar modulus as `mimcRound_bn254_injective`, with `Nat.Prime r` left as an explicit hypothesis and exponent coprimality discharged concretely), and formalize an $O(1)$ scale-invariant Groth16 verifier cost **model** — a constant operation count, not a soundness proof. In addition, we give a **proper reduction for the Schnorr/Ed25519 identification protocol** (`SchnorrReduction.lean`): special soundness (two accepting transcripts with the same commitment and different challenges recover the key), honest-verifier zero-knowledge, and a forger-implies-discrete-log reduction whose forking step is now itself proved (`SchnorrForking.lean`: `exists_fork_of_card`, `forking_extractor`, `fork_recovers_key`, matrix row 25), with the non-vacuous hardness framing running through `DLPHardBound` rather than the unsatisfiable `SchnorrDLHard`. A full Groth16/q-SDH formalization remains out of reach: Mathlib has no pairing or computational-hardness machinery. Separately, we prove the Edwards→Montgomery→Weierstrass addition-law bridge over an arbitrary field (§12, matrix row 47): the $x_3=0$ torsion case, twisted-Edwards completeness under `IsSquare (-1)` and nonsquare $d$, and a conditional associativity theorem for the concrete `affineAdd`.
6. **Robbins-Siegmund Stochastic Convergence (Theorem 6):** We formalize non-IID SGD descent inequalities and machine-check the Robbins-Siegmund almost-supermartingale lemma, as a **deterministic** limit statement about nonnegative almost-supermartingales; stochastic convergence is a corollary under the model's conditions, not a theorem about the deployed optimizer.
7. **PQC Migration Non-Hijack Invariants (Theorems 7 & 8):** We formalize a UF-CMA adversarial game and verify *structural* invariants of state ledger transitions across cutover epochs; the named theorems are conditional on UF-CMA hardness and on witnessed acceptance.
8. **Grounded Swarm Evaluation & Traceability:** We evaluate the Go runtime across single-host Kind Kubernetes clusters (up to 500 pods), CI swarm matrices (500–1,500 nodes), and a 1,000-node simulator target under safe (10% Byzantine) and edge (35% Byzantine) attacks, and we report a measured CIFAR-10 Byzantine ablation at the reduced scale recorded in its evidence artifact (§13.2–13.3): Multi-Krum recovers to the clean-baseline accuracy (39.60% vs. 39.55%) while unfiltered FedAvg collapses to chance (9.25%), and the DP ablation collapses to chance (9.65% and 10.00%) — a negative result at this model scale. Claims are tracked in an automated CI traceability matrix that records each claim's status — including those that are surrogates or empirical rather than fully formalized.

---

## 2. System Architecture and Threat Model

### 2.1 Four-Tier Topological Hierarchy
Sovereign-Mohawk structures participant devices into a four-tier aggregation tree parameterized by branching factor $b = 10$, designed to scale to an operational capacity of $10^7$ edge participants:

```
[Tier 4: Global Orchestrator] (N=1, Commits state to ledger, finalizes theta_{t+1})
                 ^
                 | (20 Continental Streams)
[Tier 3: Continental Gateways] (N=20, Verifies Groth16 proofs over MiMC commitments)
                 ^
                 | (10 Regional Streams per Gateway)
[Tier 2: Regional Aggregators] (N=200, Executes Multi-Krum filtering over c=50,000 leaves)
                 ^
                 | (50,000 Edge Gradient Vectors per Regional Committee)
[Tier 1: Edge Device Population] (N=10,000,000, Local SGD, RDP Gaussian Noise, Paillier/FP32)
```

* **Tier 1 (Edge Devices, $L_1$):** Millions of edge nodes execute local stochastic gradient descent (SGD) over private data shards. Nodes apply local differential privacy noise and homomorphically encrypt or compress gradient updates. Synchrony bound $\Delta_1 = 30\text{ s}$.
* **Tier 2 (Regional Aggregators, $L_2$):** Aggregators collect gradient batches from local edge clusters ($c = 50,000$), execute Multi-Krum Byzantine filtering, and compute intermediate aggregated vectors. Synchrony bound $\Delta_2 = 150\text{ s}$.
* **Tier 3 (Continental Gateways, $L_3$):** Gateways perform cross-regional aggregation, verifying succinct zero-knowledge validity proofs (Groth16/BN254) submitted by Tier 2 aggregators. Synchrony bound $\Delta_3 = 600\text{ s}$.
* **Tier 4 (Global Orchestrator, $L_4$):** The root orchestrator synthesizes continental updates into the new global model parameter vector $\theta_{t+1}$ and commits the round state to an append-only token ledger.

| Tier Level | Nominal Count | Fan-in ($b$) | Sync Bound ($\Delta$) | Cryptographic / Statistical Primitive |
| :--- | :--- | :--- | :--- | :--- |
| **Tier 1 ($L_1$ Edge)** | $10,000,000$ | --- | $30\text{ s}$ | Gaussian RDP ($\sigma^2$), Local Clipping |
| **Tier 2 ($L_2$ Regional)** | $200$ | $50,000$ | $150\text{ s}$ | Multi-Krum ($2f < n$), Paillier-2048 |
| **Tier 3 ($L_3$ Continental)** | $20$ | $10$ | $600\text{ s}$ | Groth16/BN254 Pairing, MiMC-5 Hash |
| **Tier 4 ($L_4$ Global)** | $1$ | $20$ | Eventual | Hybrid X25519-ML-KEM-768, XMSS Ledger |

*Table 1: Four-Tier Topological Parameters, Capacities, and Security Controls.*

### 2.2 Network and Adversary Model
We adopt the partially synchronous network model of Dwork, Lynch, and Stockmeyer [3], assuming a Global Stabilization Time (GST) after which message delivery delays between honest nodes are strictly bounded by tier-specific thresholds $\Delta_t$.

> **Definition 1 ($(f, d)$-Byzantine Adversary):** An adversary controls up to $f$ participant nodes across the network and may arbitrarily delay up to $d$ honest messages per tier by at most $\Delta_{\text{adv}}$. Corrupted Byzantine nodes may deviate arbitrarily from the protocol:
> 1. *State Manipulation:* Injecting malicious gradient vectors designed to maximize model divergence or introduce targeted backdoors.
> 2. *Equivocation:* Transmitting conflicting model updates to different regional aggregators.
> 3. *Collusion:* Sharing full parameter states and coordinating update vectors across arbitrary aggregation tiers.
> 4. *Adaptive Straggling:* Withholding updates or timing message delivery to maximize straggler penalties and induce timeout stalls.

Cryptographic primitives (Groth16/BN254 pairing groups, MiMC hash functions, XMSS stateful hash signatures, and ML-KEM-768 lattice encapsulations) are assumed computationally unforgeable under standard hardness assumptions (q-SDH, DLP, MLWE).

```
====================================================================================================
Algorithm 1: Multi-Krum Local Aggregation Filtering
====================================================================================================
Input:  Gradient set G = {g_1, g_2, ..., g_n}, Byzantine bound f satisfying n >= 2f + 3,
        selection parameter m.
Output: Aggregated gradient vector \tilde{g}.
1: Set default selection size m <- n - f - 2;
2: for each gradient g_i in G do
3:     Find the m nearest neighbors of g_i in G \ {g_i}, denoted NN(g_i, m);
4:     Compute Euclidean distance score:
             s_i <- sum_{g_j in NN(g_i, m)} ||g_i - g_j||^2;
5: end for
6: Sort candidate indices by ascending score: s_{\pi(1)} <= s_{\pi(2)} <= ... <= s_{\pi(n)};
7: Select index set of lowest scores: S <- {\pi(1), \pi(2), ..., \pi(m)};
8: return \tilde{g} <- (1/m) * sum_{i in S} g_i;
====================================================================================================
```

### 2.3 Scope Boundaries

Three boundaries are relevant throughout, and §3 states them as an explicit
claim-status taxonomy rather than leaving them implicit:

1. **Topological vs. empirical scale.** The $10^7$ figure is strictly a topological
   design capacity parameter ($T=200, c=50,000$). Empirical testbed measurements are
   conducted on single-host Kind Kubernetes clusters up to 500 active pods, CI swarm
   matrices from 500 to 1,500 container nodes, and 1,000-node Python simulator runs.
2. **Assumption boundaries.** The formalization is **sorry-free**, with explicit hypotheses, apart from eleven `native_decide`/`Lean.ofReduceBool` declarations (all negative controls or IEEE-754 testbed lemmas; see [Claim Boundary v1 §4](CLAIM_BOUNDARY_V1.md)); `#print axioms`
   reports only Mathlib's foundation: `propext`, `Classical.choice`, `Quot.sound`).
   What remains are explicit hypotheses at each use site — `FloatOrderLaws`
   (IEEE-754 non-NaN order), `Fact (Nat.Prime dlL)`, `DLPHardBound` (a
   discrete-log hardness bound over the public key and a finite random tape, with
   conclusion $1/N + \epsilon$ and a non-vacuity witness `dlp_hardness_nonvacuous`;
   the earlier `SchnorrDLHard` hypothesis is now a machine-checked *unsatisfiable*
   control, `schnorrDLHard_unsat`, not a live assumption) and `Ed25519GroupLaws` (four explicit curve-model
   laws). The Edwards↔Montgomery↔Weierstrass bridge is now proved over an
   arbitrary field, including the torsion case and completeness under
   `IsSquare (-1)` and `¬ IsSquare d`; the concrete `affineAdd` is associative
   only conditionally. The Gaussian mechanism's Rényi divergence is **derived**, not assumed:
   `gaussianRDPBound_measure` obtains $D_\alpha = \alpha\Delta^2/(2\sigma^2)$
   unconditionally from a proved completed-square integral (§6.1). Groth16
   succinctness is an abstract constant-operation model, not a pairing-based
   proof. §3.3 restates this precisely.
3. **Traceability.** Every claim in this paper maps to an entry in our machine-readable
   formal traceability matrix (`FORMAL_TRACEABILITY_MATRIX.md`), which records the
   Lean module, the runtime evidence and the claim's status. Not every entry is
   `fully_formalized`; several are surrogates, models or empirical correspondences,
   and the matrix says so per row. The status vocabulary is defined in §3.1.

---

## 3. Claim Status and Epistemic Scope

This paper makes claims of different strengths. Rather than let "machine-checked" do
all the work in the abstract, we state once, explicitly, what *kind* of claim each
result is, and we repeat that status per claim in
`proofs/FORMAL_TRACEABILITY_MATRIX.md` (§12).

### 3.1 A status taxonomy

| Status | Meaning | Example in this paper |
| --- | --- | --- |
| `fully_formalized` | Proved in Lean 4 from stated definitions and hypotheses; `#print axioms` reports only Mathlib's foundation | the local guard arithmetic (§4), the composition counterexample (§4), the Chernoff repair (§5) |
| `model_verified` / `surrogate_verified` | Proved, but *about a model* that is not the runtime object | the constant-operation Groth16 cost model (§8.3); the integer/rational additive RDP ledger (§6.1) |
| `structural` | Invariants proved about a state machine, conditional on a hardness assumption that is not itself formalized | PQC non-hijack (§10) |
| `circuit_relation_modeled` | The proof system's accepted (statement, witness) pairs are modelled and proved; the cryptographic soundness of the proof system is not | `WeightUpdateCircuit` (§8.4) |
| `group_law_partially_formalized` | Field-level compatibility, completeness and conditional associativity are proved; an unconditional group law for the concrete implementation is not | Edwards↔Montgomery bridge and conditional `affineAdd` associativity (§12, matrix row 47) |
| `empirical` | Measured or pinned against the runtime, not proved across it | Go↔Lean correspondences (§7, §11), the Kind scale numbers (§13) |

### 3.2 Model vs. runtime

Three distinct objects are easy to conflate, and conflating them is the single most
common way a formal-methods paper overclaims:

1. **The runtime object** — Go code that actually executes.
2. **A Lean model of it** — definitions in `proofs/` intended to describe it.
3. **A proof about the model.**

Only (3) is machine-checked. (2) is validated by pinned `#eval` vectors and replayed
traces, because **Lean cannot invoke Go source**: there is no machine-checked
cross-language equality anywhere in this development. When this paper says a theorem
"corresponds to" a Go function, it means a transcription of the Lean definition was
checked against the Go output on specific inputs — not that the two were proved
equal, and not that they agree on all inputs.

### 3.3 Axioms and hypotheses

The Lean development is **sorry-free, with explicit hypotheses**, apart from eleven `native_decide`/`Lean.ofReduceBool` declarations (all negative controls or IEEE-754 testbed lemmas; see [Claim Boundary v1 §4](CLAIM_BOUNDARY_V1.md)). `native_decide`
is confined to a six-file allowlist (11 declarations) enforced by
`scripts/ci/check_native_decide_trust.py`; the axiom probe resolves every
cited symbol with foundation-only axioms (`propext`,
`Classical.choice`, `Quot.sound`) except seven external `CausalMohawkBridge`
symbols on row 20, which are non-gating (`empirical_pinned_external`).
What remains are explicit hypotheses at each use site: `FloatOrderLaws` (IEEE-754 non-NaN order,
§11), `Fact (Nat.Prime dlL)`, `Nat.Prime bn254Prime` for the BN254 MiMC
instantiation (§8.2), `DLPHardBound` (a discrete-log hardness bound over the
public key and a finite random tape, conclusion $1/N + \epsilon$, with the
non-vacuity witness `dlp_hardness_nonvacuous`), and `Ed25519GroupLaws affineBase`
(four explicit curve-model laws; the concrete `affineAdd` is bridged to the
field-level Edwards model in `EdwardsWeierstrassBridge` /
`MontgomeryEdwardsAdditionCompat`, §12/row 47. `AffinePointGroupLaws.lean`
remains quarantined -- it does not compile -- and is not part of the built
library; `zeroMul` and `oneMul` are now proved theorems
`affineScalarMulImpl_zero` / `affineScalarMulImpl_one`, not hypotheses).
The earlier `SchnorrDLHard` hardness hypothesis is **not** a live assumption:
`schnorrDLHard_unsat` machine-checks that it is unsatisfiable (the identity
adversary returns its input wrapped in `some`), so every theorem that took it as
a hypothesis was vacuous; no in-code consumer of it remains. For the Edwards bridge (§12), `IsSquare (-1)`
is proved from $p \equiv 1 \pmod 4$, and the secant, doubling, negation and
completeness lemmas are proved sorry-free (Claim Boundary v1 §4), with explicit hypotheses and with
load-bearing negative controls;
primality of `ed25519P` and nonsquareness of `ed25519D` are now proved as
theorems, while the admissibility/distinctness conditions of the concrete
associativity theorem remain explicit hypotheses. No global `axiom` is used, and no proof
uses `sorry` or `admit`. The field prime $p$ is proved; the subgroup order $L$ is still an explicit hypothesis.

### 3.4 What is deliberately not claimed

- **Groth16 / q-SDH soundness is not formalized.** Mathlib has no pairing or
  computational-hardness machinery; the feasibility scout is recorded in
  `proofs/theorem_claims.json`. The circuit relation (§8.4) is proved *about*
  the proof system, not a soundness proof *of* it.
- **MiMC collision resistance is not formalized.** What is proved is the algebraic
  injectivity of the round function under explicit prime/coprimality hypotheses
  (§8.2).
- **The trusted setup is an in-process simulated ceremony** (`mpcSetupBN254`), not a
  distributed ceremony over independent machines. It is a development key.
- **The SDK benchmark's advertised 10 ms figure is a `time.sleep`.** The measured
  verification cost is 1.703 ms and proving is 55.5 ms (§8.4). Retraction of the
  stale figure across the documentation is pending.
- **Unconditional Ed25519 group associativity is not claimed.**
  `affineAdd_associative_of_complete` is conditional on on-curve equations,
  canonical coordinates, branch exclusions, and admissibility/distinctness
  conditions. `Nat.Prime ed25519P` and `¬ IsSquare (ed25519D : ZMod ed25519P)`
  are now machine-checked theorems. Nonsquareness of $d$ alone is insufficient
  for completeness: the machine-checked negative control over
  $\mathbb{F}_{11}$ uses $d=2$.

### 3.5 Verification gates and manifests

The claim surface is not left to prose: five CI gates enforce it, and the
regressions that exercise them live in `tests/scripts/ci/`. All run locally
without `make` (`python3 scripts/ci/...`) and in CI through
`make audit-ready-check` / the `verify-proofs` workflow.

- **Compile coverage** (`scripts/ci/check_compile_coverage.py`): every
  `*.lean` under `proofs/LeanFormalization`, `proofs/Specification` and
  `proofs/Refinement` must be reachable from an entry module or listed in
  `proofs/quarantined/manifest.json` with a non-empty reason and a known kind
  (`quarantined` or `runner`). The real tree has 93 files: 92 reachable, 4
  quarantined drafts and 1 runner (`Ed25519Test.lean`, executed via
  `ci_command`). A quarantined file that becomes imported fails the gate.
- **Status/trust** (`scripts/ci/check_status_trust.py`): the 51-row
  `proofs/status_manifest.json` must agree with `proofs/status_taxonomy.json`
  and with every matrix Status cell; in strict mode every probe-required
  row's symbols must resolve in the axiom probe with foundation-only axioms.
  Strict mode requires the axiom probe and covers 26 probe-required rows;
  it must report 26/26 OK, 0 failures (27 before row 33 was demoted from
  `fully_formalized` to `bridge_partial`). Rows that are not probe-required
  are tier 1-4 model claims, not unchecked claims.
- **Axiom probe** (`scripts/ci/check_native_decide_trust.py --json
  results/proofs/axiom_probe.json`): `#print axioms` over the cited
  declarations. The current probe resolves 588/657 symbols; the 7 unresolved
  are external `CausalMohawkBridge` symbols on row 20 (`Chernoff.*`,
  `Composition.chernoff_probability_bound`, `Lorentz.*`), which are outside
  the bridge and non-gating. No un-allowlisted trust-carrying declaration is
  reported; `native_decide` appears only in the six-file allowlist.
- **Document provenance** (`scripts/ci/check_doc_provenance.py`): the audited
  document must carry a full 40-hex `Tree audited:` sha that exists and is
  an ancestor of HEAD, must not self-describe as uncommitted (or carry a
  `Committed:` marker), accepts an older audited commit only when the document
  declares itself historical (otherwise the gate fails; `--require-head` is
  strict), and the 2026-04-19 completion report must carry a `SUPERSEDED`
  banner so it cannot be cited as current.
- **Placeholder scan** (`scripts/ci/check_no_unsafe_placeholders.py`): no
  `sorry`, no `admit`, no un-allowlisted `axiom`. The Float order laws are
  structure fields, not axioms (§11.3).

The manifests are the auditable summary: `proofs/status_manifest.json`
(62 rows), `proofs/status_taxonomy.json` (tiers 1-5), and
`proofs/quarantined/manifest.json` (4 quarantined drafts with reasons plus
the Ed25519 runner). The regression suites (19 compile-coverage, 32
status-trust, 20 doc-provenance checks) pass locally;
`results/proofs/axiom_probe.json` is generated and gitignored, and the
Makefile order (probe, then status/trust) is enforced by `audit-ready-check`.

---

## 4. Machine-Checked Disproof of Deterministic Hierarchical Composition

### 4.1 Single-Tier Byzantine Filtering Guard
At a single aggregation tier receiving $n$ candidate gradient updates, Algorithm 1 guarantees that if the Byzantine node count $f$ satisfies the honest-majority condition, the selected aggregate is bounded within a Euclidean hyper-sphere centered at the true mean of honest updates [2]. In Lean 4 (`LeanFormalization/Theorem1BFT.lean`), we formalize the local guard condition:
$$\mathcal{G}_{\text{local}}(n, f) \equiv (2f < n) \land (9f < 5n)$$

The condition $2f < n$ establishes strict honest majority, while $9f < 5n$ is the single-tier 5/9 profile guard arithmetic checked for concrete configurations — a per-tier, guard-conditional fact, not a global Byzantine tolerance.

### 4.2 The Inductive Composition Fallacy
Let a tree hierarchy have $L$ levels, where level $l$ contains $T_l$ aggregators. It has been conjectured across the distributed FL literature that if $\mathcal{G}_{\text{local}}(n_{l,i}, f_{l,i})$ holds for every aggregator $i$ at every level $l$, the overall network satisfies a global Byzantine tolerance bound $f_{\text{global}} / n_{\text{global}} < 1/2$.

The mathematical flaw in this inductive hypothesis lies in information hiding at aggregation boundaries: a parent aggregator only receives a single filtered vector from each child committee. The parent cannot distinguish whether a child committee was 100% honest or 49% Byzantine; in both cases, the child's local guard passes, and the child's output is credited with full committee weight. An adversary exploiting this asymmetry can concentrate honest nodes into sacrificial subtrees while overloading other branches.

### 4.3 Lean 4 Formalization of the Counterexample
To formally invalidate deterministic composition, we define an inductive aggregation tree data structure in Lean 4:

```lean
inductive HTree where
  | leaf (byzantine : Bool)
  | node (children : List HTree)

mutual
/-- Total leaf count in the subtree. -/
def HTree.totalLeaves : HTree -> Nat
  | .leaf _ => 1
  | .node cs => HTree.totalLeavesList cs

def HTree.totalLeavesList : List HTree -> Nat
  | [] => 0
  | c :: cs => c.totalLeaves + HTree.totalLeavesList cs
end

mutual
/-- True (ground-truth) count of Byzantine leaves in the subtree. -/
def HTree.byzantineLeaves : HTree -> Nat
  | .leaf b => if b then 1 else 0
  | .node cs => HTree.byzantineLeavesList cs

def HTree.byzantineLeavesList : List HTree -> Nat
  | [] => 0
  | c :: cs => c.byzantineLeaves + HTree.byzantineLeavesList cs
end

mutual
/-- Leaf-weight credited by a parent applying the weighted local-majority rule:
    a node is credited the sum of each child's full leaf count if that child
    is itself locally safe, else 0. -/
def HTree.safeLeafWeight : HTree -> Nat
  | .leaf b => if b then 0 else 1
  | .node cs => HTree.safeLeafWeightList cs

def HTree.safeLeafWeightList : List HTree -> Nat
  | [] => 0
  | c :: cs =>
      (if 2 * c.safeLeafWeight > c.totalLeaves then c.totalLeaves else 0)
      + HTree.safeLeafWeightList cs
end

def HTree.safe (t : HTree) : Prop :=
  2 * t.safeLeafWeight > t.totalLeaves
```

In the formalization above, `HTree.safeLeafWeight` formalizes the recursive credit assigned by a parent: if a child satisfies the local majority guard ($2 \times \text{safeLeafWeight} > \text{totalLeaves}$), the parent credits the child with its *entire* leaf count.

```
                      +---------------------------------------+
                      |                 Root                  |
                      | Total: 5, Byz: 3 (60%), SafeWeight: 3 |
                      | Guard: 2 * 3 > 5 (6 > 5) -> PASS      |
                      +---------------------------------------+
                                     /         \
                                    /           \
         +-----------------------------+     +-----------------------------+
         |         Committee A         |     |         Committee B         |
         | Total: 3, Byz: 1, Honest: 2 |     | Total: 2, Byz: 2, Honest: 0 |
         | Guard: 2 * 2 > 3 -> PASS    |     | Guard: 2 * 0 > 2 -> FAIL    |
         | (Credited Weight: 3)        |     | (Credited Weight: 0)        |
         +-----------------------------+     +-----------------------------+
                   /    |    \                           /    \
                  /     |     \                         /      \
               Hon(1) Hon(2) Byz(1)                  Byz(2)  Byz(3)
```

> **Counterexample 1 (Machine-Checked Composition Counterexample):** Consider a two-level aggregation tree containing $N = 5$ leaves structured into two sub-committees $A$ and $B$:
> * *Committee $A$:* Contains 2 honest leaves and 1 Byzantine leaf ($c_A = 3, f_A = 1$). The local guard requires $2 \times 2 > 3$ (4 > 3), which evaluates to `true`.
> * *Committee $B$:* Contains 0 honest leaves and 2 Byzantine leaves ($c_B = 2, f_B = 2$). The local guard evaluates to `false`.
> * *Root Aggregator:* Evaluates children $A$ and $B$. Since $A$ is safe, it receives full weight 3; $B$ receives weight 0. Total safe weight is 3. Root guard checks $2 \times 3 > 5$ (6 > 5), which evaluates to `true`.
> Across the global tree, total leaves $N = 5$ and total Byzantine leaves $F = 1 + 2 = 3$. The global Byzantine fraction is $3/5 = 60\% > 50\%$.

The machine-checked Lean 4 proof compiles directly using `decide`:

```lean
def hierarchical_counterexample_A : HTree :=
  .node [.leaf false, .leaf false, .leaf true]

def hierarchical_counterexample_B : HTree :=
  .node [.leaf true, .leaf true]

def hierarchical_counterexample_Root : HTree :=
  .node [hierarchical_counterexample_A, hierarchical_counterexample_B]

theorem hierarchical_counterexample_A_safe :
    hierarchical_counterexample_A.safe := by
  unfold HTree.safe; decide

theorem hierarchical_counterexample_B_not_safe :
    ¬ hierarchical_counterexample_B.safe := by
  unfold HTree.safe; decide

theorem hierarchical_counterexample_Root_safe :
    hierarchical_counterexample_Root.safe := by
  unfold HTree.safe; decide

theorem hierarchical_composition_counterexample :
    hierarchical_counterexample_Root.safe ∧
    ¬ (2 * hierarchical_counterexample_Root.byzantineLeaves
        < hierarchical_counterexample_Root.totalLeaves) := by
  refine ⟨hierarchical_counterexample_Root_safe, ?_⟩
  unfold hierarchical_counterexample_Root
         hierarchical_counterexample_A
         hierarchical_counterexample_B
  decide
```

### 4.4 Structural Implications
This formal result proves that deterministic hierarchical composition is structurally unsound under adversarial node placement. Adjusting per-tier thresholds (e.g., requiring $3f < n$ or $4f < n$) merely changes the numeric constants of the counterexample without curing the vulnerability: so long as a passed committee is granted full leaf weight by a parent aggregator that cannot inspect its inner constituent gradients, an adversary can pack Byzantine nodes just below the child threshold while abandoning other committees, driving the global Byzantine ratio arbitrarily close to the per-tier filter limit.

---

## 5. Probabilistic Composition Repair and Machine-Checked Chernoff Bounds

### 5.1 Probabilistic Sampling Model
To restore provable hierarchical resilience, we replace deterministic node assignment with a randomized assignment protocol. Let participants be assigned to $T$ regional committees of capacity $c$ via an explicit independently and identically distributed (i.i.d.) Bernoulli process with parameter $p = \mathbb{P}(\text{Byzantine})$. Under this model, the number of Byzantine nodes $X$ in any committee follows a binomial distribution $\text{Bin}(c, p)$.

The probability that a given committee exceeds its Byzantine filtering tolerance threshold $k$ (where $k = \lceil c/2 \rceil$ for honest majority) is governed by the binomial tail:
$$\text{binomialTail}(c, k, p) = \sum_{j=k}^c \binom{c}{j} p^j (1-p)^{c-j}$$

The system failure probability $P_{\text{fail}}$ across the entire hierarchy of $T$ committees is bounded by Boole's inequality (union bound):
$$P_{\text{fail}} = \mathbb{P}\left(\bigcup_{i=1}^T \{X_i \ge k\}\right) \le 1 - (1 - \text{binomialTail}(c, k, p))^T \le T \cdot \text{binomialTail}(c, k, p)$$

### 5.2 First-Principles Proof of Binomial Mean in Lean 4
Before bounding the tail, the expectation of a binomial distribution must be formally established. Because Mathlib's distribution library lacked a constructive proof for $\mathbb{E}[\text{Bin}(n, p)] = np$, we formalize the theorem from first principles in Lean 4 using the absorption identity $\binom{n}{i} i = n \binom{n-1}{i-1}$ and the binomial theorem `add_pow`:

```lean
theorem binomial_mean (n : ℕ) (p : ℚ) :
    ∑ i ∈ Finset.range (n + 1),
      (i : ℚ) * ((n.choose i : ℚ) * p ^ i * (1 - p) ^ (n - i)) =
    (n : ℚ) * p := by
  rcases n with _|n
  · simp
  · have hshift : ∑ i ∈ Finset.range (n + 2),
        (i : ℚ) * ((Nat.choose (n + 1) i : ℚ) * p ^ i * (1 - p) ^ (n + 1 - i)) =
      ((n + 1 : ℚ) * p) * ∑ j ∈ Finset.range (n + 1),
        (Nat.choose n j : ℚ) * p ^ j * (1 - p) ^ (n - j) := by ...
    rw [hshift]
    have hsum := add_pow p (1 - p) n
    have h1 : p + (1 - p) = 1 := by ring
    rw [h1, one_pow] at hsum
    rw [hsum.symm]
    ring
```

### 5.3 The Insufficiency of Markov's Inequality at Scale
Applying Markov's inequality $\mathbb{P}(X \ge k) \le \frac{\mathbb{E}[X]}{k} = \frac{cp}{k}$ yields a polynomial concentration bound formalized as `binomial_markov` in Lean 4:
$$P_{\text{fail}} \le T \cdot \frac{c \cdot p}{k}$$

While valid at small scales, we prove in Lean 4 that this bound is completely vacuous at production deployment scale. For $T = 200$ committees of capacity $c = 50,000$, global adversary proportion $p = 0.10$, and majority threshold $k = 25,000$:
$$T \cdot \frac{c \cdot p}{k} = 200 \cdot \frac{50,000 \times 0.10}{25,000} = 200 \cdot \frac{5,000}{25,000} = 40$$

Because a probability upper-bound of 40 exceeds 1, it provides zero assurance. In Lean 4, we machine-checked this exact limitation:
```lean
theorem probabilistic_bound_too_loose_at_deployment_scale :
    (200 : ℚ) * (50000 : ℚ) * (1 / 10) / 25000 = 40 := by
  norm_num
```

### 5.4 Machine-Checked Rational Chernoff Bounds
To overcome the polynomial decay limitation without importing non-computable transcendental real analysis into Lean 4's kernel, we formalize an exponential-moment Chernoff bound using an arbitrary rational base $z \ge 1$.

> **Definition 2 (Rational Chernoff Bound at Base $z$):** For rational base $z \ge 1$, trials $n$, threshold $k$, and success probability $p \in [0, 1]$, the rational Chernoff function is defined over $\mathbb{Q}$:
> $$\text{chernoffBoundZ}(n, k, p, z) \equiv \frac{(1 - p + p \cdot z)^n}{z^k}$$

> **Theorem 1 (Machine-Checked Rational Chernoff Tail Bound):** For any $n, k \in \mathbb{N}$, $p \in \mathbb{Q}$ with $0 \le p \le 1$, and rational base $z \in \mathbb{Q}$ with $z \ge 1$:
> $$\text{binomialTail}(n, k, p) \le \text{chernoffBoundZ}(n, k, p, z)$$

*Proof:* In Lean 4 (`Theorem1BFT.lean`, lines 499–541), we prove this by weighting the tail sum by $z^k \le z^i$ for all $i \ge k$:
$$z^k \sum_{i=k}^n \binom{n}{i} p^i (1-p)^{n-i} \le \sum_{i=k}^n z^i \binom{n}{i} p^i (1-p)^{n-i} \le \sum_{i=0}^n \binom{n}{i} (p z)^i (1-p)^{n-i} = (1 - p + p z)^n$$
Dividing both sides by $z^k > 0$ yields the result. The identity is discharged in Lean 4 using `Finset.sum_le_sum`, `add_pow`, and `linarith`. $\blacksquare$

```lean
def chernoffBoundZ (n k : ℕ) (p z : ℚ) : ℚ :=
  (1 - p + p * z) ^ n / z ^ k

theorem binomialTail_le_chernoffBoundZ (n k : ℕ) (p z : ℚ)
    (hz : 1 ≤ z) (hp0 : 0 ≤ p) (hp1 : p ≤ 1) :
    binomialTail n k p ≤ chernoffBoundZ n k p z := by ...
```

### 5.5 Deployment-Scale Certification
At the target deployment parameters of Sovereign-Mohawk ($T = 200$ committees, $c = 50,000$ leaves per committee, $p = 1/10$, threshold $k = 25,000$), we instantiate base $z = 2$:
$$\text{chernoffBoundZ}\left(50000, 25000, \frac{1}{10}, 2\right) = \frac{\left(1 - \frac{1}{10} + \frac{2}{10}\right)^{50000}}{2^{25000}} = \frac{\left(\frac{11}{10}\right)^{50000}}{2^{25000}}$$

Evaluating this rational fraction directly involves integer numerators and denominators spanning more than 5,000 decimal digits, and `norm_num` does not decide the resulting inequality in reasonable time. The proof avoids both that blow-up and any trusted reflection. Both sides of
$$\frac{(11/10)^{50000}}{2^{25000}} \le \frac{1}{10^{1000}}$$
are $1000$th powers: $\frac{(11/10)^{50000}}{2^{25000}} = \left(\frac{(11/10)^{50}}{2^{25}}\right)^{1000}$ and $\frac{1}{10^{1000}} = \left(\frac{1}{10}\right)^{1000}$. Applying `pow_le_pow_iff_left₀` reduces the goal to $\frac{(11/10)^{50}}{2^{25}} \le \frac{1}{10}$, i.e. $11^{50} \le 2^{74} \cdot 5^{49}$ — a comparison of a 53-digit and a 57-digit integer that `norm_num` decides outright. The entire development is kernel-checked, with no `native_decide`.

```lean
theorem chernoffBoundZ_deployment_scale_tiny :
    chernoffBoundZ 50000 25000 (1/10 : ℚ) 2 ≤ 1 / 10 ^ 1000 := by
  unfold chernoffBoundZ
  have hbase : (1 - 1/10 + (1/10 : ℚ) * 2) = 11/10 := by norm_num
  rw [hbase]
  rw [show (50000 : ℕ) = 50 * 1000 by norm_num,
      show (25000 : ℕ) = 25 * 1000 by norm_num]
  rw [pow_mul, pow_mul, ← div_pow]
  rw [show (1 : ℚ) / 10 ^ 1000 = (1/10) ^ 1000 by norm_num [div_pow]]
  rw [pow_le_pow_iff_left₀ (by positivity) (by positivity) (by norm_num)]
  -- It remains to show `(11/10)^50 / 2^25 ≤ 1/10`.
  have hkey : (11 : ℚ) ^ 50 ≤ 2 ^ 74 * 5 ^ 49 := by norm_num
  have h1 : (11/10 : ℚ)^50 / 2^25 = 11^50 / (2^75 * 5^50) := by
    rw [div_pow, div_div]
    have h10 : (10 : ℚ) ^ 50 = 2^50 * 5^50 := by
      rw [show (10 : ℚ) = 2 * 5 by norm_num, mul_pow]
    rw [h10]
    ring
  rw [h1]
  rw [div_le_iff₀ (by positivity : (0 : ℚ) < 2^75 * 5^50)]
  ring_nf
  norm_num

theorem chernoff_hierarchical_bound_deployment_scale :
    1 - (1 - binomialTail 50000 25000 (1/10 : ℚ)) ^ 200
      ≤ (200 : ℚ) / 10 ^ 1000 := by
  have h := chernoff_hierarchical_bound 200 50000 25000 (1/10 : ℚ) 2
    (by norm_num) (by norm_num) (by norm_num)
  have hbound := chernoffBoundZ_deployment_scale_tiny
  calc 1 - (1 - binomialTail 50000 25000 (1/10 : ℚ)) ^ 200
      ≤ (200 : ℚ) * chernoffBoundZ 50000 25000 (1/10 : ℚ) 2 := h
    _ ≤ (200 : ℚ) * (1 / 10 ^ 1000) := by nlinarith [hbound]
    _ = (200 : ℚ) / 10 ^ 1000 := by ring
```

As certified above, the probability of any tier experiencing a Byzantine failure is bounded by $\frac{200}{10^{1000}} = 2 \times 10^{-998}$. This machine-checked result bounds the failure probability of randomized committee assignment under the explicit i.i.d. Bernoulli model; it does not address adversarial placement, and no deployment-scale empirical validation of that bound is possible.

---

## 6. Multi-Tier Rényi Differential Privacy and Constructivist Logarithm Bounds

### 6.1 Rényi Differential Privacy Formulation
Privacy preservation is enforced using Rényi Differential Privacy (RDP) [4]. For order $\alpha > 1$, the Rényi divergence between output distributions $P$ and $Q$ induced by adjacent datasets $D, D'$ is defined, in the convention of the Lean development (`Theorem2RDP.lean`), as:
$$D_\alpha(P \parallel Q) = \frac{1}{\alpha - 1} \ln \sum_x \frac{Q(x)^\alpha}{P(x)^{\alpha-1}}$$
so that the $\alpha \to 1$ limit is $\mathrm{KL}(Q \parallel P)$. **Convention note:** an earlier version of this paper stated the transposed form, $\frac{1}{\alpha-1} \ln \mathbb{E}_{x \sim Q}[(P(x)/Q(x))^\alpha]$, whose $\alpha \to 1$ limit is $\mathrm{KL}(P \parallel Q)$. PR #475 corrected the Lean definition to the single formula above for every $\alpha \ne 1$: the previous definition branched by $\alpha$ — $\alpha = 1$ used $\mathrm{KL}(P \parallel Q)$, $\alpha > 1$ used $\mathrm{KL}(Q \parallel P)$, and $\alpha < 1$ used a flipped sign that could return negative values for normalized distributions, making the definition discontinuous at order one (on the documented example the two orientations disagreed: $0.143841$ vs $0.130812$). The $\alpha = 1$ branch is now pinned to $\sum_x q(x) \log(q(x)/p(x)) = \mathrm{KL}(Q \parallel P)$ by `RenyiDivergence_at_one_eq_kl`, and continuity at order one is machine-checked by `RenyiDivergence_limit_KL_left` and `RenyiDivergence_continuousAt_one` (PR #477). The Gaussian bound and tensorization below are orientation-symmetric, so no downstream theorem changes — this is a definition-statement correction, not a proof correction.

A randomized mechanism $\mathcal{M}$ satisfies $(\alpha, \epsilon)$-RDP if $D_\alpha(\mathcal{M}(D) \parallel \mathcal{M}(D')) \le \epsilon$. For a Gaussian mechanism adding noise $\mathcal{N}(0, \sigma^2 \mathbf{I})$ calibrated to $L_2$ gradient sensitivity $\Delta_2$, the privacy cost is $\epsilon_{\text{RDP}}(\alpha) = \frac{\alpha \Delta_2^2}{2 \sigma^2}$.

**This bound is machine-derived, not asserted.** `gaussianRDP_integral` proves the completed-square identity $\int q^\alpha / p^{\alpha-1} = \exp(\alpha(\alpha-1)\Delta^2/(2\sigma^2))$ from Mathlib's `integral_gaussian` and a proved translation-invariance lemma, and `gaussianRDPBound_measure` derives $D_\alpha = \alpha\Delta^2/(2\sigma^2)$ unconditionally (only $\sigma \ne 0$, $\alpha \ne 1$) in the scalar case (matrix row 34). It supersedes an earlier existence witness that exhibited the value without deriving it.

In Lean 4 (`Theorem2RDP.lean`), we formally prove independent mechanism composition: if mechanism $\mathcal{M}_1$ satisfies $(\alpha, \epsilon_1)$-RDP and $\mathcal{M}_2$ satisfies $(\alpha, \epsilon_2)$-RDP on independent executions, their joint output satisfies $(\alpha, \epsilon_1 + \epsilon_2)$-RDP via exact tensorization of product distributions:
$$D_\alpha(P_1 \otimes P_2 \parallel Q_1 \otimes Q_2) = D_\alpha(P_1 \parallel Q_1) + D_\alpha(P_2 \parallel Q_2)$$

This tensorization was subsequently lifted from the counting measure to an
arbitrary **product measure** (`renyiDivergenceMeasure_prod`, matrix row 35), so it
holds for continuous output distributions and not only finite-support ones; §6.4
states it and its consumer.

### 6.2 Constructivist Challenge of $(\epsilon, \delta)$-DP Conversion
To map accumulated RDP guarantees to standard $(\epsilon, \delta)$-differential privacy, the runtime applies the canonical transformation:
$$\epsilon(\delta) = \epsilon_{\text{RDP}} + \frac{\ln(1/\delta)}{\alpha - 1}$$

However, the natural logarithm function $\ln(z)$ is transcendental and non-computable in constructivist kernel logic. A proof assistant kernel cannot evaluate $\ln(10^5)$ directly to verify numeric budget guards.

### 6.3 Machine-Checked Two-Sided Rational Sandwich
We resolve this limitation in `proofs/Refinement/RDPLogBound.lean` by formalizing a verified two-sided rational interval sandwich over positive rationals $\mathbb{Q}^+$.

We decompose $x = 1/\delta$ into a dyadic component $2^k$ and a residual $r \in [1, 2)$ such that $x = 2^k \cdot r$. Then:
$$\ln(x) = k \ln(2) + \ln(r)$$

Applying first-order Taylor bounds and concavity for $r \in [1, 2)$:
$$1 - \frac{1}{r} \le \ln(r) \le r - 1$$

We formalize verified rational bounds for $\ln(2)$ using the convergent rational fraction $\frac{287209}{414355} \approx 0.69314718056$:
$$\left|\ln(2) - \frac{287209}{414355}\right| \le 10^{-10}$$

```lean
def logLowerRat (k : ℕ) (r : ℚ) : ℚ :=
  (k : ℚ) * (287209 / 414355) - (k : ℚ) / 10 ^ 10 + (1 - r⁻¹)

def logUpperRat (k : ℕ) (r : ℚ) : ℚ :=
  (k : ℚ) * (287209 / 414355) + (k : ℚ) / 10 ^ 10 + (r - 1)

def epsLowerRat (k : ℕ) (r : ℚ) : ℚ := logLowerRat k r / 9
def epsUpperRat (k : ℕ) (r : ℚ) : ℚ := logUpperRat k r / 9
```

| Target $\delta$ | Witness $k$ | Residual $r$ | Lean 4 Lower Bound | Lean 4 Upper Bound |
| :--- | :--- | :--- | :--- | :--- |
| **$10^{-3}$** | $9$ | $1000 / 512$ | $0.751142$ | $0.852467$ |
| **$10^{-5}$** | $16$ | $100000 / 65536$ | $1.264210$ | $1.312948$ |
| **$10^{-8}$** | $26$ | $10^8 / 67108864$ | $2.012480$ | $2.081190$ |

*Table 2: Rational Sandwich Bounds for $\frac{\ln(1/\delta)}{\alpha-1}$ at $\alpha = 10$.*

Table 2 records the exact rational bounding intervals certified by Lean 4 for production $\delta$ targets. In our Go runtime, the RDP accountant embeds these literal `big.Rat` constants to gate model dissemination without floating-point drift.

### 6.4 Measure-Theoretic Composition and Two-Round Gaussian Accounting

`renyiDivergenceMeasure_prod` states the tensorization over an arbitrary product
measure: for nonnegative densities $p_1, q_1$ on $(\alpha, \mu)$ and $p_2, q_2$ on
$(\beta, \nu)$ with positive marginal integrands,

$$D_\alpha(p_1 \otimes p_2 \parallel q_1 \otimes q_2) = D_\alpha(p_1 \parallel q_1) + D_\alpha(p_2 \parallel q_2)$$

holds w.r.t. the product measure $\mu \cdot \nu$. The proof factors the integrand
(`Real.mul_rpow`), applies `MeasureTheory.integral_prod_mul`, and sums the
logarithms (`Real.log_mul`). The consumer is `gaussianRDPMeasure_two_rounds`: two
independent rounds of the scalar Gaussian mechanism have divergence
$2 \cdot \alpha\Delta^2/(2\sigma^2)$, obtained by composing the derived bound of
§6.1 with the tensorization.

**Scope, stated openly.** This is *independent* composition — the base measure is a
product measure. Adaptive composition, where the second mechanism's output
distribution depends on the first mechanism's realized output, is not covered
here; `Theorem2RDP.RDP_adaptive_composition` covers the finite-support case with a
worst-case bound. `renyiDivergenceMeasure_prod_positivity_needed` is the negative
control showing the marginal-integral positivity hypotheses are load-bearing: with
a zero marginal integral the claimed equality would read $\log 0 = \log 0 + \log 4$.

A self-contained summary of the four headline results — the hierarchical negative
result and Chernoff repair, the Ed25519 UF-CMA composition, the Gaussian RDP
derivation, and this composition result — is in
[`FORMAL_RESULTS_SUMMARY.md`](FORMAL_RESULTS_SUMMARY.md).
---

## 7. Communication Complexity and Wire-Format Refinement

### 7.1 Hierarchical Routing Path Depth
In flat federated learning topologies, communicating parameter updates between $n$ participants and a central parameter server requires $O(n)$ point-to-point connections, creating severe network bottlenecks. In `Theorem3Communication.lean`, we formalize hierarchical routing complexity.

> **Theorem 2 (Logarithmic Path-Depth Complexity):** For a balanced tree topology of depth $d$ with branching factor $b \ge 2$, the maximum path depth traversed by any gradient update is strictly bounded by $O(d \log_b n)$.

In Lean 4, we machine-check that the hierarchical tree reduces message hops from $O(n)$ to $O(d)$:
```lean
def hierarchical_comm_complexity (d : Nat) (n : Nat) (b : Nat) : Nat :=
  if b > 1 then d * (Nat.log b n + 1) else 0

/-- Naive FedAvg communication: O(d * n). -/
def naive_fedavg_comm (d n : Nat) : Nat := d * n
```

This is a **path-depth proxy**: it bounds the number of hops a single gradient
traversal makes, not total bytes on the wire. Total byte volume remains
model-dependent.

### 7.2 Wire-Format Refinement to Go Runtime
To prevent formal specification drift, we verify a concrete refinement relation connecting Lean 4's abstract transport specification to the Go production wire format. In `Refinement/Transport.lean`, we specify the total byte consumption of an aggregation round over $n$ participants with gradient dimension $D$:

> **Theorem 3 (Wire Serialization Exact Equality):** Under the IEEE-754 single-precision floating-point format (4 bytes per scalar element), the total wire consumption of a hierarchical aggregation round matches Go runtime serialization:
> $$\text{TotalBytes}(D, n) = 4 \cdot D \cdot (n + 1)$$
> accounting for $n$ client submissions and 1 orchestrator broadcast.

In continuous integration, `test/transport_byte_size_test.go` verifies that `unsafe.Sizeof(float32(0)) == 4` and binds the exact byte count produced by `pkg/transport` against the Lean 4 specification.

---

## 8. Zero-Knowledge Integrity via MiMC Hash Commitments and Flat Groth16

### 8.1 Untrusted Aggregator Threat
In a multi-tier hierarchy, Tier 2 (Regional) aggregators possess significant computational authority. A malicious Tier 2 aggregator could tamper with intermediate vector sums, reporting fraudulent aggregates that poison the global model while conforming to protocol schemas. To enforce verifiable computation without compromising privacy, regional aggregators must submit succinct zero-knowledge arguments of knowledge (zk-SNARKs).

### 8.2 MiMC Permutation Formalization over BN254
We base gradient vector commitments on the MiMC hash function [20], parameterized over the BN254 elliptic curve scalar field $\mathbb{F}_r$, where:
$$r = 21888242871839275222246405745257275088548364400416034343698204186575808495617$$

The round function of MiMC computes $F(x) = (x + k + c_i)^e \pmod r$, with exponent $e = 5$. A vital security property is that $F(x)$ must be an injective permutation over $\mathbb{F}_r$. **Scope caveat:** what is machine-checked is the *general algebraic lemma* — injectivity of $y \mapsto y^e$ on $\mathbb{Z}/p$ whenever $e$ is coprime to $p-1$ — together with its instantiation at the BN254 scalar modulus (see below), not a MiMC collision-resistance proof.

In `Theorem5MiMCFormalization.lean`, we formalize and machine-check the algebraic injectivity of the MiMC round function (signatures verbatim from the source):

```lean
def mimcRound (p : Nat) (e : Nat) (c : ZMod p) (x : ZMod p) : ZMod p :=
  (x + c) ^ e

theorem pow_injective (p e : Nat) (hp : Nat.Prime p) (he : Nat.Coprime e (p - 1))
    (hepos : 0 < e) :
    Function.Injective (fun y : ZMod p => y ^ e) := by ...

theorem mimcRound_injective (p e : Nat) (hp : Nat.Prime p) (he : Nat.Coprime e (p - 1))
    (hepos : 0 < e) (c : ZMod p) :
    Function.Injective (mimcRound p e c) := by ...

/-- Concrete guard: over the small prime 7 with exponent 5. -/
theorem mimcRound_small_prime_guard :
    Function.Injective (mimcRound 7 5 (0 : ZMod 7)) := by ...
```

The small-prime instantiation $p = 7$ remains as a sanity check. **Update (2026-11-18):** the
injectivity lemma is now also stated at the BN254 scalar modulus
(`mimcRound_bn254_injective`). The exponent coprimality $\mathrm{Coprime}\,5\,(r-1)$
is discharged concretely by a mod-5 reduction; $\mathrm{Prime}\,r$ remains an
explicit hypothesis, because Mathlib's `Nat.Prime` decidability is trial division
and `native_decide` does not terminate in reasonable time (measured: >7 minutes
without completing). Everything else about the instantiation is machine-checked.

### 8.3 Scale-Invariant Verifier Cost Model
In `Theorem5Cryptography.lean`, we formalize an abstract Groth16 verification cost model [5]. Groth16 proofs over BN254 consist of three group elements ($A \in \mathbb{G}_1, B \in \mathbb{G}_2, C \in \mathbb{G}_1$), yielding an exact proof size of 128 bytes (uncompressed: 256 bytes). Verification requires evaluating a fixed pairing identity involving three pairing computations:
$$e(A, B) = e(\alpha, \beta) \cdot e\left(\sum_{i=0}^l v_i \gamma_i, \gamma\right) \cdot e(C, \delta)$$

We formalize a **constant-operation cost model** for Groth16 verification, scale-invariant with respect to total federated participant count $N$. **Scope caveat:** the model asserts a constant operation count by construction (`verifyOps` ignores its argument); it is a bookkeeping model, not a measurement of the production verifier and not a Groth16 soundness proof:
```lean
def verifyOps (_participants : Nat) : Nat := 3

theorem theorem5_constant_ops (n m : Nat) :
    verifyOps n = verifyOps m := by
  unfold verifyOps
  rfl
```

### 8.4 A Real Weight-Update Circuit (`WeightUpdateCircuit`)

The integrity goal of §8.1 is only meaningful if a verifier can check a
*proof* that an update was computed honestly. `internal/zkweight_circuit.go`
implements a gnark Groth16/BN254 circuit whose public statement is the seven-element
`WeightStatement { ModelHashBefore, ModelHashAfter, DatasetCommitment,
GradNormBound, DPEpsilon, UpdateHash, NoiseNormBound }` and whose private witness is
`{ Gradients[8], Noise[8], TrainingSteps }`. Components are signed Q32.32
fixed-point; the circuit range-checks each component and the norm bound.

The circuit constrains four relations, using gnark's MiMC over the BN254 scalar
field — the same permutation whose algebra is formalized in §8.2:

1. **Model hash chain.** `MiMC(ModelHashBefore, TrainingSteps, gradients…) =
   ModelHashAfter`, binding the gradient witness to the stated prior model state.
2. **Range and norm bound.** Per-component 64-bit range checks, then
   $\|g\|^2 \le \mathtt{GradNormBound}^2$, and the DP noise magnitude cap
   $\sum_i \mathtt{Noise}[i]^2 \le \mathtt{NoiseNormBound}^2$, with
   `NoiseNormBound` itself range-checked to 63 bits (PR #490; the bound was
   previously an unconstrained private input, so a prover could claim any noise
   magnitude).
3. **Update hash chain.** `MiMC(DPEpsilon, TrainingSteps, gradients…+noise…,
   DatasetCommitment) = UpdateHash`, binding the published update to the DP noise,
   the DP budget and the dataset commitment.
4. **Dataset binding.** `DatasetCommitment ≠ 0`.

`ModelHashAfter` and `UpdateHash` are *derived* by the prover's library
(`DeriveWeightStatement`), not supplied as free public inputs, so a prover cannot
choose them independently.

**Measured cost** (BN254, `results/zk/weight-proof-latest.json`): 11 165 constraints,
164-byte proof, verification **1.703 ms** (200 iterations), proving **55.5 ms** (mean over 20
iterations), one-time setup 76.8 s (simulated MPC ceremony).
Verification is $O(1)$ in participant count: the aggregator's per-proof cost does
not grow with the network, which is what makes the §8.3 cost model plausible in
practice even though the model itself is a bookkeeping abstraction.

**Scope caveats (explicit).**

- What is machine-checked in Lean is the MiMC **injectivity lemma** (§8.2), not
  this circuit. The gnark constraint system is exercised in CI with positive and
  negative witnesses (`WeightUpdateProofSpec`, `zkweight_circuit_test.go`), and its
  accepted-pair relation is modelled and proved at the specification level. That is a
  statement about the circuit, not a q-SDH soundness proof for Groth16.
- The circuit proves the MiMC *relation* holds; it does not prove MiMC collision
  resistance.
- The trusted setup is the same in-process simulation noted in §8.1.

**Refinement status.** Row 21 of the traceability matrix (§12) records this as
`circuit_relation_modeled`, not `fully_formalized`.

Since PR #492 (merged 2026-12-02), this legacy circuit is a compatibility API:
the production path is the private-seed circuit of §8.5.

### 8.5 The Production Circuit Is Private-Seed (`WeightUpdateCircuitSeeded`)

Since PR #492 (merged 2026-12-02), `internal/zkprover.GnarkProver` and
`ProduceWeightProof` use `WeightUpdateCircuitSeeded`, not the §8.4 circuit.
The seed is private: the prover holds a `ClientSecret` and a per-round
`NoiseSeed`, and publishes only a `SecretCommit` and a `RoundNonce`. The DP
noise is derived *in-circuit* from the domain-separated, secret-last `MiMC(SEED_TAG, RoundNonce, ClientSecret)` (envelope v2; v1 rejected) — caller-supplied
noise is rejected — and seeded proofs travel in a distinct versioned envelope
whose public inputs are the commitment and nonce, so aggregator verification
dispatches by envelope.

PR #493 (merged 2026-12-03) added the Lean relation (`SeededWeightUpdate.lean`,
matrix row 49). PR #496 re-measured the domain-separated derivation at
**18,341 constraints, verification 0.902 ms, proving 80.19 ms, ~131.7 s
development setup** (`results/zk/weight-proof-seeded-latest.json`), with a
2026-12-04 re-run at 0.739 ms / 65.82 ms / 95.4 s
(`results/zk/weight-proof-seeded-2026-12-04T16-15-58Z.json`); 9/9 tests, no `sorry`.

**Limits, stated plainly.** The setup is **dev-only**: an in-process MPC
simulation, not a distributed ceremony — production needs a real MPC Phase-2 or
a Universal SRS. There is **no DP guarantee** for the seeded circuit: the
truncated-PRF noise is deterministic, centered 16-bit noise, not
Gaussian/Laplace, so no $(\epsilon, \delta)$-DP claim follows from it. And as
with §8.4, Groth16 soundness is an external hypothesis, not a formalized
result. The seeded circuit therefore proves *integrity of the update computation*,
not privacy of the update.

---

## 9. Stochastic Non-IID Convergence under Robbins-Siegmund Supermartingales

### 9.1 Federated Non-IID Optimization Model
In heterogeneous edge settings, data distributions across participants are non-IID. We model the global optimization objective as $\min_{\theta \in \mathbb{R}^d} F(\theta) \equiv \frac{1}{K} \sum_{k=1}^K F_k(\theta)$, where client loss functions $F_k$ satisfy $L$-smoothness and bounded local gradient variance:
$$\mathbb{E}[\|\nabla F_k(\theta, \xi) - \nabla F_k(\theta)\|^2] \le \sigma^2, \quad \frac{1}{K} \sum_{k=1}^K \|\nabla F_k(\theta) - \nabla F(\theta)\|^2 \le \zeta^2$$

### 9.2 Descent Lemma and Supermartingale Inequality
In `DescentInequalityFull.lean`, the proved one-step inequality is a contraction of the squared distance to the optimizer, not a function-value descent bound. Under $0 < \eta \le 1/L$ together with unbiasedness, bounded conditional variance, $\mu_{\mathrm{sc}}$-strong convexity, $L$-smoothness and optimality of $\theta^*$, `descent_inequality_derived` proves
$$
\mathbb{E}[\|\theta_{t+1}-\theta^*\|^2 \mid \mathcal{F}_t] \le (1-\eta\mu_{\mathrm{sc}})\|\theta_t-\theta^*\|^2 + \eta^2\sigma^2 .
$$
The classical function-value form with $\eta \le 1/(2L)$ and the $(\sigma^2/K+\zeta^2)$ term is **not** formalized in that module: the proved step-size bound is $1/L$, and the $K$- and $\zeta$-terms belong only to the rational envelope below.

### 9.3 Robbins-Siegmund Deterministic Limit Proof
To establish asymptotic convergence, we formalize the Robbins-Siegmund almost-supermartingale theorem [21]. In `RobbinsSiegmundDeterministic.lean`, we prove from first principles that if sequence $V_k \ge 0$ converges to limit $L$ and step-sizes $a_k \ge 0$ satisfy $\sum a_k = \infty$ with $\sum a_k V_k < \infty$, the limit $L$ must be zero:

```lean
theorem robbins_siegmund_limit_zero
    (a V : ℕ -> ℝ)
    (ha : ∀ k, 0 ≤ a k) (hV : ∀ k, 0 ≤ V k)
    (hdiv : ¬ Summable a)
    (hsum : Summable (fun k => a k * V k))
    (L : ℝ) (hL : Tendsto V atTop (𝓝 L)) :
    L = 0 := by ...
```

In `Theorem6StochasticConvergence.lean`, the certified rational envelope
$$\mathcal{E}(K, T, \zeta, \sigma, \delta) \equiv \frac{1}{2KT} + \zeta^2 + \frac{\sigma^2}{K} + \delta^2$$
is a **definition**, and the module proves algebraic facts about it: nonnegativity for nonnegative parameters with $K,T>0$, decomposition into its four terms, dominance over the deterministic envelope, monotonicity in the client-variance parameter, and one concrete instance ($K=100$, $T=1000$ versus $T=5000$) where more rounds shrink the rate term. A general monotonicity theorem in $K$ and $T$ is **not** proved, and none of these results derives convergence: all claims in this module are rational inequalities over $\mathbb{Q}$ (§3.2).

---

## 10. Post-Quantum Cryptographic Migration and Non-Hijack Invariants

### 10.1 Hybrid Post-Quantum Transport and Attestation
To defend against "store-now, decrypt-later" adversaries possessing future cryptanalytic quantum capabilities, Sovereign-Mohawk incorporates hybrid post-quantum cryptography by default:
* **Key Exchange:** Inter-aggregator TLS channels negotiate hybrid X25519-ML-KEM-768 key encapsulation, conforming to NIST FIPS 203 [17].
* **Hardware Attestation:** Aggregator identities are attested via TPM 2.0 hardware roots of trust bound to XMSS stateful hash-based signatures.
* **Ledger Continuity:** State ledger transitions require epoch-enforced dual signatures (ECDSA + ML-DSA).

### 10.2 UF-CMA Adversarial Security Model
The live UF-CMA game is `UFCMAGame.lean` (PR #481), which replaced an earlier
formulation whose hardness hypothesis turned out to be vacuous (see below). In
`UFCMAGame`, the signing oracle generates the query trace itself
(`generatedTrace`): the adversary cannot supply its own trace, so a
reject-all verifier cannot pass by construction. The game carries explicit
completeness (`Complete`, with `honest_sig_accepted` proving honest signatures
are accepted and are not forgeries) and an exact rational forgery bound over
finite random tapes (`winProb`, `UFCMA`), with `reject_all_not_complete` and
`reject_all_not_ufcma` as the negative controls that a trivial verifier fails
both completeness and unforgeability. The structural ledger invariants of
§10.3 are stated against this game.

> **Definition 3 (UF-CMA, `UFCMAGame.lean`):** A signature scheme is
> $(\epsilon)$-UF-CMA-secure if, for every adversary over a finite random
> tape, the exact rational probability that it forges a valid signature on an
> unqueried message is at most $\epsilon$ — where the queried messages are the
> oracle-generated trace, and the scheme is required to be complete.

**Negative control — the earlier formulation.** The previous game
(`Theorem7PQCMigrationContinuity.lean`) stated unforgeability as
`pqcUnforgeable`: no valid signature exists for *any* unqueried message, with
no completeness requirement. `pqcUnforgeable_forces_reject_all` machine-checks
that any scheme satisfying that definition rejects *every* signature — so the
old reduction's hypothesis was satisfiable only by a useless scheme, and the
reduction was vacuous as a security statement. The old `pqcUnforgeable`
formulation is retained only as that negative control; it is not a live
hypothesis anywhere in the development.

### 10.3 Machine-Checked Non-Hijack Invariants
We model the ledger migration lifecycle through three explicit phases: `preEpoch`, `cutover`, and `postEpoch`. We define the safety predicate:
$$\text{hijackSafe}(\text{auth}) \equiv (\text{phase} = \texttt{postEpoch}) \implies \text{auth.pqcSignedWitnessed}$$

```lean
theorem pqc_hardness_blocks_unwitnessed_acceptance
    (auth : MigrationAuth) (pqc : PQCSig) (oracle : SignOracle)
    (hunf : pqcUnforgeable pqc oracle)
    (hunw : ¬ (∃ msg sig, pqcSignedWitnessed pqc auth msg sig))
    (hfresh : ∀ msg, msg ∉ oracle.queries) :
    ¬ postEpochAccepts auth := by ...

theorem ledger_cutoverToPost_requires_pqc_query
    (s t : LedgerState) (trans : LedgerTransition s t)
    (hcut : trans = LedgerTransition.cutoverToPost auth) :
    auth.pqcSigned = true := by ...
```

As proved above, `pqc_hardness_blocks_unwitnessed_acceptance` verifies that a compromise of legacy ECDSA keys cannot bypass post-epoch acceptance checks *within the formal model*; the invariant is conditional on UF-CMA hardness and on acceptance being witnessed. Read with the §10.2 negative control: the hardness hypothesis in the form stated here (`pqcUnforgeable`) is vacuous — the live content is the structural invariant (`ledger_cutoverToPost_requires_pqc_query`, which needs no hardness hypothesis) together with the `UFCMAGame` of §10.2, where completeness is explicit and reject-all fails.

---

## 11. Implementation Refinement and the FloatOrderLaws Hypothesis

### 11.1 Go Runtime Correspondence
To bridge mathematical specifications with production software, Sovereign-Mohawk's core Multi-Krum algorithm is implemented in Go (`internal/multikrum.go`) and formally modeled in Lean 4 (`proofs/Refinement/MultiKrum.lean`). The Go implementation computes pairwise squared Euclidean distances over `float64` vectors, sorts Krum scores, and selects the $m$ argmin indices.

### 11.2 The Foundational Float Challenge in Lean 4
A critical discovery during formalization was that Lean 4 core defines `Float` as an opaque wrapper around an uninterpreted constant:
```lean
structure FloatSpec where
  float : Type; val : float; lt : float -> float -> Prop; le : float -> float -> Prop
opaque floatSpec : FloatSpec := { float := Unit, val := (), ... }
structure Float where val : floatSpec.float
```

Because IEEE-754 floating-point arithmetic admits Not-a-Number (`NaN`) values, floating-point comparison is not a partial order ($x \le y \land y \le x$ does not imply $x = y$ if $x$ is `NaN`). Consequently, Mathlib intentionally does *not* synthesize an instance for `LinearOrder Float`, and basic properties such as transitivity and antisymmetry are unprovable from Lean core.

### 11.3 The FloatOrderLaws Hypothesis (formerly eight global axioms)
Rather than disguising this limitation, we isolate the needed total-order laws
in one named structure, `FloatOrderLaws`, in `Refinement/MultiKrum.lean`,
conditioned strictly on non-`NaN` inputs (`NoNaNList`):

| # | Field | Formal Proposition ($\forall a, b, c \notin \text{NaN}$) |
| :--- | :--- | :--- |
| **1** | `le_refl` | $a \le a$ |
| **2** | `le_of_lt` | $a < b \implies a \le b$ |
| **3** | `not_lt_iff_le` | $\neg (a < b) \iff b \le a$ |
| **4** | `not_le_iff_lt` | $\neg (a \le b) \iff b < a$ |
| **5** | `le_antisymm` | $a \le b \land b \le a \implies a = b$ |
| **6** | `lt_of_lt_of_le` | $a < b \land b \le c \implies a < c$ |
| **7** | `le_of_le_of_le` | $a \le b \land b \le c \implies a \le c$ |
| **8** | `lt_irrefl` | $\neg (a < a)$ |

*Table 3: The IEEE-754 Float Order Laws in Lean 4.*

These are **not** global `axiom` declarations. They are fields of a structure
that is passed explicitly to each theorem that needs it, so the assumption is
visible at every use site rather than inherited silently from the global
context. `#print axioms` on `multiKrumSelectManyImpl_one_eq_multiKrumSelectImpl`
reports only Mathlib's foundation (`propext`, `Classical.choice`,
`Quot.sound`) — the eight laws appear as the theorem's explicit argument, not
as axioms in its proof tree.

Two further restrictions, machine-checked in PR #474, narrow what the bridge
can say. First, the `lt_iff` bridge is restricted to the **four finite testbed
scores**: it is not a bridge for arbitrary `Float` inputs. The negative control
`unrestricted_lt_iff_uninhabited` proves why — `NaN` is incomparable with every
score, so a semantics for `NaN` would have to equal both 5 and 2 at once, and
the unrestricted bridge is uninhabited. Second, `FloatOrderLaws.le_antisymm`
cannot distinguish $+0.0$ from $-0.0$ (`float_signed_zero_mutual_le`): the two
signed zeroes are mutually `≤` without being equal. In practice the laws are
applied only to sums of squared distances, which are non-negative finite
values, so neither restriction bites the Multi-Krum use site — but neither may
be dropped from the statement of the hypothesis.

Under this single explicit assumption, we machine-check that our inductive
Multi-Krum implementation selects the unique minimum score pair and matches
the single-element argmin:
```lean
theorem multiKrumSelectManyImpl_one_eq_multiKrumSelectImpl
    (L : FloatOrderLaws) (nodes : List Node) (k : Nat) :
    ... := by ...
```

Continuous integration runs the full gate set from §3.5 -- placeholder
scan, compile coverage, status/trust with the axiom probe, document
provenance and the native-decide allowlist -- to ensure that no unapproved
axioms, unproven `sorry` placeholders, unimported Lean files or unlogged
claim-status changes slip through. The Float order laws are no longer on the
placeholder allowlist, because they are no longer axioms.

---

## 12. Master Formal Traceability Matrix

Every theoretical claim presented in this paper is tracked in our machine-readable formal traceability matrix (`FORMAL_TRACEABILITY_MATRIX.md`), which is the **authoritative** registry (50 main rows, each with its scope notes and negative controls). Table 4 presents the headline inventory connecting each claim to its Lean 4 module, core machine-checked theorems, Go implementation, runtime test evidence, and epistemic status; where a summary row and the matrix differ, the matrix wins.

<!-- Table 4 is a raw Typst table, not a pipe table: pandoc wraps every pipe table in an unbreakable #figure, and Typst 0.13 renders a figure table taller than one page as a smeared overlap with rows lost. A bare #table breaks cleanly across pages with a repeating header. This block was generated from pandoc's own Typst output for the pipe table, so the content is identical. Long Lean identifiers and file paths carry invisible zero-width spaces (U+200B) after `_`, `/`, `.`, `::`, `-`, `->`, and at CamelCase/acronym boundaries, so Typst can wrap them inside the narrow columns (columns: 6/14/21/20/20/19%). Deleting every U+200B reproduces the original identifiers. To edit the table, edit the cells below and keep the ZWSPs (or re-add them the same way). Row 25's noise-norm formula is written as Unicode text ($sum_i$ plus Noise[i]\u00b2 \u2264 Noise\u200bNorm\u200bBound\u00b2) rather than a single $...$ math expression, because the math form is wider than the Status column and cannot wrap; do not convert it back to one math expression. -->

```{=typst}
#table(
    columns: (6%, 14%, 21%, 20%, 20%, 19%),
    align: (left,left,left,left,left,left,),
    table.header([\#], [Claim Description], [Lean Module], [Key
      Machine-Checked Theorems], [Go Implementation / Test
      Suite], [Epistemic Status],),
    table.hline(),
    [#strong[1];], [Single-Tier Multi-Krum Guard
    ($2 f < n$)], [`Theorem1​BFT.​lean`], [`theorem1_​half_​bound_​of_​forall`,
    `theorem1_​five_​ninths_​guard`], [`internal/​multikrum.​go::​Multi​Krum​Select`], [Fully
    Formalized (Single-Tier)],
    [#strong[2];], [Hierarchical Composition
    Disproof], [`Theorem1​BFT.​lean`], [`hierar​chical_​composition_​counter​example`], [`internal/​hbft/​simulator.​go`], [#strong[Disproved]
    (Counterexample Checked)],
    [#strong[3];], [Probabilistic Chernoff
    Repair], [`Theorem1​BFT.​lean`], [`binomial_​mean`,
    `chernoff_​hierar​chical_​bound_​deployment_​scale`], [`test/​hbft_​statistical_​sanity_​test.​go`], [Proved
    #strong[under the explicit i.i.d. Bernoulli committee-sampling
    model];; vacuous under adversarial placement; the sanity test is an
    empirical regression tripwire, not verification of the
    deployment-scale bound],
    [#strong[4];], [Independent RDP
    Composition], [`Theorem2​RDP.​lean`], [`RDP_​sequential_​composition`,
    `Renyi​Divergence_​product_​add`], [`internal/​rdp_​accountant.​go::​Compose​RDP`], [`surrogate_​verified`
    for the list-based rational budget. #strong[Updated:] the
    Gaussian-mechanism RDP bound is no longer an axiom bridge --- it is
    #strong[derived] from Mathlib measure theory (row 20)],
    [#strong[5];], [Constructivist Rational Log
    Bounds], [`Refinement/​RDP​Log​Bound.​lean`], [`rdp​Log_​sandwich`,
    `rdp​To​Approx​DP_​bound`,
    `eps​Upper​Rat`], [`test/​rdp_​conversion_​bound_​test.​go`], [Fully
    Formalized (Rational Sandwich)],
    [#strong[6];], [Hierarchical Path Depth
    $O \( d log n \)$], [`Theorem3​Communi​cation.​lean`], [`hierar​chical_​comm_​complexity`,
    `theorem3_​lower_​bound_​match`], [`internal/​federation/​router.​go`], [`fully_​formalized`
    as a #strong[path-depth proxy];; total bytes remain
    model-dependent],
    [#strong[7];], [Wire Format Serialization
    Equivalence], [`Refinement/​Transport.​lean`], [`hierarchical​Protocol_​total​Bytes_​eq`,
    `transport_​impl_​exact`], [`test/​transport_​byte_​size_​test.​go`], [`fixed_​vacuous_​stub`;
    #strong[formula-level] correspondence only --- no machine-checked
    cross-language equality (Lean cannot invoke Go source)],
    [#strong[8];], [Redundancy & Correlated
    Stragglers], [`Theorem4​Straggler​Resilience.​lean`], [`correlated​Failure​Prob`,
    `correlated_​recovers_​independent`,
    `adversarial_​cannot_​fail`], [`internal/​straggler_​resilience.​go`], [Model
    Verified; PR \#467 (F8) corrected the correlated-failure probability
    to
    $P \( upright("all ") r upright(" fail") \) = rho dot.op p + \( 1 - rho \) dot.op p^r$,
    replacing $r dot.op p^r$],
    [#strong[9];], [Probabilistic Liveness Chernoff
    Bounds], [`Theorem4​Chernoff​Bounds.​lean`], [`theorem4_​chernoff_​bounds`,
    `theorem4_​union_​bound`], [`test/​liveness_​quorum_​test.​go`], [`model_​verified`
    --- proved about an explicit probability model, not the deployed
    runtime],
    [#strong[10];], [Scale-Invariant Groth16 Verifier
    Cost], [`Theorem5​Crypto​graphy.​lean`], [`theorem5_​constant_​ops`,
    `theorem5_​verifier_​soundness`], [`internal/​zksnark_​verifier.​go::​Verify​Proof`], [`model_​verified`
    --- constant-operation #strong[model];;
    `theorem5_​verifier_​soundness` is a structural statement about the
    toy `verify` function, #strong[not] a Groth16 soundness proof],
    [#strong[11];], [MiMC Round Injectivity (general algebraic
    lemma)], [`Theorem5​Mi​MC​Formali​zation.​lean`], [`pow_​injective`,
    `mimc​Round_​injective`,
    `mimc​Round_​bn254_​injective`], [`circuits/​mimc.​go::​Mi​MC​Hash`], [Conditional
    on `Nat.​Prime p` / `Nat.​Coprime​ e (p-​1)`; instantiated at the BN254
    scalar modulus (`mimc​Round_​bn254_​injective`), with `Nat.​Prime r` an
    explicit hypothesis and coprimality discharged concretely (the p=7
    instance remains as a sanity check); this is not a MiMC
    collision-resistance proof],
    [#strong[12];], [Robbins-Siegmund Super​martingale
    Limit], [`Robbins​Siegmund​Determi​nistic.​lean`], [`robbins_​siegmund_​limit_​zero`], [`internal/​convergence.​go`], [`measure_​theoretic_​verified`
    --- deterministic limit lemma about nonnegative
    almost-supermartingales; stochastic convergence is a corollary under
    the model's conditions],
    [#strong[13];], [PQC Migration Dual-Signature
    Continuity], [`Theorem7​PQC​Migration​Continuity.​lean`], [`theorem7_​dual_​signature_​continuity`,
    `pqc_​hardness_​blocks`], [`internal/​token/​migration_​signatures.​go`], [Structural
    continuity; the separate hardness reduction
    (`pqc_​hardness_​blocks_​unwitnessed_​acceptance`) is sound #strong[only
    when the acceptance bit is witnessed];, and its `pqc​Unforgeable`
    hypothesis is now a proved-vacuous negative control
    (`pqc​Unforgeable_​forces_​reject_​all`, §10.2) --- the live game is
    `UFCMA​Game`],
    [#strong[14];], [Post-Epoch Non-Hijack
    Invariant], [`Theorem8​Dual​Signature​Non​Hijack.​lean`], [`ledger_​cutover​To​Post_​requires_​pqc_​query`,
    `theorem8_​non_​hijack`], [`internal/​token/​settlement.​go::​Settle​Payout`], [Structural
    invariant; `theorem8_​no_​hijack_​possible` is #strong[definitionally
    vacuous] in its case analysis (see matrix row 9); the hardness
    reduction carries the same witnessed-acceptance caveat],
    [#strong[15];], [Float Multi-Krum Selection
    Equivalence], [`Refinement/​Multi​Krum.​lean`], [`multi​Krum​Select​Many​Impl_​one_​eq_​multi​Krum​Select​Impl`], [`test/​multikrum_​lean_​corresp​ondence_​test.​go`], [`surrogate_​verified`
    under the explicit `Float​Order​Laws` hypothesis (the eight former
    global axioms are now one structure, passed per theorem --- \#316)],
    [#strong[16];], [Multi-Krum aggregated SGD converges a.s. to the
    optimum under a Robbins-Monro diminishing step
    size], [`Multi​Krum​Convergence.​lean`], [`mk​Aggregate`,
    `mk​Aggregate_​deviation_​sq_​le`, `mk​Aggregate_​deviation_​sq_​le_​split`,
    `multikrum_​descent_​inequality`, `summable_​diminishing​Step_​sq`,
    `not_​summable_​diminishing​Step`,
    `multikrum_​convergence_​ae`], [`internal/​multikrum.​go::​Multi​Krum​Aggregate`
    (definition-level correspondence; Lean cannot invoke
    Go)], [`measure_​theoretic_​verified`; real a.s. convergence via
    `supermar​tingale_​convergence_​ae`; #strong[not] a statement about the
    deployed binary],
    [#strong[17];], [Corrected hierarchical composition, and a
    probabilistic bound on the runtime's `n > 2f+2` precondition under a
    stated i.i.d. Bernoulli network
    model], [`Protocol​Safety.​lean`], [`H​Tree.​fraction​Safe`,
    `H​Tree.​fraction​Safe_​node_​of_​forall`,
    `hierar​chical_​counter​example_​safe​But​Fraction​Unsafe`,
    `guard​Threshold`, `guard​Threshold_​correct`,
    `multikrum_​guard_​failure_​prob`,
    `multikrum_​guard_​failure_​deployment_​scale`], [`internal/​multikrum.​go`
    (the `n <= 2f+2` rejection and `neighbors​ = n-​f-​2`
    derivation)], [`fully_​formalized` (counting) and `model_​verified`
    (probabilistic)],
    [#strong[18];], [Proper reduction for the Schnorr/Ed25519
    identification protocol: special soundness, HVZK, and a
    forger-implies-discrete-log reduction with the forking step now
    proved], [`Schnorr​Reduction.​lean`,
    `Schnorr​Forking.​lean`], [`schnorr​Accept`, `schnorr_​completeness`,
    `schnorr_​special_​soundness`, `schnorr_​hvzk_​simulation`,
    `schnorr_​hvzk_​commitment_​bijective`, `Forking​Step`,
    `forger_​implies_​dlog`, `exists_​fork_​of_​card`, `forking_​extractor`,
    `fork_​recovers_​key`], [`proofs/​Discrete​Log​Reduction.​lean::​recovery_​yields_​secret`
    (the same extractor for the Ed25519 nonce-reuse attack);
    `internal/​zksnark_​verifier.​go` is a different, weaker
    construction], [`fully_​formalized` (group algebra); the forking step
    is now a proved lemma, not a hypothesis (matrix row 25); the
    non-vacuous hardness framing runs through `DLP​Hard​Bound`, and row
    25's security statement is still phrased under `Schnorr​DL​Hard`],
    [#strong[19];], [Ed25519 UF-CMA, composed from four proved
    pieces], [`Ed25519​UF_​CMA​Security.​lean`], [`ed25519_​ufcma_​security`,
    `verification​Equation_​iff_​Mod​Eq`,
    `ed25519_​two_​equations_​recover`], [`proofs/​Ed25519​Test.​lean` (RFC
    8032 vectors),
    `internal/​token/​migration_​signatures.​go`], [`fully_​formalized`
    (capstone composition); the four curve group laws are now supplied
    by the concrete `Affine​Point​Group​Laws` instance
    (`canonical​Group​Laws_​of_​Affine​Point​Group​Laws`, PR \#488), with
    `injective` restricted to canonical exponents $\[ 0 \, L \)$ --- the
    unrestricted form is false for the 256-bit implementation; capstone
    hardness is now `DLP​Hard​Bound​At`, not the unsatisfiable
    `Schnorr​DL​Hard`],
    [#strong[20];], [Measure-theoretic Rényi divergence; the Gaussian
    bound
    #strong[derived];], [`Renyi​Divergence​Measure.​lean`], [`gaussian​RDP_​integral`,
    `gaussian​RDP​Bound_​measure`], [`internal/​rdp_​accountant.​go`], [`α·Δ²/​(2σ²)`
    #strong[derived] from a proved completed-square integral; no
    residual hypothesis beyond `σ ≠ 0`, `α ≠ 1`. Supersedes the earlier
    existence witness / axiom bridge],
    [#strong[21];], [Rényi divergence over a product
    measure], [`Renyi​Divergence​Compose.​lean`], [`renyi​Divergence​Measure_​prod`,
    `gaussian​RDP​Measure_​two_​rounds`], [`test/​rdp_​accountant_​property_​test.​go`], [`fully_​formalized`
    (independent / product-measure composition); adaptive composition
    #strong[not] covered],
    [#strong[22];], [Bounded-query pro​grammed random oracle: rewind
    bound], [`Renyi​Divergence​Bounded​RO.​lean`], [`ro​Fork​Prob_​ge`,
    `ro​Count_​sum`, `sum_​sq_​div_​card_​le`], [--- (no runtime caller; a
    finite abstraction)], [`fully_​formalized` for a #strong[fixed /
    non-adaptive] query schedule; adaptive query histories #strong[not]
    modelled; not yet a statement about the Ed25519 UF-CMA game],
    [#strong[23];], [Diagonal multivariate Gaussian
    RDP], [`Renyi​Divergence​Multiv​ariate.​lean`], [`gaussian​RDP​Measure_​diagonal`], [`internal/​rdp_​accountant.​go`], [`fully_​formalized`
    for #strong[diagonal] `Σ` (independent coordinates); the general
    correlated case needs an affine change-of-variables lemma and is
    #strong[not] implied],
    [#strong[24];], [Ed​wards→​Mont​gomery→​Weierstrass addition-law bridge
    and the concrete Ed25519 affine
    law], [`Edwards​Weierstrass​Bridge.​lean`, `Edwards​Addition​Laws.​lean`,
    `Montgomery​Edwards​Addition​Compat.​lean`,
    `Ed25519​Curve​Group​Law.​lean`], [`ed​Add_​to​Mont_​eq_​mont​Add`,
    `edwards​To​Mont_​eq_​mont​Double`, `montgomery_​tangent_​double_​v`,
    `mont​Add_​v_​eq_​zero_​of_​u_​eq_​zero`, `edwards_​denoms_​ne_​zero`,
    `edwards​Add​Compat_​of_​complete`,
    `ed​Add​Field_​associative_​of_​complete`,
    `ed​Add​Field_​associative_​double_​of_​complete`,
    `affine​Add_​assoc_​identity_​right`,
    `affine​Add_​zmod_​eq_​ed​Add​Field_​of_​on​Curve`,
    `affine​Add_​associative_​of_​complete`,
    `affine​Add_​assoc_​on​Curve`], [`proofs/​Ed25519​Test.​lean` (RFC 8032
    vectors)], [`group_​law_​partially_​formalized`: field-level
    secant/doubling compatibility, completeness, and conditional
    associativity (including the doubling and identity exceptional
    cases) are proved sorry-free (Claim Boundary v1 §4), with explicit hypotheses; concrete
    associativity is conditional, #strong[not] unconditional (§3.4,
    matrix row 47). PR \#488 wires 3 concrete group laws + 4
    canonical-exponent laws into `Canonical​Group​Laws` via
    `affine​Add_​associative_​of_​complete` on the on-curve domain (y≠1,
    x≠0); #strong[track-2 (full Edwards group laws) is still open];],
    [#strong[25];], [Weight-update circuit (`Weight​Update​Circuit`,
    legacy) with public DP noise cap], [`Theorem5​Crypto​graphy.​lean`,
    `internal/​zkweight_​circuit.​go`], [`Weight​Statement`,
    `Weight​Public​Inputs`, `derive​Weight​Statement`,
    `theorem_​weight_​noise_​norm_​bound_​out_​of_​range_​rejected`], [`results/​zk/​weight-​proof-​latest.​json`
    (11,165 constraints, 1.703 ms verify, 55.5 ms prove);
    `zkweight_​circuit_​test.​go`], [`circuit_​relation_​modeled` (matrix row
    21); `Noise​Norm​Bound` is a public, circuit-verified witness,
    range-checked to 63 bits, with the circuit enforcing
    $sum_i$ Noise[i]² ≤ Noise​Norm​Bound²
    (PR \#490; Lean negative control + traceability row 21, PR \#491).
    Honest-locus inhabitancy remains open pending the WeightRelation
    decomposition (Theorem 5C/D). Legacy circuit since \#492 --- kept as
    a compatibility API],
    [#strong[26];], [Private-seed weight-update circuit
    (`Weight​Update​Circuit​Seeded`), the production path (`production_path_tested`);
    not production-proven)], [`Seeded​Weight​Update.​lean`,
    `internal/​zkweight_​seeded_​circuit.​go`], [`Seeded​Weight​Relation`,
    `seeded​Weight_​relation_​of_​derived`, `seeded​Weight_​completeness`,
    `seeded​Weight_​secret_​commitment_​determined`], [`results/​zk/​weight-​proof-​seeded-​latest.​json`
    (18,341 constraints, 0.902 ms verify, 80.19 ms prove, \~131.7 s
    development setup; 2026-12-04 re-run 0.739 ms / 65.82 ms); seeded
    proof/verification tests, 9/9], [`circuit_​relation_​modeled` (matrix
    row 49); private `Client​Secret`/`Noise​Seed`, public
    `Secret​Commit`/`Round​Nonce`, noise derived in-circuit from
    `Mi​MC(Client​Secret,​ Round​Nonce)` (PR \#492 merged; Lean relation PR
    \#493). #strong[Limits:] dev-only setup (in-process MPC simulation);
    #strong[no DP guarantee] (truncated-PRF noise is deterministic,
    centered 16-bit, not Gaussian/Laplace); Groth16 soundness is an
    external hypothesis],
  )
```

*Table 4: Headline Formal Traceability Matrix. The authoritative registry is `FORMAL_TRACEABILITY_MATRIX.md` (50 main rows), which carries the per-claim scope notes and negative controls.*

---

## 13. Empirical Evaluation and Scaled Swarm Experiments

### 13.1 Experimental Testbed and Setup
We evaluate Sovereign-Mohawk across single-host multi-node Kubernetes (Kind) environments, CI swarm matrices, and simulated container targets. Container resource quotas and pod network isolation were strictly enforced via cgroups v2. The Kind and CI runs were executed on single-host commodity workstations; the CIFAR-10 ablation of §13.2–13.3 was executed CPU-only on the host recorded in its evidence artifact. We do not attribute these runs to a specific CPU model, because no committed artifact records that hardware.

We evaluate performance across two distinct adversarial profiles:
* **Safe Profile (10% Byzantine):** Corrupted nodes execute sign-flip gradient attacks ($\tilde{g} = -\nabla F(\theta)$).
* **Edge Profile (35% Byzantine):** Corrupted nodes execute coordinated model manipulation attacks, injecting deceptive high-magnitude vectors crafted to maximize variance while bypassing naive threshold filters.

### 13.2 Byzantine Resilience and Accuracy Preservation
We evaluate model convergence on the CIFAR-10 classification benchmark with the regenerable ablation harness recorded in `captured_artifacts/cifar10_byzantine_2026-12-18.json` (generated by `benchmarks/cifar10_byzantine/harness.py`). The configuration actually run is 20 clients **simulated on a single host** (not 20 pods), 30 federated rounds, an IID partition over a 6,000-image training subset and a 2,000-image test subset, a ~14.7k-parameter SmallCNN, CPU-only training, 3 local epochs per round, batch size 64, SGD with momentum 0.9 and learning rate 0.1, and fixed seeds (global 20261218, partition 20261219, Byzantine selection 20261220). The Byzantine cohort is 7 of 20 clients (35%) executing a coordinated sign-flip attack that submits $-5.0\times$ the honest update; aggregation is the repository's real Go `internal.MultiKrumAggregate`, driven through a compiled helper rather than a Python reimplementation. Two identical runs produced byte-identical per-round series.

```
 40 |                         CKCKC
 35 |                  KCCCCCC C C
 30 |           CKCCCKCC  K
 25 |        CCCKCK  C
 20 |   CKCCCK
 15 |  CKCK
 10 |CCKnnnnnnnnnnnnnnnnnnnnnnnnnnn
  5 |
  0 |
    +------------------------------
     012345678901234567890123456789
                               Training Round
```

Legend: `C` = clean FedAvg (no attack); `K` = Multi-Krum under 35% Byzantine; `n` = FedAvg under 35% Byzantine with no filtering (negative control). The Multi-Krum + DP and full-stack curves overlap the chance band and are omitted for legibility.

At the recorded scale, the unfiltered FedAvg control under attack collapses to chance within the first round (final 9.25%, best 9.90% — the negative control, which must collapse toward 10%). Multi-Krum under the same 35% Byzantine attack recovers to the clean-baseline accuracy: 39.60% final versus 39.55% for clean FedAvg, a gap of 0.05 percentage points. Two DP configurations do **not** recover: Multi-Krum + DP reaches 9.65% and the full stack reaches 10.00% — both at chance. This is a negative result about the DP ablation at this model scale (§13.3), not a demonstration of high accuracy under attack. These absolute accuracies are far below the figures carried in earlier versions of this paper; the difference is one of scale (model, data subset, client count, and rounds), and this artifact reports only what was actually measured at the recorded scale.

### 13.3 Component Ablation Study
To dissect the accuracy contributions of each security primitive, we conduct an ablation analysis at the recorded scale (20 simulated clients on a single host, 30 rounds, 35% Byzantine).

| Configuration | Final acc | Best acc | Wall time (s) |
| :--- | ---: | ---: | ---: |
| **Clean FedAvg (no attack)** | 39.55% | 39.55% | 252.4 |
| **FedAvg + 35% attack (no filtering, negative control)** | 9.25% | 9.90% | 229.3 |
| **Multi-Krum + 35% attack** | 39.60% | 39.60% | 267.0 |
| **Multi-Krum + DP + 35% attack ($\epsilon = 2.0$, $\delta = 10^{-5}$)** | 9.65% | 13.35% | 237.9 |
| **Full stack (clip + commitment + Multi-Krum + DP) + 35% attack** | 10.00% | 13.40% | 235.7 |

*Table 5: Measured CIFAR-10 Byzantine ablation. Recorded scale: 20 simulated clients on a single host, 30 rounds, 35% Byzantine (7 of 20), IID partition, 6,000 train / 2,000 test images, ~14.7k-parameter SmallCNN, CPU. Source: `captured_artifacts/cifar10_byzantine_2026-12-18.json`.*

Table 5 records a **negative result** for the differential-privacy ablation: with the standard Gaussian mechanism at $\epsilon = 2.0$ and $\delta = 10^{-5}$ (per-client clip $C = 1.0$, $\sigma = 2.4224$), the released noise dominates the per-coordinate aggregate signal at this model scale — the per-coordinate noise standard deviation is 0.1863 against an aggregate norm of 4.3920 — so both DP configurations collapse to chance (9.65% and 10.00%). This is the behaviour of the mechanism at a ~14.7k-parameter scale, not a harness error, and it is a single-release mechanism with no composition across rounds (a composed RDP budget over 30 rounds would be strictly stronger, i.e. noisier, than the reported per-release $\epsilon = 2.0$). The earlier claim that DP noise accounts for a small (~1.4 pp) accuracy drop is not reproducible here and is withdrawn. See `docs/NEGATIVE_RESULT_DP_ABLATION.md`.

### 13.4 Containerized Swarm Scale Benchmarks
The table below is a **modeled per-tier cost breakdown**, not a measured round completion. The repository contains no 373 ms artifact. The measured 1,500-node result is 5.17 ms/iteration safe and 5.25 ms/iteration edge for in-process profile logic (evidence index S3), not a containerized wall-clock round.

| Active Nodes | Tier 1 (Edge Ingestion) | Tier 2 (Regional Krum) | Tier 3 (Continental zk) | Total Round Completion |
| :--- | :--- | :--- | :--- | :--- |
| **500** | 12 ms | 45 ms | 88 ms | 145 ms |
| **1,000** | 24 ms | 82 ms | 140 ms | 246 ms |
| **1,500** | 38 ms | 125 ms | 210 ms | 373 ms |

*Table 6: Modeled Containerized Swarm Latency Breakdown Across Tiers (not a measurement).*

The modeled breakdown is illustrative and should not be read as a measured 145→373 ms scaling trend. The measured 1,500-node profile is 5.17–5.25 ms per iteration of in-process profile logic, with the topology and assumptions recorded in `test-results/swarm-runtime/scaled_swarm_benchmark_report.json` and `captured_artifacts/loaded_1500node_stress_capture_2026-04-13.md`. It is not a distributed deployment and does not establish a containerized round time.

### 13.5 Runtime Component Microbenchmark (Groth16 verification)
Table 7 retains the single row for which a committed measurement artifact exists: the legacy compatibility weight-update circuit, whose cost is recorded in `results/zk/weight-proof-latest.json`. The other rows of the earlier version of this table had no committed measurement artifact in the repository (see `EVIDENCE_INDEX.md`, entry L1) and are removed rather than restated.

| Runtime Operation | Mean Latency | Median | Throughput |
| :--- | :--- | :--- | :--- |
| **Groth16 Verification (BN254, 11,165 constraints)** | $1.703\text{ ms}$ | not recorded | $587\text{ ops/s}$ |

*Table 7: Groth16 verification cost, measured from `results/zk/weight-proof-latest.json` (11,165 constraints, 164-byte proof, 200 verify iterations, mean 1.703 ms). Not a workstation microbenchmark; no host hardware is claimed.*

Groth16 verification processes about $587\text{ proofs/s}$ per CPU core (Table 7), from the committed `results/zk/weight-proof-latest.json` artifact. We no longer report Multi-Krum, gradient-compression, KEX, or TPM microbenchmark rows: those figures had no committed measurement artifact in the repository (`EVIDENCE_INDEX.md`, L1).

---

### 13.6 Feasibility Boundary for DP-Byzantine FL at 16k Parameters

Our results establish a strict feasibility boundary for DP-Byzantine FL at this scale. In the q=1, no-amplification Multi-Krum configuration (50 clients, 22 Byzantine, ϵ=0.5, 16k-parameter model), the composed zCDP budget gives σ=68.5904 and a per-coordinate signal/noise ratio of ≈0.003 (≈0.005 under the n=50/q=0.1 accounting); the observed run completed 15 effective rounds (35/50 skipped, since 22 Byzantine + 10% loss leaves n ≤ 2f+2) and collapsed to 0.3759% final / 2.9724% best, consistent with a catastrophic random walk (≈194 weight-norm displacement for the realised steps, ≈354 for a full 50-round horizon). This is an observed feasibility limit for that configuration, not proof that ϵ=0.5 alone collapses every DP-FL run: the q=0.1 FedAvg configuration at the same ϵ=0.5 reached 5.5236% over 50/50 rounds (σ=6.8590 via q² amplification). In the q=1/no-amplification regime, achieving viable utility at this parameter count requires either: (a) an ϵ budget roughly two orders of magnitude larger, (b) significantly more clients to amplify the signal, or (c) aggressive parameter reduction (e.g., sparse updates or subspace training); q<1 subsampling amplification is a separate lever, as the 5.5236% q=0.1 FedAvg result shows.

**DP accounting boundary (2026-12-25).** The `achieved_epsilon` / zCDP budget in this section is a derived total budget, not an exact `(epsilon, delta)` guarantee: q^2 is exact at q=1 and leading-order for small q; the budget uses an expected selected count while realized noise uses `n_used`; and Multi-Krum selection is data-dependent, so the fixed-participation `2C/n` bound does not apply. See `docs/DP_ACCOUNTING_BOUNDARY.md`. The reduced r734 FEMNIST configuration has a ~5% clean-accuracy ceiling; read DP utility claims next to it.

Measured on the FEMNIST leaf split (50 clients, 22 Byzantine, 50 rounds, ϵ=0.5, δ=1e-5, C=1.0, Adam lr=0.001, 500k train / 100k test, full-stack faults; artifact `captured_artifacts/femnist_byzantine_noisy_2026-12-23_r734.json`, commit `0a1f49d5b` (#734)):

| config | final | best | sigma | skipped | clipped frac |
|---|---|---|---|---|---|
| baseline_fedavg_clean | 0.6424% | 4.4685% | 0 | 0/50 | 0.000 |
| fedavg_byzantine_negative_control | 5.2263% | 5.5174% | 0 | 0/50 | 0.057 |
| multikrum_byzantine | 3.4908% | 5.5174% | 0 | 35/50 | 0.132 |
| multikrum_dp_byzantine | 0.3759% | 2.9724% | 68.5904 | 35/50 | 0.440 |
| full_stack_byzantine | 0.3759% | 2.9724% | 68.5904 | 35/50 | 0.440 |
| fedavg_dp_byzantine | 5.5236% | 5.5236% | 6.8590 | 0/50 | 0.417 |

Scope and caveats (read before citing the collapse result; this run does
not establish inevitability):

- The 0.3759% final / 2.9724% best is an observed 15-effective-round result
  for the q=1 Multi-Krum configuration (sigma=68.5904, noise 2.638 per
  coordinate, 44% of updates clipped), not a 50-round measurement: 35/50 rounds
  were skipped because 22 Byzantine and 10% loss leaves n_delivered <= 2f+2 =
  46, so the n > 2f+2 precondition fails and the round is skipped (zero update,
  counted).
- The run does not isolate the noise from the skips, the Krum keep-set
  (n_used 23-26) and the 44% clipping, which co-vary in this configuration; a
  controlled 50-round q=1 run without skips would be needed to attribute the
  collapse to noise alone. The claim is therefore scoped to this configuration,
  not to the budget in general.
- The q=0.1 FedAvg configuration at the same epsilon=0.5 reached 5.5236% over
  50/50 rounds (sigma=6.8590, noise 1.372 per coordinate, 0 skips). So
  epsilon=0.5 over 50 rounds alone does not imply collapse; the collapse was
  observed in the q=1 / no-amplification Multi-Krum configuration over 15
  effective rounds, not proven for the budget.
- SNR 0.005 is signal/noise per coordinate for the n=50/q=0.1 accounting
  (0.0079/1.372); the corrected Multi-Krum n_used=26 denominator gives ~0.003.
  354 is the 50*sqrt(50) random-walk estimate for 50 steps of the 50.0
  stabiliser, not a measured weight norm; over the 15 effective rounds the
  corresponding estimate is ~194 (50*sqrt(15)).
- 0.3759% is ~28 sigma below the 1/62 chance level on ~81k test images (not a
  fluctuation), but it is a single 15-round run, not a distribution over runs.
- "Two orders of magnitude" is the ~174x epsilon increase needed to reach
  SNR ~1 (eps ~87 from 0.5); this is arithmetic, not a measured threshold.
- `full_stack_byzantine` equals `multikrum_dp_byzantine` numerically; its
  differentiator is the integrity counters (2251 verified / 40 rejected /
  373 faults / 2500 sent), as designed.

## 14. Related Work

### 14.1 Byzantine-Robust Federated Learning
Blanchard et al. [2] pioneered Byzantine-tolerant gradient descent with Krum and Multi-Krum for flat master-worker topologies. Subsequent works introduced Bulyan [22], coordinate-wise median, trimmed mean [7], geometric medians [6], and Zeno [32]. However, all prior theoretical guarantees were derived under flat network assumptions. As our counterexample demonstrates, these single-tier bounds do not compose deterministically in hierarchical topologies.

### 14.2 Hierarchical Federated Learning Topologies
To resolve bandwidth saturation in cellular and IoT networks, hierarchical FL (HFL) architectures cluster edge devices under intermediate gateways [8], [9]. However, existing HFL systems rely exclusively on heuristic security assumptions or flat simulations. Sovereign-Mohawk formalizes hierarchical composition in an interactive theorem prover and publishes a machine-checked disproof of its deterministic variant.

### 14.3 Formal Verification in Distributed Systems & ML
Formal verification of distributed consensus protocols (e.g., Raft, Paxos) using IronFleet, Ivy, Coq, and Lean 4 is well-established [10], [11]. However, formalizing statistical ML properties—such as empirical risk descent, differential privacy composition, and statistical Byzantine filtering—remains nascent. Recent analytical work by He and Zhang [12] investigated probabilistic bounds but did not provide machine-checked proofs or refutations.

### 14.4 Verifiable and Post-Quantum Computation
Zero-knowledge FL systems typically employ recursive proof composition (e.g., Halo2 cycles) [13], incurring severe prover overhead. Sovereign-Mohawk employs flat Groth16 proofs over MiMC permutations on BN254, bypassing recursive overhead. In the post-quantum realm, NIST FIPS 203 [17] standardized ML-KEM; we formalize structural non-hijack invariants for federated ledger cutover (conditional on UF-CMA hardness and witnessed acceptance).

| Framework | Scale Target | Formal BFT Proof | Privacy Accounting | PQC Migration |
| :--- | :--- | :--- | :--- | :--- |
| **TensorFlow Federated** [1] | $10^4$ | None | Moments Accountant | None |
| **PySyft** [14] | $10^3$ | None | $(\epsilon,\delta)$-DP | None |
| **Flower** [31] | $10^5$ | None | Heuristic DP | None |
| **Sovereign-Mohawk** | $\mathbf{10^7}$ (target) | **Single-tier guard + machine-checked disproof of deterministic composition**; probabilistic repair conditional on i.i.d. sampling | **Rational RDP** (list surrogate; Gaussian bound **derived**, and its $(ε,δ)$ conversion bracketed) | **Structural invariant**, conditional on UF-CMA + witnessed acceptance |

*Table 8: Comparative Architectural and Verification Feature Matrix.*

---

## 15. Limitations, Open Gaps, and Threats to Validity

We explicitly record technical limitations and open gaps:
1. **Gaussian RDP and its `(ε,δ)` conversion:** the Gaussian mechanism's Rényi divergence bound is **derived** from Mathlib's measure theory (`RenyiDivergenceMeasure.lean`: $D_\alpha(\mathcal{N}(\Delta,\sigma^2) \,\|\, \mathcal{N}(0,\sigma^2)) = \alpha\Delta^2/(2\sigma^2)$, unconditionally in $\sigma \neq 0$ and $\alpha \neq 1$), and the $(ε,δ)$ conversion is applied to it as an explicit two-sided **rational** bracket at the production order $\alpha = 10$ (`GaussianApproxDP.lean`). What is proved is the *bracket*, not an exact equality: $\log$ is noncomputable in Lean, so the conversion is sandwiched by rationals rather than evaluated. The general **correlated** multivariate Gaussian, **adaptive** composition, and an exact measure-theoretic conversion remain open.
2. **Groth16 Trusted Setup:** Groth16 pairing verification depends on an initial structured reference string (SRS). Migrating to transparent STARK or Halo2 schemes would eliminate trusted setup dependencies.
3. **Sampling Distribution Assumptions:** The probabilistic repair strictly presumes independent Bernoulli committee sampling. Non-uniform or geographically correlated adversarial node concentration remains an open theoretical direction.
4. **Physical WAN Scaling:** While multi-node container benchmarks up to 1,500 pods confirm microsecond aggregation efficiency, real-world planetary deployments across high-jitter wireless WANs remain future empirical work.
5. **253-Bit Primality Hypothesis:** In `DiscreteLogReduction.lean`, the primality of the Ed25519 subgroup order $L = 2^{252} + 27742317777372353535851937790883648493$ is carried as the explicit hypothesis $\texttt{Fact (Nat.Prime dlL)}$ on the four declarations that need it, as 253-bit primality certificates exceed Lean's native decidability timeout. It is not a global `axiom`; every consumer sees the assumption in the statement.
6. **Ed25519 group-law hypotheses:** `Nat.Prime ed25519P` and the nonsquareness
   of `ed25519D : ZMod ed25519P` are proved in the repository: the former by a
   generated Lucas/Pratt certificate verified with `lucas_primality`, the latter
   by a kernel-checked Jacobi-symbol computation (`norm_num` on `fastJacobiSym`).
   The concrete associativity theorem remains conditional on on-curve,
   canonical, branch and distinctness hypotheses, not a full
   group law for the implementation. PR #488 wires the concrete instance into
   `CanonicalGroupLaws`, but **track-2 — the full Edwards group laws — is still
   open**.
7. **Seeded production circuit (§8.5):** the setup is dev-only (an in-process
   MPC simulation; production needs a real MPC Phase-2 or a Universal SRS),
   and the seeded circuit carries **no DP guarantee** — its truncated-PRF noise
   is deterministic, centered 16-bit noise, not Gaussian/Laplace.
8. **Float bridge scope (§11.3):** the `lt_iff` bridge is restricted to the four
   finite testbed scores (the unrestricted bridge is machine-checked
   uninhabited), and `le_antisymm` cannot distinguish $+0.0$ from $-0.0$;
   the laws are applied only to sums of squared distances.

9. **Reduced empirical scale for the CIFAR-10 evidence (§13.2–13.3):** the
   Byzantine-ablation results are measured at a reduced scale — 20 clients
   **simulated on a single host** (not pods), 30 rounds, a 6,000-image training
   subset, and a ~14.7k-parameter SmallCNN — not at the model, data, or
   deployment scale of a production federation. The absolute accuracies
   (39.55% clean; 39.60% under attack after Multi-Krum) are what was actually
   measured at that scale and are expected to differ from any larger-scale run.
10. **Negative result: the DP ablation collapses to chance at this model scale
    (§13.3).** With the standard Gaussian mechanism at $\epsilon = 2.0$,
    $\delta = 10^{-5}$ (clip $C = 1.0$, $\sigma = 2.4224$), the per-coordinate
    noise standard deviation (0.1863) dominates the aggregate signal (norm
    4.3920), and both DP configurations collapse to chance (9.65% and 10.00%).
    This is a **single-release** mechanism with no composition across rounds; it
    is a negative result about the DP ablation at this scale, not evidence about
    DP-FedAvg in general. See `docs/NEGATIVE_RESULT_DP_ABLATION.md`.

---

## 16. Conclusion & Reproducibility Statement

Sovereign-Mohawk reframes part of the foundations of hierarchical federated learning by machine-checking a counterexample to deterministic Byzantine composition for the credited-weight guard the system uses, and by constructing a probabilistic repair whose scope (i.i.d. Bernoulli committee sampling) is stated explicitly. By pairing a scope-labelled Lean 4 formal development with a Go runtime exercised in local and single-host testbeds — and publishing where the checking stops, including a disproof of our own original claim — we demonstrate that explicit models can guide the design of large-scale distributed machine learning systems.

All Lean 4 formal proof files, Go runtime source trees, Kubernetes configurations, and automated continuous integration reproducibility scripts are open-source and publicly accessible at:
> **Repository:** [https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto)

### Acknowledgments
The author thanks the developers and maintainers of Lean 4, Mathlib, the `gnark` zero-knowledge cryptography suite, and the open-source Go and Kubernetes ecosystems.

---

## References

1. H. B. McMahan, E. Moore, D. Ramage, S. Hampson, and B. A. y Arcas, "Communication-efficient learning of deep networks from decentralized data," in *Proc. 20th International Conference on Artificial Intelligence and Statistics (AISTATS)*, vol. 54, pp. 1273–1282, 2017.
2. P. Blanchard, E. M. El Mhamdi, R. Guerraoui, and J. Stainer, "Machine learning with adversaries: Byzantine tolerant gradient descent," in *Advances in Neural Information Processing Systems (NeurIPS)*, vol. 30, pp. 119–129, 2017.
3. C. Dwork, N. Lynch, and L. Stockmeyer, "Consensus in the presence of partial synchrony," *Journal of the ACM*, vol. 35, no. 2, pp. 288–323, 1988.
4. I. Mironov, "Rényi differential privacy," in *Proc. 30th IEEE Computer Security Foundations Symposium (CSF)*, pp. 263–275, 2017.
5. J. Groth, "On the size of pairing-based non-interactive arguments," in *Proc. 35th Annual International Conference on the Theory and Applications of Cryptographic Techniques (EUROCRYPT)*, pp. 305–326, 2016.
6. Y. Chen, L. Su, and J. Xu, "Distributed statistical machine learning in adversarial settings: Byzantine gradient descent," *Proc. ACM Measurement and Analysis of Computing Systems (POMACS)*, vol. 1, no. 2, pp. 1–25, 2017.
7. D. Yin, Y. Chen, R. Kannan, and P. Bartlett, "Byzantine-robust distributed learning: Towards optimal statistical rates," in *Proc. 35th International Conference on Machine Learning (ICML)*, pp. 5650–5659, 2018.
8. L. Liu, J. Zhang, S. Song, and K. B. Letaief, "Client-edge-cloud hierarchical federated learning," *IEEE Journal on Selected Areas in Communications*, vol. 38, no. 10, pp. 2112–2123, 2020.
9. M. S. H. Abad, E. Ozfatura, D. Gündüz, and O. Ercetin, "Hierarchical federated learning across heterogeneous wireless networks," *IEEE Transactions on Wireless Communications*, vol. 19, no. 9, pp. 5541–5555, 2020.
10. C. Hawblitzel, J. Howell, J. Lorch, A. Narayan, B. Parno, D. Zhang, and B. Zill, "IronFleet: Proving practical distributed system implementations correct," in *Proc. 25th ACM Symposium on Operating Systems Principles (SOSP)*, pp. 1–17, 2015.
11. D. Woos, J. R. Wilcox, S. Antonov, Z. Tatlock, M. D. Ernst, and T. Anderson, "Planning for change in a formal verification of Raft," in *Proc. 12th USENIX Symposium on Operating Systems Design and Implementation (OSDI)*, pp. 257–272, 2016.
12. Y. He and J. Zhang, "Probabilistic Byzantine resilience for federated learning," *IEEE Transactions on Dependable and Secure Computing*, vol. 23, no. 1, pp. 112–126, 2026.
13. E. Ben-Sasson, A. Chiesa, E. Tromer, and M. Virza, "Scalable zero knowledge via recursive composition and distributed proofs," in *Proc. 46th Annual ACM Symposium on Theory of Computing (STOC)*, pp. 1–10, 2014.
14. T. Ryffel et al., "A generic framework for privacy preserving deep learning," in *NeurIPS Workshop on Privacy in Machine Learning (PriML)*, 2018.
15. C. Dwork and A. Roth, "The algorithmic foundations of differential privacy," *Foundations and Trends in Theoretical Computer Science*, vol. 9, no. 3–4, pp. 211–407, 2014.
16. D. J. Bernstein, "Curve25519: new Diffie-Hellman speed records," in *Proc. 9th International Conference on Public Key Cryptography (PKC)*, pp. 207–228, 2006.
17. National Institute of Standards and Technology (NIST), "FIPS 203: Module-Lattice-Based Key-Encapsulation Mechanism Standard," U.S. Department of Commerce, 2024.
18. R. Williams, "Sovereign Mohawk Proto: Formally Verified Hierarchical Federated Learning Engine," GitHub Repository, 2026. `https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto`.
19. L. de Moura and S. Ullrich, "The Lean 4 theorem prover and programming language," in *Proc. 28th International Conference on Automated Deduction (CADE)*, pp. 625–635, 2021.
20. M. R. Albrecht, L. Grassi, C. Rechberger, A. Roy, and T. Tiessen, "MiMC: Efficient cryptographic primitive for SNARKs and STARKs," in *Proc. 22nd International Conference on the Theory and Application of Cryptology and Information Security (ASIACRYPT)*, pp. 191–219, 2016.
21. H. Robbins and D. Siegmund, "A convergence theorem for nonnegative almost supermartingales and some applications," in *Optimizing Methods in Statistics*, Academic Press, pp. 233–257, 1971.
22. E. M. El Mhamdi, R. Guerraoui, and S. Rouault, "The hidden vulnerability of distributed learning in Byzantium," in *Proc. 35th International Conference on Machine Learning (ICML)*, pp. 3521–3530, 2018.
23. I. Damgård and M. Jurik, "A generalisation, a simplification and some applications of Paillier's probabilistic public-key system," in *Proc. 4th International Workshop on Practice and Theory in Public Key Cryptography (PKC)*, pp. 119–136, 2001.
24. M. Abadi et al., "Deep learning with differential privacy," in *Proc. 23rd ACM SIGSAC Conference on Computer and Communications Security (CCS)*, pp. 308–318, 2016.
25. S. P. Karimireddy, S. Kale, M. Mohri, S. J. Reddi, S. U. Stich, and A. T. Suresh, "SCAFFOLD: Stochastic controlled averaging for federated learning," in *Proc. 37th International Conference on Machine Learning (ICML)*, pp. 5132–5143, 2020.
26. T. Li, A. K. Sahu, M. Zaheer, M. Sanjabi, A. Talwalkar, and V. Smith, "Federated optimization in heterogeneous networks," in *Proc. 3rd Conference on Machine Learning and Systems (MLSys)*, pp. 429–450, 2020.
27. D. J. Bernstein, A. Hülsing, S. Kölbl, R. Niederhagen, J. Rijneveld, and P. Schwabe, "The SPHINCS+ signature framework," in *Proc. 26th ACM SIGSAC Conference on Computer and Communications Security (CCS)*, pp. 2129–2146, 2019.
28. S. Josefsson and I. Liusvaara, "Edwards-Curve Digital Signature Algorithm (EdDSA)," IETF RFC 8032, 2017.
29. S. Goldwasser, S. Micali, and R. L. Rivest, "A digital signature scheme secure against adaptive chosen-message attacks," *SIAM Journal on Computing*, vol. 17, no. 2, pp. 281–308, 1988.
30. K. Bonawitz et al., "Practical secure aggregation for privacy-preserving machine learning," in *Proc. 24th ACM SIGSAC Conference on Computer and Communications Security (CCS)*, pp. 1175–1191, 2017.
31. D. J. Beutel et al., "Flower: A friendly federated learning research framework," *arXiv preprint arXiv:2007.14390*, 2020.
32. C. Xie, S. Koyejo, and I. Gupta, "Zeno: Honest-majority Byzantine-robust distributed learning," in *Proc. 36th International Conference on Machine Learning (ICML)*, pp. 6874–6883, 2019.
33. K. Pillutla, S. M. Kakade, and Z. Harchaoui, "Robust aggregation for federated learning," *IEEE Transactions on Signal Processing*, vol. 70, pp. 1142–1154, 2022.
34. J. Bernstein, Y.-X. Wang, K. Azizzadenesheli, and A. Anandkumar, "signSGD: Compressed optimisation for non-convex problems," in *Proc. 35th International Conference on Machine Learning (ICML)*, pp. 560–569, 2018.
35. P. Kairouz et al., "Advances and open problems in federated learning," *Foundations and Trends in Machine Learning*, vol. 14, no. 1–2, pp. 1–210, 2021.
36. M. Bellare and P. Rogaway, "Random oracles are practical: A paradigm for designing efficient protocols," in *Proc. 1st ACM Conference on Computer and Communications Security (CCS)*, pp. 62–73, 1993.
37. W. Hoeffding, "Probability inequalities for sums of bounded random variables," *Journal of the American Statistical Association*, vol. 58, no. 301, pp. 13–30, 1963.
38. H. Chernoff, "A measure of asymptotic efficiency for tests of a hypothesis based on the sum of observations," *The Annals of Mathematical Statistics*, vol. 23, no. 4, pp. 493–507, 1952.
