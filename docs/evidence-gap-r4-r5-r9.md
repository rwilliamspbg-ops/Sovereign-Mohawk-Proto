# Evidence-gap R4/R5/R9 status

- **R4/G8** — `scripts/ci/check_failure_injection_report.py` verifies the
  2026-03-28 failure-injection report against the four chaos summaries: one
  threshold and artifact per scenario, no duplicates, no missing artifacts.
  The report remains a dated historical capture (`2026-04-24T13:39:34Z`); the
  check does not re-run or re-label it as current.
- **R5/G9/N5** — `results/recovery_time_report.json` and
  `results/fl/fault_tolerance_report.json` now carry `record_type: model/synthetic`,
  a generator note, and a synthetic note. They remain model/synthetic records,
  not live-deployment measurements.
- **R9/U2** — the Kind matrix remains a historical single-host 500-pod profile.
  A rerun is planned only if `kind`/`kubectl` are available; otherwise the
  historical gap is documented here and no current Kind claim is made.

## Next

R12 (clean Lean build), R13 (N1/N9 reruns), R14 (external/infrastructure).
