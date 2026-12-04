# Assurance-Honesty Pass

> **Status:** applied 2026-12-04 for display-name and handoff wording; see
> `reports/patches/assurance/README.md`. This compares public assurance
> language with `docs/AUDIT_ASSURANCE_STATUS.md` and the evidence in the
> repository. It is a demotion/naming pass, not a new assurance claim. The
> frozen table remains authoritative; this report records the labels that
> needed to move with it.

## 1. Bottom line

The evidence supports: a research prototype; machine-checked Lean results about
stated models; empirical Go↔Lean correspondence; a 500-node TPM-gated scale
test; a 500-pod **single-host** Kind cluster; 1,500-node CI swarm profiles; a
10k synthetic smoke; and self-attested go-live attestations.

The evidence does **not** support: an external audit; GA/mainnet/production
readiness; multi-host or WAN operation; a 10k deployment; or any implication
that a CI badge is an assurance.

The main label problem is not the prose — the README, SECURITY.md, and the
paper are unusually careful — it is the **display names of three workflows**:
“Security Audit Gate”, “Mainnet Readiness Gate”, and “Mainnet Chaos Gate”.
The scope notes explain the limits, but a badge or a search result displays the
name alone. The minimal fix is to change the workflow display names and the
adjacent alt text/links, **not** the workflow filenames, so `gh workflow run`
and historical references keep working.

## 2. Inventory

| ID | Location | Current wording | Implication | Evidence | Action |
|---|---|---|---|---|---|
| A-01 | README.md:14, index.html:165; `security-audit-gate.yml` | “Security Audit Gate” | Sounds like an external security audit | `govulncheck ./...` is a dependency CVE scan; `AUDITS.md` has no reviewers; CERTIK is a handoff | Rename display name to “Dependency CVE Scan”; update alt text/link text. |
| A-02 | README.md:21, index.html:172; `mainnet-readiness-gate.yml` | “Mainnet Readiness Gate” | Suggests mainnet readiness | CI Docker-stack invariant check (target health, proof/hybrid counts); latest gate runs in `advisory` host-preflight mode with warnings | Rename display name to “Research Readiness Gate”; keep filename. |
| A-03 | README.md:22, index.html:173; `mainnet-chaos-gate.yml` | “Mainnet Chaos Gate” | Suggests mainnet chaos readiness | CI chaos/invariant check; no production or multi-host run | Rename display name to “Research Chaos Gate”; keep filename. |
| A-04 | README.md:36, index.html:158, docs/README.md:17 | Badge scope notes | Honest, but buried after the badges | CI jobs only; attestations self-attested | Keep; maybe move the note above the badges for visibility. |
| A-05 | README.md:973-978 | “One-Click **Mainnet** + PQC Contract Readiness” | Mainnet implication | Local/CI readiness script; no mainnet deployment | Rename heading to “One-Click Research Readiness + PQC Contract Check”. |
| A-06 | README.md:1294-1306 | “v1.0.0 GA Closure”; “Go-Live Artifacts Complete” | Could imply GA | Text explicitly says the GA tag cut is next; no GA tag | Keep; the text is correct. Consider “GA closure preparation” to reduce ambiguity. |
| A-07 | README.md:1324 | “CERTIK_AUDIT_SUMMARY.md - Redacted external-audit findings” | Implies an audit with findings | The summary says final findings and remediation sign-off are PENDING; it is a handoff | Change to “audit handoff package; final findings pending”. |
| A-08 | docs/DoD_Alignment_Addendum.md:23 | “external CertiK audit completed” | Flatly wrong | Same handoff; `ROADMAP.md:174` records the audit as pending | Replace and downgrade row strength. |
| A-09 | docs/PUBLIC_ARTIFACTS.md:10-13 | “Security audit handoff pack” | Correct | Handoff artifacts | Keep. |
| A-10 | index.html:126, 305 | “Go-Live Attestations: 9/9 Self-Attested (not independently audited)” | Honest | Attestation JSONs | Keep. |
| A-11 | README.md:514 | “production enforcement” for PQC | Could imply production hardening | Default deployment-profile enforcement; release-candidate scope | Narrow to “default deployment-profile enforcement (release-candidate scope; not a production-hardening guarantee)”. |
| A-12 | README.md:421-426 | Comparative table: 10M parameter, disproven composition, model-level estimates | Mostly honest | Matrix; scale section | Keep. |
| A-13 | README.md:1069, 1155 | “500-1500 node profiles”, “swarm matrix” | Could imply a deployment | CI swarm/runtime profiles | Keep; ensure “profile” is not dropped downstream. |
| A-14 | docs/LAN_MULTIHOST_READINESS_2026-11-28.md | Two-host reachability only; no stack launched | Honest | Explicit blockers | Keep. |
| A-15 | results/go-live/attestations/* | `self_attested`, `independent_review: false` | Honest | Attestation schema | Keep; any public copy must retain both fields. |
| A-16 | ROADMAP.md:40-41 | “Mainnet readiness gate workflow … active” | Historical/current workflow name | The workflow exists; “mainnet” is a label | Update wording to “research readiness gate workflow (file retained)” or leave historical. |

**Historical archives and CHANGELOG:** `docs/archive/**`, `CHANGELOG.md`, and
`results/archive/**` record what was true at the time. Do not rewrite them
silently. Add a note in the README or archive index that historical “mainnet”
labels refer to pre-freeze workflow names and are not current readiness claims.

## 3. Proposed renames (display names only)

| Workflow file | Current `name:` | Proposed `name:` | Why not rename the file |
|---|---|---|---|
| `.github/workflows/security-audit-gate.yml` | Security Audit Gate | Dependency CVE Scan | Keeps `gh workflow run security-audit-gate.yml` and external links valid; the display label no longer implies an audit. |
| `.github/workflows/mainnet-readiness-gate.yml` | Mainnet Readiness Gate | Research Readiness Gate | Same. |
| `.github/workflows/mainnet-chaos-gate.yml` | Mainnet Chaos Gate | Research Chaos Gate | Same. |

Also update the README badge alt text/link text, index.html alt text, and
`docs/README.md` so the visible label matches the workflow `name:`. Keep the
filenames and the `gh workflow run` commands; update only prose that calls the
workload “mainnet” in current (non-archive) docs.

## 4. Assurance Status replacement content

The frozen table in `docs/AUDIT_ASSURANCE_STATUS.md` already reflects the
evidence. The only rows this pass would sharpen are:

- **Independent external security audit:** None — add “CertiK handoff; final
  findings PENDING” (already present).
- **Largest reproducible scale:** Partial — add “500-pod single-host Kind;
  1,500-node CI swarm; 10k synthetic” (already present).
- **Multi-host/WAN:** None — add “2-host LAN reachability only; no stack” (already present).
- **Supply-chain/release provenance:** Partial — add “no reviewed signed GA
  release; unsigned tag; SLSA file is a template” (partially present; the
  release-policy proposal fills the detail).

No row should be upgraded. If anything conflicts with the frozen table, the
frozen table wins and this report is wrong.

## 5. Patches

See `reports/patches/assurance/README.md` for exact before/after text.

Priority: A-02/A-03 (workflow display names + README/index labels), A-01
(dependency scan label), A-05 (heading), A-07/A-08 (audit handoff wording),
A-11 (production enforcement), A-16 (ROADMAP wording).

Do **not** change: archive/CHANGELOG historical names; the workflow filenames;
the attestation `self_attested` fields; or the Assurance Status table without
the coordinated consistency pass.