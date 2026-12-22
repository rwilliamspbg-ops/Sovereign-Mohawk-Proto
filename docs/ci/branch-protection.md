# Proposed branch-protection change for #699 (NOT applied)

This document records the exact API change proposed for `main` so the owner can
review and apply it with sign-off. **Nothing here has been applied.** The repo
currently has `enforce_admins: false` and an active ruleset (`main`, id
13115633) that only blocks branch deletion/force-push.

## Why branch protection and not the ruleset

Branch protection already exists and already carries the 14 required checks.
The minimal change is to add the one aggregator check. The active ruleset is
left alone (it still blocks deletion/force-push). If the owner prefers rulesets
instead, an equivalent `required_status_checks` rule would be needed, but that
is a larger change and is not proposed here.

## Exact payload

[`branch-protection.proposed.json`](branch-protection.proposed.json) is the
exact body for:

```
PUT /repos/{owner}/{repo}/branches/main/protection
```

It:

- keeps `strict: true` and all 14 existing contexts/checks (app_id 15368,
  GitHub Actions);
- appends the single required check `required-gates` (the aggregator), for 15
  total;
- sets `enforce_admins: true` in the final payload (staged rollout below);
- leaves force-pushes/deletions/block-creations/lock/conversation-resolution/
  signatures/linear-history at their current disabled/false values.

## Staged application (recommended)

Stage 1 — make the aggregator required, still allow admin bypass:

1. Review the payload; change only `required_status_checks` if you want
   `enforce_admins` to remain false for now.
2. Back up the current protection first:
   ```sh
   gh api /repos/OWNER/REPO/branches/main/protection > /tmp/main-protection-backup.json
   ```
3. Apply. With `jq` and `gh`:
   ```sh
   jq . docs/ci/branch-protection.proposed.json \
     | gh api --method PUT /repos/OWNER/REPO/branches/main/protection --input -
   ```
4. Verify:
   ```sh
   gh api /repos/OWNER/REPO/branches/main/protection \
     --jq '{enforce_admins: .enforce_admins.enabled, checks: [.required_status_checks.checks[].context]}'
   ```
   Expect `enforce_admins: false` in stage 1 and 15 checks including
   `required-gates`.
5. Open a real PR and confirm the `required-gates` check appears and is
   required (the PR page shows it as a required check).

Stage 2 — close the admin-bypass path:

1. After the aggregator has been required and observed clean on real PRs (and
   the negative-blocking demo is recorded), apply the full payload with
   `enforce_admins: true` using the same command.
2. Re-run the verification above; expect `enforce_admins: true`.
3. Record the owner sign-off/date in the PR or issue. GitHub's audit log
   records protection/ruleset changes; keep that audit trail with the decision.

## Rollback

Restore the backup from step 2:

```sh
gh api --method PUT /repos/OWNER/REPO/branches/main/protection \
  --input /tmp/main-protection-backup.json
```

If the backup was not saved, re-GET the current protection before any change;
do not apply a payload reconstructed from memory. The proposed JSON is a
target state, not a backup.

## Notes / cautions

- `required-gates` must exist as a check name before it can be required. The
  aggregator runs on `pull_request` to `main`; once merged, it appears on PRs.
  Applying the protection change before the workflow is merged would make the
  required check permanently pending/blocked for PRs. Order: merge workflow
  first (or apply protection only after the workflow is on `main`).
- `enforce_admins: true` means admins are subject to required checks; it does
  not prevent admins from changing the protection/ruleset settings (those are
  settings changes and are audited). Treat any such change as a reviewed,
  audited action.
- App id 15368 is GitHub Actions. If the check ever runs from a different app,
  update the `checks` entry (or the check will not match).
- The active ruleset `main` (id 13115633) is not modified by this proposal.