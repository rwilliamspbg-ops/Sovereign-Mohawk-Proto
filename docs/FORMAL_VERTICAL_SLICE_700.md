# Formal Vertical Slice #700 — Committee Election (gates and CI)

The Lean/Go slice itself landed via PR #721. This document describes the
reproducibility gates, the strict differential test, and the CI wiring added
here so the slice cannot silently drift.

## Scope

The slice covers the committee-election selection core:

- Go: `internal/hbft/committee_election.go`
  (`selectCommitteeByScores`: sort candidates by 32-byte big-endian score, then
  node ID; reject non-positive targets and under-populated electorates; return
  the selected IDs sorted).
- Lean oracle: `proofs/LeanFormalization/CommitteeElectionOracle.lean`
  (same selection semantics, exposed through a text grammar).
- Formal statements/axioms: `proofs/CommitteeElectionOracleAxioms.lean` and the
  Lean formalization modules it depends on. The axiom probe expects eight
  theorems from this slice.
- Corpus: `proofs/committee_election_vectors.txt` (nine checked-in cases).
- Differential test: `internal/hbft/committee_election_lean_differential_test.go`
  (`//go:build lean_diff`), plus the vector/helpers in
  `internal/hbft/committee_election_selection_test.go`.
- Gates: `scripts/ci/check_committee_vectors.py`,
  `scripts/ci/probe_committee_axioms.py`,
  `scripts/ci/check_committee_oracle_staleness.py` (oracle-change staleness),
  and their negative-control suites in `tests/scripts/ci/`.
- Oracle fingerprint: `proofs/committee_oracle_fingerprint.json` (committed),
  covering the three Lean files, the toolchain/lake package files, and the
  corpus (see Gate 4).
- CI: `.github/workflows/full-validation-pr-gate.yml` (the required
  `full-validation-fast` job).

The slice is a differential/regression boundary, not a replacement for the
formal proofs: the Lean oracle is the reference implementation, and the axiom
probe/formal modules establish the logical assumptions of the slice.

## The corpus

`proofs/committee_election_vectors.txt` is a deterministic text format:

- Header: `# committee_election_vectors v1`.
- One `CASE <id> <target> <n>` block per case, followed by `n` key lines.
- Each key line: `<idLen> <idBytes...> <32 scoreBytes...>` (decimal bytes).
- A `RESULT <id> OK <k> <idLen> <idBytes...>...` or
  `RESULT <id> ERR underQuorum <valid> <target>` / `ERR invalidTarget` line.

The checked-out file uses CRLF line endings (the git index stores LF); the Lean
oracle writes CRLF. The gate normalizes CRLF/CR/LF to LF before comparison, so
tooling line-ending changes do not produce false drift. The nine cases exercise exact fits, ties,
under-quorum, invalid targets, and boundary IDs.

## Gate 1 — vector corpus drift

`python3 scripts/ci/check_committee_vectors.py --check` regenerates the corpus
with the Lean oracle and compares it to the committed file:

```bash
cd <repo>
python3 scripts/ci/check_committee_vectors.py --check
```

It fails on:

- a case missing from the generated output, or a generated case missing from
  the committed file (with the case ID);
- a changed case (it prints the committed and generated blocks);
- duplicate case IDs, wrong declared key counts, missing/duplicate RESULT
  lines, out-of-range bytes, empty node IDs, duplicate candidate IDs,
  `underQuorum` count mismatches, and `invalidTarget` with a non-zero target;
- a renderer that emits CR characters (the round-trip check requires LF only).

`--write` regenerates `proofs/committee_election_vectors.txt` after a deliberate
oracle change; commit the regenerated file in the same PR. The negative-control
suite `tests/scripts/ci/test_check_committee_vectors.py` (checks a–p) exercises
every failure mode and the real regeneration when `proofs/.lake` is present.

## Gate 2 — axiom/sorry probe

`python3 scripts/ci/probe_committee_axioms.py` runs
`proofs/CommitteeElectionOracleAxioms.lean` with `lake env lean`, parses the
`#print axioms` output, and checks:

