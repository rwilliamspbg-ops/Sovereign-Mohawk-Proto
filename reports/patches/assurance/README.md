# Assurance-Honesty Patches — Proposed/Applied by Orchestrator

Display names only. Workflow **filenames are intentionally unchanged** so
`gh workflow run <filename>` and historical links keep working. The badge image
displays the workflow `name:` field, so changing `name:` and the adjacent alt
text fixes the public label without breaking the workflow contract.

| Patch | File | Before | After |
|---|---|---|---|
| P-01 | `.github/workflows/security-audit-gate.yml` | `name: Security Audit Gate` | `name: Dependency CVE Scan` |
| P-02 | `.github/workflows/mainnet-readiness-gate.yml` | `name: Mainnet Readiness Gate` | `name: Research Readiness Gate` |
| P-03 | `.github/workflows/mainnet-readiness-gate.yml` | `name: Mainnet Readiness Invariants` | `name: Research Readiness Invariants` |
| P-04 | `.github/workflows/mainnet-chaos-gate.yml` | `name: Mainnet Chaos Gate` | `name: Research Chaos Gate` |
| P-05 | `README.md` | alt `Security Audit Gate` | alt `Dependency CVE Scan` |
| P-06 | `README.md` | alt `Mainnet Readiness Gate` | alt `Research Readiness Gate` |
| P-07 | `README.md` | alt `Mainnet Chaos Gate` | alt `Research Chaos Gate` |
| P-08 | `README.md` | `*Mainnet Readiness Gate*` | `*Research Readiness Gate*` |
| P-09 | `README.md` | `### One-Click Mainnet + PQC Contract Readiness` | `### One-Click Research Readiness + PQC Contract Check` |
| P-10 | `index.html` | `the Mainnet Readiness Gate checks` | `the Research Readiness Gate checks` |
| P-11 | `index.html` | alt `Mainnet Readiness Gate` | alt `Research Readiness Gate` |
| P-12 | `index.html` | alt `Mainnet Chaos Gate` | alt `Research Chaos Gate` |
| P-13 | `docs/README.md` | alt `Mainnet Readiness Gate` | alt `Research Readiness Gate` |
| P-14 | `docs/README.md` | `*Mainnet Readiness Gate*` | `*Research Readiness Gate*` |
| P-15 | `DASHBOARD.md` | `` `Mainnet Readiness Gate` now retries `` | `` `Research Readiness Gate` now retries `` |
| P-16 | `ROADMAP.md` | `### A0. Mainnet-Readiness CI Gates` | `### A0. Research-Readiness CI Gates` |
| P-17 | `ROADMAP.md` | `Mainnet readiness gate workflow` | `Research readiness gate workflow (filename retained)` |
| P-18 | `ROADMAP.md` | `Mainnet chaos gate workflow` | `Research chaos gate workflow (filename retained)` |

## Not patched (deliberately)

- `CHANGELOG.md`, `docs/archive/**`, `results/archive/**`: historical records.
  Add a note that historical “mainnet” labels refer to pre-freeze workflow
  display names.
- Workflow filenames and every `gh workflow run <filename>` command.
- Attestation `self_attested` / `independent_review: false` fields.
- `docs/AUDIT_ASSURANCE_STATUS.md`: it is frozen and already reflects the
  evidence. If a change is needed, version it separately.

## Cross-reference

The audit-handoff wording fixes are in the claim-surface patch set (README
P-03 and DoD P-07), not duplicated here. The DoD row that says “external
CertiK audit completed” is a factual error, not a naming issue; patch it with
the claim-surface set.