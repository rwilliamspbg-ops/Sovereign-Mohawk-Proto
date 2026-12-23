# VRF-to-Go election-path refinement (2026-12-23)

**Status:** `structural_refinement` (matrix row 52). This is a Lean
preimage/domain-separation and selection refinement plus a conditional
correspondence theorem. It is **not** a proof about the Go binary, and it does
not implement or prove SHA-256 or RFC 9381 VRF.

## 1. Production path under test

`internal/hbft/committee_election.go`:

- `ElectCommittee` (line 150) — beacon retrieval, alpha derivation,
  candidate vetting, score computation, selection, committee root.
- `beaconHashBytes` (line 295) — beacon bytes/domain construction.
- `electionAlpha` (line 313) — alpha derivation from the beacon/epoch.
- `committeeRootHash` (line 331) — committee root from the selected IDs.
- `scoredCandidate` (line 359) — candidate score key.
- `selectCommitteeByScores` (line 376) — sort/select/under-quorum path.

## 2. Lean model and declarations

`proofs/Refinement/CommitteeElectionPath.lean` (24 declarations checked by
`scripts/check_committee_path.py`) contains:

- byte/big-endian and list primitives: `beBytes`, `be64`, `be32`, `lp`,
  `flatMap_lp`, with injectivity lemmas (`beBytes_inj`, `be64_inj`,
  `be32_inj`, `lp_inj`, `flatMap_lp_inj`).
- root and beacon preimages: `rootPreimage`/`rootPreimageWithTag`,
  `beaconPreimage`, `alpha`, `scorePreimage`/`scoreKeys`, with prefix/suffix/
  injectivity/domain-separation lemmas and `rootPreimageWithTag_ignored_tag`.
- the oracle path: `goSelected`, `selectCommittee`, `runElection`,
  `goElectPath`, and the exact/under-quorum/invalid-target/permutation
  lemmas (`goElectPath_invalidTarget`, `goElectPath_underQuorum`,
  `goElectPath_ok`, `goElectPath_ok_32`, `goElectPath_perm_eq`,
  `goSelected_eq_oracle_of_32`).
- the composed path and the conditional correspondence: `goPath` and
  `goPath_correspondence`.

`proofs/Refinement/CommitteeElectionPathProbe.lean` is the axiom probe
(24 declarations, no `sorryAx`, foundation axioms only). It is registered as a
runner in `proofs/quarantined/manifest.json` and checked by
`scripts/check_committee_path.py`; `scripts/check_refinement.py` carries the
required symbol list.

## 3. What is proved

The refinement is deliberately split into two layers.

**Preimage/domain-separation layer (unconditional).** The byte encodings,
root preimage, tagged root preimage, beacon preimage, alpha, and score preimage
are injective in their arguments; the root preimage is prefix/suffix stable and
appends correctly; the tagged variant ignores the tag; the beacon preimage
splits and its prefix is in the preimage domain; alpha is injective from a
32-byte hash and differs from the tagged/score variants. These are pure
compositions of the byte/list primitives and do not depend on hash security.

**Selection layer (conditional on the parameterized digest and `scoresAre32`).**
`goSelected` equals the executable oracle when the score keys are 32 bytes;
selection is permutation invariant, exact for the target, returns the
under-quorum error when the pool is too small, and returns `invalidTarget` for
target 0. `goElectPath` composes selection with the root preimage and carries
the same errors. `goPath_correspondence` states the bridge to a composed Go
path:

> If the production digest equals the parameterized Lean digest `h` and the
> production root equals `h` applied to the Lean root preimage, then the
> composed production path equals `goElectPath` for every epoch, beacon hash,
> vetted candidate list, and target.

This is the precise, falsifiable correspondence: a deviation in the hash or
root falsifies its hypothesis and makes the composed paths differ. It is
conditional by construction. It does not claim that the production hash/root
are the parameterized ones, and it does not claim byte-level Go equality.

## 4. Go differential test

`internal/hbft/committee_election_path_diff_test.go`, test
`TestElectCommittee_PathReference`, exercises the full `ElectCommittee` path
against an independent reference implementation. It covers:

- 22 fixed vectors (including domain/tag mismatches, bad beacons, under-quorum,
  invalid target, and tie ordering);
- 300 seeded randomized small cases;
- a coordinator case and a score-tie case with subtests for the partial tie,
  full tie by node ID, and tie-prefix byte order.

Result: 326 subtests, 0 failures. Sensitivity overlays catch a removed root
separator, a reversed tie-break, an omitted domain tag, and a swapped score
input order.

The test is empirical, not a proof. It cannot construct a true full-path score
tie without a SHA-256 collision, so the tie-break is pinned at the selection
boundary rather than observed end-to-end. The stub beacon is permissive;
signature/freshness is covered by the existing edge tests. The test does not
model an adaptive/grinding/Byzantine orchestrator and does not establish Go↔Lean
byte equality.

### 4.1 Runtime preimage byte harness

`scripts/check_committee_path.py` now also runs `TestElectCommittee_PathBytes` and
the Lean probe (`CommitteeElectionPathProbe.lean`), which print the same six
fixed-vector preimages as decimal CSV: beacon with and without the optional
issued-at, the beacon hash, alpha, the root preimage, and the score preimage.
The gate fails on any name or byte mismatch. This is runtime agreement on fixed
vectors; it is not a SHA-256/VRF proof and not a Go-binary proof.

## 5. Residuals and falsification

Residuals (explicit, not hidden):

- SHA-256 compression, security, and the 32-byte length hypothesis;
- RFC 9381 VRF evaluation/verification and Ed25519 signature verification;
- fixed-vector preimage byte equality (covered by the runtime harness in
  section 4.1; the SHA-256/VRF proof is still open);
- Lean `String`↔UTF-8 injectivity/order, `hb.length = 32`,
  `nodeID` length `< 2^32`, and randomness length 32;
- adaptive/grinding/Byzantine-orchestrator models.

Falsification: change the production digest, root separator, tie-break, or
score key order and rerun the path test, the sensitivity overlay, or the
preimage byte harness; a real deviation should fail the corresponding
correspondence hypothesis, differential vector, or byte comparison. The runtime
harness now covers fixed-vector preimage bytes, but a full-byte equality claim
would still require a verified extraction or a checked correspondence lemma for
SHA-256/VRF plus a Go-binary proof; neither exists, so no such claim is made.

## 6. Gate results

| Gate | Result |
|---|---|
| `lake build LeanFormalization` | PASS (8409 jobs, incremental) |
| `lake build Refinement` | PASS (8354 jobs) |
| `python3 scripts/check_committee_path.py` | PASS (24 declarations, no `sorryAx`, foundation axioms only; 6 fixed-vector preimage names agree) |
| `go test ./internal/hbft/ -run TestElectCommittee_PathBytes` | PASS (6 fixed-vector preimage names agree) |
| `python3 scripts/check_theorem_claims.py` | PASS (52 matrix rows / 52 manifest entries / 7 claim records) |
| `python3 scripts/ci/check_compile_coverage.py` | PASS (119 files, 116 reachable, 4 quarantined, 3 runners) |
| `python3 scripts/ci/check_refinement_coverage.py --fail-on-unmapped` | PASS |
| `go test ./internal/hbft/ -run TestElectCommittee_PathReference` | PASS (326 subtests, 0 failures) |
| `go test -tags lean_diff ./internal/hbft/ -run TestCommitteeSelection_LeanDifferentialFuzz` | PASS (9.8s) |
| `gofmt -l` / `go vet ./internal/hbft/` | clean |

`docs/FORMAL_CLAIM_BOUNDARY.md` was regenerated and passes `--check`.

## 7. Next increment

The runtime harness now compares fixed-vector preimage bytes (beacon
include/exclude, beacon hash, alpha, root, score) between the Lean probe and
the Go reference. The remaining path to a stronger claim is a checked
correspondence lemma or verified extraction for SHA-256/VRF, followed by the
VRF/Ed25519 layer and the adaptive/grinding/orchestrator model. The
hypergeometric `N>c` instantiation remains a separate gap (row 48).