- all eight expected theorems are present;
- every axiom is in the allow-list `propext`, `Classical.choice`, `Quot.sound`;
- forbidden `sorryAx`, `native_decide`, `Lean.ofReduceBool`, and custom
  `ax_` axioms are rejected;
- missing/extra theorem entries and malformed output are reported.

Exit codes: `0` clean, `1` any problem/probe failure. The JSON output
(`--json`) contains the schema, probe name, return code, expected/resolved
counts, allowed axioms, per-theorem axioms/allowed/resolved, `ok`, `problems`,
and a raw-output tail. The CLI accepts absolute `--proofs`/`--json` paths,
including the MSYS/git-bash `/x/...` form on Windows (normalized to `X:/...`).

The negative-control suite
`tests/scripts/ci/test_probe_committee_axioms.py` (checks a–l) covers parsing,
forbidden/unexpected axioms, missing/extra/duplicate entries, no-axiom form,
non-probe output, the real probe when the Lean build is present, and the
absolute-path CLI (native and MSYS on Windows).

## Gate 3 — strict Go <-> Lean differential test

`internal/hbft/committee_election_lean_differential_test.go` (build tag
`lean_diff`) compares the Go core with the Lean oracle through the shared text
grammar:

- checked-in vectors (corpus staleness/agreement) plus seeded fuzz cases
  (default 300, seed 7001) with full-range and tied scores;
- a strict parser: one RESULT per input case, in input order, exact token
  counts, valid bytes, selected IDs that are candidates and unique, and
  `underQuorum`/`invalidTarget` counts matching the CASE header. Truncated,
  reordered, duplicated, or malformed output fails instead of being dropped;
- a per-invocation timeout (`-lean-diff-timeout`, default 60s) and a JSONL
  artifact (`-lean-diff-artifact`, default
  `test-results/committee-election-differential/lean_diff.jsonl`);
- a batched shrink (`shrinkAll`) that minimizes all failures in one Lean batch
  per pass, canonicalizes keys by (score, nodeID), verifies the canonical repro
  still mismatches, and reports the original input, both sides, and the
  minimized repro;
- unit tests for the strict parser, canonical ordering, and the artifact writer
  (`TestCommitteeSelection_LeanDifferentialStrict`,
  `TestCommitteeSelectionCanonicalCase`, `TestDifferentialArtifactJSON`).

The fuzz test is `TestCommitteeSelection_LeanDifferentialFuzz`. A negative
control (inverted Go comparator) produces five minimized two-key, target-1
cases in the artifact and exits non-zero; the test suite/CI verifies the clean
path exits zero.

### Artifact schema (`lean_diff.jsonl`)

One JSON object per case, including minimized repros:

```json
{"seed":7001,"iteration":-1,"case_id":"honest_majority_n5_t3","domain":"vector",
 "input_sha256":"e69b...","go_ok":true,"go_ids":["n01","n02","n04"],
 "lean_ok":true,"lean_ids":["n01","n02","n04"],"match":true}
```

Fields: `seed`, `iteration` (`-1` for vectors), `case_id`, `domain`
(`vector`/`fuzz`), `input_sha256`, `go_ok`/`go_ids`/`go_err`,
`lean_ok`/`lean_ids`/`lean_err`, `match`, optional `error`, and optional
`minimized` (`id`, `target`, `keys[{node_id,score}]`). The CI uploads the
artifact under `test-results/full-validation/committee-election-differential/`.

## Gate 4 — oracle-change staleness fingerprint

`python3 scripts/ci/check_committee_oracle_staleness.py --check` compares a
deterministic fingerprint of the oracle's build inputs with the committed
`proofs/committee_oracle_fingerprint.json`. It closes the gap the nine corpus
cases leave open: an edit that moves a definition but leaves every corpus case
byte-identical (an unused helper, a comparator no case exercises, a comment, a
toolchain bump, a Mathlib pin bump) would pass Gate 1 while the Lean that the
Go differential test consumes has changed.

The fingerprint covers exactly these seven repo-relative files. The scope is
explicit and reviewed; it is not a whole-tree hash.

