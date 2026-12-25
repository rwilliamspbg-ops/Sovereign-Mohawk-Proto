# CI Merge Gate Policy — No Merge with Red Required Gates Without a Written Waiver

**Status:** ADOPTED on branch `feat/remaining-evidence-gaps` (working tree, not
committed or pushed). Effective for all PRs to `main` once the owner commits
this file. This page is the rule; `docs/REQUIRED_GATES.md` is the gate
inventory and branch-protection record.
**Owner:** repository maintainers (`rwilliamspbg-ops`).
**Related:** [docs/REQUIRED_GATES.md](../REQUIRED_GATES.md),
[docs/ci/branch-protection.md](ci/branch-protection.md),
`.github/workflows/required-gates.yml`,
`.github/workflows/full-validation-pr-gate.yml`,
`.github/workflows/verify-formal-proofs.yml`.

---

## 1. Purpose

Make the merge rule explicit and auditable: **a red required gate blocks
merge**. The only exception is a written waiver in the PR body that names the
failed gate and states why merging is still correct. A green check is evidence;
a waiver is a recorded, reviewable exception — never an implicit one.

## 2. Required gates

The four gates named in this policy are mandatory on every PR that can run
them:

| Gate | Check name | Workflow / job |
| --- | --- | --- |
| Full Validation | `full-validation-fast` | Full Validation PR Gate |
| Verify Formal Proofs | `verify-lean-formalization` | Verify Formal Proofs |
| Required Gates | `required-gates` | Required Gates Aggregator (polls applicable path gates) |
| build-and-test | `build-and-test` | Build and Test |

The rule also covers **every other branch-protection required check**
(15 total: `build-and-test`, `go-test`, `lint`, `markdown-link-check`,
`Analyze (CodeQL) (go)`, `Analyze (CodeQL) (python)`, `full-validation-fast`,
`pin-check`, `artifact-sync-check`, `validate-sync`, `govulncheck`,
`trivy-fs`, `go-vulncheck`, `dependency-review`, `required-gates`). If a
waiver is requested, it must name the failed gate even when that gate is not
one of the four above.

Path-dependent gates (`go-test-race`, `proof-regression-check`,
`theorem-dependency-audit`, `ed25519-vector-gate`, `fuzz`) are required
through the `required-gates` aggregator, which fails when an applicable gate is
missing, skipped, or not green.

## 3. Definitions

- **Required gate:** any check listed in branch protection
  (`required_status_checks`) or any applicable path gate that the
  `required-gates` aggregator includes for the changed files.
- **Green:** check conclusion `success`.
- **Red:** `failure`, `cancelled`, `timed_out`, `action_required`, or `stale`.
  `stale` is not green and must be re-run or refreshed before merge.
- **Not green / unfinished:** `skipped`, `neutral`, `pending`, `in_progress`,
  `queued`. A pending or in-progress required gate is not mergeable; wait for a
  terminal result. A skipped required gate must be investigated — the
  aggregator treats a missing or skipped applicable gate as failure. Skipped
  **by design** on non-required checks (for example
  `Attach Performance Evidence to Release`, `fedavg-baseline-main`) does not
  block a merge.
- **Waiver:** the written PR-body record described in §4–§6.

## 4. The rule

No pull request may be merged — through the web UI, `gh pr merge`, a merge
queue, an admin merge, the API, or a sync/merge commit — while any required
gate is red, **unless** the PR body contains a written waiver that satisfies
all of the following:

1. **Names the failed gate exactly** — check name, workflow, and job (e.g.
   `full-validation-fast` / Full Validation PR Gate).
2. **Gives evidence** — the failing run URL, head commit SHA, and timestamp.
3. **States why merging is still correct** — the concrete impact and why the
   red result does not change the merge decision (for example a known transient
   infrastructure failure with a green rerun on the same commit, or a documented
   environment limitation with compensating controls). “It passed earlier” is
   not sufficient unless the current head is green.
4. **Lists the follow-up** — action, owner, and due date or issue number.
5. **Is approved in the PR conversation** by a maintainer; the waiver text
   stays in the PR body, not only in a comment.

If a required gate is red at merge time and no such waiver exists, the merge
must be blocked. A waiver is **per gate, per head SHA, per merge**; a re-push
invalidates it unless the new head is green for that gate or a new waiver is
written. A waiver for one run does not cover a later red run of the same gate.

Security gates (`govulncheck`, `trivy-fs`, `dependency-review`, CodeQL) are not
waivable on infrastructure grounds; a red security gate requires a fix or an
explicit security-owner approval recorded in the PR body.

## 5. Process and enforcement

1. Author runs `gh pr checks <PR>` (or the Checks tab) and confirms every
   required gate is terminal and green, or identifies the red gate.
2. If red and a waiver is claimed, the author adds the waiver to the PR body
   using the template in §6 and asks a maintainer to review it.
3. Maintainer verifies the run URL/commit, the gate name, the justification,
   the follow-up, and approves the waiver in the conversation.
