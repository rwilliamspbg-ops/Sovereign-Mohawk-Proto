# Stream C audit: cross-host/conformance and race/-count hardening

**Date.** 2026-12-17 · **Scope.** Read-only audit of TPM/enrollment cross-host paths, the last-verified watermark, and existing race/`-count` coverage. No files were edited, committed, or pushed by the audit.

**State at audit.** PR #597 is merged as `bc648bf56`. The Lean expectation bridge is in PR #598 (`phase2/expectation-bridge`, head `df4ae7a69`), open against `main`. This audit predates any #598 merge and does not depend on it.

**Environment.** Windows host, `CGO_ENABLED=0`, `GOOS=windows`; no cgo/C compiler available for the race detector, and race is unsupported on Windows anyway. `go test` runs were made on the native Windows toolchain.

## What was run

- `go test ./internal/tpm/ -count=2` — PASS (21.168s).
- `go test ./internal/tpm/ -run TestXMSSSingleUseAdvance -count=3` — PASS.
- `go test ./internal/tpm/ -list '.*' | grep -c '^Test'` — 32 tests.
- Not run: `-race` anywhere, `-count=50`, full `./...`, any real two-host test, Lean builds.

## 1. TPM/enrollment cross-host paths and tests

**Code path.** Issuer `Attestor.GenerateQuote` → `enrollIdentity` (`internal/tpm/identity.go:167-198`) writes an in-memory record and, optionally, a `0600 <hex(nodeID)>-<index>.identity` file under `MOHAWK_TPM_IDENTITY_STATE_DIR`. Issuer-side `ProvisionEnrollmentFromQuote` (`identity.go:243-256`) provisions from a quote. Verifier `Verify` (`internal/tpm/tpm.go:240`) requires the exact `(nodeID,index)` via `lookupIdentityEnrollment` (`identity.go:307-334`, memory then disk), full field match (`verifyEnrolledIdentity`, `:141-161`), signature, then watermark (`tpm.go:334-341`). `CheckEnrollmentProvisioned` (`identity.go:287-303`) is read-only.

**Mechanism.** Cross-host coordination is a **shared directory, not an RPC**: there is no enrollment HTTP/gRPC handler. `cmd/node-agent/main.go:529-556` provisions before submit when `OrchestratorURL`/`RouterURL` is set, and fails closed if the state dir is unset; `:120-123`/`:272-275` apply it, with a configurable sleep `:558-570` (`MOHAWK_ENROLLMENT_SETTLE_MS`, default 0). Verifiers fail closed (`cmd/orchestrator/workers.go:37-39`, `cmd/federated-router/main.go:96-98`).

**Existing tests.** `internal/tpm/crossprocess_enrollment_test.go` (4: provisioning, fail-closed without provisioning, unshared store, read-only verifier gate); `internal/tpm/xsms_correspondence_test.go` (10, including a real 3-process substituted-key test `:687-714` and a simulated-restart test `:520-592`); `cmd/node-agent/crossprocess_enrollment_test.go` (4 provisioning-gate tests); `cmd/node-agent/enrollment_settle_test.go` (1, env contract only). All are in-process or child-process-of-same-binary with a shared temp dir — no sockets, TLS, second machine, or partition.

**Real evidence.** `results/go-live/evidence/lan_multihost_2026-12-17.md` (gitignored: `.gitignore:57` matches `results/**`) reports 8 agents on Host B vs orchestrator/router on Host A, state dir replicated B→A by rsync (~1s), `MOHAWK_ENROLLMENT_SETTLE_MS=3000`, 8/8 healthy, 79/80 enrollment records in sync, no failure series — but only after resetting the orchestrator's watermark. It documents the residual: agents restart (index→0) while the orchestrator does not, so `replay index 0 <= N` until the orchestrator restarts; the remedy (persist signer index and/or orchestrator mark) is not included. It also sits at the documented 8-connection ceiling, so it is not evidence above it.