| File | Why it is in scope |
| --- | --- |
| `proofs/CommitteeElectionOracleAxioms.lean` | axiom-probe entry point; the eight `#print axioms` declarations |
| `proofs/LeanFormalization/CommitteeElectionOracleTheorems.lean` | the formal statements/theorems the probe checks |
| `proofs/LeanFormalization/CommitteeElectionOracle.lean` | the executable oracle (`selectCommittee`, `selectedIDs`, `cases`, corpus renderer, `--eval` parser) |
| `proofs/lean-toolchain` | pinned Lean toolchain (`leanprover/lean4:v4.30.0-rc2`) |
| `proofs/lakefile.lean` | Lean package requirements (mathlib/checkdecls/doc-gen4) |
| `proofs/lake-manifest.json` | resolved dependency lock (mathlib rev, tooling revs) |
| `proofs/committee_election_vectors.txt` | the checked-in corpus, so a corpus change without a fingerprint refresh (or vice versa) fails |

The fingerprint is SHA-256 over the newline-normalized bytes of each file
(CRLF/CR/LF compare equal, so checkout/tooling line-ending differences are not
mistaken for oracle changes) plus the corpus case count; the aggregate covers
every scope entry, so the file cannot be partially updated. `--check` is pure
Python: no Lean build and no network. It fails when a scope file is missing,
when the fingerprint carries an entry outside the scope, when any file hash
differs, or when the aggregate does not match.

`--write` is the deliberate-change path: it regenerates the corpus with the
Lean oracle (`check_committee_vectors.py --write`) and then writes the
fingerprint from the new sources and new corpus, so the two cannot drift apart.
It requires `lake` on PATH and a built `proofs/.lake/build`, and refuses to run
otherwise rather than fingerprinting a possibly stale corpus. After `--write`,
review the corpus diff, run the axiom probe and the differential test, and
commit the regenerated corpus and the fingerprint together.

Exit codes: `0` current, `1` mismatch/missing/malformed fingerprint or
regeneration failure, `2` usage error. The machine-readable report (`--json`)
contains the schema, mode, `ok`, the fingerprint path, both aggregates, the
scope file count, the corpus case count, the changed/missing/extra file lists,
`aggregate_matches`, and `problems`.

Negative controls `tests/scripts/ci/test_check_committee_oracle_staleness.py`
(checks a–t) cover: a clean fixture; a comment-only oracle change whose corpus
is byte-identical; axiom/toolchain/lakefile/manifest changes; a corpus change
without a refresh; a partial refresh missing the axiom entry; an extra
fingerprint entry outside the scope; a missing scope file; an unreferenced
extra file (documented scope limit); malformed JSON/schema/files entry; a
missing fingerprint; CRLF/LF equivalence; absolute/MSYS paths; the real
regeneration/probe when `proofs/.lake` is present; the real tree matching the
committed fingerprint; and `--write` refusing without a built `proofs/.lake`.

### Limits of Gate 4

- The fingerprint is an equality check, not a proof: it says "these exact bytes
  were fingerprinted last time", not that the Lean is correct. Gates 1–3 remain
  the behavioral/axiom evidence.
- It covers committed inputs and committed pins, not a local build cache:
  changes only under `proofs/.lake` (for example a stale local olean) do not
  change the fingerprint. CI builds from the committed pins.
- It does not replace Gate 1: whether the corpus matches Lean's output is still
  `check_committee_vectors.py --check`. The corpus is hashed so the two
  artifacts cannot be updated independently.

## CI wiring

`.github/workflows/full-validation-pr-gate.yml` (required job
`full-validation-fast`) now runs, after the Lean build and the correspondence
vector gate:

1. `Check committee-election vectors have not drifted` —
   `python3 scripts/ci/check_committee_vectors.py --check`.
2. `Check committee-election oracle fingerprint is current` —
   `python3 scripts/ci/check_committee_oracle_staleness.py --check --json
   test-results/full-validation/committee-oracle-staleness.json` (pure Python,
   no Lean needed; runs right after the vector gate).