4. If any required gate is red without a compliant waiver, do not merge. If a
   gate is pending/in-progress, wait; do not merge on pending.
5. Enforcement is branch protection with `enforce_admins: true` and `strict:
   true`. Any admin bypass must still include the waiver and an audit note in
   the PR body; bypass is recorded in the repository audit log.
6. Prefer fixing the gate or re-running the failed job/workflow. A green rerun
   on the same commit is a green gate, not a waiver. Transient infrastructure
   failures (for example a Lean toolchain download 503) should be retried
   first; if they persist, use the waiver process.

## 6. PR-body template

```markdown
### Required CI Gates

- [x] `build-and-test` — green (run <url>, commit <sha>, <time>)
- [x] `full-validation-fast` — green (run <url>, commit <sha>, <time>)
- [x] `verify-lean-formalization` — green (run <url>, commit <sha>, <time>)
- [x] `required-gates` — green (run <url>, commit <sha>, <time>)
- [ ] `<gate>` — RED (run <url>, commit <sha>, <time>)
  - Waiver: <why merging is still correct>
  - Follow-up: <action> — owner <owner> — due <date/issue>
  - Approved by: <maintainer> (<time>)
```

Every required gate must be listed with its current state. A waiver line is
valid only with all five elements of §4. “Expected to pass”, “should be green”,
or a comment-only explanation is not a waiver.

## 7. Audit record

- This document is the rule; the PR body is the waiver record; branch
  protection is the enforcement mechanism.
- Append every red-gate waiver and any admin bypass to
  `reports/merge-waivers.md` (date, PR, gate, run URL, waiver text, approver,
  follow-up, outcome).
- Before merging, a maintainer checks `gh pr checks <PR>` and the PR body; a
  red required gate without a compliant waiver is a stop condition.

## 8. Adoption record — PR #759 (historical)

PR #759 (`test(evidence): add multihost aggregation gap suite and Multi-Krum
regression`) merged at **2026-12-25T17:19:20Z** (merge commit
`d794ce0ca21e1aa44877375d5499ec77f48cbc6a`, head `66e0080dca`).

Run history on the PR branch:

| Commit (UTC) | Failed required check | Later |
| --- | --- | --- |
| `ba7229e495` 14:42:26Z | `check` — Validate static site data (stale Go test count) | fixed by `2380a9b636` |
| `239b0562d3` 14:42:44Z | `check` — Validate static site data | fixed by `2380a9b636` |
| `e50676ffe3` 15:30:54Z | `check` — Validate static site data | fixed by `3935d0ac70` |
| `ad172d3a66` 15:32:03Z | `check` — Validate static site data | fixed by `3935d0ac70` |
| `a24c9e0d79` 15:56:09Z | `full-validation-fast` (Lean elan 503 / transient) | retried in `fdfdef0a76`, green |
| `fdfdef0a76` 16:30:57Z | `check` — Validate static site data | fixed by `66e0080dca` (count 1,381 → 1,382) |

Final head `66e0080dca`: 43 check runs — 41 `success`, 2 `skipped` by design
(`Attach Performance Evidence to Release`, `fedavg-baseline-main`). All four
named gates are green, including `required-gates`, `full-validation-fast`,
`verify-lean-formalization`, and `build-and-test`.

**Why it merged:** the merge used the final head, whose required checks were
all green. It was not merged on a waiver: the red checks were on intermediate
commits and were fixed by follow-up commits (test-count corrections
`3935d0ac70`/`66e0080dca`, Lean elan retry in `fdfdef0a76`). Verify Formal
Proofs was green on every PR commit checked (`a24c9e0d79`, `fdfdef0a76`,
`66e0080dca`); no Verify Formal Proofs failure appears in the PR run history.
The residual gaps disclosed in the PR body (clean Lean build from empty
`.lake`, strict go-live host preflight, WAN/hardware TPM/pentest blocked) are
evidence gaps, not red required checks.

Under this policy, each intermediate red above would have required a fix or a
written PR-body waiver naming the gate and why merging was still correct. The
actual history used fixes; no waiver was needed or used at the final merge.

*Snapshot: 2026-12-25. This section is historical; do not edit it to hide a
later red run.*

## 9. Current-main snapshot (2026-12-25)

Main head at this snapshot: `d794ce0ca21e1aa44877375d5499ec77f48cbc6a`.

- `gh api repos/.../commits/main/status` returned `state=pending` with **zero**
  status entries: GitHub does not expose a required-gate rollup for the bare
  main commit through that endpoint. This is not evidence of a red gate.
- The most recent main workflows were release-badge/coverage jobs; the observed
  conclusions were `success` and `skipped` by design. No red required gate was
  observed on those runs.
- PR #760's `required-gates` check was green on its prior head. The post-Krum
  commit `f5b095641` and this CI-policy commit re-run the required aggregator;
  until those complete, do not claim a green badge for the new head. A green
  badge requires a green main/head, not merely a green historical run.

If a later main run is red, list the failing check, run URL, commit/time, and
either fix it or add a compliant waiver here and in the PR body. Do not infer
green from the absence of a status entry.
