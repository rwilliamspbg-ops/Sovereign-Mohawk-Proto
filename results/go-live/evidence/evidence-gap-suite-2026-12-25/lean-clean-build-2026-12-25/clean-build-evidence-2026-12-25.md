# Clean Lean build + formal validation evidence

- **Date:** 2026-12-25 (UTC)
- **Repo:** `C:/Users/rwill/Sovereign-Mohawk-Proto`
- **Commit:** `f8d1a29ff74d890a3a55cabbf53ccb3bf31252c1`
- **Commit date/subject:** 2026-12-25 09:15:57 -0800 — `test(evidence): bidirectional WAN/return path, 0.05+ low-bias live, 1024 simulator, truncated hash label`
- **Branch:** `feat/remaining-evidence-gaps` (main worktree). The clean build used a detached HEAD in a separate worktree.
- **Clean worktree:** `C:/Users/rwill/AppData/Local/hermes/cache/scratch/smp-leanclean-20261225`
- **Overall result:** PASS — clean `lake build` exit 0; the direct underlying target command `lake build LeanFormalization Specification Refinement` exit 0 (7.263s, replay of the clean build). No source changes, no commit, no push. The make wrapper was not used for the final result.

## Result summary

| Stage | Command (abbreviated) | Start (UTC) | End (UTC) | Duration | Exit | Result |
|---|---|---|---|---|---|---|
| Dependency fetch | `lake update` | 18:11:43 | 18:29:05 | 17m 22s | 0 | PASS |
| Prebuilt Mathlib cache | `lake exe cache get` | 18:29:29 | 18:34:00 | 4m 30.160s | 0 | PASS |
| Clean `lake build` | `lake build` (empty build dir) | 18:44:03 | 18:53:47 | 9m 43.711s | 0 | PASS |
| Direct underlying target command | `lake build LeanFormalization Specification Refinement` | 19:02:57 | 19:03:05 | 7.263s | 0 | PASS (replay of clean build) |

The direct command is the first recipe of the `verify-formal-proofs` target, run without the make wrapper per instruction. It replays the clean build's products; the fresh clean build is the row above (empty build dir). Earlier make-wrapper attempts (`make: command not found`, then `No module named pytest`) are recorded in the logs but are not the deliverable and are not needed for the final PASS.

## Environment

- Windows 11, 16 logical cores, ~24.7 GB RAM, C: 931 GB (~106 GB free at start).
- Lean `4.30.0-rc2` (`x86_64-w64-windows-gnu`), Lake `5.0.0-src+3dc1a08`, elan `4.2.4`.
- GNU Make `4.4.1` (installed via `winget install --id ezwinports.make -e`; the installer updated PATH, so the run used the install directory on `PATH`).
- Python `3.14.9`, pytest `9.2.0` (installed via `python3 -m pip install pytest`).
- Mathlib: official precompiled cache for `v4.30.0-rc2` (`5450b53e5ddc75d46418fabb605edbf36bd0beb6`), 8,297 files.

## Clean-checkout procedure

