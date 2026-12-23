"""Unit tests for per-rep combined_tps emission in the WAN summary (#717).

Run: python3 -m unittest benchmarks.test_wan_summary  (from repo root).
"""
import importlib.util
import unittest
from pathlib import Path

_spec = importlib.util.spec_from_file_location(
    "wan_distributed_2500", Path(__file__).with_name("wan_distributed_2500.py"))
wan = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(wan)


class TestPerRepCombinedTps(unittest.TestCase):
    def test_ok_rep_matches_aggregate_formula(self):
        row = {"status": "ok", "wall_seconds": 3.0}
        self.assertAlmostEqual(wan.per_rep_combined_tps(row, 2500, 3), 2500.0)

    def test_non_ok_rep_is_blank(self):
        row = {"status": "partial", "wall_seconds": 3.0}
        self.assertEqual(wan.per_rep_combined_tps(row, 2500, 3), "")

    def test_zero_wall_is_blank(self):
        row = {"status": "ok", "wall_seconds": 0}
        self.assertEqual(wan.per_rep_combined_tps(row, 2500, 3), "")

    def test_missing_wall_is_blank(self):
        self.assertEqual(wan.per_rep_combined_tps({"status": "ok"}, 2500, 3), "")


if __name__ == "__main__":
    unittest.main()
