import sys
import numpy as np

sys.path.insert(0, r"C:\Users\rwill\Sovereign-Mohawk-Proto\benchmarks\cifar10_byzantine")
import harness as h

rng = np.random.default_rng(0)
# 7 updates: 5 clean, 1 NaN, 1 zero-norm
deltas = [rng.standard_normal(64) for _ in range(5)]
deltas.append(np.full(64, np.nan))
deltas.append(np.zeros(64))

agg, sel = h.multikrum(deltas, f=1, m=3)
print("sanitized: agg finite:", bool(np.all(np.isfinite(agg))), "sel:", sel,
      "sel subset of clean idx:", set(sel) <= {0, 1, 2, 3, 4})
assert np.all(np.isfinite(agg)), "agg not finite after sanitize"
assert set(sel) <= {0, 1, 2, 3, 4}, f"sel not remapped to clean idx: {sel}"

# all-finite path unchanged (bit-identical behaviour)
agg2, sel2 = h.multikrum(deltas[:5], f=1, m=3)
print("clean path: agg finite:", bool(np.all(np.isfinite(agg2))), "sel:", sel2)
assert np.all(np.isfinite(agg2))

# fallback path: too few valid updates (2 valid, f=2 -> need 2f+1=5)
agg3, sel3 = h.multikrum([deltas[0], deltas[1], np.full(64, np.nan)], f=2, m=1)
print("fallback(too few): agg finite:", bool(np.all(np.isfinite(agg3))), "sel:", sel3)
print("GUARD TEST PASSED")
