#!/usr/bin/env bash
# Measure BFT simulation rounds and report modeled bytes plus measured Joules
# when a RAPL counter is available. On platforms without a usable energy
# counter the script still exits successfully and reports energy_source=unavailable.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
out="${1:-$root/test-results/bft-bounds/bft-bounds.json}"
iterations="${ITERATIONS:-5000}"

mkdir -p "$(dirname "$out")"
cd "$root"
go run ./cmd/bftbench -iterations "$iterations" -out "$out"

python3 - "$out" <<'PY'
import json
import sys

with open(sys.argv[1], encoding="utf-8") as f:
    r = json.load(f)

print(f"rounds={r['rounds']} bytes/op={r['bytes_per_round']} bytes_total={r['bytes_total']}")
print(f"ns/op={r['ns_per_round']:.3f} chernoff_bound={r['chernoff_bound']:.6g}")
print(f"energy_source={r['energy_source']}")
if r.get("joules_per_round") is not None:
    print(f"joules/op={r['joules_per_round']:.9g}")
    print(f"bytes/joule={r['bytes_per_joule']:.6g}")
else:
    print("joules/op=unavailable (no usable hardware energy counter)")
PY