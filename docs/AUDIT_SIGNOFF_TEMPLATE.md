# Audit sign-off — template

Standard sign-off for **any** outside review of Sovereign-Mohawk-Proto (quick
claim-boundary check, ZK circuit audit, formal-methods review, pentest). Copy the
block below into a comment on the relevant audit issue **and** hand it to the
maintainer as a file under `results/audits/`, so the attestation is version-
controlled rather than only an issue comment. Unsigned or unscoped praise does
not count as external review.

This is the **attestation**. The companion
[`AUDIT_REPORT_TEMPLATE.md`](AUDIT_REPORT_TEMPLATE.md) is the **report**: long
findings, evidence, and per-finding severity. A review usually produces both — a
report for the detail and a sign-off for the scoped claim. Write `none` / `not
checked` rather than leaving a field blank.

## Template — copy, fill, sign

```text
Audit sign-off
Reviewer: [name/handle]
Affiliation / independence: [org or independent; any conflict of interest]
Date (UTC): [YYYY-MM-DD]
Scope: [exactly what was reviewed — files, circuits, claims, systems]
Out of scope: [what was NOT reviewed]
Commit(s) reviewed: [full SHA(s), repo(s)]
Artifacts/hashes: [VK, binaries, logs, reports checked]
CI state at reviewed SHA: [green/red, gate names, waivers]
Commands/tests run: [exact commands]
Results: [pass/fail counts, key outputs]
Findings by severity: Critical [n] / High [n] / Medium [n] / Low [n] / Info [n]
  - [finding: file/line, evidence, impact, suggested fix]
Claims confirmed: [list, each tied to evidence]
Claims NOT confirmed / limits: [e.g. AG-01 guard defaults OFF, AG-05 orchestrator output binding open, DP approximate, no production/external-soundness claim beyond this scope]
Verdict: [pass / pass with findings / fail — for this scope only]
Signature: [typed name = attestation | GPG key ID + signed statement | SSH signature]
```

## How to sign

1. Fill every field; write `none` / `not checked` rather than leaving blanks.
2. Pin full commit SHAs — findings do not transfer to later commits
   automatically.
3. For cryptographic signing, sign the filled template text (GPG
   `--clearsign` or SSH `ssh-keygen -Y sign`) and paste the signed block plus
   the public key/fingerprint. A typed name is acceptable for the 5-10 minute
   quick check **if labelled as an attestation**, and say which you used.
4. Post it as a comment on the audit issue. For the quick check, the issue is
   [#786](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/issues/786);
   the review request process is
   [`EXTERNAL_AUDIT_SCOPE.md`](EXTERNAL_AUDIT_SCOPE.md).

## What the maintainer does with it

Per this template's own rule — *the maintainer links it from the claim boundary
without editing findings* — a sign-off is not finished when the comment is
posted:

1. record it under `results/audits/<date>-signoff-<scope>.md`, with the signed
   block quoted verbatim and any remediation status **outside** the quote;
2. add a row to [`AUDITS.md`](../AUDITS.md) (reviewer, scope, date, links) —
   that file is the public log of every external review, and an unlogged review
   is the failure mode this step exists to prevent;
3. link the record from [`CLAIM_BOUNDARY_V1.md`](CLAIM_BOUNDARY_V1.md), which is
   the authoritative statement of what may be claimed;
4. leave the reviewer's findings unedited. Correcting a finding is a *new*
   comment with new evidence, not a rewrite of the attestation.

The 2026-12-28 quick check is recorded at
[`results/audits/2026-12-28-signoff-claim-boundary-quick-check.md`](../results/audits/2026-12-28-signoff-claim-boundary-quick-check.md)
as the worked example.

## Claim hygiene

A sign-off covers only its stated scope and SHA. It must not be quoted as
general production readiness, Byzantine-proof, exact DP, or external soundness
beyond that scope. AG-01 defaults OFF and AG-05 remains open until separately
closed and re-reviewed. A remediation performed **after** the reviewed SHA does
not inherit the sign-off; it needs its own review, and the maintainer cannot be
the independent reviewer of their own repository.
