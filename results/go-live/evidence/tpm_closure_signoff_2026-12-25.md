# TPM Production Sign-Off Closure Report

- Date (UTC): 2026-12-25
- Commit under test: `aef182026` (`chore/tpm-signoff-windows-matrix`)
- Base: `f75b99f84` (`main`, merge of PR #750)
- Workflow: `TPM Production Sign-Off` run [51715113093](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/actions/runs/51715113093)
- Go toolchain in the sign-off matrix: go1.27.5 (linux/amd64, darwin/arm64, windows/amd64)
- Verdict: **Re-signed** — prior 2026-04-11 bundle is superseded.

## What was found

The 2026-04-11 closure summary claims `3/3` platforms, but the workflow that
produces it had no Windows matrix entry (`matrix.include` listed only
`linux` and `macos`) and its build/validate steps were invoked with
`--allow-missing-platforms`. A green run could therefore attest a 3-platform
closure while carrying only 2 platform rows, and the committed attestation
never had to be re-generated against current code. 1,874 commits landed after
2026-04-11, so the old bundle was stale by construction.

This is a fail-open in the TPM signal, not a TPM implementation defect: the
quote/verify code paths were not shown to fail on Windows.

## Fix

`chore/tpm-signoff-windows-matrix` adds `windows-latest` to the workflow
matrix and removes both `--allow-missing-platforms` flags, so the bundle
builder and the closure validator now require all three
`linux`/`windows`/`macos` rows. The quote/verify tests are software quote
generation and verification (`internal/tpm/tpm_verify_test.go`); no physical
TPM device is required, which is why a hosted `windows-latest` runner is a
valid sign-off environment for the code paths.

## Re-sign evidence (all generated 2026-12-25)

| Artifact | Result |
| --- | --- |
| `tpm_attestation_cross_platform_matrix_2026-12-25.json` | 3/3 rows `pass`, `all_platforms_pass=true` |
| `tpm_attestation_cross_platform_matrix_2026-12-25.md` | human-readable 3/3 matrix |
| `tpm_attestation_closure_validation_2026-12-25.json` | `ok: true`, no failures, no `--allow-missing-platforms` |
| `tpm_attestation_closure_validation_2026-12-25.md` | `PASS`, 3/3 present/pass/evidence |
| `tpm_closure_summary_2026-12-25.json` | `closure_ok: true`, `ga_ready: false` (GA still blocked by audit/scale, correctly) |
| `tpm_closure_summary_2026-12-25.md` | human-readable closure dashboard |
| `tpm_production_signoff_bundle_2026-12-25.tar.gz` | packaged bundle (matrix, validation, summary, attestation) |
| `results/go-live/attestations/tpm_attestation_production_closure.json` | regenerated attestation, `self_attested`, `independent_review: false` |

Workflow run 51715113093 reports all three matrix jobs (`linux`, `macos`,
`windows`) and the bundle job `success`.

## Reproduction

From the repository root, after the workflow has produced
`test-results/tpm-signoff/{linux,macos,windows}/row.json`:

```bash
python3 scripts/build_tpm_signoff_bundle.py \
  --rows-dir test-results/tpm-signoff/rows \
  --date-stamp "$(date -u +%Y-%m-%d)"
python3 scripts/validate_tpm_attestation_closure.py \
  --matrix "results/go-live/evidence/tpm_attestation_cross_platform_matrix_$(date -u +%Y-%m-%d).json" \
  --attestation results/go-live/attestations/tpm_attestation_production_closure.json \
  --output-json "results/go-live/evidence/tpm_attestation_closure_validation_$(date -u +%Y-%m-%d).json" \
  --output-md "results/go-live/evidence/tpm_attestation_closure_validation_$(date -u +%Y-%m-%d).md"
python3 scripts/generate_tpm_closure_summary.py \
  --output-json "results/go-live/evidence/tpm_closure_summary_$(date -u +%Y-%m-%d).json" \
  --output-md "results/go-live/evidence/tpm_closure_summary_$(date -u +%Y-%m-%d).md"
```

Local reproduction used the three row artifacts downloaded from run
51715113093 (`tpm-signoff-row-{linux,macos,windows}`), which is exactly the
input the workflow's bundle job consumes.

## Residual risks (unchanged by this re-sign)

1. **Self-attested, not independently audited.** `independent_review` is
   `false`. This is a CI-generated closure of the code paths, not a third
   party assessment. The external audit in A1 remains open.
2. **Software quote/verify, not hardware endorsement.** The sign-off exercises
   the attestation implementation on three OS/architectures; it does not
   attest a specific TPM chip, endorsement key, or firmware. Platform evidence
   for real devices remains the operator-capture templates.
3. **Strict go-live gate still fails.** `go_live_strict_ok: false` (host
   UDP/sysctl tuning preflight, 2026-03-28 snapshot). TPM closure is
   independent of that gate; both must pass before a GA tag.
4. **Known residual outside this closure.** The in-memory XMSS replay
   watermark is not persisted across orchestrator restarts; a post-restart
   agent restart is rejected until the orchestrator restarts. Documented in
   `results/go-live/evidence/lan_multihost_2026-12-17.md` and
   `docs/review/STREAM_C_AUDIT_2026-12-17.md` (owner decision pending).
5. **`ga_ready: false`** in the closure summary is intentional and correct:
   TPM readiness is one input to GA, not a GA waiver.

## Conclusion

TPM production closure is **current** for commit `aef182026` and is now
**3/3 with a fail-closed validator**. No silent reliance on the 2026-03/04
artifacts remains: the 2026-12-25 bundle supersedes them, and the workflow
can no longer produce a green 2-of-3 attestation.