#!/usr/bin/env bash
# review_repro.sh - read-only reproduction gates for the Stream D external-review package.
#
# Guarantees:
#   * idempotent: re-running produces the same results and changes no repository file.
#   * non-modifying: requires a clean tracked tree at start (exit 4 otherwise), then
#     snapshots untracked non-ignored content and exits 3 if it changes during the run.
#     The Lean build writes only proofs/.lake (gitignored build artifacts); nothing else
#     is created, rewritten, or deleted. Pre-existing untracked files are allowed; their
#     content is snapshotted so a concurrent write is still detected.
#   * honest about scope: steps that need a clean build, CI, network, or a regenerated
#     probe are listed as NOT RUN rather than reported as passed.
#
# Usage:
#   bash scripts/review_repro.sh [--skip-build] [--base-ref REF]
#
# Exit codes:
#   0  every executed gate passed (skips recorded)
#   1  first failing gate (command, rc, and output tail are printed)
#   2  usage error or missing required tool
#   3  working tree changed during the run (non-modification violation)
#   4  tracked modifications present before the run (clean-tree requirement)

set -euo pipefail

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd -- "$SCRIPT_DIR/.." && pwd)"
cd "$REPO_ROOT"

SKIP_BUILD=0
BASE_REF="origin/main"

usage() {
  cat <<'EOF'
Usage: bash scripts/review_repro.sh [--skip-build] [--base-ref REF]

Runs read-only reproduction gates for the Stream D external-review package:
  - tool versions, HEAD, manifest/taxonomy counts
  - claim lint
  - placeholder/axiom scan (0 sorry/admit, 0 unlisted axioms)
  - claim Status transitions vs REF (default origin/main), when the ref exists
  - Lean/Go refinement alignment (Specification/System.lean vs internal/)
  - traceability: modules, theorem symbols, runtime test symbols
  - generated claim-boundary currency (--check)
  - Lean umbrella build of LeanFormalization (skipped with --skip-build, or when
    proofs/.lake/packages/mathlib is absent, which would require a clean build/network)

Options:
  --skip-build      run only the static gates (fast smoke)
  --base-ref REF    git ref for the claim-transition diff (default: origin/main)
  -h, --help        show this help

The script never runs `make audit-ready-check`, never regenerates
results/proofs/axiom_probe.json, and never touches the matrix, manifest, taxonomy,
generated boundary, transitions log, or any CI/network step.
EOF
}

while (($#)); do
  case "$1" in
    --skip-build) SKIP_BUILD=1 ;;
    --base-ref)
      BASE_REF="${2:?--base-ref requires a value}"
      shift
      ;;
    -h|--help) usage; exit 0 ;;
    *)
      printf 'unknown option: %s\n' "$1" >&2
      exit 2
      ;;
  esac
  shift
done

for tool in lake lean go python3 git bash; do
  if ! command -v "$tool" >/dev/null 2>&1; then
    printf 'missing required tool: %s\n' "$tool" >&2
    exit 2
  fi
done

# Require a clean tracked tree: otherwise the before/after comparison would be
# based on a dirty baseline and a pre-existing modification could mask a change
# during the run (false PASS). Untracked files are allowed but content-snapshotted.
if ! git diff --quiet || ! git diff --cached --quiet; then
  printf 'ERROR: tracked modifications present; commit or stash them before running.\n' >&2
  git --no-pager diff --stat
  git --no-pager diff --cached --stat
  exit 4
fi

STEP_N=0
STATUS_LINES=()

next_step() {
  STEP_N=$((STEP_N + 1))
  printf '\n-- [%d] %s\n' "$STEP_N" "$1"
}

pass() { STATUS_LINES+=("PASS  $*"); }
skip() { STATUS_LINES+=("SKIP  $*"); }

# Content manifest of untracked, non-ignored files: path<TAB>git blob hash.
# Using hashes (not mtimes) keeps the check stable across touches and detects
# real content changes to files that already existed.
untracked_manifest() {
  git ls-files --others --exclude-standard | while IFS= read -r f; do
    printf '%s\t%s\n' "$f" "$(git hash-object -- "$f" 2>/dev/null || printf MISSING)"
  done
}

