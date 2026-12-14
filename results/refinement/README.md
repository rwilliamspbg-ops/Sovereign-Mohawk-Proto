# Refinement evidence packages (Go ↔ Lean), review cycle 2026-12-04

Re-executable, pinned Go↔Lean correspondence packages for
[Sovereign Mohawk Proto](../../README.md). Each package isolates one
high-value bridge, pins the exact inputs and expected outputs, and ships a
single runner that rebuilds, re-runs, and diffs against those pins.

This directory is **evidence**, not a claim surface. It does not upgrade any
row of `docs/AUDIT_ASSURANCE_STATUS.md`: Go↔Lean correspondence is
**Partial / empirical** there, and these packages keep it at that level
(Lean cannot invoke Go; every package says so in its own limits).

## Packages

| # | Package | Matrix row | Lean module | Go symbol(s) | Runner |
|---|---|---|---|---|---|
| 1 | [`multikrum/`](multikrum/) | 12 | `Refinement/MultiKrum.lean` | `internal.MultiKrumSelect(Aggregate)` | `bash results/refinement/multikrum/run.sh` |
| 2 | [`rdp-accountant/`](rdp-accountant/) | 13 | `Refinement/RDPAccountant.lean`, `Refinement/RDPLogBound.lean` | `internal.RDPAccountant.RecordStepRat/RecordShardStepRat/CheckBudget` | `bash results/refinement/rdp-accountant/run.sh` |
| 3 | [`seeded-zk-weight/`](seeded-zk-weight/) | 49 (cf. 21–22) | `LeanFormalization/SeededWeightUpdate.lean` | `internal.SeededSecretCommit/NoiseSeed/NoiseComponent`, `DeriveWeightNoiseFromSeed` | `bash results/refinement/seeded-zk-weight/run.sh` |
| 4 | [`pqc-oracle-trace/`](pqc-oracle-trace/) | 8–9 (Workstream 4b) | `LeanFormalization/PQCOracleMigration.lean` | `token.Ledger.MigrateWithDualSignatureCryptographic`, `MigrationSigningDigest` | `bash results/refinement/pqc-oracle-trace/run.sh` |
| 5 | [`dp-mechanism/`](dp-mechanism/) | 50 | `LeanFormalization/GaussianMechanism.lean` | `dpmechanism.Gaussian.RDP`, `dpmechanism.Gaussian.NoiseMultiplier` | `bash results/refinement/dp-mechanism/run.sh` |

Each package contains: `cmd/main.go` (Go entrypoint), `Lean/Bridge.lean`
(theorem references + kernel-checked pins + `#print axioms`),
`expected/go_output.json`, `expected/lean_output.txt`, `run.sh`, and a
`README.md` with the pinned values, the exact verification transcript, and
the limits (encoding window, non-NaN, model assumptions, what is not proved).

Run all five:

```
for p in multikrum rdp-accountant seeded-zk-weight pqc-oracle-trace dp-mechanism; do
  bash results/refinement/$p/run.sh || exit 1
done
```

Any diff against `expected/` exits non-zero.

## What was actually verified in this session

