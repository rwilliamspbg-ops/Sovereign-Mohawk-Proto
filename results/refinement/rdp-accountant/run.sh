#!/usr/bin/env bash
# Re-execute the RDP accountant Go<->Lean bridge and diff against pinned
# expected outputs. Exits non-zero on any mismatch.
set -euo pipefail

PKG_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$PKG_DIR/../../.." && pwd)"
cd "$ROOT"

fail() { echo "FAIL: $*" >&2; exit 1; }

echo "== 1. Go: repo correspondence test (hardcoded Lean vectors) =="
go test ./test -run 'TestRDPAccountantLeanCorrespondence' -count=1

echo
echo "== 2. Go entrypoint: internal/rdp_accountant.go on the pinned ledgers =="
TMP_GO="$ROOT/results/refinement/.rdp_go_output.json"
go run ./results/refinement/rdp-accountant/cmd > "$TMP_GO"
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
echo "== 3. Lean: lake build Refinement.RDPAccountant =="
( cd proofs && lake build Refinement.RDPAccountant 2>&1 \
  | sed -E 's/\([0-9]+ jobs\)/(N jobs)/' | tail -1 )

echo
echo "== 4. Lean: bridge file (pinned rationals + axiom provenance) =="
TMP_LEAN="$ROOT/results/refinement/.rdp_lean_output.txt"
( cd proofs && lake env lean ../results/refinement/rdp-accountant/Lean/Bridge.lean 2>&1 \
  | grep -v '^warning:' ) > "$TMP_LEAN"
diff -u --strip-trailing-cr "$PKG_DIR/expected/lean_output.txt" "$TMP_LEAN" \
  || { echo "FAIL: expected/lean_output.txt does not match the pinned output" >&2; exit 1; }
echo "lean_output.txt matches"
rm -f "$TMP_LEAN"

echo
echo "PASS: RDP accountant bridge reproducible"