3. `Run committee-election Go <-> Lean differential test` —
   `go test -tags lean_diff ./internal/hbft/ -run
   'TestCommitteeSelection_LeanDifferential(Fuzz|Strict)$|TestCommitteeSelectionCanonicalCase|TestDifferentialArtifactJSON'
   -count=1 -v -lean-diff-artifact
   test-results/full-validation/committee-election-differential/lean_diff.jsonl`.
4. `Audit committee-election oracle axioms` —
   `python3 scripts/ci/probe_committee_axioms.py --json
   test-results/full-validation/committee-election-axiom-probe.json`.
5. `Run committee-election vector/axiom gate tests` — all three negative-control
   suites (including the real regeneration/probe when the Lean build is present).

The job uploads `test-results/full-validation/`, which now contains the axiom
probe JSON, the staleness report JSON, and the fuzz/differential artifact. The
branch-protection required contexts are unchanged (still 15, including
`full-validation-fast`); the new steps run inside that job, so they add no new
required context.

## Reproduce

From the repository root, with `lake`/Lean available and the Lean build present:

```bash
python3 scripts/ci/check_committee_vectors.py --check
python3 scripts/ci/probe_committee_axioms.py \
  --json test-results/full-validation/committee-election-axiom-probe.json
python3 scripts/ci/check_committee_oracle_staleness.py --check
python3 tests/scripts/ci/test_check_committee_vectors.py
python3 tests/scripts/ci/test_probe_committee_axioms.py
python3 tests/scripts/ci/test_check_committee_oracle_staleness.py

go test -tags lean_diff ./internal/hbft/ \
  -run 'TestCommitteeSelection_LeanDifferential(Fuzz|Strict)$|TestCommitteeSelectionCanonicalCase|TestDifferentialArtifactJSON' \
  -count=1 -v \
  -lean-diff-artifact test-results/full-validation/committee-election-differential/lean_diff.jsonl
```

After a deliberate oracle change, regenerate the corpus and refresh the
fingerprint in one step, then commit both together:

```bash
python3 scripts/ci/check_committee_oracle_staleness.py --write
```

`--write` runs the #728 corpus regenerator and then writes
`proofs/committee_oracle_fingerprint.json` from the new sources and corpus. It
requires `lake` and a built `proofs/.lake/build`; it refuses otherwise rather
than fingerprinting a possibly stale corpus. The axiom probe
(`probe_committee_axioms.py`) and the differential test must still be run and
passing; the fingerprint is not a substitute for them.

## Guarantees and limits

- The differential test compares Go and Lean on the nine vectors and 300 seeded
  fuzz cases; it is a regression/differential check, not a proof of the Lean
  theorems. The formal statements and axiom probe are separate evidence.
- The corpus is nine cases; the fuzz default is 300 cases/seed 7001, both
  adjustable (`--lean-diff-iterations`, `--lean-diff-seed`). The axiom probe
  checks the eight theorems listed in `CommitteeElectionOracleAxioms.lean`; it
  does not audit every Lean file.
- Gate 4 is an equality check over seven committed inputs (three Lean files,
  the toolchain, `lakefile.lean`/`lake-manifest.json`, and the corpus), not a
  whole-tree hash: an unreferenced file that no scope file imports does not
  change it. The corpus is hashed so the corpus and fingerprint cannot be
  updated independently; Gate 1 still proves the corpus matches Lean's output.
- The fingerprint does not cover changes only under `proofs/.lake` (local build
  cache) and is not a proof; it fails on oracle/axiom/toolchain/pin/corpus
  drift without a committed refresh. It adds no required context: it runs
  inside the existing required `full-validation-fast` job.
- The artifact is evidence of the run, not a committed source file; CI uploads
  it under `test-results/full-validation/`. Local artifacts are ignored/removed
  before committing.
- The Windows/MSYS absolute-path normalization is a CLI convenience; the
  scripts use native paths elsewhere. The required job runs on Ubuntu with the
  Lean build from the composite action.
- The full-validation-fast job is the required gate; the scheduled deep/race
  and other profiles remain separate and are not replaced by this PR.