check_tree() {
  local after_tracked after_untracked viol=0 p h now new_paths
  after_tracked="$(git diff --no-ext-diff; git diff --cached --no-ext-diff)"
  after_untracked="$(untracked_manifest)"

  if [[ "$after_tracked" != "$TREE_TRACKED_BEFORE" ]]; then
    viol=1
    printf '\nTRACKED CONTENT CHANGED during this run:\n%s\n' \
      "$(diff <(printf '%s\n' "$TREE_TRACKED_BEFORE") <(printf '%s\n' "$after_tracked") || true)"
  fi

  # Pre-existing untracked files must keep the same content.
  while IFS=$'\t' read -r p h; do
    [[ -z "${p:-}" ]] && continue
    now="$(git hash-object -- "$p" 2>/dev/null || printf MISSING)"
    if [[ "$now" != "$h" ]]; then
      viol=1
      printf 'UNTRACKED FILE CONTENT CHANGED: %s\n' "$p"
    fi
  done <<< "$TREE_UNTRACKED_BEFORE"

  # New untracked paths cannot be attributed to this script (it writes no files);
  # report them as concurrent activity rather than a violation.
  new_paths="$(comm -13 \
    <(printf '%s\n' "$TREE_UNTRACKED_BEFORE" | cut -f1 | sort -u) \
    <(printf '%s\n' "$after_untracked" | cut -f1 | sort -u))"
  if [[ -n "$new_paths" ]]; then
    printf '\nWARNING: new untracked paths appeared during this run (concurrent process; this script creates no files):\n%s\n' "$new_paths"
  fi

  if ((viol)); then
    printf 'NON-MODIFICATION VIOLATION (exit 3)\n'
    printf 'REVIEW REPRO: FAIL (non-modification violation)\n'
    exit 3
  fi
}
trap check_tree EXIT

# Capture the tree baseline after all helpers are defined, before any gate runs.
TREE_TRACKED_BEFORE="$(git diff --no-ext-diff; git diff --cached --no-ext-diff)"
TREE_UNTRACKED_BEFORE="$(untracked_manifest)"

run_gate() {
  # run_gate <label> <expected> <cwd> <command...>
  local id="$1" expected="$2" wd="$3"
  shift 3
  next_step "$id"
  printf '   cwd:     %s\n' "$wd"
  printf '   command: %s\n' "$*"
  printf '   expect:  %s\n' "$expected"
  local out rc=0
  out="$(cd "$wd" && "$@" 2>&1)" || rc=$?
  if [[ -n "$out" ]]; then
    printf '%s\n' "$out" | tail -n 40 | sed 's/^/   | /'
  fi
  if ((rc != 0)); then
    printf '   RESULT: FAIL (rc=%d)\n' "$rc"
    printf '\nFIRST FAILING STEP: [%s] %s\n' "$id" "$*"
    printf 'rc=%d. See the output above.\n' "$rc"
    exit "$rc"
  fi
  printf '   RESULT: PASS (rc=0)\n'
  pass "$id"
}

next_step "preflight: tool versions, HEAD, manifest/taxonomy counts"
printf '   repo:    %s\n' "$REPO_ROOT"
printf '   HEAD:    %s\n' "$(git rev-parse HEAD)"
printf '   branch:  %s\n' "$(git rev-parse --abbrev-ref HEAD)"
printf '   lake:    %s\n' "$(lake --version 2>&1 | head -n1)"
printf '   lean:    %s\n' "$(lean --version 2>&1 | head -n1)"
printf '   go:      %s\n' "$(go version)"
printf '   python3: %s\n' "$(python3 --version 2>&1)"
printf '   bash:    %s\n' "$BASH_VERSION"
printf '   manifest rows: %s\n' \
  "$(python3 -c 'import json; print(len(json.load(open("proofs/status_manifest.json"))))')"