**Gaps.** No test for enrollment RPC/failure modes (disk full, permissions, partial replica), cert rotation with a reused index, or the 64-entry eviction bound (`identity.go:184-194` is untested; no test references 64).

## 2. Last-verified watermark semantics and pinning

**Semantics.** `xmssSeenIndex` (`internal/tpm/tpm.go:108`) is a package-level `map[string]uint64` keyed by **nodeID only**, written only after the signature verifies (`tpm.go:334-341`), under `xmssSeenMutex`. It is never loaded or persisted — no state file, no startup restore. Therefore: last-verified-wins (a lower index after a higher one is rejected, fail-closed), replay-protection lifetime is **process uptime**, per process and per nodeID, and an orchestrator restart re-opens the window for all previously issued quotes. An agent restart with `MOHAWK_TPM_XMSS_STATE_DIR` unset fails closed until the orchestrator restarts (the live residual above).

**Pinning.**
- `TestXMSSReplayedAndStaleIndexRejected` (`xsms_correspondence_test.go:206-240`): exact replay, stale lower-after-newer rejected, forward 0→1→2 passes, expired-but-valid rejected.
- `TestXMSSSingleUseAdvance` (`:597-623`): 5 quotes, each single-use, all replays rejected.
- `TestGenerateAndVerifyQuoteXMSSReplayProtection` (`tpm_verify_test.go:22-42`): same quote twice.
- `TestXMSSIndexPersistsAcrossAttestorRestart` (`:520-592`): deletes the watermark and asserts **all pre-restart quotes verify** with a “fresh watermark” — i.e. it pins restart-clears-replay as intended behavior (and would need updating if the watermark is ever persisted).

**Not pinned.** The last-vs-max distinction. The stale-lower subtest passes under max-verified too; no test asserts a lower index is *accepted* after a higher one (the only observation is `CORRESPONDENCE_XMSS.md:155`, explicitly “not pinned by a committed test”). No concurrent/out-of-order interleaving test; no test that the watermark is per-process (the restart test simulates it in-process by deleting the map, not by spawning a process). No test for the unset-signer-state-dir restart path, despite `xmss_state_test.go:51-90` describing that exact bug.

**Owner decision.** None recorded. `docs/SCIENTIFIC_PLAN_PHASE1_STATUS.md:215-217` says “Documented, not patched; decide separately with the concurrency/ordering requirements”; `CORRESPONDENCE_XMSS.md:170` asks the question. No owner is named. `CODEOWNERS` has no `/internal/tpm` entry (default `* @rwilliamspbg-ops`), and root `CODEOWNERS` itself is marked PROPOSED/not enforced.

## 3. Race/`-count` coverage and gaps

**CI.**
- `.github/workflows/go-test.yml:31-46` — blocking `go-test`: `CGO_ENABLED=1`, `./...`, default `-count=1`, coverage. `:99-134` — blocking `go-test-race`: `CGO_ENABLED=1`, `go test -race -timeout 30m ./...` (no `continue-on-error`), uploads report.
- `.github/workflows/stress-race.yml:1-19` — `workflow_dispatch` + PR paths `internal/**`,`test/**`; job `continue-on-error: true`, 45m; runs `go test -race -count=10 -timeout 25m ./internal/router/... ./internal/tpm/... ./internal/transport/... ./test/...`. It omits `internal/cluster` and `internal/federation`, contradicting the comment in `go-test.yml:94-98` that those are the previously-unchecked mutex paths (they are covered only by the blocking full `./...` job). Non-blocking, so its failures do not gate.

**`-count`.** Only `stress-race` uses `-count=10` (non-blocking, subset); benchmarks use `-count`; everything else is `-count=1`. No CI job runs `-count=50`. The doc’s `-count=50` (452s) claim is unverified by this audit; `-count=2` on the full `internal/tpm` package and `-count=3` on one test were verified.