1. Created a separate worktree at the requested commit, leaving the main worktree's uncommitted changes untouched:

   ```bash
   cd /c/Users/rwill/Sovereign-Mohawk-Proto
   git worktree add "C:/Users/rwill/AppData/Local/hermes/cache/scratch/smp-leanclean-20261225" \
     f8d1a29ff74d890a3a55cabbf53ccb3bf31252c1
   ```

   Verified immediately: `git status --porcelain` empty, `proofs/.lake` absent. (The main worktree's HEAD was observed at `0492f851b` mid-session, an external commit; it was not used or modified here.)

2. Fetched dependencies and the upstream Mathlib cache from the empty `.lake`:

   ```bash
   cd "C:/Users/rwill/AppData/Local/hermes/cache/scratch/smp-leanclean-20261225/proofs"
   export MATHLIB_CACHE_DIR="$PWD/.lake/mathlib-cache"
   lake update
   lake exe cache get
   ```

   - `lake update` exit 0: cloned 13 dependencies at the manifest revisions, built `cache:exe`, downloaded 8,297 Mathlib cache files (`Decompressed 8297 file(s)`), exit 0 at 18:29:05Z.
   - `lake exe cache get` exit 0: `No files to download` / `Already decompressed 8297 file(s)`, 4m 30.160s.
   - `lake update` rewrote `proofs/lake-manifest.json` with CRLF line endings (git emitted a CRLF-normalization warning; no content diff). It was restored with `git checkout -- proofs/lake-manifest.json`; the worktree was clean apart from untracked `logs/`.
   - **Cache caveat:** Mathlib itself is not recompiled from source. `lake exe cache get` restores upstream precompiled Mathlib oleans, the same method used by `.github/actions/lean-build-and-lint/action.yml`. The project build directory (`proofs/.lake/build`) was removed before the recorded clean build, so no prior project build artifacts were used. A from-source Mathlib build was not attempted (multi-hour; memory was tight during dependency fetch). This is a clean project build against the CI-standard precompiled dependency cache, not a full Mathlib-from-source build.

3. Recorded clean build with an empty build directory:

   ```bash
   cd "C:/Users/rwill/AppData/Local/hermes/cache/scratch/smp-leanclean-20261225/proofs"
   export MATHLIB_CACHE_DIR="$PWD/.lake/mathlib-cache"
   lake build
   ```

   Before this run: `rm -rf proofs/.lake/build`. The first `lake build` (log `02`) was started at 18:34:10Z and terminated by the 600s background-tool cap at 8,366/8,443 jobs; that is a tooling timeout, not a build failure, and it is preserved separately. The recorded build (`03`) started after the build directory was wiped.

## Clean `lake build` result

- **Command:** `cd proofs && export MATHLIB_CACHE_DIR="$PWD/.lake/mathlib-cache" && lake build`
- **Start/end:** 2026-12-25T18:44:03Z → 18:53:47Z
- **Duration:** 9m 43.711s (583.7s)
- **Exit:** 0
- **Result:** `Build completed successfully (8443 jobs).`
- **Errors:** 0 (`error:` lines: 0)
- **Warnings:** 91 warning lines, all linter/diagnostics; no proof failures. Breakdown:

  | Category | Count |
  |---|---:|
  | Unused section variables (auto-included section vars unused in theorems) | 38 |
  | Unused variables | 28 |
  | Unused simp arguments | 9 |
  | Exponent threshold (Ed25519PrimeCert: exponent 16777216 > 10,000,000; native exponentiation) | 7 |
  | `simp`/`simpa` suggestions | 5 |
  | Tactic-combinability suggestions (`tac1 <;> tac2`) | 2 |
  | Duplicate namespace (`UFCMA`) | 1 |
  | Deprecated declaration (`MeasureTheory.measureReal_univ_eq_one`) | 1 |
  | **Total** | **91** |

  All 91 lines are in `evidence/logs/03-lake-build-clean.log`. The dominant files are `NoiseBundleDerivation.lean` (13), `MontgomeryEdwardsAdditionCompat.lean` (9), `Theorem6MeasureTheoreticConvergence.lean` (8), `Ed25519PrimeCert.lean` (7), and `Measurability.lean` (4).
- **Non-fatal `ring` hints (info, not warnings):** 4 occurrences — `MontgomeryEdwardsAdditionCompat.lean:132`, `:1767`, and `RenyiDivergenceMultivariateCovariance.lean:782`, `:788` suggest `ring_nf` because `ring` did not close the goal. Build exit 0.

## Direct underlying target command (no make wrapper)

The `verify-formal-proofs` target's first recipe is `cd proofs && lake build LeanFormalization Specification Refinement`. Per instruction, this was run directly from the clean worktree root, without the make wrapper:

```bash
cd "C:/Users/rwill/AppData/Local/hermes/cache/scratch/smp-leanclean-20261225/proofs"
export MATHLIB_CACHE_DIR="$PWD/.lake/mathlib-cache"
lake build LeanFormalization Specification Refinement
```

- **Commit:** `f8d1a29ff74d890a3a55cabbf53ccb3bf31252c1`
- **Date:** 2026-12-25 (UTC)
- **Start/end:** 19:02:57Z → 19:03:05Z
- **Duration:** 7.263s
- **Exit:** 0
- **Result:** `Build completed successfully (8443 jobs).`
- **Errors:** 0 (`error:` lines: 0)
- **Warnings:** 91 warning lines (the same linter diagnostics as the clean build); no proof failures. Breakdown: 38 unused section variables, 28 unused variables, 9 unused simp arguments, 7 exponent-threshold notices, 5 `simp`/`simpa` suggestions, 2 tactic-combinability suggestions, 1 duplicate namespace, 1 deprecated declaration.
- **Note:** this run replays the clean build's products (build dir populated by the clean build in `03-lake-build-clean.log`); it is the exact target command, not a fresh recompile. The fresh clean build with an empty build dir is the 9m 43.711s run recorded above.
- **Log:** `evidence/logs/08-direct-lake-build.log`
- **Artifact path:** `evidence/clean-build-evidence-2026-12-25.md`

## Formal validation target

Repository target: `make verify-formal-proofs` (`Makefile:347-370`). It builds `LeanFormalization`, `Specification`, and `Refinement`, runs `LeanFormalization/Ed25519Test.lean`, then runs the claim/float-order/compile-coverage/axiom-trust/doc-provenance/claim-boundary/transition-log/refinement-coverage/claim-scope checks.

**Deliverable:** the direct underlying command above (no make wrapper). The make-wrapper runs below are an environment record only and are not needed for the final PASS.

### Make-wrapper run 1 — `make` not installed

- Command: `make verify-formal-proofs` from the worktree root.
- Start/end: 18:53:55Z → 18:53:56Z; exit 127.
- Exact failure: `bash: make: command not found`.
- Minimal fix: install GNU Make 4.4.1 (`winget install --id ezwinports.make -e ...`); re-run with the install directory on `PATH`.
- Log: `evidence/logs/04-verify-formal-proofs.log`.

### Make-wrapper run 2 — pytest missing

- Command: `make verify-formal-proofs` with GNU Make 4.4.1 on `PATH`.
- Start/end: 18:55:57Z → 18:57:49Z; duration 1m 51.823s; exit 2.
- Exact failure: `python3 .../python3.exe: No module named pytest`, then `make: *** [Makefile:351: verify-formal-proofs] Error 1`.
- All steps before pytest passed: Lean build completed (8443 jobs), Ed25519 `5/5 as expected`, theorem-claims reconciliation `62 matrix rows, 62 manifest entries, 7 claim records`, and `FloatOrderLaws assumption boundary check passed`.
- Minimal fix: `python3 -m pip install pytest` (installed pytest 9.2.0). No source change.
- Log: `evidence/logs/05-verify-formal-proofs.log`.

### Make-wrapper full run (supplementary, not deliverable)

- Command: `make verify-formal-proofs` with GNU Make 4.4.1 and pytest 9.2.0.
- Start/end: 2026-12-25T18:58:13Z → 18:59:28Z
- **Duration:** 1m 14.575s
- **Exit:** 0
- **Result:** all recipes ran to completion; final line `EXIT_MAKE_VERIFY_FORMAL_PROOFS=0`.
- **Errors:** 0.
- **Warnings:** the same 91 Lean linter lines (replayed build) plus one non-fatal audit-snapshot warning:
  `WARNING: audit snapshot is a historical checkpoint (332 commit(s) behind HEAD); it is not a current audit`
  and the doc-provenance output noting audited commit `e6f6ce6eb0af893ea01ef33ec2cb21da08fd1c27` is 332 commits behind HEAD and carries a `SUPERSEDED` banner. These are informational/staleness notices, not check failures; the target exit 0.

Verified sub-results (verbatim from the log):

```
RFC 8032 vectors: 5/5 as expected
theorem claims reconciliation passed: 62 matrix rows, 62 manifest entries, 7 claim records; all statuses in status_taxonomy.json
FloatOrderLaws assumption boundary check passed: ...
6 passed in 0.97s
formal proof claim lint passed
Native-decide trust check passed: no `native_decide` outside the 6 allowlisted files, and no cited declaration carries the `Lean.ofReduceBool` axiom.
Status/trust check passed: every manifest status is a known taxonomy id, every matrix Status cell agrees, and every axiom-probe-required symbol resolves with foundation-only axioms.
doc provenance check passed: ... historical checkpoint ... SUPERSEDED banner ...
formal claim boundary check passed: ...
claim transition log check passed: 57 entries; all entries carry numeric PR links
refinement coverage check passed: 0 changed files, 22 covered surfaces, 85 non-refinement file(s), 30 file(s) in acknowledged open-gap areas (not covered)
claim scope citation check passed: 293 public markdown files, 9 with deployment-scale citations, all caveated
```

## Conclusion

- Clean-checkout `lake build`: **PASS** (exit 0, 8,443 jobs, 9m 43.711s, 0 errors, 91 linter warnings).
- Direct underlying target command `lake build LeanFormalization Specification Refinement`: **PASS** (exit 0, 7.263s, 8,443 jobs, 0 errors, 91 warnings; replay of the clean build). This is the deliverable, run without the make wrapper.
- Supplementary make-wrapper run `make verify-formal-proofs`: **PASS** (exit 0, 1m 14.575s, 0 errors) after installing `make` and `pytest`; the two make-wrapper failures were missing host tools, not Lean/source defects. The make wrapper is not the deliverable.
- No repository files were modified, committed, or pushed. The clean worktree is clean except untracked `logs/` and ignored `.lake` build artifacts. The main worktree's uncommitted changes were not touched.
- Known non-fatal finding: the formal audit snapshot is 332 commits behind HEAD and is marked `SUPERSEDED`; the validation target still passes, but the audit artifact is not current.

## Artifacts

- Evidence markdown: `C:/Users/rwill/AppData/Local/hermes/cache/scratch/smp-leanclean-20261225/evidence/clean-build-evidence-2026-12-25.md`
- Logs: `C:/Users/rwill/AppData/Local/hermes/cache/scratch/smp-leanclean-20261225/evidence/logs/`
  - `01-lake-update.log` — dependency/cache fetch (exit 0)
  - `02-lake-build.log`, `02-lake-build-tool-timeout-killed.log` — first build, terminated by the 600s tool cap at 8,366/8,443 (not a build failure)
  - `03-lake-build-clean.log` — recorded clean build (exit 0)
  - `04-verify-formal-proofs.log` — `make: command not found` (exit 127)
  - `05-verify-formal-proofs.log` — pytest missing (exit 2)
  - `06-verify-formal-proofs-rerun.log` — supplementary make-wrapper PASS (exit 0)
  - `08-direct-lake-build.log` — direct underlying target command (exit 0, 7.263s)
- Clean worktree: `C:/Users/rwill/AppData/Local/hermes/cache/scratch/smp-leanclean-20261225`

## Scope note

This covers the Lean build and the direct underlying target command (`lake build LeanFormalization Specification Refinement`); the make wrapper was not used. The full-validation PR gate additionally runs Go builds/tests, FIPS runtime checks, and broader Python suites; those were not run here.