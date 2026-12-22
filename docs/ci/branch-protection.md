# Applied branch-protection state for #699 (2026-12-22)

**Status: APPLIED and verified via the API.** This page replaces the old
"proposed / not applied" page. `main` branch protection now carries **15
required checks** (including `required-gates`), `enforce_admins: true`,
`strict: true`, with every check pinned to app 15368 (GitHub Actions). The
disabled `Rule #1` ruleset (id 13115539) was repaired the same day: four
stale/nonexistent required checks were removed, its other rules were preserved,
and it remains `disabled`. See
[docs/REQUIRED_GATES.md](../REQUIRED_GATES.md) for the gate matrix, the
aggregator design, and the negative-test evidence (PR #724) and positive
control (PR #725).

---

## 1. Current applied state (verified 2026-12-22)

```
gh api /repos/rwilliamspbg-ops/Sovereign-Mohawk-Proto/branches/main/protection \
  --jq '{enforce_admins: .enforce_admins.enabled,
         strict: .required_status_checks.strict,
         count: (.required_status_checks.checks | length),
         contexts: [.required_status_checks.checks[].context]}'
```

Observed output:

```json
{"contexts":["build-and-test","go-test","lint","markdown-link-check","Analyze (CodeQL) (go)","Analyze (CodeQL) (python)","full-validation-fast","pin-check","artifact-sync-check","validate-sync","govulncheck","trivy-fs","go-vulncheck","dependency-review","required-gates"],"count":15,"enforce_admins":true,"strict":true}
```

Full details:

| Setting | Value |
| --- | --- |
| Required status checks | 15, all `app_id` 15368 |
| `strict` | `true` |
| `enforce_admins` | `true` |
| `restrictions` | `null` (no user/team restrictions) |
| `allow_force_pushes` / `allow_deletions` | `false` / `false` |
| `block_creations` / `required_conversation_resolution` | `false` / `false` |
| `lock_branch` / `required_signatures` / `required_linear_history` | `false` / `false` / `false` |

The 15 contexts: `build-and-test`, `go-test`, `lint`, `markdown-link-check`,
`Analyze (CodeQL) (go)`, `Analyze (CodeQL) (python)`, `full-validation-fast`,
`pin-check`, `artifact-sync-check`, `validate-sync`, `govulncheck`, `trivy-fs`,
`go-vulncheck`, `dependency-review`, `required-gates`.

Effective gate: **branch protection**. The active ruleset `main` (id 13115633)
contains only `deletion` and `non_fast_forward` and does not add status-check
requirements. The disabled `Rule #1` ruleset (id 13115539) is inert.

## 2. Before / after

| Setting | Before | After |
| --- | --- | --- |
| Required checks | 14 (the 15 minus `required-gates`) | 15 (adds `required-gates`) |
| Check app pinning | app 15368 for the 14 | app 15368 for all 15 |
| `strict` | `true` | `true` (unchanged) |
| `enforce_admins` | `false` | `true` |
| `restrictions` | `null` | `null` (unchanged) |
| Other protection toggles | false | false (unchanged) |

No existing required check was removed or renamed. The only functional change
is the addition of the aggregator plus enforcement of admins.

## 3. Exact payload applied

[`branch-protection.applied.json`](branch-protection.applied.json) is the body
of:

```
PUT /repos/{owner}/{repo}/branches/main/protection
```

It keeps `strict: true` and all 14 existing contexts/checks (app_id 15368),
appends `required-gates` (app_id 15368), and sets `enforce_admins: true`. All
other protection toggles are false. The file is the record of the applied
payload; it is not a backup. To roll back, use the backup/PUT command in
§5 rather than reconstructing a payload from memory.

## 4. How it was applied / verified

Applied 2026-12-22 with a single `PUT` of the 15-check, `enforce_admins: true`
payload (the earlier two-stage rollout was collapsed: the aggregator was added
and admin enforcement enabled together). Verification after the PUT:

1. `GET /repos/{owner}/{repo}/branches/main/protection` — 15 checks, all app
   15368, `strict: true`, `enforce_admins.enabled: true`.
2. A real open PR (#725) runs `required-gates` and is green, demonstrating the
   aggregator is live and the required check is satisfiable.
3. The negative test (#724) shows a red always-applicable gate
   (`go-test-race`) makes `required-gates` fail and blocks merge at 15/15.
4. The JSON file was re-PUTted and re-GETted; the normalized state (15 checks
   at app 15368, `strict`, `enforce_admins`, `restrictions`, and all toggles)
   was identical before and after, confirming the file is a valid, idempotent
   PUT body.

The exact observed compact output is in §1. The full applied payload is the
JSON file; the pre-change state (14 checks, `enforce_admins: false`) is
recorded in the PR body and in the git history of this document set.

## 5. Rollback

Restore a pre-change backup taken before the PUT:

```sh
gh api /repos/OWNER/REPO/branches/main/protection > /tmp/main-protection-backup.json
# ... later, if required:
gh api --method PUT /repos/OWNER/REPO/branches/main/protection \
  --input /tmp/main-protection-backup.json
```

Rolling back to 14 checks with `enforce_admins: false` would re-open the
admin-bypass path and remove the aggregator requirement; treat it as a
reviewed, audited settings change, not a routine revert. If no backup exists,
re-GET the current protection before any change and do not reconstruct from
memory. `docs/ci/branch-protection.applied.json` is a target/record, not a
backup.

## 6. Disabled `Rule #1` ruleset (id 13115539): repair, not deletion

`Rule #1` is a **disabled** branch ruleset. It is not effective, but its
`required_status_checks` rule listed four entries that were stale or
nonexistent:

| Before (required_status_checks) | Status |
| --- | --- |
| `build` | nonexistent check/workflow name |
| `lint` | exists as a branch-protection check, but unpinned and duplicate here |
| `build-and-test` | exists, pinned to integration 15368, but duplicate of branch protection |
| `performance regression` | nonexistent check/workflow name |

Before (verified via `GET /repos/{owner}/{repo}/rulesets/13115539`):
`enforcement: disabled`; rules = `deletion`, `non_fast_forward`,
`required_status_checks` with the four entries above
(`strict_required_status_checks_policy: true`,
`do_not_enforce_on_create: false`), `code_quality` (`severity: errors`),
`code_scanning` (tools CodeQL / `build test` / `linter`, thresholds
`high_or_higher` / `errors`), and `copilot_code_review`
(`review_on_push: true`, `review_draft_pull_requests: true`). Conditions:
`ref_name` include/exclude both empty (applies to all branches).

After (verified via the same GET): same id/name/target/conditions and same
`enforcement: disabled`; `required_status_checks` is now an **empty list**;
the other five rules are unchanged (`deletion`, `non_fast_forward`,
`code_quality`, `code_scanning`, `copilot_code_review`).

Why repair rather than delete: branch protection is now the effective gate and
carries all 15 checks with the app pin, so the disabled ruleset enforces
nothing either way. Deleting was not necessary and would have discarded the
ruleset's intended code-quality/CodeQL/CI-review configuration and its audit
history. Repair removes the four stale entries while keeping those rules
configured for a future deliberate enable. Deletion would be justified only if
the owner wanted a single source of truth and was comfortable dropping those
rules and the history; it is not required now. Note the ruleset's empty
include/exclude means it would apply to all branches if ever enabled, which is
why stale entries were risky.

## 7. Notes / cautions

- App id 15368 is GitHub Actions. If a check ever runs from a different app,
  update the `checks` entry (or the check will not match).
- `required-gates` must exist as a check name before it can be required. It
  does: the workflow is on `main` and the check runs on recent PRs
  (e.g. #725). Applying protection before the workflow existed would make the
  required check permanently pending/blocked.
- `enforce_admins: true` means admins are subject to required checks; it does
  not prevent admins from changing the protection/ruleset settings (those are
  settings changes and are audited). Treat any such change as a reviewed,
  audited action.
- Branch protection and rulesets are additive; the active ruleset `main`
  (id 13115633) still only blocks deletion/force-push. The disabled
  `Rule #1` (id 13115539) has no effect. If a future ruleset is enabled, it
  must not reintroduce the stale `build` / `performance regression` names.
- The inventory in `docs/REQUIRED_GATES.md` §2 predates the 2026-12-22 change
  and therefore classifies 14 checks as required; the current contract is 15.
- Advisory green (including `mutation`, `Benchmark Evidence Check`, and
  path-filtered non-required checks) is not a proof, kill-rate, or coverage
  claim and is not a substitute for a required gate.