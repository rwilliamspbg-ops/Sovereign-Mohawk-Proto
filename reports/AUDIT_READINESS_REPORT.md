# Audit Readiness Report — Sovereign Mohawk Proto

> **Status:** 2026-12-04. This is the maintainer-facing summary of the
> audit-readiness cycle on `audit/readiness-v1`. It distinguishes what was
> tightened, what is still open, and what must not be claimed. It is not an
> audit report and does not assert that an external review occurred.

## 1. Executive summary

The repository is in a defensible **documentation and evidence-index** state,
not an audit-ready state. The public claim surface has been collapsed onto a
frozen claim boundary, the assurance labels have been aligned with the evidence,
and the largest misleading labels (workflow display names, “production
enforcement”, “external-audit findings”, the DoD addendum’s “CertiK audit
completed”) have been narrowed or corrected.

What is still missing is the thing an external reviewer actually needs:
independent review, artifact-binding release provenance, multi-host evidence,
and a complete set of re-executable Go↔Lean refinement packages. The repo has
strong Lean artifacts and honest caveats, but no completed audit, no GA, no
multi-host/WAN evidence, and no reviewed signed release.

**Bottom line:** use this repository for research and controlled experiments.
Do not present it as audited, production-hardened, mainnet-ready, or
multi-host production.

## 2. What was tightened

### 2.1 Control plane

- `docs/CLAIM_BOUNDARY_V1.md` — authoritative claim surface; v1.1 correction
  for the ZK cost artifact (11,165 constraints; 1.703 ms verify / 55.5 ms
  prove). It separates proved-about-models, empirical, and explicit
  non-claims.
- `docs/AUDIT_ASSURANCE_STATUS.md` — frozen assurance table: no external
  audit, no independent formal review, Lean formal verification is
  model-conditional, Go↔Lean correspondence is empirical, largest scale is
  500-pod single-host, no multi-host/WAN, release provenance is partial.
- `docs/AUDIT_READINESS_PLAN.md` — priority order, ownership, and definition
  of done.

### 2.2 Claim surface

- `reports/claim_surface_inventory.md` — 30-item triage of README, SECURITY,
  the paper, the DoD addendum, index.html, and attestation language.
- Nine proposed/Applied fixes, including:
  - README now points to CB v1 as the authority.
  - README’s “production enforcement” narrowed to default deployment-profile
    enforcement (release-candidate scope).
  - README’s “Redacted external-audit findings” corrected to “audit handoff
    package; final findings pending”.
  - `docs/DoD_Alignment_Addendum.md` row 5 no longer says the CertiK audit was
    completed; rows 1/5/6 were narrowed and their strengths downgraded.
  - The academic paper’s “industrial Go production runtime” language was
    replaced with local/single-host testbed wording.

### 2.3 Assurance and naming

- `reports/assurance_honesty_pass.md` and the applied display-name changes:
  “Security Audit Gate” → “Dependency CVE Scan”, “Mainnet Readiness Gate” →
  “Research Readiness Gate”, “Mainnet Chaos Gate” → “Research Chaos Gate”.
  Workflow **filenames were retained** so `gh workflow run` and links still
  work.
- README, index.html, docs/README, DASHBOARD, and ROADMAP now carry the
  Research/Dependency labels; archive/CHANGELOG historical names were left
  intact and are not current claims.

### 2.4 Scope, threat model, and security-critical paths

- `SCOPE.md` — in-scope vs experimental/supporting, explicit out-of-scope,
  fail-closed requirements for verifier boot, attestation, PQC epoch, and VK
  presence, plus cross-dependencies.
- `reports/security_critical_paths.md` — 12 paths with code refs, fail-closed
  status (enforced / enforced-in-production-mode / config-gated / partial /
  stubbed), evidence, and residual gaps.
- `docs/security/THREAT_MODEL.md` — STRIDE-style model, assets, adversaries,
  trust boundaries, out-of-scope, control-to-evidence table, residual risks,
  and explicit non-claims. It corrects the Multi-Krum code reference and adds
  the residual-risk/non-claim section.

### 2.5 Evidence and release verification

- `EVIDENCE_INDEX.md` — 32-entry evidence map with a canonical scale ladder
  (500-pod single-host Kind > 500-node TPM-gated FL test > 1,500-node CI swarm
  > 10k synthetic smoke > 1k simulator > 10M simulation), regeneration
  commands, and “what it does not prove”.
- `reports/evidence_gaps.md` — 9 broken/mismatched, 9 non-regenerable, 5
  unverifiable, 2 pending citations. G1 (superseded 9,569/0.675/38 ZK figures
  attached to the current artifact) is **resolved** by updating the control
  docs to the 11,165-constraint capture. G2 (30.63 µs Multi-Krum has no
  committed measurement) and G3 (TPM per-platform evidence logs are cited but
  absent) remain open.
