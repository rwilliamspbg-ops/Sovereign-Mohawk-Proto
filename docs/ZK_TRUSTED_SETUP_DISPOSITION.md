# Trusted Setup Disposition Record

**Status:** draft v1.0 — captured for the stakeholder decision recorded in `docs/ZK_WEIGHT_UPDATE_CIRCUIT_SPEC_REPORT.md` blocker 2. The recommendation below is the project's default; the decision to switch is pending stakeholder sign-off.

**Circuit:** `WeightUpdateCircuitSeeded` (gnark / Groth16 / BN254).

---

## 1. What the current setup is

The production prover uses `mpcSetupBN254()` in `internal/zkweight_seeded_circuit.go` with **3 in-process contributors** and a **public beacon** string. The result is a Groth16 proving key + verifying key whose derivation happens inside one OS process. `WeightSeededVerifierStatus()` reports this provenance, and the production code path marks the seeded path **development-only** in the sense that the key material is never distributed or destroyed across independent machines.

This is an **in-process MPC simulation**, not a distributed trusted setup ceremony. It is a development key.

---

## 2. Options for production

| # | Option | Description | Toxic waste | Security posture |
|---|---|---|---|---|
| 1 | **Real multi-party ceremony** | Independent contributors on separate machines compute distributed key shares; each share is destroyed on the spot (e.g., a multi-party MPC over pairs/groups); the verifier key is hard-coded from a ceremony that ran once and was publicly attested. | **Destroyed** at ceremony end. | Production-grade; matches "independent-party setup ceremony" requirement. |
| 2 | **Transparent/universal setup** | Switch to a transparent setup backend (e.g., a structured-reference-string backend with a public, auditable setup such as Powers-of-Tau or a Groth16 universality scheme) so no single trusted party ever holds the full key. | None — no toxic waste. | Production-grade; requires implementing/porting a transparent backend for BN254 Groth16. |
| 3 | **Downgrade + label** | Keep `mpcSetupBN254` for now, but label the verifying key and every deriving artifact as `development-only` in code and docs; publish an explicit upgrade path and a deadline; no production deployment may use these keys. | **Not applicable** (development). | Not a security upgrade; explicitly non-production. Must be labeled honestly everywhere. |

Recommended: **Option 1** is the only route to a security claim the project can stand behind. **Option 2** is the cleanest long-term if the team can implement a transparent backend; it removes toxic waste entirely.

---

## 3. Decision record (pending)

- [ ] Stakeholder selects Option 1 / 2 / 3.
- [ ] If Option 1: define the multi-party ceremony (participant count, machines, contribution schedule, share-destruction attestation, verification-key pinning, and public evidence bundle).
- [ ] If Option 2: identify/implement the transparent backend, update `mpcSetupBN254` or add a new setup entry point, and wire it into the full test path.
- [ ] If Option 3: set a stated deadline, label the key `development-only` everywhere, and add a CI gate that fails if the `development-only` label is absent from any production-facing artifact.

Until a decision is made, **all** public references to the seeded setup (docs, badges, CI reports, audit scope) must say "development key — not a production ceremony".

---

## 4. What changes in the codebase

- `internal/zkweight_seeded_circuit.go::WeightSeededVerifierStatus()` — currently reflects in-process simulation; keep as the authoritative provenance, and wire the chosen option's status so the code and the truth value agree.
- `internal/zkprover/gnark.go` / `internal/zkprover/produce.go` — consumers must route to the production status once switched; fail closed otherwise.
- `.github/workflows/zk-seeded-circuit-gate.yml` — once a real ceremony exists, the setup-time gate should assert the provenance status is the production one.

---

## 5. Residual risks

- A real ceremony adds operator burden and a release candidate that must be regenerated for each circuit/arity change; the proof of concept must include regeneration + re-test evidence.
- A transparent setup may stress-test the current R1CS compile/prove path; the budget gate (`results/zk/*.json`) must be re-measured after any setup change and remain green.
- The GNARK Groth16 BN254 example configuration used here is per the gnark-crypto defaults; the production ceremony must be anchored to a specific, pinned gnark-crypto version.