**Gaps.** `internal/tpm` tests contain **zero goroutines** (`grep "go func"` → none), so the mutexes around `xmssSeenIndex`/enrollments/attestors are never exercised by a test, even though `-race` would catch it if one existed. No blocking `-count>1` job. The `-race` run on the subset is advisory.

## 4. Prioritized next steps

**P0 — owner decision, no code.** Last-verified vs max-verified, and whether the mark is persisted/shared (or keyed by cert/key ID). Files: `internal/tpm/tpm.go:108,334-341`; `internal/tpm/identity.go:53-55`; `docs/SCIENTIFIC_PLAN_PHASE1_STATUS.md:215`; `CORRESPONDENCE_XMSS.md:155,170`. No owner currently assigned — assign one before any order-semantics test is written.

**P1 — tests that close the stated gaps** (in `internal/tpm/`; after P0):
- `TestXMSSWatermarkOrderSemantics`: verify index 2, then index 1, assert the chosen exact rejection (and a companion test if the decision flips). Place near `xsms_correspondence_test.go:206`.
- `TestXMSSWatermarkConcurrentOutOfOrder`: goroutines/barrier over indices 0..N under `-race`, asserting a defined outcome; the only way the watermark mutex gets exercised.
- `TestXMSSReplayAcrossFreshProcess`: spawn a verifier with a clean state and verify a quote the parent already verified → currently accepts; pin that as the gap or fix persistence first. Reuse the helper modes in `xsms_correspondence_test.go:772-841` (only `issue`, `issue-swapped`, `verify-substituted` exist).
- `TestEnrollmentEvictionBoundary`: 65 enrollments for one node (`identity.go:184-194`), verify oldest fails closed and newest passes; disk-backed fallback too.
- `TestXMSSRestartWithUnsetSignerStateDir`: `MOHAWK_TPM_XMSS_STATE_DIR=""`, restart, assert fail-closed `replay index 0 <= N` (documents the live residual).

**P2 — CI.** Make `stress-race` blocking (drop `continue-on-error: true`) and add `internal/cluster/... ./internal/federation/...` to its package list; add `-count=10` to the blocking `go-test-race` job or a new required job. Commands: `go test -race -count=10 -timeout 25m ./internal/tpm/...` and `go test -race -timeout 30m ./...` (Linux runner, `CGO_ENABLED=1`). Consider runtime before making it blocking.

**P3 — docs drift.**
- `CORRESPONDENCE_XMSS.md` says `resetXMSSStateForTest` is “called at the start of every XMSS test”, but it is absent from `TestGenerateAndVerifyQuoteXMSSReplayProtection` (`tpm_verify_test.go:22`) and the four `crossprocess_enrollment_test.go` tests (those delete/avoid the state instead). Correct the comment or add the helper.
- `results/go-live/evidence/lan_multihost_2026-12-17.md` is gitignored; commit or relocate it if it is to be cited as evidence. It also records the post-restart clean snapshot and the restart residual, so it should not be presented as uninterrupted operation.

## 5. Not verified / blockers

- No `-race` run anywhere (no cgo/compiler on this Windows host; race unsupported on Windows). No `-count=50`, no full `./...`, no Lean, no real two-host test.
- The only cross-host evidence is gitignored and its clean snapshot is post-restart; it does not demonstrate uninterrupted operation across the documented restart residual.
- The watermark decision is the one thing that needs an owner before any code change.
- No blocker to the audit itself.

## 6. Reproduction commands

```
go test ./internal/tpm/ -count=2
go test ./internal/tpm/ -run 'TestXMSS|XSMS' -count=10 -timeout 25m
go vet ./internal/tpm/...
gh pr view 597 --json state,statusCheckRollup
```

On a Linux runner with `CGO_ENABLED=1`: `go test -race -count=10 -timeout 25m ./internal/tpm/...` and `go test -race -timeout 30m ./...`.