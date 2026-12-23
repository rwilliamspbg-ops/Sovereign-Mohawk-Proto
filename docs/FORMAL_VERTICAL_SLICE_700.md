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
  `scripts/ci/probe_committee_axioms.py`, and their negative-control suites in
  `tests/scripts/ci/`.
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

The committed file uses CRLF line endings; the Lean oracle writes CRLF. The
gate normalizes CRLF to LF before comparison, so tooling line-ending changes
do not produce false drift. The nine cases exercise exact fits, ties,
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

## CI wiring

`.github/workflows/full-validation-pr-gate.yml` (required job
`full-validation-fast`) now runs, after the Lean build and the correspondence
vector gate:

1. `Check committee-election vectors have not drifted` —
   `python3 scripts/ci/check_committee_vectors.py --check`.
2. `Run committee-election Go <-> Lean differential test` —
   `go test -tags lean_diff ./internal/hbft/ -run
   'TestCommitteeSelection_LeanDifferential(Fuzz|Strict)$|TestCommitteeSelectionCanonicalCase|TestDifferentialArtifactJSON'
   -count=1 -v -lean-diff-artifact
   test-results/full-validation/committee-election-differential/lean_diff.jsonl`.
3. `Audit committee-election oracle axioms` —
   `python3 scripts/ci/probe_committee_axioms.py --json
   test-results/full-validation/committee-election-axiom-probe.json`.
4. `Run committee-election vector/axiom gate tests` — both negative-control
   suites (including the real regeneration/probe when the Lean build is present).

The job uploads `test-results/full-validation/`, which now contains the axiom
probe JSON and the fuzz/differential artifact. The branch-protection required
contexts are unchanged (still 15, including `full-validation-fast`); adding
steps inside the required job does not add a new required context.

## Reproduce

From the repository root, with `lake`/Lean available and the Lean build present:

```bash
python3 scripts/ci/check_committee_vectors.py --check
python3 scripts/ci/probe_committee_axioms.py \
  --json test-results/full-validation/committee-election-axiom-probe.json
python3 tests/scripts/ci/test_check_committee_vectors.py
python3 tests/scripts/ci/test_probe_committee_axioms.py

go test -tags lean_diff ./internal/hbft/ \
  -run 'TestCommitteeSelection_LeanDifferential(Fuzz|Strict)$|TestCommitteeSelectionCanonicalCase|TestDifferentialArtifactJSON' \
  -count=1 -v \
  -lean-diff-artifact test-results/full-validation/committee-election-differential/lean_diff.jsonl
```

After a deliberate oracle change, regenerate the corpus and commit it:

```bash
python3 scripts/ci/check_committee_vectors.py --write
```

## Guarantees and limits

- The differential test compares Go and Lean on the nine vectors and 300 seeded
  fuzz cases; it is a regression/differential check, not a proof of the Lean
  theorems. The formal statements and axiom probe are separate evidence.
- The corpus is nine cases; the fuzz default is 300 cases/seed 7001, both
  adjustable (`--lean-diff-iterations`, `--lean-diff-seed`). The axiom probe
  checks the eight theorems listed in `CommitteeElectionOracleAxioms.lean`; it
  does not audit every Lean file.
- The artifact is evidence of the run, not a committed source file; CI uploads
  it under `test-results/full-validation/`. Local artifacts are ignored/removed
  before committing.
- The Windows/MSYS absolute-path normalization is a CLI convenience; the
  scripts use native paths elsewhere. The required job runs on Ubuntu with the
  Lean build from the composite action.
- The full-validation-fast job is the required gate; the scheduled deep/race
  and other profiles remain separate and are not replaced by this PR.