- `docs/VERIFY_RELEASE.md` — an honest third-party verification procedure for
  `v2.2.0-rc1`, including the unsigned tag, missing checksum certificate,
  hand-written SLSA template, no artifact-binding provenance, no complete
  manifest, and no binary/wheel SBOM.
- `docs/release_policy_proposal.md` — phased release policy (manifest, gates,
  tight signing identity, artifact-binding provenance, SBOM coverage, signed
  tags, advisory response, key management), separating existing posture from
  proposals.
- `CODEOWNERS` — proposed ownership for Lean claims, crypto, aggregation,
  attestation, and release workflows. It is a proposal, not an active control;
  the existing narrower `.github/CODEOWNERS` must be merged and branch
  protection configured before it enforces anything.

### 2.6 ZK figure correction

The 9,569-constraint / 0.675 ms / 38 ms figures were a prior circuit capture. The legacy compatibility `WeightUpdateCircuit` is 11,165 constraints / 1.703 ms verify / 55.5 ms prove / 76.8 s setup. The optional seeded `WeightUpdateCircuitSeeded` from PR #496 is 18,341 constraints / 0.902 ms verify / 80.19 ms prove / ~131.7 s development setup; a 2026-12-04 re-run gave 0.739 / 65.82 / 95.4 s. README, the quick reference, the white paper, the assurance table, the claim boundary (v1.2), the evidence index, the protocol analysis, and the cryptography notes now distinguish the two; historical notes carry supersession markers. This was a correction, not a strengthening.

### 2.7 Evidence audit integration

The evidence audit (`reports/evidence_gaps.md`, 32 entries) checked 88 path
candidates: four brace/glob patterns expand correctly, four real missing
paths (G4, G5, P2, and a CI-only upload), and six TPM evidence logs (G3).
G1 is resolved by the ZK correction; G2–G9 remain open. P1
(`results/refinement/`) and P2 (`reports/refinement_coverage.md`) were
pending during the audit and are now delivered by the four refinement
packages and the coverage map. The paper’s 145→373 ms Table 6 was a modeled
per-tier breakdown, not a measurement; it is now labeled as such and the
measured 1,500-node profile (5.17–5.25 ms per iteration) is cited with its
caveats. The go-live README’s 2026-04-17 strict PASS was unsupported; it now
points to the real 2026-03-28 strict `ok:false` snapshot and the advisory
`ok:true` warning. Full register: 9 broken/mismatched (G1–G9), 9
non-regenerable (N1–N9), 5 unverifiable (U1–U5), and P1/P2 now delivered.

## 3. What remains open

| Open item | Why it matters | Current state / next step |
|---|---|---|
| No independent external security audit | The central assurance claim | CertiK is a handoff; final findings and remediation sign-off are PENDING. Engage a reviewer with `SCOPE.md` and `EVIDENCE_INDEX.md`. |
| No independent formal review | Lean results are self-checked so far | `AUDITS.md` has no reviewers. The zero-budget review program is still open. |
| No multi-host/WAN evidence | The largest scale is single-host | 2-host LAN reachability only; no stack, agents, or gradients. Add a real multi-host test before any multi-host claim. |
| No GA / signed release | Release provenance is weak | Tag is unsigned; SLSA file is a template; no artifact-binding provenance; no binary/wheel SBOM; no complete manifest. Adopt `docs/release_policy_proposal.md` phase 1. |
| Refinement packages (4 bridges) | Delivered this cycle | `results/refinement/` contains `multikrum`, `rdp-accountant`, `seeded-zk-weight`, and `pqc-oracle-trace`, plus the index (`results/refinement/README.md`) and coverage map (`reports/refinement_coverage.md`). Go entrypoints were re-run and reproduced their pinned outputs byte-for-byte. Lean pins are B-reported (clean 8,328-job build, 0 Lean errors) but were not re-executed by the main agent; see the coverage map for limits. |
| G2: 30.63 µs Multi-Krum has no committed measurement | A public number is not inspectable | Archive the CI benchmark output or demote to “reported by the performance gate”. |
| G3: TPM per-platform evidence logs are cited but absent | The closure attestation is self-referential | Commit the per-platform logs/Go version files or regenerate the matrix from real runner output. |
| G4: go-live README claims a 2026-04-17 strict pass that is absent | A public readiness claim with no supporting artifact | README now points to the real 2026-03-28 strict `ok:false` and the advisory `ok:true` warning; strict remains a GA blocker. |
| G5: 1,024-node simulator result cites missing `phase6/flower-local-sim-1k.txt` and other phase6 artifacts | Throughput/accuracy claim is not inspectable | Mark 3,885.9 nodes/s unverified; capture stdout to a committed JSON or rewrite the LAN report. |
| G6: paper’s 145→373 ms swarm table is modeled, not measured | Overstates measured scale latency by ~2 orders of magnitude | Table 6 relabeled modeled; measured 1,500-node profile is 5.17/5.25 ms/iteration with caveats. |
| G7: 700-replica ceiling described two ways | Low if environment-qualified; high if aggregated | Add host qualifiers; no single max-replica claim. |
| G8: chaos recovery times differ between summaries and the validation report | Readers compare different runs/thresholds | Record threshold/run ID or regenerate; cite the specific file. |
| G9: recovery/fault-tolerance reports have no generator | Numbers unrepeatable from the checkout | Mark as model/synthetic commit records or add a generator. |
| CODEOWNERS not active | Ownership is documentation only | Merge into the file GitHub uses, remove duplicates, enable “Require review from Code Owners”. |
| Release policy not adopted | The gaps in `VERIFY_RELEASE.md` remain | Phase 1: manifest, publish gates, tight signing identity, aggregator digest, no moving `:latest` for releases. |

