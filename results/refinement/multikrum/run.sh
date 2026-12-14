#!/usr/bin/env bash
# Re-execute the Multi-Krum Go<->Lean bridge and diff against the pinned
# expected outputs. Exits non-zero on any mismatch.
#
# Requirements: Go (module toolchain) and Lean 4.30.0-rc2 with Mathlib built
# (the repo's proofs/.lake). ~seconds with a warm build; the first `lake build`
# of a clean checkout is minutes.
set -euo pipefail

PKG_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$PKG_DIR/../../.." && pwd)"
cd "$ROOT"

fail() { echo "FAIL: $*" >&2; exit 1; }

echo "== 1. Go: repo correspondence tests (independent hardcoded Lean vectors) =="
go test ./internal -run 'TestMultiKrumLeanCorrespondence' -count=1
go test ./internal -run 'TestMultiKrumLeanCorrespondence_GeneralM' -count=1
go test ./internal -run 'TestMultiKrumSelect_Differential' -count=1
go test ./internal -run 'TestMultiKrumSelect_DifferentialTieHeavy' -count=1

echo
echo "== 2. Go entrypoint: internal/multikrum.go on the pinned inputs =="
TMP_GO="$ROOT/results/refinement/.multikrum_go_output.json"
go run ./results/refinement/multikrum/cmd > "$TMP_GO"
# Fail-closed on mismatch. Two traps this avoids: (1) under `set -e` a failing
# `diff` inside an AND-OR list does NOT abort the script -- bash honours -e only
# for the list's last command -- so the earlier `diff && echo` form printed PASS
# on a mismatch and the runner could not fail at all; (2) git's autocrlf makes
# the checked-in expected files CRLF in a Windows working tree while the freshly
# generated files are LF, so `--strip-trailing-cr` keeps this a content pin.
diff -u --strip-trailing-cr "$PKG_DIR/expected/go_output.json" "$TMP_GO" \
  || { echo "FAIL: expected/go_output.json does not match the pinned output" >&2; exit 1; }
echo "go_output.json matches (sha256 $(sha256sum "$TMP_GO" | cut -d' ' -f1))"
rm -f "$TMP_GO"

echo
echo "== 3. Lean: lake build Refinement.MultiKrum =="
( cd proofs && lake build Refinement.MultiKrum 2>&1 \
  | sed -E 's/\([0-9]+ jobs\)/(N jobs)/' | tail -2 )

echo
echo "== 4. Lean: bridge file (checks + axiom provenance + pinned scores) =="
TMP_LEAN="$ROOT/results/refinement/.multikrum_lean_output.txt"
( cd proofs && lake env lean ../results/refinement/multikrum/Lean/Bridge.lean 2>&1 \
  | grep -v '^warning:' ) > "$TMP_LEAN"
diff -u --strip-trailing-cr "$PKG_DIR/expected/lean_output.txt" "$TMP_LEAN" \
  || { echo "FAIL: expected/lean_output.txt does not match the pinned output" >&2; exit 1; }
echo "lean_output.txt matches"
rm -f "$TMP_LEAN"

echo
echo "PASS: Multi-Krum bridge reproducible"