printf '   taxonomy ids: %s\n' \
  "$(python3 -c 'import json; print(len(json.load(open("proofs/status_taxonomy.json"))))')"
pass "preflight (versions, HEAD, manifest/taxonomy counts)"

run_gate "claim lint (read-only)" \
  "rc=0; 'formal proof claim lint passed'" "$REPO_ROOT" \
  python3 scripts/ci/lint_formal_proof_claims.py

run_gate "placeholder/axiom scan (read-only)" \
  "rc=0; 'Placeholder scan passed ... (0 allowlisted)'" "$REPO_ROOT" \
  python3 scripts/ci/check_no_unsafe_placeholders.py

if git rev-parse --verify --quiet "$BASE_REF" >/dev/null; then
  run_gate "claim Status transitions vs $BASE_REF (read-only diff)" \
    "rc=0; no silent Status transitions" "$REPO_ROOT" \
    python3 scripts/ci/check_claim_transitions.py --base-ref "$BASE_REF"
else
  next_step "claim Status transitions vs $BASE_REF (SKIPPED: ref unavailable)"
  printf '   SKIP: %s does not exist locally; a full clone / origin/main is needed.\n' "$BASE_REF"
  skip "claim Status transitions vs $BASE_REF (SKIP: ref unavailable)"
fi

run_gate "Lean/Go refinement alignment (read-only)" \
  "rc=0; 'refinement check passed'" "$REPO_ROOT" \
  python3 scripts/check_refinement.py --lean proofs/Specification/System.lean --go internal/

run_gate "traceability: modules, theorem symbols, runtime tests (read-only)" \
  "rc=0; 'Traceability validation passed'" "$REPO_ROOT" \
  bash scripts/ci/validate_formal_traceability.sh

run_gate "generated claim-boundary currency (read-only --check)" \
  "rc=0; 'formal claim boundary check passed'" "$REPO_ROOT" \
  python3 scripts/ci/generate_formal_claim_boundary.py --check

if ((SKIP_BUILD)); then
  next_step "lean build LeanFormalization (SKIPPED: --skip-build)"
  printf '   SKIP: --skip-build was given; static gates above are unaffected.\n'
  skip "lean build LeanFormalization (SKIP: --skip-build)"
elif [[ ! -d proofs/.lake/packages/mathlib ]]; then
  next_step "lean build LeanFormalization (SKIPPED: clean build / network needed)"
  printf '   SKIP: proofs/.lake/packages/mathlib is absent; building would fetch\n'
  printf '         packages (clean build/network), which this read-only script does not do.\n'
  skip "lean build LeanFormalization (SKIP: needs clean build/CI/network)"
else
  run_gate "lean build LeanFormalization (proofs/; writes only gitignored proofs/.lake)" \
    "rc=0; 'Build completed successfully'" "$REPO_ROOT/proofs" \
    lake build LeanFormalization
fi

next_step "summary"
printf '%s\n' "${STATUS_LINES[@]}"
printf '\nNot run by this script (need clean build / CI / network / regenerated probe):\n'
cat <<'EOF'
  - make audit-ready-check: regenerates results/proofs/axiom_probe.json and runs
    check_status_trust, check_doc_provenance, check_theorem_runtime_consistency,
    check_claim_transition_log, check_refinement_coverage, check_claim_scope_citations,
    and check_claim_counts; expects a clean tree.
  - check_status_trust.py --axiom-probe results/proofs/axiom_probe.json (needs the regenerated probe).
  - check_doc_provenance.py (needs audited commit e6f6ce6eb0af893ea01ef33ec2cb21da08fd1c27
    in a full clone).
  - cold lake build with an empty proofs/.lake and package fetching (network).
  - GitHub Actions / CI jobs (verify-proofs, verify-formal-proofs, full-validation-pr-gate).
  - runtime Go tests, benchmarks, and live measurements.
  - #print axioms per theorem / a fresh axiom probe (the text scan is not an axiom probe).
EOF

printf '\nREVIEW REPRO: PASS (%d steps executed; skips recorded)\n' "$STEP_N"
exit 0