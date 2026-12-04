#!/usr/bin/env bash
# Re-execute the PQC oracle-trace / dual-signature migration Go<->Lean bridge
# and diff against pinned expected outputs. Exits non-zero on any mismatch.
set -euo pipefail

PKG_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$PKG_DIR/../../.." && pwd)"
cd "$ROOT"

echo "== 1. Go: repo dual-signature migration tests =="
go test ./test -run 'TestMigrationSigningDigestFieldSensitivity' -count=1
go test ./test -run 'TestUtilityCoinDualSignatureMigrationCryptographic' -count=1

echo
echo "== 2. Go entrypoint: internal/token dual-signature gate =="
TMP_GO="$ROOT/results/refinement/.pqc_go_output.json"
go run ./results/refinement/pqc-oracle-trace/cmd > "$TMP_GO"
diff -u "$PKG_DIR/expected/go_output.json" "$TMP_GO" \
  && echo "go_output.json matches (sha256 $(sha256sum "$TMP_GO" | cut -d' ' -f1))"
rm -f "$TMP_GO"

echo
echo "== 3. Lean: lake build LeanFormalization.PQCOracleMigration =="
( cd proofs && lake build LeanFormalization.PQCOracleMigration 2>&1 \
  | sed -E 's/\([0-9]+ jobs\)/(N jobs)/' | tail -1 )

echo
echo "== 4. Lean: bridge file (theorems + encoding window + axioms) =="
TMP_LEAN="$ROOT/results/refinement/.pqc_lean_output.txt"
( cd proofs && lake env lean ../results/refinement/pqc-oracle-trace/Lean/Bridge.lean 2>&1 \
  | grep -v '^warning:' ) > "$TMP_LEAN"
diff -u "$PKG_DIR/expected/lean_output.txt" "$TMP_LEAN" \
  && echo "lean_output.txt matches"
rm -f "$TMP_LEAN"

echo
echo "PASS: PQC oracle-trace bridge reproducible"