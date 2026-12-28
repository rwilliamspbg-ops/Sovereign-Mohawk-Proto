# Adversarial gap remediation plan

Source revision: `test/adversarial-suite-2026-12-26` (PR #768). Every row below is
grounded in an artifact under `results/go-live/evidence/adversarial-2026-12-26/`
or a live run recorded in the same directory. `gap` rows are measured weaknesses;
`pass` rows are closed; `blocked` rows need an environment or a party that is not
present. Nothing here is a production-readiness claim.

## Measured baseline (what the suite found)

| Surface | Result |
|---|---|
| Aggregation | clear-outlier and targeted backdoor rejected (rate 0); subtle low-bias 0.01/0.05, colluding convex-hull, near-cluster infiltration selected at rate 1.0 across f=2..6, m∈{n−f, n−f−2, n−f−4} |
| Proofs (hash-commitment) | forged/mismatch/mixed-batch/length-extension rejected; identical commitment accepted twice (stateless) |
| ZK (gnark/Groth16) | 10/10 adversarial cases rejected; identical proof replay accepted; no embedded-VK API/format exists |
| Privacy/RDP | composition `sum(RDP)+log(1/δ)/(α−1)` correct; per-tier epsilons non-additive; membership/property probes are model-level bounds |
| TPM/identity (software) | replay, watermark bypass, cloned-identity Sybil, PCR/signature forgery, identity binding, missing state dir all fail closed |
| Liveness/committee | straggler+Byzantine decides every round with poison filtered; election grinding capture tracks stake; adaptive corruption matches hypergeometric re-election; identity binding rejects a forged submission |
| Orchestrator trust | **malicious aggregator can drop/forge output with no client-side output check** |
| Leakage | 0 secret-shaped metric/log findings; 13 identity-bearing label/log gaps recorded |
| Live | chaos recovery 20 s / 10 s (threshold 90 s); netem baseline 5/5, 5 % loss 5/5, 100 % egress partition 0/5 `outage_expected` |

## Root causes and remediation rows

Classification: `tractable` (local code/test change), `heavy/blocked`
(environment or cost), `redesign/external` (model or third-party change).

| ID | Root cause (rows) | Verified state | Class | Fix design | Acceptance criteria | Complexity | Order |
|---|---|---|---|---|---|---|---|
| AG-01 | Coherent-bias aggregation: Multi-Krum separates only `Far` outliers and the runtime does not enforce the separation hypothesis (19 rows: low-bias 0.01/0.05, colluding convex-hull, near-cluster infiltration, f/m sweep) | Measured selection rate 1.0 for every subtle/coherent case; clear outlier and targeted backdoor 0. **2026-12-27:** coherent-bias detector + robust selector landed default-off; live wiring landed in `cmd/orchestrator` (guard ON -> median of the Krum-selected set when coherent, static otherwise; fail-closed on invalid config; default mean bit-identical) with `coherent_bias_live_test.go` unit-green (low-bias -> median, clear-outlier -> static mean, honest-clean -> no false quarantine, invalid threshold -> error). **Live two-host evidence pending** (needs the `mohawk/orchestrator:main-certs` image / AG-08). | redesign | Implement a robust aggregator (coordinate-wise median / trimmed mean / norm-based) behind a default-off flag; validate on the live two-host harness at bias 0.01/0.05 and compare against Multi-Krum; do not change Multi-Krum's math or `n_used` when disabled | Live multi-host low-bias run filters the Byzantine at rate 1.0 with 0 honest false quarantines over 10 rounds; unit probes stay green | High | 1 |
| AG-02 | Proof freshness: both the hash-commitment verifier and the gnark path accept an identical proof/commitment replay (2 rows: `gap_stateless_replay_accepted`, `gap_stateless_replay`) | Identical `(root, data, salt)` accepted twice; identical gnark proof accepted | tractable | Bind the statement to a per-round/tier/commitment nonce and reject a nonce already seen for that context; keep the verifier stateless per-request but reject context reuse | Replaying the same proof under a different round/tier/commitment is rejected; replay of the exact same context is rejected after first use | Medium | 2 |
| AG-03 | No VK-free legacy format or embedded-VK API to reject (2 residual gaps) | Verifier API takes no VK argument and the envelope carries no VK field; appended bytes rejected as trailing | tractable | Document the VK-free envelope format and add a parser that rejects any legacy/embedded-VK blob fail-closed, with a test | A crafted legacy blob with an embedded VK is rejected with a clear error; valid VK-free envelopes still verify | Low | 3 |
| AG-04 | RDP accountant API gaps: no per-round step counter, adaptive participation is caller-modelled, constructor does not validate `maxEpsilon`/`delta`, membership/property results are model-level (5 recorded gaps) | Composition math correct; rejected steps consume no budget; labels zCDP-derived | tractable | Add a per-round roster/guard helper (or document the mandatory `CanRecordRDP` call), validate constructor parameters, and add an explicit zCDP-derived label to every derived epsilon | Double-spend through the public API is impossible; invalid params fail closed at construction; the budget is a zCDP-derived total budget, not an exact guarantee; see docs/DP_ACCOUNTING_BOUNDARY.md | Medium | 4 |
| AG-05 | Byzantine orchestrator: the aggregator can select/drop/forge and no client-side check binds the published aggregate to its inputs (1 trust gap) | **2026-12-27:** aggregate output binding landed default-off in `internal/federation/aggregate_binding.go` (`InputDigest`/`OutputDigest`/`SignBinding`/`VerifyBinding`, Ed25519 over round+digests, wire versions 3/4). A produced aggregate is bound and self-verified before the aggregation callback; a binding failure skips the round and publishes nothing. Unit-green: OFF bit-identical (no binding, unchanged Multi-Krum math and legacy wire), ON sign/verify round-trip, tampered InputDigest/OutputDigest/vector/signature and signer/verifier mismatch fail closed, missing/invalid key and unknown flag value fail closed at construction. **Live two-host evidence pending** (needs the `mohawk/orchestrator:main-certs` image / second host with LAN certs = AG-08); the guard is empirical runtime policy, not a Lean theorem. Covers the federation `GradientMessage` path; the orchestrator in-process collector (AG-01) is a separate path. | redesign | Bind the aggregate output to the input set: commit the input digests and the aggregate, sign the output, and verify it client-side; or move the aggregation to a BFT/consensus path | A forged or dropped aggregate is rejected by a client-side verification step; a tampered output fails closed — unit-verified; live two-host confirmation still pending (AG-08) | High | 5 |
| AG-06 | Identity-bearing observability: 8 metric label names and 5 log lines carry node/task/endpoint/policy/scope/scenario/tier/verifier identity (13 rows) | 0 secret-shaped values; identity labels present | tractable | Publish an allowlist doc for identity labels that are intentional internal observability, and replace any label that is not needed with a coarse class; add a gate that fails on unlisted identity labels | Every identity label is either allowlisted with a scope note or replaced; the leakage scan reports 0 unlisted identity labels | Low | 6 |
| AG-07 | Differential-fuzz strictness mislabelled as gaps (non-finite/overflow/dimension/empty rejections) | Go core equals the Lean-spec transcription on all 19 pinned vectors and 48 mutated inputs; strictness rejections recorded as `gap` | tractable | Relabel strictness rejections as `documented_strictness` in the artifact and add a note that they are fail-closed behaviour, not defects | Artifact verdicts distinguish `documented_strictness` from `gap`; the report total for real gaps drops accordingly | Low | 7 |
| AG-08 | Live two-host adaptive suite not run (needs `mohawk/orchestrator:main-certs`) | Desk-mini has `mohawk/node-agent:adaptive` and certs; the orchestrator image is absent | heavy/blocked | Build `mohawk/orchestrator:main-certs` with the LAN certs baked in, then run `run-config.sh adaptive-lowbias-m6 2 6 6,7 10 adaptive 0.01` and `colluding` variants | Live low-bias run reproduces the unit gap (or shows AG-01's fix closes it); artifacts captured under the evidence dir | Medium | 8 |
| AG-09 | Kind scale 100+/300/500 blocked by the host kernel key quota | 50/50 passes; 100 fails around 71 ready with `runc ... session key: disk quota exceeded`; `sysctl` writes are permission-denied | heavy/blocked | Run on a host with writable `kernel.keys.maxkeys`/`maxbytes` (CAP_SYS_ADMIN), or a multi-node kind cluster under separate users, or a runtime that does not need one session key per container | 100/300/500 reach ready with the same artifacts as the 50 run; the historical 500-pod label is replaced only then | Heavy | 9 |
| AG-10 | Netem partition is one-way egress only | Baseline and 5 % loss pass; 100 % egress partition is an expected outage with no false accepts | tractable | Add an ifb/ingress redirect on both hosts (or a two-host toxiproxy) to shape both directions, and grade the two-way partition | A symmetric two-way partition is applied and cleared; fail-closed behaviour is observable, not only timeouts | Medium | 10 |
| AG-11 | Hardware TPM attestation untested | Software backend passes all six identity cases; `hasHardwareTPMBuild()=false` | heavy/blocked | Run the identity suite on a host with a TPM 2.0 device and the hardware backend enabled; keep the software results labelled software-only | PCR mismatch / quote forgery / replay rejected on the hardware backend; results labelled hardware | Heavy | 11 |
| AG-12 | External/independent pentest not performed | Internal smoke pentest only (see `results/go-live/evidence/pentest-2026-12-26/`) | external | Engage an external reviewer with the scope in `docs/PENTEST_SCOPE.md`; provide the compose stack, API surface, and the adversarial evidence | Signed external report with findings and a remediation plan | External | 12 |
| AG-13 | Gradient inversion / reconstruction on released aggregates untested | Not covered | tractable | Add a reconstruction attack probe against the released aggregate with DP off and on, and measure reconstruction error | With DP on, reconstruction error stays above the configured threshold; with DP off the gap is documented | Medium | 13 |
| AG-14 | Timing / cache / network side-channels untested | Not covered | tractable | Add timing probes around the zk prover, Multi-Krum selection, and attestation verify; run with enough samples for a statistical bound | No statistically significant timing difference above the stated bound, or the difference is documented with a mitigation | Medium | 14 |
| AG-15 | Clean Lean rebuild from zero (N8) | Incremental `lake build` passes (8443 jobs); a clean build from empty `.lake` was not run (Mathlib rebuild prohibitive) | heavy/blocked | Run a clean build in CI with a cached Mathlib, or in a disposable workspace with a long timeout; archive the log | A clean build log with 0 errors is committed; the N8 row is closed or explicitly re-labelled | Medium | 15 |
| AG-16 | Go↔Lean vertical-slice differential fuzzing (Issue #700) | 19 pinned vectors + 48 mutated inputs on the aggregation path pass; the committee-election path is not fuzzed | tractable | Extend the differential fuzz to the committee-election + aggregation path and seed it from the pinned vectors | The fuzz target runs in CI with a corpus and reports 0 divergences | Medium | 16 |

## Closed / no-gap rows (do not re-open without new evidence)

- Committee-election grinding with a fixed VRF pool and candidate-set padding/pruning: capture tracks the adversary's effective stake (base 0.2040 at stake 0.2000; padded 0.5093 at 0.5000; pruned 0.3307 at 0.3333).
- Adaptive corruption between epochs: average pool seats 0.8017 at stake 0.7500; majority at the hypergeometric rate (7/600 vs ~5.3 expected).
- Straggler+Byzantine: 40/40 decisions, poison filtered every round.
- Identity binding: a forged submission that passes Multi-Krum is rejected by committee identity binding.
- Clear-outlier and targeted single-coordinate backdoor: rejected at rate 0.

## Execution order

1. AG-01 (robust aggregator) and AG-05 (output binding) are the two model-level changes; land them behind flags with live validation.
2. AG-02, AG-03, AG-04, AG-06, AG-07 are local hardening/test changes and can land in one or two PRs.
3. AG-08, AG-10 unblock the live evidence for AG-01; AG-09, AG-11 need hardware/environment; AG-12 is external.
4. AG-13, AG-14, AG-16 are additive probes; AG-15 is a build-matrix task.

## Definition of done

A row is DONE only with a current artifact or an explicit blocked/retired record.
A green aggregate summary is not a decision-level pass. Planned rows stay PLAN.
The report and this plan share the same IDs and statuses; if a row lands after a
snapshot, update both in the same commit.
