# Claim Boundary v1.3 — Proposed Correction (seeded circuit status)

**Status:** Proposed 2026-12-07. v1.2 is frozen and unchanged. This is a change proposal, not an edit.

**Authority:** `proofs/FORMAL_TRACEABILITY_MATRIX.md` row 49 (live matrix @ `5654dbc22`, blob `bb6ca598`): “Production private-seed `WeightUpdateCircuitSeeded`”, Status `production_path_tested`; Notes: “The production prover uses a separate seeded circuit and versioned envelope while legacy `WeightUpdateCircuit` APIs remain separate.” Limits on the same row: `circuit_relation_modeled`, surrogate hash, Groth16/q-SDH soundness NOT formalized, no DP guarantee, setup is an in-process development simulation, not a production ceremony.

## Why v1.3 is needed

v1.2 row 47 says “optional seeded … the seeded mode is optional, not the default.” That conflicts with the authoritative matrix, which names the seeded circuit the production private-seed path and records `production_path_tested`. The code and the paper’s row 26 support the matrix; v1.2 is the stale surface. v1.3 corrects the parenthetical and the changelog; it does not strengthen any claim.

## Change 1 — row 47 (ZK cost artifacts)

**Before**

> ZK cost artifacts: legacy compatibility `WeightUpdateCircuit` 1.703 ms verify / 55.5 ms prove (11,165 constraints; 2026-12-01); optional seeded `WeightUpdateCircuitSeeded` 0.902 ms verify / 80.19 ms prove / ~131.7 s development setup (18,341 constraints; 2026-12-03, PR #496) | Point-in-time measurements on the stated circuit and machine; the seeded mode is optional, not the default, and its setup is an in-process development ceremony. | Production verifier latency, hardware-independent cost, a real trusted setup, or knowledge soundness. No 10 ms verifier is claimed.

**After**

> ZK cost artifacts: legacy compatibility `WeightUpdateCircuit` 1.703 ms verify / 55.5 ms prove (11,165 constraints; 2026-12-01); seeded `WeightUpdateCircuitSeeded` 0.902 ms verify / 80.19 ms prove / ~131.7 s development setup (18,341 constraints; 2026-12-03, PR #496), the production private-seed path with `production_path_tested` status | Point-in-time measurements on the stated circuit and machine; the seeded relation is `circuit_relation_modeled` over a surrogate hash, Groth16/q-SDH soundness is not formalized, there is no DP guarantee, and the setup is an in-process development ceremony, not a production ceremony. | Production verifier latency, hardware-independent cost, a real trusted setup, or knowledge soundness. No 10 ms verifier is claimed.

## Change 2 — header/changelog

**Before**

> v1.2 adds the optional seeded `WeightUpdateCircuitSeeded` from PR #496: 18,341 constraints; 0.902 ms verify / 80.19 ms prove / ~131.7 s development setup (`results/zk/weight-proof-seeded-latest.json`).

**After**

> v1.3 corrects the v1.2 parenthetical: the seeded circuit is the production private-seed path (`production_path_tested`), not an optional default; its relation is `circuit_relation_modeled` over a surrogate hash, Groth16/q-SDH soundness is not formalized, there is no DP guarantee, and setup is an in-process development ceremony, not a production ceremony.

## Consistency pass after applying v1.3

- `docs/ACADEMIC_PAPER.md` row 26 — corrected 2026-12-07 (production path, surrogate hash, domain-separated derivation).
- `docs/WHITE_PAPER.md` — corrected 2026-12-07.
- `EVIDENCE_INDEX.md` — corrected 2026-12-07.
- `README.md:7` — ensure the 1.703/55.5 figure is labeled legacy compatibility; no change if already qualified.
- `docs/AUDIT_ASSURANCE_STATUS.md` — performance row should say “seeded production path, surrogate relation” rather than “optional”.
- `docs/FORMAL_CLAIM_BOUNDARY.md` — regenerate from the matrix; it is derived, not edited.

## Acceptance

- v1.2 remains frozen and unchanged.
- v1.3 is applied only with owner sign-off and a version bump.
- No claim is strengthened; the matrix’s limits remain explicit.
- Consistency pass passes: no “optional, not the default” remains in a live surface.