"""Unit tests for full_suite assertion-driven status logic (#685 follow-up).

Run: python3 -m unittest benchmarks.test_full_suite  (from repo root, with
benchmarks/ on sys.path) or: python3 benchmarks/test_full_suite.py
These tests exercise only the pure assessment/sanitize/tc-gating logic; they
do not run benchmarks, ssh, or sudo tc.
"""
import importlib.util
import json
import math
import unittest
from pathlib import Path
from types import SimpleNamespace
from unittest import mock

_spec = importlib.util.spec_from_file_location(
    "full_suite", Path(__file__).with_name("full_suite.py"))
full_suite = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(full_suite)


def tc_args(**kw):
    base = dict(allow_tc=False, ssh_host="", tc_interface="", tc_dst="",
                virtual=10, rounds=1, reps=3)
    base.update(kw)
    return SimpleNamespace(**base)


class TestAssessFaultLevels(unittest.TestCase):
    def test_none_zero_success_is_partial_not_ok(self):
        # Regression (#685 Area I): 0/5 successful at fault=none was "ok".
        levels = [{"fault": "none", "rounds": 5, "successful_rounds": 0,
                   "failed_rounds": 5}]
        self.assertEqual(full_suite.assess_fault_levels(levels), "partial")

    def test_none_all_success_is_ok(self):
        levels = [{"fault": "none", "rounds": 200, "successful_rounds": 200,
                   "failed_rounds": 0},
                  {"fault": "corruption", "rounds": 200,
                   "successful_rounds": 0, "failed_rounds": 200}]
        self.assertEqual(full_suite.assess_fault_levels(levels), "ok")

    def test_missing_levels_is_gap(self):
        self.assertEqual(full_suite.assess_fault_levels([]), "gap")
        self.assertEqual(full_suite.assess_fault_levels(None), "gap")


class TestAssessConditions(unittest.TestCase):
    def test_all_conditions_full_reps_ok(self):
        rows = [{"status": "ok", "n_ok": 3, "combined_tps": 2000.0}] * 4
        self.assertEqual(full_suite.assess_conditions(rows, 3), "ok")

    def test_partial_reps_not_ok(self):
        rows = [{"status": "ok", "n_ok": 2, "combined_tps": 2000.0}]
        self.assertEqual(full_suite.assess_conditions(rows, 3), "partial")

    def test_gap_condition_not_ok(self):
        rows = [{"status": "gap", "n_ok": None, "combined_tps": None}]
        self.assertEqual(full_suite.assess_conditions(rows, 3), "partial")


class TestAssessLiveAggregator(unittest.TestCase):
    def _data(self, robust_count=1):
        return {"all_match_gate": True, "robust_count": robust_count,
                "configs": [
                    {"f": 0, "expected_blocks_above_gate": False,
                     "robust": False, "matches_gate": True},
                    {"f": 10, "expected_blocks_above_gate": False,
                     "robust": True, "matches_gate": True},
                    {"f": 50, "expected_blocks_above_gate": True,
                     "robust": False, "matches_gate": True}]}

    def test_exact_robust_count_ok(self):
        self.assertEqual(full_suite.assess_live_aggregator(self._data()), "ok")

    def test_inflated_robust_count_partial(self):
        self.assertEqual(
            full_suite.assess_live_aggregator(self._data(robust_count=2)),
            "partial")

    def test_gate_mismatch_partial(self):
        d = self._data()
        d["all_match_gate"] = False
        self.assertEqual(full_suite.assess_live_aggregator(d), "partial")


class TestAssessRobustRows(unittest.TestCase):
    def test_f_positive_all_robust_ok(self):
        rows = [{"f": 0, "robust": False}, {"f": 2, "robust": True,
                                           "krum_selected_malicious": 0}]
        self.assertEqual(full_suite.assess_robust_rows(rows), "ok")

    def test_nonrobust_row_partial(self):
        rows = [{"f": 2, "robust": False, "krum_selected_malicious": 0}]
        self.assertEqual(full_suite.assess_robust_rows(rows), "partial")


class TestSanitize(unittest.TestCase):
    def test_nan_inf_hostname_removed_strict_json(self):
        out = full_suite.sanitize({"hostname": "host1", "a": float("nan"),
                                   "b": [float("inf"), 1.5]})
        self.assertEqual(out, {"a": None, "b": [None, 1.5]})
        json.dumps(out, allow_nan=False)  # must not raise
        self.assertFalse(math.isnan(out["b"][1]))