## 4. Recommended scope for the next external review

A focused review should cover, in this order:

1. **Verifier boot and production guards** — startup fail-closed, production
   mode/build-tag enforcement, runtime verifier replacement/rotation.
2. **Attestation** — actual hardware-TPM backend selection, non-TPM refusal,
   XMSS/quote binding, and platform-specific caveats.
3. **PQC migration** — dual-signature bundle, witnessed acceptance, epoch
   configuration, key lifecycle, and the Go↔Lean witness equivalence.
4. **ZK verification** — circuit-bound statement, legacy `genesisVK`
   fail-closed, setup provenance, and the external Groth16/q-SDH assumptions.
5. **Multi-Krum and global composition** — the per-tier guard, the disproved
   hierarchical composition, and why no global bound is claimed.
6. **RDP end-to-end** — accountant budget enforcement, noise/participation
   assumptions, and the gap between the model and the Go runtime.
7. **Release provenance** — manifest, gates, signatures, SBOM coverage, and
   reproducibility.
8. **Multi-host/WAN** — only after a real multi-host test is designed; do not
   scope it as “production” until the topology is defined.

Explicitly out of scope for the first review: formal proof of the Go binary,
Groth16/q-SDH soundness, physical/side-channel attacks, and operational
security of a production deployment.

## 5. Residual risks

1. **Global Byzantine tolerance is not established.** Per-tier guards are
   enforced; hierarchical deterministic composition is disproved; the
   probabilistic repair assumes a sampling model production does not implement.
2. **Privacy is a model, not a proof.** The accountant enforces a budget on
   the checked path; end-to-end DP depends on noise, participation, and
   data-processing assumptions.
3. **Cryptographic soundness is external.** Groth16/q-SDH, the trusted setup,
   and PQC libraries are assumptions or dev simulations.
4. **Attestation is platform-dependent.** TPM is stubbed/abstracted on some
   platforms; the production build tag changes the requirement, but the
   deployment must use it.
5. **Release assurance is incomplete.** No signed tag, no artifact-binding
   provenance, no complete manifest, no binary/wheel SBOM, no reviewed signed
   GA release.
6. **Evidence gaps remain.** G2–G9 mean some public claims are not fully
   inspectable from the checkout: the 30.63 µs benchmark, TPM logs, the
   go-live strict README, the 1,024-node simulator artifacts, the modeled
   373 ms table, the 700-replica qualifiers, chaos recovery thresholds, and
   the ungenerated recovery/fault-tolerance reports.
   `reports/evidence_gaps.md` is the full register.
7. **Operational misuse and supply-chain compromise** are not prevented by
   role gates or CI alone.

## 6. How to verify this report

- Read `docs/CLAIM_BOUNDARY_V1.md` and `docs/AUDIT_ASSURANCE_STATUS.md` first.
- Use `SCOPE.md` and `reports/security_critical_paths.md` for the audit surface
  and fail-closed status.
- Use `EVIDENCE_INDEX.md` and `reports/evidence_gaps.md` for artifacts and
  known gaps.
- Use `docs/VERIFY_RELEASE.md` for the honest release verification procedure.
- Re-run the consistency checks: no public document should assert an external
  audit, a completed GA, multi-host production, or a universal Byzantine bound
  without an evidence link.

## 7. Change control

This report is a snapshot at the commit on `audit/readiness-v1`. It will be
updated when B’s refinement index/coverage lands, when the release policy phase
1 is adopted, or when an external engagement is actually completed. Any
upgrade to the assurance table requires a named artifact and a scope/date; CI
greenness is not an upgrade.