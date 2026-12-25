# v1.0.0 GA Readiness Report — 2026-12-25

- Branch: `chore/tpm-signoff-windows-matrix` (PR #751)
- Base: `f75b99f84` (`main`, merge of PR #750)
- Method: evidence over claims. No item is marked complete without a named
  artifact, a workflow run, or a command result recorded below.
- Recommendation: **NO-GO for the v1.0.0 tag today.** The green items are
  narrow and caveated: TPM closure is current only as a self-attested software
  3/3 (no independent review, no hardware endorsement); formal gates are green
  on the current tree but 51 probe symbols remain unresolved and non-gating;
  and the multi-host evidence is a happy-path LAN run of 8 honest agents at the
  8-connection ceiling, not a Byzantine, WAN, or 1M result. The external
  audit/pentest and the 1M-scale criterion remain open, the strict go-live gate
  still fails, and the tag is blocked by default.

## 1. GA readiness scorecard

| Dimension | Status | Evidence | Notes |
| --- | --- | --- | --- |
| TPM production sign-off | **CURRENT ONLY AS SELF-ATTESTED SOFTWARE 3/3 — 2026-12-25** | `results/go-live/evidence/tpm_closure_signoff_2026-12-25.md`; matrix/validation/summary `2026-12-25`; workflow runs 51715113093 and 51715650416 (success) | 3/3 platforms pass; validator runs without `--allow-missing-platforms`; attestation still `self_attested`, `independent_review: false` |
| External audit / penetration test | **OPEN — blocked** | `docs/security/AUDIT_ENGAGEMENT_BRIEF_2026-12-25.md`; `results/security-audit/audit_closure_report_2026-03-31.md` (findings "Pending") | No external party has audited or tested the code. Internal review/smoke reports are not external. |
| Multi-host evidence | **PARTIAL — modest LAN happy path closed; Byzantine/WAN/1M open** | `results/go-live/evidence/lan_multihost_2026-12-17.md`; `multihost_2026-12-25-f2fix-image/` (final), `multihost_2026-12-25-f2fix/`, `multihost_2026-12-25-f1fix/`, `multihost_2026-12-25/` (before records) | 12-17 at `bc648bf56`: 8 rounds, 64 received/56 TPM success at snapshot (138 later), `multikrum_selected 0` (no aggregation batch). Final 2026-12-25 on current tip (`094f79fd2`, image `95d73dfbc3a2`): 96 received/88 accepted/8 stale-duplicate round-1 rejections, 11 decisions all success (`selected=2 filtered=6`), last_round 11, 8/8 agents, TPM 96/0, 0 attestation failures/CRITICAL. All rows: 2 hosts, 8 honest agents, 8-connection ceiling, software attestation, no Byzantine fault injection, no WAN/1M. |
| Formal residual | **GREEN FOR THE LISTED GATES ONLY; 51 PROBE SYMBOLS UNRESOLVED/NON-GATING** | `lake build` (8443 jobs), `scripts/ci/validate_formal_traceability.sh` (53 modules, 812 symbols, 85 runtime refs), `check_claim_counts` (62 rows / 5 assumptions), `check_status_trust` (31/31, 0 fail) after probe regeneration | Trusted-setup ceremony and q-SDH/pairing remain blocked on external assumptions/ceremony; 51 probe symbols unresolved but non-gating (modules not opened by the probe) |
| GA checklist / tag | **NOT READY — tag blocked** | `ROADMAP.md` A5 and exit criteria; `.github/workflows/ga-tag-safety.yml` | A1 audit open; 1M-scale rehearsal open; strict go-live gate false; attestations self-attested |

## 2. What changed in this cycle

1. **TPM sign-off drift fixed and re-signed.** The workflow only matrixed
   linux/macos while validating with `--allow-missing-platforms`, so a green
   run could attest 3/3 with 2 rows, and the 2026-04-11 bundle was stale after
   1,874 commits. Added `windows-latest`, removed both bypass flags, re-signed
   on `aef182026` (run 51715113093), committed the 2026-12-25 bundle, updated
   `ROADMAP.md` A2 and the evidence index, and added `.gitignore` exceptions.
   Commits `aef182026`, `bb0765dc5`; PR #751.
2. **External audit engagement package.** `docs/security/AUDIT_ENGAGEMENT_BRIEF_2026-12-25.md`
   gives scope, threat-model references, a handoff index, engagement options,
   a timeline/ROE, known residuals, a ready-to-send brief, and a tracking
   checklist. It states explicitly that no external audit has been performed.
3. **Multi-host evidence committed, indexed, and rerun on current tip.** The
   2026-12-17 two-host bundle (previously gitignored) is tracked, with an
   addendum recording exact values and what it does/does not establish; it was
   at `bc648bf56` and its snapshot had `multikrum_selected 0` (no aggregation
   batch). The 2026-12-25 rerun on the fixed tip (`094f79fd2`, image
   `95d73dfbc3a2`) is the current record: 96 received/88 accepted/8
   stale-duplicate round-1 rejections, 11 successful decisions, last_round 11.
   `ROADMAP.md` A4 is split into a closed modest-scale item and an open WAN
   item; the open items are Byzantine faults, WAN, and 1M scale, not just WAN.
4. **Formal gates verified and a stale probe refreshed.** `lake build` and the
   traceability/claim-count/status-trust gates pass on the current tree; the
   native-decide probe was stale for rows 59–62, and regenerating it cleared
   `check_status_trust` (31/31 required symbols, 0 failures). This is not full
   coverage: 51 probe symbols remain unresolved and non-gating (modules not
   opened by the probe), and trusted-setup/q-SDH/pairing remain external
   assumptions. The probe is gitignored and generated by
   `make audit-ready-check`/CI, not committed.

## 3. Prioritized task list (owner + acceptance)

| Priority | Task | Owner | Acceptance / evidence |
| --- | --- | --- | --- |
| P0 | Complete external audit/pentest, or record a written risk waiver with owner/expiry | Human owner + external firm | Report with severity/repro/remediation; `ROADMAP.md` A1 and `docs/AUDIT_ASSURANCE_STATUS.md` updated only with named artifact + date |
| P0 | Re-run the multi-host evidence on the release commit (or formally scope it to `bc648bf56`) and capture a completed aggregation batch (`multikrum_selected > 0`) | Agent/human | New bundle under `results/go-live/evidence/` with logs/metrics and a scope statement; no watermark-reset caveat unless documented |
| P0 | Resolve the strict go-live host preflight (UDP/sysctl tuning) or record why it is not a GA blocker | Human owner | `go_live_gate_strict_*.json` with `ok: true`, or a written waiver |
| P1 | Decide the 1M-scale criterion: keep it as a GA exit criterion or revise the scope explicitly | Human owner | Roadmap/exit-criteria diff with rationale; no silent checkbox change |
| P1 | Close the XMSS replay-watermark persistence residual (or accept with owner/expiry) | Owner (decision pending in STREAM_C audit) | Persisted signer/orchestrator state or a documented risk acceptance; regression test |
| P1 | Extend the native-decide probe to the 51 unresolved symbols (or document why each is non-gating) | Agent | Probe resolution rate and an explicit non-gating rationale; `check_status_trust` still green |
| P2 | Formal: transport byte-level decode refinement (matrix row 28) and any remaining group-law completion rows | Agent/formal contributor | Lean build green, matrix row updated with the new theorem/PR, traceability revalidated |
| P2 | Pre-tag: changelog/version/evidence index/claim-boundary consistency pass | Agent | `make ga-tag-ready-check` and the release checklist green; no claim outside Claim Boundary v1 |

Dependencies: P0 audit and P0 re-run are independent of each other; both must
land before a tag. The strict-gate resolution is independent but is a tag
precondition under the current gate. The 1M scope decision is human-only.

## 4. Risk register

| ID | Risk / blocker | Impact | Mitigation / status |
| --- | --- | --- | --- |
| R1 | No completed external audit or pentest; CertiK findings pending | **Blocks GA tag** | Engagement brief + tracking checklist; requires firm engagement, budget/signing, or written waiver |
| R2 | No 1M-scale evidence; scale criterion may be scope-mis-specified | **Blocks GA tag as written** | Keep unchecked; human scope decision; 500-pod/2-host evidence is not a 1M result |
| R3 | Strict go-live gate fails (host UDP/sysctl preflight, 2026-03-28 snapshot) | Blocks tag under current gate | Fix host preflight or document waiver; advisory gate passes |
| R4 | XMSS replay watermark is in-memory; F-2 fixed cross-role contamination, but orchestrator recreation resets `/replay-state`; agent/orchestrator restart residual | Security/availability after restart | Persist state or document acceptance; owner decision pending; regression test for cross-role isolation |
| R5 | Final 2026-12-25 run is on current tip (`094f79fd2`, image `95d73dfbc3a2`) but is happy-path 8 honest agents at the 8-connection ceiling: 96 received/88 accepted/8 stale-duplicate round-1 rejections, 11 decisions, no final aggregated model artifact; no Byzantine fault injection, WAN, or 1M. The 12-17 run remains historical at `bc648bf56` with `multikrum_selected 0` at snapshot | Evidence is real but narrow; the 12-17 portion is not current | Keep the final bundle as current happy-path evidence; add injected-fault/WAN runs or formally scope; capture a final aggregated model/round artifact; treat the ceiling as environmental |
| R6 | TPM attestation is self-attested and software-level; no hardware endorsement | Limits independence/hardware claims | Keep `independent_review: false`; external audit covers this; operator capture templates |
| R7 | No production trusted-setup ceremony; setup provenance `single_party_dev` | ZK setup claim limited | Keep scoped; ceremony out of scope for tractable formal work |
| R8 | 51 probe symbols unresolved (modules not opened by probe); 84–85% resolution | Non-gating coverage gap | Extend probe or document; current gates green |
| R9 | Attestations/self-attestation and claim-surface drift | Overclaim risk | Claim Boundary v1 is authoritative; consistency checks pass; audit brief states limitations |

## 5. GA checklist status (ROADMAP A5 / exit criteria)

- [x] Release performance evidence automation, bridge profiling, aggregate
  integration, Multi-Krum runtime enforcement, SLO/SLI baseline, failure-injection
  artifacts, RC checklist/deployment guide — all present (see Phase 3 Closure
  Checklist).
- [x] TPM attestation path enabled in production mode (software sign-off, 3/3,
  self-attested).
- [x] Operations runbook published and drilled.
- [ ] External audit completed with no unresolved critical findings — **open**;
  engagement package prepared, no findings yet.
- [ ] 1M-scale rehearsal passed with documented SLO results — **open**; no such
  artifact exists. 500-pod single-host and 2-host/8-agent evidence do not satisfy it.
- [ ] Cut GA tag — **not done**; deliberately blocked.

## 6. Release mechanics (prepared, not executed)

The tag is blocked by default. When P0 items close and the strict gate (or a
written waiver) is in place, the sequence is:

```bash
# 1. Confirm the gate and evidence pointers on main
git switch main && git pull --ff-only
python3 scripts/validate_go_live_gates.py          # expect strict ok=true or a recorded waiver
python3 scripts/validate_tpm_attestation_closure.py \
  --matrix results/go-live/evidence/tpm_attestation_cross_platform_matrix_$(date -u +%Y-%m-%d).json \
  --attestation results/go-live/attestations/tpm_attestation_production_closure.json

# 2. Confirm the tag-safety guard would allow v1.0.0
make ga-tag-ready-check

# 3. Annotated tag + push (only after human confirmation)
git tag -a v1.0.0 -m "Sovereign-Mohawk v1.0.0 GA"
git push origin v1.0.0
```

Do not force-push a tag, do not move an existing release tag, and do not tag
while A1 or the 1M criterion is open without a written waiver recorded in this
report. `ga-tag-safety.yml` blocks final `vX.Y.Z` tags unless TPM closure and a
strict go-live artifact pass; the 1M criterion is a roadmap/exit-criteria gate
enforced by this report and human sign-off, not by that workflow.

## 7. Non-claims for this report

- This is not an external audit, penetration test, certification, or hardware
  attestation result.
- It is not a 1M-node, WAN, multi-region, Byzantine-threshold, or production
  trusted-setup result.
- It does not establish an end-to-end DP guarantee; the production noise
  mechanism is not a Gaussian/Laplace mechanism.
- TPM closure is self-attested software quote/verify across three OS/architectures,
  not independent review and not a specific TPM device/firmware attestation.

---

## 8. 2026-12-25 addendum — F-1/F-2 fixes, image build, 8-agent rerun, Pages/10ms correction

This addendum updates the scorecard for work merged after the 2026-12-17 evidence row
above. It does not close the audit/pentest, 1M-scale, or WAN items; the recommendation
remains **NO-GO**.

- **F-1 replay-key fix** (#753, `a2102af66`): the replay guard now hashes
  round+vector; same-round replays and stale rounds are still rejected. The
  f1fix after-run is partial, not clean: 80 received/72 accepted/8
  `stale_or_duplicate_round` (round-1 startup retries), 9 decisions, 9
  attestation failures (8 index-0 F-2 + 1 enrollment sync lag), TPM 71
  success/18 failure (each failure logged twice), 0 CRITICAL. F-1 fixes the
  duplicate-vector class; it does not claim a clean final run.
- **F-2 watermark isolation** (#754, `094f79fd2`): the verifier replay watermark
  is isolated from the shared issuer state via `MOHAWK_TPM_REPLAY_WATERMARK_DIR`
  (`/replay-state`); the regression test proves isolation; existing
  replay-rejection tests still pass. The one-off f2fix run removed the index-0
  F-2/attestation failures but still had 18 `stale_or_duplicate_round`
  rejections and a stale `round=25` initial sample (8 decisions, 89 received/70
  accepted). The final f2fix-image run removed those too: 96 received/88
  accepted/8 round-1 stale-duplicate retries, 11 decisions, last_round 11, TPM
  96/0, 0 attestation failures, 0 CRITICAL. The 8 round-1 rejections remain and
  are reported here, not zeroed.
- **Orchestrator image build** (#755): `scripts/build-orchestrator-image.sh` +
  `make build-orchestrator` build `cmd/orchestrator/Dockerfile` (`./cmd/orchestrator`,
  mTLS) plus an optional certs-baked variant; the root Dockerfile builds
  `cmd/aggregator` and is not used for the orchestrator image. The 2026-12-25
  rerun used the proper image (log: `orchestrator listening with mTLS on :8080`).
- **Final 2026-12-25 2-host/8-agent rerun** (proper image, fresh agents, current
  tip `094f79fd2`, image `95d73dfbc3a2`): 96 received/88 accepted/8
  `stale_or_duplicate_round` round-1 retries (one per agent); 11/11 Multi-Krum
  decisions success (`batch=8 f=2 m=2 selected=2 filtered=6`); last_round 11;
  8/8 agents; TPM 96 success/0 failure; 0 attestation failures; 0 CRITICAL.
  Evidence: `results/go-live/evidence/multihost_2026-12-25-f2fix-image/`
  (supersedes the one-off `f2fix/` for the image build). This is a happy-path
  LAN run of 8 honest agents at the documented 8-connection ceiling. It is not
  Byzantine-fault, WAN, multi-region, or 1M evidence; it does not close R1/R2
  or the open WAN item, and it has per-decision selection counts but no final
  aggregated model/round artifact.

### 8.1 Measurement ledger (the cells the summary must not delete)

| Run / commit / image | Received lines | Accepted unique | Rejected | MK decisions (success) | last_round | TPM success/failure | Attestation failures | CRITICAL |
|---|---:|---:|---|---:|---:|---:|---:|---:|
| `multihost_2026-12-25` pre-F-1 (`9f6d701c6`) | 88 | 8 | 80 (72 `duplicate_gradient` + 8 stale) | 1 | 10 (attempted) | 80 / 16 | 8× index-0 F-2, logged twice | 0 |
| `multihost_2026-12-25-f1fix` (`a2102af66`) | 80 | 72 | 8 (`stale_or_duplicate_round`, round 1) | 9 | 9 | 71 / 18 (each failure logged twice) | 9 events: 8 index-0 F-2 + 1 enrollment lag | 0 |
| `multihost_2026-12-25-f2fix` one-off (`094f79fd2`, `3bec298a4161`) | 89 | 70 | 18 (`stale_or_duplicate_round`) | 8 | 25 (stale initial; rounds 1–10 completed) | 88 / 0 | 0 | 0 |
| `multihost_2026-12-25-f2fix-image` final (`094f79fd2`, image `95d73dfbc3a2`) | 96 | 88 | 8 (`stale_or_duplicate_round`, round 1) | 11 | 11 | 96 / 0 | 0 | 0 |
| `lan_multihost_2026-12-17` (`bc648bf56`, historical) | 64 | not enumerated | not enumerated | 0 (`selected 0` at snapshot) | 8 | 56 at snapshot / 138 later | 0 | 0 |

Reading the ledger:
- "Received" counts `gradient received` log lines, including submissions the
  replay guard later rejects. The Prometheus `gradients_received_total` counter
  is described as accepted but empirically counts these received lines (final
  run: 12/node × 8 = 96, of which 88 accepted). The 8 rejections are
  `stale_or_duplicate_round` round-1 startup retries, one per agent; they are
  fail-closed rejections, not accepted gradients.
- The final run's 11 decisions are all `batch=8 f=2 m=2 selected=2 filtered=6
  result=success`; this is aggregation robustness on 8 honest agents, not
  Byzantine-fault tolerance. No final aggregated model/round artifact was
  captured.
- The one-off f2fix run started with a stale `round=25` gradient before the real
  rounds 1–10; its `last_round 25` is that stale sample, not a completed round.
  The final run's last_round 11 is the highest completed round.
- The 12-17 run's 56 TPM successes are the snapshot in
  `...-orchestrator-metrics.txt`; the addendum's 138 is a later separate TPM
  capture. The addendum's 59 clean-snapshot figure does not match the file's
  56; this report uses the file value 56 and flags the 59/138 as unreconciled
  snapshots. Its `multikrum_selected` was 0 at the snapshot, so no aggregation
  batch was captured then. It is historical and not on current tip.

### 8.2 Other corrections and risk-register updates

- **TPM re-sign 3/3** on `aef182026` (workflow 51715113093); still self-attested,
  not independently audited.
- **Pages/10ms correction:** `index.html`'s "Proof Verify Mean 10.55ms" card and the
  10.55 ms status note were replaced with the measured ZK verify figures from the ZK
  artifacts: 1.703 ms verify / 55.5 ms prove (legacy `WeightUpdateCircuit`) and
  0.902 ms verify / 80.19 ms prove (seeded `WeightUpdateCircuitSeeded`), point-in-time
  on the stated circuit/machine; no 10 ms verifier is claimed. The live Pages site may
  still serve a cached/older build with the old 10 ms abstract/Theorem 5 text until the
  next Pages deploy; the repo source is corrected.
- Risk-register rows updated to match the ledger above: R4 (F-2 cross-role
  isolation fixed; orchestrator recreation still resets `/replay-state` —
  documented residual) and R5 (final 2026-12-25 run on current tip with 96/88/8
  and 11 decisions; 12-17 remains historical at `bc648bf56` with `selected 0`
  at snapshot; no Byzantine/WAN/1M; no final aggregated model artifact). The
  ledger is the authoritative cell set; a summary that omits these cells is
  stale.
- Open/unchanged: external audit+pentest (R1), 1M-scale (R2), strict gate (R3),
  trusted setup (R7), probe symbols (R8), self-attestation (R6/R9). Recommendation:
  **NO-GO**.