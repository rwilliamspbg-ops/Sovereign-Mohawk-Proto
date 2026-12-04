# Audit-Readiness Plan

> Objective: make the repository's public claims, scope, and evidence legible to
> an external reviewer without overstating what has been done. This is a
> documentation and evidence-plan cycle. It does not create an audit, a
> deployment, or a formal result that does not already exist.

## Control plane (main agent)

1. Freeze **Claim Boundary v1** — `docs/CLAIM_BOUNDARY_V1.md`.
2. Freeze **Assurance Status** — `docs/AUDIT_ASSURANCE_STATUS.md`.
3. Integrate subagent outputs into coherent PRs; resolve conflicts.
4. Final consistency pass: README, SECURITY.md, website, academic paper, badges,
   and release notes must not outrun the control documents.
5. Produce the **Audit Readiness Report**: what tightened, what remains open,
   recommended scope for the next external review, residual risks.

## Priority order

| Priority | Work | Why now |
|---|---|---|
| P0 | Freeze claim boundary + assurance status | Every other output must point to one authority; prevents new claims from drifting. |
| P1 | Scope and security-critical paths (`SCOPE.md`, `reports/security_critical_paths.md`) | Bounds audit blast radius and makes fail-closed expectations explicit. |
| P1 | Claim-surface inventory and demotions (`reports/claim_surface_inventory.md` + patches) | Removes or narrows language stronger than the boundary. |
| P2 | Assurance honesty pass (renames, demotions, Assurance Status draft) | Aligns labels with evidence; prevents "mainnet"/"audited" implication. |
| P2 | Refinement evidence packages (3–5 bridges) + coverage matrix | Makes the Go↔Lean story re-executable rather than narrative. |
| P3 | Threat model + control-to-evidence map | Single security entry point for a reviewer. |
| P3 | Evidence index + reproducibility audit | Every major number resolves to an artifact; catches broken citations. |
| P3 | Release/process hardening (verify-a-release, CODEOWNERS, release policy) | Lowers single-maintainer and supply-chain risk visible to auditors. |
| P4 | Integrate, consistency pass, final report, PR | Close the loop; no claim ships without a pointer. |

## Parallel workstreams

- **A — Claim surface collapse:** inventory, demotions, superseded/vacuous
  statements (e.g. remaining `pqcUnforgeable` consumers). No edits to the
  control documents; proposals only.
- **B — Refinement evidence:** 3–5 high-value bridges, uniform layout under
  `results/refinement/`, coverage matrix.
- **C — Scope & surface area:** `SCOPE.md` draft + security-critical paths and
  fail-closed status.
- **D — Assurance honesty pass:** audit labels/renames; draft Assurance Status
  content; no edits to the frozen table.
- **E — Threat model & control mapping:** `docs/security/THREAT_MODEL.md` plus
  control-to-evidence table.
- **F — Evidence index:** `EVIDENCE_INDEX.md`, regeneration commands, gaps.
- **G — Release & process hardening:** `docs/VERIFY_RELEASE.md`, CODEOWNERS and
  release-policy proposals.

## Dependencies

- A and D can run against the frozen boundary; their inventories inform each
  other but do not block.
- C's in-scope list informs B's bridge prioritization (highest-value bridges
  inside the security/formal surface).
- E's trust boundaries inform C's fail-closed list and A's non-claims.
- F consumes the artifacts produced by A–G; it may start with the existing
  `results/` tree and update after integration.

## Definition of done

- A reviewer can read the claim boundary, the assurance table, and the scope
  document and know exactly what is proved, what is tested, and what is not
  claimed.
- Every major number in the public docs resolves to a path or command.
- No public label implies an independent audit, multi-host production scale, or
  GA without an evidence link.
- All proposals are either merged as narrow patches or explicitly reported as
  open with an owner and a reason.
- The final report distinguishes verified from unverified and does not present
  CI greenness as assurance.