# Claim-Surface Patches — Applied and Verified 2026-12-07

These patches were applied in the audit series and verified in the working tree
on 2026-12-07. Re-check the "before" string before editing; the repository uses
CRLF in these files, and the strings below are chosen to be line-local so CRLF
is preserved. The authoritative claim surface is `docs/CLAIM_BOUNDARY_V1.md`.

| Patch | File | Classification | Why |
|---|---|---|---|
| P-01 | README.md | Needs narrowing | Point readers to CB v1 as the authority; keep the existing disclaimer. |
| P-02 | README.md | Needs narrowing | "Production enforcement" can imply production hardening; CB v1 says release-candidate scope. |
| P-03 | README.md | Demote/delete | The CertiK summary records findings as PENDING; "external-audit findings" is false. |
| P-04 | SECURITY.md | Needs narrowing | Per-tier enforcement is not a global Byzantine bound. |
| P-05 | docs/ACADEMIC_PAPER.md | Needs narrowing | "Industrial Go production runtime" overstates deployment reality. |
| P-06 | docs/ACADEMIC_PAPER.md | Needs narrowing | Same phrase in the conclusion. |
| P-07 | docs/DoD_Alignment_Addendum.md | Demote/delete | Says the CertiK audit was completed; it was a handoff with findings pending. |
| P-08 | docs/DoD_Alignment_Addendum.md | Needs narrowing | "At every layer" / Zero Trust language exceeds the TPM attestation support. |
| P-09 | docs/DoD_Alignment_Addendum.md | Needs narrowing | Lists model-level Lean results as if they were cryptographic-integrity proofs. |

Also change the **Strength** cells in `docs/DoD_Alignment_Addendum.md`:

- Row 1 (Zero Trust): `Strong` → `Moderate`
- Row 5 (SCRM/SBOM): `Strong` → `Moderate`
- Row 6 (High-Assurance/Formal Methods): `Strong` → `Moderate-to-Strong`

---

## P-01 — README.md:7

Before:

```text
Start with the [one-page Formal Claim Boundary](../../../docs/FORMAL_CLAIM_BOUNDARY.md), then the [traceability matrix](../../../proofs/FORMAL_TRACEABILITY_MATRIX.md)
```

After:

```text
Start with [Claim Boundary v1](../../../docs/CLAIM_BOUNDARY_V1.md) (the authoritative claim surface), then the [formal claim boundary](../../../docs/FORMAL_CLAIM_BOUNDARY.md) and the [traceability matrix](../../../proofs/FORMAL_TRACEABILITY_MATRIX.md)
```

## P-02 — README.md:514

Before:

```text
This release closes the 2026–2027 PQC readiness program from migration scaffolding to production enforcement:
```

After:

```text
This release closes the 2026–2027 PQC readiness program from migration scaffolding to default deployment-profile enforcement (release-candidate scope; not a production-hardening guarantee):
```

## P-03 — README.md:1324

Before:

```text
* [CERTIK_AUDIT_SUMMARY.md](../../../docs/CERTIK_AUDIT_SUMMARY.md) - Redacted external-audit findings and mitigation summary
```

After:

```text
* [CERTIK_AUDIT_SUMMARY.md](../../../docs/CERTIK_AUDIT_SUMMARY.md) - CertiK audit handoff package; final external findings and remediation sign-off are pending, not a completed audit
```

## P-04 — SECURITY.md:24

Before:

```text
1. **Byzantine Guard (`internal/multikrum.go`):** Enforces $n > 2f + 2$ at every Multi-Krum aggregation tier.
```

After:

```text
1. **Byzantine Guard (`internal/multikrum.go`):** Enforces $n > 2f + 2$ at each Multi-Krum aggregation tier. This is a per-tier precondition; it does not establish global Byzantine tolerance under hierarchical composition (see the disproved-composition result in the traceability matrix).
```

## P-05 — docs/ACADEMIC_PAPER.md:50

Before:

```text
an industrial-grade federated learning architecture that pairs a scope-labelled Lean 4 formal development with a high-performance Go production runtime.
```

After:

```text
a high-performance Go runtime paired with a scope-labelled Lean 4 formal development; the runtime has been exercised in local and single-host research testbeds, not a production-hardened deployment.
```

## P-06 — docs/ACADEMIC_PAPER.md:16 and :1068

Before (both occurrences):

```text
industrial Go production runtime
```

After (both occurrences):

```text
Go runtime exercised in local and single-host research testbeds
```

Note: line 16 reads "with an industrial Go production runtime and evaluate"; line
1068 reads "with an industrial Go production runtime — and publishing". The
replacement is deliberately short so both fit grammatically. If the result reads
awkwardly, use: "with a Go runtime (local/single-host testbeds)".

## P-07 — docs/DoD_Alignment_Addendum.md:23

Before:

```text
Generates SBOMs per release; external CertiK audit completed; supply-chain CI gates enforced.
```

After:

```text
CI generates SBOMs and supply-chain scans; a CertiK audit handoff was delivered, but final external findings and remediation sign-off are pending (not a completed audit).
```

## P-08 — docs/DoD_Alignment_Addendum.md:19

Before:

```text
Enforces “never trust, always verify”, continuous authentication/authorization, and least-privilege at every layer via TPM-backed attestation and fail-closed policy enforcement.
```

After:

```text
Includes TPM-backed attestation, continuous authentication/authorization controls, and fail-closed verifier boot; TPM support is platform-specific (see SECURITY.md). This is not a Zero Trust certification or authorization.
```

## P-09 — docs/DoD_Alignment_Addendum.md:24

Before:

```text
Machine-checked Lean4 proofs for BFT (5/9 honest-majority), differential privacy, liveness, and cryptographic integrity with full traceability matrix.
```

After:

```text
Machine-checked Lean 4 results about stated models: single-tier Byzantine guard arithmetic, a hierarchical-composition counterexample, RDP algebra, liveness models, and circuit-relation models, with a full traceability matrix; not a proof of the Go binary, Groth16 soundness, or unconditional group laws.
```

---

## Verification note

Applied with the repository's existing line endings preserved. Verified 2026-12-07:

- `README.md:7` contains the `Claim Boundary v1` pointer; `:514` contains the release-candidate scope phrase; `:1324` contains the audit-handoff wording.
- `SECURITY.md:24` contains the per-tier caveat.
- `docs/ACADEMIC_PAPER.md` has 0 occurrences of `industrial Go production runtime` and the P-05 replacement at line 50.
- `docs/DoD_Alignment_Addendum.md:19,23,24` contain the P-07/P-08/P-09 text and the `Moderate` / `Moderate-to-Strong` strength cells.
- No public document contains `external CertiK audit completed` or `Redacted external-audit findings`.

Remaining gap: the patch manifests are documentation only; the claim surfaces are the deliverable. The ledger in `reports/proposal/claim_ledger.md` tracks the proposal-side review.