Exact commands and results (full transcripts in each package's `expected/`):

1. `go build ./internal/ ./test/` — clean.
2. `go test ./internal -run 'TestMultiKrumLeanCorrespondence|TestMultiKrumLeanCorrespondence_GeneralM|TestMultiKrumSelect_Differential|TestMultiKrumSelect_DifferentialTieHeavy' -count=1` — **PASS** (pinned vectors + 2000-case differential).
3. `go test ./test -run 'TestRDPAccountantLeanCorrespondence' -count=1` — **PASS** (4 exact-rational vectors).
4. `go test ./internal -run 'TestSeededDerivationGoldenVectors|TestSeededLegacyDerivationVectors|TestSeededCircuitMatchesHostDerivation|TestSeededCircuitRejectsTamperedDerivation' -count=1` — **PASS** (golden MiMC digests + circuit constraint satisfaction + tamper rejections).
5. `go test ./test -run 'TestMigrationSigningDigestFieldSensitivity|TestUtilityCoinDualSignatureMigrationCryptographic' -count=1` — **PASS** (digest field sensitivity + real ECDSA/Ed25519 dual-signature accept/reject).
6. `cd proofs && lake build Refinement.MultiKrum Refinement.RDPAccountant LeanFormalization.SeededWeightUpdate LeanFormalization.PQCOracleMigration` — **Build completed successfully (8328 jobs)**; this rebuilds the import closure of the PQC module, including Theorem7/8, `UFCMAGame`, `UFCMAMigrationSecurity`, `Common`.
7. `lake env lean` on each `Lean/Bridge.lean` — **0 errors**; every printed axiom dependency is `[propext, Classical.choice, Quot.sound]` (or "does not depend on any axioms" for `seededDomainTags_pairwiseDistinct`). No `sorryAx`, no `Lean.ofReduceBool`.
8. All four `run.sh` scripts — **PASS**, with `go_output.json` and `lean_output.txt` diffs clean.

Pinned hashes (sha256 of the expected files):

| package | go_output.json | lean_output.txt |
|---|---|---|
| multikrum | `103404bc1bd7becb0e2076f91038fab405085e0fff9a8e666750c1b8adc4e5b8` | `45dfe1551fc0cc05c6b379774661a010eeb0c05b93ae12ffe6e4f1f5f2a4c516` |
| rdp-accountant | `3fa758a7e630852386d85420967ded706ce4cb3648802bf8c39020345a08f558` | `c891043af9026e27101d3e1022de9de937f213ce9d8378a57cc893cdfad6d3f8` |
| seeded-zk-weight | `707ba865a6ec08e46c6c8b29ee1bed6d82210c9445b75244b71aea5619241a3c` | `57faff5c28cc65872a7de255082c7ac2fd4dd384044b61899fe6b0f6a9e2685b` |
| pqc-oracle-trace | `9dcc7b0290b17f7d2ab03ad163cedbc83c933f1357efe9e1c8710f224fde521a` | `7cb0a41c7c78357f13a28b53ab0710102fa8d4ce7c0d190d28a1f3bed448b245` |
| dp-mechanism | `7689a0dcec0054352aa448012cd2625aeae5b5e0aa07f4e4d20180399c9b6798` | `16d4a0d0a5a7e24eecf5927fda1870265ac487521b3b5c32acc8b81e3b5a631a` |

Toolchain: Go `go1.27.4 windows/amd64`; Lean `4.30.0-rc2` (Lake 5.0.0),
Mathlib `v4.30.0-rc2` already built in `proofs/.lake` (7933 Mathlib oleans).

## What these packages do NOT do

* **No machine-checked cross-language equality.** Every package is an
  exercised correspondence: the Lean side is a theorem about a *model*, the
  Go side is a program, and the link is pinned inputs/outputs. The
  Multi-Krum Float half and the RDP `Real.log` conversion are explicitly
  outside the kernel-proved part.
* **No new claim strength.** The assurance table's "Go↔Lean correspondence:
  Partial / empirical" row is unchanged; these packages supply regenerable
  artifacts for that row, not an upgrade. See
  `reports/refinement_coverage.md` for the row-by-row mapping and gaps.
* **Attestation is not covered.** There is no `Refinement/Attestation` module
  and no formalized attestation-path theorem; attestation integrity remains
  **Partial / self-attested** (`independent_review: false`). It is recorded
  as a gap, not papered over.
* **Not re-executed here:** a cold Lean build from an empty `.lake` (the
  repo ships built oleans; a cold build is minutes-to-tens-of-minutes and
  was not needed to verify these pins), any multi-host or real-network
  behavior, and any of the 50 matrix rows without a dedicated package (row 21 is covered only by the seeded package as context).

## Layout

```
results/refinement/
├── README.md                     ← this file
├── multikrum/                    package 1
├── rdp-accountant/               package 2
├── seeded-zk-weight/             package 3
├── pqc-oracle-trace/             package 4
├── dp-mechanism/                 package 5
└── expected/                     (per-package pins live inside each package)
reports/refinement_coverage.md    matrix rows → packages → gaps
```

## Change control

These documents are new evidence artifacts. They do not edit
`docs/CLAIM_BOUNDARY_V1.md`, `docs/AUDIT_ASSURANCE_STATUS.md`, or the
traceability matrix; those are frozen for this cycle. If a package finds a
claim that the control documents overstate, the correct move is a
proposal to narrow/demote, not a stronger claim here. No git
add/commit/push was performed.