class TestTcGating(unittest.TestCase):
    def test_tc_refused_without_allow_flag(self):
        args = tc_args(ssh_host="h", tc_interface="eth0", tc_dst="192.0.2.1/32")
        self.assertFalse(full_suite._tc_configured(args))
        self.assertFalse(full_suite._tc_apply(args, "30ms", "1%", "100mbit"))

    def test_tc_refused_without_target(self):
        self.assertFalse(full_suite._tc_configured(tc_args(allow_tc=True)))

    def test_compression_bw_fail_closed_when_tc_fails(self):
        # B must not run the harness (and report bandwidth numbers) for a
        # tc condition that was never applied.
        with mock.patch.object(full_suite, "_tc_apply", return_value=False), \
                mock.patch.object(full_suite, "_tc_clear", return_value=False), \
                mock.patch.object(full_suite, "_run_harness") as harness:
            out = full_suite.test_compression_bw(tc_args())
        harness.assert_not_called()
        self.assertEqual(out["status"], "partial")
        self.assertTrue(all(r["status"] == "gap" for r in out["results"]))



def zk_net_artifact(net="wan", rtt=80, **over):
    data = {"net": net, "rtt_ms": rtt, "all_passed": True,
            "timing_scope": "accept_timing is transport+verify only",
            "accept_timing": {"n": 7, "mean_ms": 81.6},
            "prove_timing": {"n": 7, "mean_ms": 30.0},
            "end_to_end_timing": {"n": 7, "mean_ms": 111.6},
            "checks": [{"name": n, "passed": True}
                       for n in sorted(full_suite.ZK_NET_EXPECTED_CHECKS)]}
    data.update(over)
    return data


class TestAssessZkNetworkMode(unittest.TestCase):
    def test_matching_all_passed_artifact_ok(self):
        self.assertEqual(
            full_suite.assess_zk_network_mode(zk_net_artifact(), "wan", 80), "ok")
        self.assertEqual(
            full_suite.assess_zk_network_mode(
                zk_net_artifact(net="lan", rtt=0), "lan", 0), "ok")

    def test_missing_artifact_is_gap_not_ok(self):
        # Regression (#696): exit 0 + missing artifact showed mode "ok", 0/0.
        self.assertEqual(full_suite.assess_zk_network_mode({}, "wan", 80), "gap")
        self.assertEqual(full_suite.assess_zk_network_mode(None, "wan", 80), "gap")

    def test_all_passed_false_is_partial(self):
        self.assertEqual(
            full_suite.assess_zk_network_mode(
                zk_net_artifact(all_passed=False), "wan", 80), "partial")

    def test_mode_or_rtt_mismatch_is_partial(self):
        # A stale LAN artifact must not satisfy a WAN request (and vice versa).
        self.assertEqual(
            full_suite.assess_zk_network_mode(
                zk_net_artifact(net="lan", rtt=0), "wan", 80), "partial")
        self.assertEqual(
            full_suite.assess_zk_network_mode(
                zk_net_artifact(rtt=120), "wan", 80), "partial")

    def test_failed_or_missing_check_is_partial(self):
        data = zk_net_artifact()
        data["checks"][0]["passed"] = False
        self.assertEqual(
            full_suite.assess_zk_network_mode(data, "wan", 80), "partial")
        data = zk_net_artifact()
        data["checks"] = [c for c in data["checks"]
                          if c["name"] != "fail_closed_oversized_length_prefix"]
        self.assertEqual(
            full_suite.assess_zk_network_mode(data, "wan", 80), "partial")

    def test_wrong_repetition_count_is_partial(self):
        data = zk_net_artifact()
        data["accept_timing"]["n"] = 1
        self.assertEqual(
            full_suite.assess_zk_network_mode(data, "wan", 80), "partial")


class TestAssessZkRigor(unittest.TestCase):
    def test_ok_only_when_assertions_pass(self):
        good = {"all_passed": True, "soundness": [{"passed": True}],
                "prove": {"mean_ms": 1.0}, "verify": {"mean_ms": 0.5}}
        self.assertEqual(full_suite.assess_zk_rigor(good), "ok")
        self.assertEqual(full_suite.assess_zk_rigor({}), "gap")
        bad = dict(good, all_passed=False)
        self.assertEqual(full_suite.assess_zk_rigor(bad), "partial")


if __name__ == "__main__":
    unittest.main()
