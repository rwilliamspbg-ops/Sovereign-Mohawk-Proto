#!/usr/bin/env bash
# Re-execute the seeded ZK weight-update Go<->Lean bridge and diff against
# pinned expected outputs. Exits non-zero on any mismatch.
set -euo pipefail

PKG_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$PKG_DIR/../../.." && pwd)"
cd "$ROOT"

echo "== 1. Go: repo golden-vector + circuit cross-path tests =="
go test ./internal -run 'TestSeededDerivationGoldenVectors|TestSeededLegacyDerivationVectors' -count=1
go test ./internal -run 'TestSeededCircuitMatchesHostDerivation|TestSeededCircuitRejectsTamperedDerivation' -count=1

echo
echo "== 2. Go entrypoint: internal/zkweight_seeded_derivation.go + circuit mapping =="
TMP_GO="$ROOT/results/refinement/.seeded_go_output.json"
go run ./results/refinement/seeded-zk-weight/cmd > "$TMP_GO"
diff -u "$PKG_DIR/expected/go_output.json" "$TMP_GO" \
  && echo "go_output.json matches (sha256 $(sha256sum "$TMP_GO" | cut -d' ' -f1))"
rm -f "$TMP_GO"

echo
echo "== 3. Lean: lake build LeanFormalization.SeededWeightUpdate =="
( cd proofs && lake build LeanFormalization.SeededWeightUpdate 2>&1 \
  | sed -E 's/\([0-9]+ jobs\)/(N jobs)/' | tail -1 )

echo
echo "== 4. Lean: bridge file (window instantiations + axiom provenance) =="
TMP_LEAN="$ROOT/results/refinement/.seeded_lean_output.txt"
( cd proofs && lake env lean ../results/refinement/seeded-zk-weight/Lean/Bridge.lean 2>&1 \
  | grep -v '^warning:' ) > "$TMP_LEAN"
diff -u "$PKG_DIR/expected/lean_output.txt" "$TMP_LEAN" \
  && echo "lean_output.txt matches"
rm -f "$TMP_LEAN"

echo
echo "PASS: seeded ZK weight-update bridge reproducible"