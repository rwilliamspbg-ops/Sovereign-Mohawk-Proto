# External Reviews & Audits

This file is the public log of every external review contribution, no matter
how small. Maintained per the zero-budget audit plan.

## Status

- **Seeking further external review** (as of 2026-12-29). One review has been
  completed and is logged below; it covered its stated scope only.
- Audit scope: [`docs/EXTERNAL_AUDIT_SCOPE.md`](docs/EXTERNAL_AUDIT_SCOPE.md)
- Sign-off template: [`docs/AUDIT_SIGNOFF_TEMPLATE.md`](docs/AUDIT_SIGNOFF_TEMPLATE.md)
- Report template: [`docs/AUDIT_REPORT_TEMPLATE.md`](docs/AUDIT_REPORT_TEMPLATE.md)
- Open review issues: search GitHub for label `audit-help-wanted`.

## Reviewers

| Reviewer | Scope | Date | Notes |
|---|---|---|---|
| Junhao Chen ([@yisuanwang](https://github.com/yisuanwang)), SIGS Tsinghua — independent, no conflict of interest | Claim Boundary v1 quick surface check + focused ZK circuit refinement review (`docs/EXTERNAL_AUDIT_SCOPE.md` §3 target 3; traceability rows 21–22), pinned `fc3d6189641935080684adc96c125ce3ea6087a0` | 2026-12-28 | [report](results/audits/2026-12-28-zk-refinement-and-claim-boundary.md) · [sign-off](results/audits/2026-12-28-signoff-claim-boundary-quick-check.md) · verdict **pass with findings** (for that scope only) · findings F1–F4 tracked as [#792](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/issues/792) [#793](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/issues/793) [#794](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/issues/794) [#795](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/issues/795), fixed in [#797](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/pull/797) [#798](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/pull/798) [#799](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/pull/799) [#800](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/pull/800) |

## How to add an entry

1. Complete a review (issue comment, PR, or email to maintainer) and sign it
   with [`docs/AUDIT_SIGNOFF_TEMPLATE.md`](docs/AUDIT_SIGNOFF_TEMPLATE.md) —
   an unscoped or unsigned comment is not a review.
2. Maintainer records the sign-off under `results/audits/<date>-signoff-<scope>.md`
   with the signed block quoted verbatim, and links it from
   [`docs/CLAIM_BOUNDARY_V1.md`](docs/CLAIM_BOUNDARY_V1.md).
3. Maintainer adds a row above with name/handle, scope, date, and links to both
   the report and the sign-off.
4. If the review led to a code change, reference the PR in the Notes column.
5. Never edit a reviewer's findings. Correcting one is a new comment with new
   evidence, not a rewrite of the attestation.

## Credits policy

- Every reviewer is credited here and in `CHANGELOG.md`.
- Substantive reviews (new theorem, discharged axiom, found vulnerability) earn
  co-authorship on the resulting technical note or paper.
- Letters of recommendation / LinkedIn endorsements available on request.
