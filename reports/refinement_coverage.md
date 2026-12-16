# Refinement coverage: traceability matrix → packages → gaps

Companion to [`results/refinement/README.md`](../results/refinement/README.md).
Maps all 49 rows of `proofs/FORMAL_TRACEABILITY_MATRIX.md` (plus the
Workstream 4b oracle-trace subsection) to the four re-executable packages
built this cycle, and records what is **not** covered.

Legend for the package column: **PKG** = has a re-executable package under
`results/refinement/`; `—` = no package this cycle (the Lean module may
still exist and be part of the checked build, but it was not re-executed
here as a package).

| Row | Claim (short) | Lean module | Package | Status / what this cycle verified | Gap / not covered |
|---|---|---|---|---|---|
| 1 | Single-tier 5/9 guard; hierarchical composition disproved; Chernoff under i.i.d. Bernoulli | `Theorem1BFT.lean` | — | Not re-executed here | No package; Chernoff repair is model-level, runtime assignment deterministic/test-only (row 48) |
| 2 | Integer composition surrogate; Gaussian RDP derived | `Theorem2RDP.lean` | — | Not re-executed here | Surrogate ledger; see rows 13/34 for the packaged/derived Gaussian side |
| 3 | Hierarchical routing O(d log n) | `Theorem3Communication.lean` | — | Not re-executed here | Path depth only; no sublinear total-byte theorem |
| 4 | Redundancy/dropout liveness surrogate | `Theorem4Liveness.lean` | — | Not re-executed here | Measure-theoretic scaffolding only |
| 5 | Constant verifier-cost model; MiMC; weight circuit | `Theorem5Cryptography.lean` | — (seeded variant packaged in row 49) | Not re-executed here | Abstract cost model; not Groth16/q-SDH |
| 6 | Convergence envelope (superseded by 16) | `Theorem6Convergence.lean` | — | Not re-executed here | Retained as a numeric guard; row 16 is the stronger artifact |
| 7 | Flower-compatible client bridge | multiple | — | Not re-executed here | SDK/integration tests, not a Lean↔Go refinement package |
| 8 | PQC migration dual-signature continuity | `Theorem7PQCMigrationContinuity.lean` | **PKG** (`pqc-oracle-trace`, Workstream 4b) | `lake build` of the import closure (8328 jobs) + `PQCOracleMigration` bridge + Go dual-signature accept/reject matrix | Witnessed-acceptance reduction is about an abstract `PQCSig`; Lean `PQCSig` remains abstract (no algorithm identifier, key format, or vectors), so this row makes no concrete-ML-DSA claim. Go's PQC leg implements ML-DSA-44/65/87 for real via `github.com/cloudflare/circl` v1.6.3 (packed FIPS 204 public keys/signatures): fixed-seed sign/verify round-trips through the full bundle path, a parameter sweep (three fixed seeds × 12 message lengths per set), and negative controls; the ACVP-format vectors are self-consistent with circl's public `0x00 0x00 \|\| M` framing, not independent official ACVP vectors. Ed25519 is classical-only, accepted only under the explicit `ed25519` label and never as an ML-DSA label; generic `ml-dsa`/`mldsa` (no parameter set) and the deprecated `mldsa-ed25519-compat` alias remain rejected with `ErrMLDSANotImplemented`. No UF-CMA game; independent ACVP/FIPS-204 conformance is not covered (circl's checked-in sigVer corpus is not driven through the public Verify API, and the repo's ACVP-format vectors are ordinary self-consistent Go test coverage, not pinned output). The regenerated `pqc-oracle-trace` pin includes a genuine ML-DSA-65 bundle positive and an Ed25519-labelled ML-DSA-65 rejection with the real packed-key-size error. Hex ML-DSA/Ed25519/ECDSA material also tolerates embedded whitespace/newlines and the 0X prefix (in addition to 0x) while still resolving the unique reading of the expected packed size, with regressions in migration_signatures_hex_noncanonical_test.go and integrity_hex_noncanonical_test.go. |
| 9 | Legacy-only migration cannot satisfy post-cutover non-hijack | `Theorem8DualSignatureNonHijack.lean` | **PKG** (same package, Workstream 4b) | same build + bridge | `theorem8_pqc_prevents_hijack` is a structural projection, not a hardness reduction (documented in the matrix); the real reduction is the witnessed-acceptance lemma |
| 10 | Chernoff liveness extension | `Theorem4ChernoffBounds.lean` | — | Not re-executed here | Quorum-threshold (c-out-of-r) probability still planned |
| 11 | Real-valued convergence envelope | `Theorem6ConvergenceReals.lean` | — | Not re-executed here | Scaffolding for Gaps 1–4; full derivation is row 30's domain |
| 12 | Multi-Krum selection ↔ Go, `k = n-f-2`, general m | `Refinement/MultiKrum.lean` | **PKG** (`multikrum`) | `lake build` + bridge (8 declarations, standard axioms) + Go pinned vectors (7) + envelope cases + repo tests (4 vectors, 2 general-m, 2000-case differential) | Float↔ℝ bridge is conditional (`FloatTestbedBridge`); no machine-checked cross-language equality; `m>1` Lean theorem is the `m=1` statement |
| 13 | RDP accountant ledger ↔ Go; conversion gap | `Refinement/RDPAccountant.lean`, `RDPLogBound.lean` | **PKG** (`rdp-accountant`) | `lake build` + bridge (kernel-checked `13/25`, `1/4`, `27/100`, `5/4`; 5 declarations, standard axioms) + Go exact-rational vectors + budget-gap demo | Conversion is a float64 `log` in Go and noncomputable in Lean; no numeric Lean conversion; surrogate ledger |
| 14 | Naive hierarchical byte count `d*(n+1)*4` | `Refinement/Transport.lean` | — | Not re-executed here | Formula-level only; no single Go function computes a full round's bytes (cgo FFI) |
| 15 | Ledger conservation + absent-account / insufficient-balance gaps | `Refinement/Ledger.lean` | — | Not re-executed here | The previously described counterexamples `transferSpec_absent_account_drops_value` and `transferSpec_permits_insufficient_balance` do not exist as declarations and are false against the current `transferSpec` (they described a superseded revision); the guards are pinned as `transferSpec_absent_receiver_creates_account`/`..._conserves` and `transferSpec_insufficient_balance_guard`/`..._noop`. `Nodup`/pre-existence invariants remain assumed, not enforced by the Lean type. Go side (2026-12-15, defect #4): checked int64 arithmetic and `loadState`/`Restore` state validation reject overflow/negative/inconsistent states; Lean uses unbounded `Int`/`Nat` and does not model int64 width, so this is Go-only. |
| 16 | Multi-Krum aggregated SGD a.s. convergence | `MultiKrumConvergence.lean` | — | Not re-executed here | Model-level; not a statement about the deployed binary |
| 17 | Hierarchical composition correction + guard-failure probability | `ProtocolSafety.lean` | — | Not re-executed here | Idealized i.i.d. Bernoulli assignment; no deployed committee assignment |
| 18 | Schnorr special soundness / forking / UF-CMA-ish reduction | `SchnorrReduction.lean` | — | Not re-executed here | Abstract group; forking step is an explicit hypothesis in this module (superseded by rows 25/31/32 for the combinatorial/RO versions) |
| 19 | Krum selection safety under clustering/separation | `KrumSelection.lean` | — | Not re-executed here | Separation model is an assumption; a strong adversary can place gradients inside the cluster |
| 20 | External CausalMohawkBridge Chernoff/Lorentz | external repo | — | Not re-executed here | Deliberately outside this repo's claim surface |
| 21 | WeightUpdateCircuit: Groth16/BN254 statement, norm guard, range checks | `Theorem5Cryptography.lean` | partial (seeded variant in row 49 package) | Not re-executed here for the legacy circuit | Groth16/q-SDH knowledge soundness not formalized; real constants/trusted setup absent |
| 22 | `Refinement/ZKCircuit.lean` structural refinement | `Refinement/ZKCircuit.lean` | — | Not re-executed here | Soundness direction (exists witness) is explicitly not claimed |
| 23 | Hypothesis-necessity negative controls | `HypothesisNecessity.lean` | — | Not re-executed here | Proof-internal; no Go predicate |
| 24 | MiMC permutation over BN254, 110 rounds | `Theorem5MiMCFormalization.lean` | — | Not re-executed here | Round constants are a parameter; gnark-crypto's sha3-derived constants not reproduced |
| 25 | Schnorr combinatorial forking lemma | `SchnorrForking.lean` | — | Not re-executed here | Cardinality bound; no probabilistic amplification |
| 26 | Ed25519 verification equation ↔ Schnorr extractor | `Ed25519VerificationEquation.lean` | — | Not re-executed here | Group laws assumed (`Ed25519GroupLaws`), not proved |
| 27 | Convergence/straggler refinement bridges | `Refinement/Convergence.lean`, `Straggler.lean` | — | Not re-executed here | Exact on bridged cases, inequality on capped/floor cases |
| 28 | Ed25519 DLP refinement (coordinate check) | `Refinement/DLP.lean` | — | Not re-executed here | Byte-level decode not refined; not UF-CMA (needs nonce reuse) |
| 29 | Hierarchical BFT refinement (`2f+2 < n` ⇒ `2f < n`) | `Refinement/BFT.lean` | — | Not re-executed here | One-directional; gap witness `n=4, f=1` |
| 30 | SGD descent lemma → real rate | `Theorem6MeasureTheoreticConvergence.lean` | — | Not re-executed here | Descent lemma is an explicit hypothesis (smoothness/convexity) |
| 31 | Schnorr RO forking, `ε² − ε/N` | `SchnorrUF_CMA.lean` | — | Not re-executed here | Identification game, not full signature UF-CMA |
| 32 | Schnorr UF-CMA with signing oracle | `SchnorrUF_CMAWithOracle.lean` | — | Not re-executed here | Uniform-challenge RO abstraction; signing oracle is `k` abstract honest signatures |
| 33 | Ed25519 UF-CMA capstone | `Ed25519UF_CMASecurity.lean` | — | Not re-executed here | Group laws assumed; RO abstraction; not the production curve/library stack |
| 34 | Measure-theoretic Renyi divergence + Gaussian completed-square | `RenyiDivergenceMeasure.lean` | — | Not re-executed here | `D_α = αΔ²/(2σ²)` derived unconditionally on the model |
| 35 | Product-measure composition (two rounds) | `RenyiDivergenceCompose.lean` | — | Not re-executed here | Independent composition only; adaptive not covered |
| 36 | Bounded-query programmed RO: rewind ≥ ε² | `RenyiDivergenceBoundedRO.lean` | — | Not re-executed here | Fixed/non-adaptive query schedule |
| 37 | Diagonal multivariate Gaussian RDP | `RenyiDivergenceMultivariate.lean` | — | Not re-executed here | Diagonal covariance only; correlated case needs row 44 |
| 38 | Ed25519 field-arithmetic bridge (`fadd`/`fsub`/`fmul`/`fPow`) | `Ed25519FieldBridge.lean` | — | Not re-executed here | Field layer only; curve group law still assumed |
| 39 | Gaussian `(ε,δ)` conversion rational bracket | `Refinement/GaussianApproxDP.lean` | — | Not re-executed here | Rational sandwich, not exact equality; `Real.log` noncomputable |
| 40 | Ed25519 `affineAdd` commutativity/identity (first increment) | `Ed25519CurveGroupLaw.lean` | — | Not re-executed here | Associativity and scalar-mul laws not proved |
| 41 | Adaptive RO queries do not change the forking bound | `RenyiDivergenceAdaptiveRO.lean` | — | Not re-executed here | Classical `ε²−ε/N` loss not recovered |
| 42 | Multi-Krum under split Byzantine (`Far`/`Near`) | `KrumSelectionAdversarial.lean` | — | Not re-executed here | Separation hypothesis; damage bounded, not `Near` size |
| 43 | Multi-Krum convergence without exact unbiasedness (`∑ηβ²<∞`) | `MultiKrumConvergenceBias.lean` | — | Not re-executed here | Constant nonzero bias gives no convergence to zero; residual gap unquantified |
| 44 | Multivariate Gaussian quadratic-form integral (change of variables) | `RenyiDivergenceMultivariateCovariance.lean` | — | Not re-executed here | Infrastructure only; correlated divergence not stated |
| 45 | Ed25519 `affineScalarMulImpl` base cases/invariants | `Ed25519ScalarMulStructure.lean` | — | Not re-executed here | Associativity of `affineAdd` still open |
| 46 | Edwards → Montgomery change of variables | `EdwardsWeierstrassBridge.lean` | — | Not re-executed here | Change of variables, not the full group law |
| 47 | Edwards addition compatibility incl. `x₃=0` torsion | `MontgomeryEdwardsAdditionCompat.lean` (+ others) | — | Not re-executed here | Conditional on completeness/distinctness hypotheses |
| 48 | Committee-selection bias model / union bound | `CommitteeSelection.lean` | — | Not re-executed here | Assignment model not instantiated by the runtime; no production committee policy |
| 49 | Seeded `WeightUpdateCircuitSeeded`: domain-separated MiMC, 16-bit noise, accept/bind | `LeanFormalization/SeededWeightUpdate.lean` | **PKG** (`seeded-zk-weight`) | `lake build` + bridge (window instantiations, chain theorems; one declaration axiom-free) + Go golden MiMC digests + 8 centred noise values + repo circuit cross-path/tamper tests | Groth16/q-SDH soundness, real 110-round constants, real trusted setup not formalized; Lean does not evaluate MiMC; no DP claim for deterministic PRF noise |

## Workstream 4b (Oracle-trace migration, #470)

| Item | Lean module | Package | Status / gap |
|---|---|---|---|
| `blocks_unwitnessed_acceptance` / `_post_epoch_accept` / `_hijack_safety` | `LeanFormalization/PQCOracleMigration.lean` | **PKG** (`pqc-oracle-trace`) | Built in the 8328-job closure; bridge checks the three statements, the induced scheme, and the encoding window at 8 bits/42; all standard axioms |
| `pqcDecodeSig_encodeSig` | same | same | Kernel-checked at a concrete value |
| Abstract `PQCSig`/`SignOracle` → bit-tape scheme | same | same | Window hypotheses `hqueries`/`hmsg`/`hsig` are not discharged by Go; finite scheme does not cover infinite `List UInt8`/`Nat` domains |

## Attestation path (explicitly not formalized)

There is **no** `Refinement/Attestation` module and no Lean theorem about the
attestation/gate path in this cycle. `docs/AUDIT_ASSURANCE_STATUS.md` records
attestation integrity as **Partial**: go-live attestations are
`self_attested` with `independent_review: false`, and the latest go-live gate
runs in `advisory` host-preflight mode. This package set therefore makes **no**
claim about attestation integrity, and the coverage map leaves the attestation
row unmapped rather than implying a bridge. Closing it would require a Lean
model of the attestation record and the gate's host-preflight checks, plus a
Go entrypoint that produces a pinned attestation — none of which exists here.

## Aggregate gaps for this cycle

1. **44 of 49 rows have no dedicated package.** The four packages cover rows 8–9 (Workstream 4b), 12, 13, and 49; row 21 is covered only by the seeded package as context. The remaining rows are documented in the matrix with their own statuses; this cycle did not re-execute them.
2. **No machine-checked cross-language equality** for any package. Lean cannot
   invoke Go; every bridge is pinned-input/pinned-output correspondence.
3. **Known non-kernel boundaries**: `Float` arithmetic/order (Multi-Krum),
   `Real.log` (RDP conversion, Gaussian bracket), MiMC constants and Groth16
   (seeded ZK), and the finite encoding window (PQC oracle trace).
4. **Not verified here**: a cold Lean build from an empty `.lake`; any row
   without a package; multi-host/WAN behavior; and any claim that a green
   runner is an audit or independent review.
5. **Determinism notes**: the PQC package regenerates the ECDSA legacy key per
   run (ECDSA is randomized) and pins the digest, the PQC Ed25519 leg (fixed
   seed), and the accept/reject matrix; the other packages are fully
   deterministic given the toolchain.