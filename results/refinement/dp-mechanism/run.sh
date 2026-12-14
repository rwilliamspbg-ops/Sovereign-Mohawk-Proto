#!/usr/bin/env bash
# Re-execute the Gaussian-mechanism Go<->Lean bridge and diff against the pinned
# expected outputs. Exits non-zero on any mismatch.
#
# Requirements: Go (module toolchain) and, for step 3, Lean 4 with Mathlib built
# (the repo's proofs/.lake). Step 3 needs lake and a built Mathlib; in a bare
# worktree with no .lake it cannot run, which is expected and is not a failure of
# this package. Steps 1, 2 and 4 are Go + Python only.
set -euo pipefail

PKG_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$PKG_DIR/../../.." && pwd)"
cd "$ROOT"

fail() { echo "FAIL: $*" >&2; exit 1; }

echo "== 1. Go: repo correspondence test (hardcoded Lean vectors) =="
go test ./internal/dpmechanism \
  -run 'TestGaussianRDPMatchesLeanMechanismBound|TestGaussianNoiseMultiplierMatchesLeanRows|TestGaussianRDPRejectsVarianceForSigma' \
  -count=1

echo
echo "== 2. Go entrypoint: internal/dpmechanism on the pinned rows =="
TMP_GO="$ROOT/results/refinement/.dp_go_output.json"
go run ./results/refinement/dp-mechanism/cmd > "$TMP_GO"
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
echo "== 3. Lean bridge: lake env lean Lean/Bridge.lean =="
TMP_LEAN="$ROOT/results/refinement/.dp_lean_output.txt"
( cd proofs && lake env lean ../results/refinement/dp-mechanism/Lean/Bridge.lean 2>&1 \
  | grep -v '^warning:' ) > "$TMP_LEAN"
diff -u --strip-trailing-cr "$PKG_DIR/expected/lean_output.txt" "$TMP_LEAN" \
  || { echo "FAIL: expected/lean_output.txt does not match the pinned output" >&2; exit 1; }
echo "lean_output.txt matches"
rm -f "$TMP_LEAN"

echo
echo "== 4. Cross-check: Go JSON vs Lean lines (rdp + noise multiplier) =="
# cd into the package and pass relative paths: on Windows git-bash a native
# python3 cannot open an MSYS /c/... path, but it can open a path relative to
# the (translated) working directory.
( cd "$PKG_DIR" && python3 - expected/go_output.json expected/lean_output.txt <<'PY'
# This is the point of the package: it does not merely pin both sides, it
# asserts they AGREE, row by row, on the two mechanism quantities. The Go side
# is exact-rational (big.Rat) text; the Lean side is exact-rational text too.
import json
import sys
from fractions import Fraction

go_path, lean_path = sys.argv[1], sys.argv[2]

doc = json.load(open(go_path, encoding="utf-8"))
if doc.get("package") != "dp-mechanism":
    sys.exit("FAIL: unexpected package %r" % (doc.get("package"),))
if doc.get("matrix_row") != 50:
    sys.exit("FAIL: unexpected matrix_row %r" % (doc.get("matrix_row"),))

lean = {}
with open(lean_path, encoding="utf-8") as fh:
    for line in fh:
        line = line.strip()
        if not line:
            continue
        fields = dict(kv.split("=", 1) for kv in line.split())
        lean[(fields["sensitivity"], fields["sigma"], fields["alpha"])] = fields

# The pinned row order is fixed; a reordered Go output must not pass silently.
pinned_order = [("1", "1", "10"), ("3", "2", "2"), ("2", "4", "4"), ("1", "2", "8")]
got_order = [(r["sensitivity"], r["sigma"], r["alpha"]) for r in doc["rows"]]
if got_order != pinned_order:
    sys.exit("FAIL: Go row order %r != pinned %r" % (got_order, pinned_order))
if len(lean) != len(pinned_order):
    sys.exit("FAIL: lean_output.txt has %d rows, expected %d" % (len(lean), len(pinned_order)))

bad = []
for r in doc["rows"]:
    key = (r["sensitivity"], r["sigma"], r["alpha"])
    if key not in lean:
        bad.append("row %r: absent from lean_output.txt" % (key,))
        continue
    l = lean[key]

    # rdp = alpha * Delta^2 / (2 * sigma^2). On these four rows it is always a
    # dyadic rational, so the Go exact rational must equal the Lean rational
    # exactly -- string comparison of reduced fractions, no tolerance.
    go_rdp = Fraction(r["rdp"])
    lean_rdp = Fraction(l["rdp"])
    if go_rdp != lean_rdp:
        bad.append("row %r: rdp Go=%s != Lean=%s" % (key, go_rdp, lean_rdp))

    # noise_multiplier = sigma / Delta. Go returns a float64, so on row (3,2,2)
    # it is the exact rational of the float64 nearest 2/3 (2/3 is not dyadic).
    # Agreement is still exact rational equality -- against the Lean rational, or
    # against its float64 image -- with no tolerance.
    go_nm = Fraction(r["noise_multiplier"])
    lean_nm = Fraction(l["noise_multiplier"])
    lean_nm_f64 = Fraction(float(lean_nm))
    if go_nm not in (lean_nm, lean_nm_f64):
        bad.append("row %r: noise_multiplier Go=%s != Lean=%s (float64 %s)"
                   % (key, go_nm, lean_nm, lean_nm_f64))

    print("  (%s,%s,%s): rdp %s == %s; noise %s == %s [float64 %s]"
          % (key[0], key[1], key[2], go_rdp, lean_rdp, go_nm, lean_nm, lean_nm_f64))

if bad:
    for b in bad:
        print("MISMATCH: " + b, file=sys.stderr)
    sys.exit(1)

print("cross-check OK: %d/%d rows agree between go_output.json and lean_output.txt "
      "(rdp exact; noise_multiplier exact up to the float64 transport of sigma/Delta)"
      % (len(doc["rows"]), len(doc["rows"])))
PY
)

echo
echo "PASS: dp-mechanism bridge reproducible"
