"""Unit tests for full_suite assertion-driven status logic (#685 follow-up).

Run: python3 -m unittest benchmarks.test_full_suite  (from repo root, with
benchmarks/ on sys.path) or: python3 benchmarks/test_full_suite.py
These tests exercise only the pure assessment/sanitize/tc-gating logic; they
do not run benchmarks, ssh, or sudo tc.
"""
import importlib.util
import csv
import json
import math
import os
import shutil
import statistics
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path
from types import SimpleNamespace
from unittest import mock

_spec = importlib.util.spec_from_file_location(
    "full_suite", Path(__file__).with_name("full_suite.py"))
full_suite = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(full_suite)

_spec = importlib.util.spec_from_file_location(
    "rerun_log", Path(__file__).with_name("rerun_log.py"))
rerun_log = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(rerun_log)

_spec = importlib.util.spec_from_file_location(
    "check_benchmark_evidence",
    Path(__file__).resolve().parent.parent / "scripts" / "ci" / "check_benchmark_evidence.py")
check_benchmark_evidence = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(check_benchmark_evidence)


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


def zk_rigor_artifact(**over):
    data = {"all_passed": True,
            "soundness": [{"name": n, "passed": True}
                          for n in sorted(full_suite.ZK_RIGOR_EXPECTED_CHECKS)],
            "prove": {"n": 7, "mean_ms": 30.0},
            "verify": {"n": 7, "mean_ms": 0.5}}
    data.update(over)
    return data


class TestAssessZkRigor(unittest.TestCase):
    def test_ok_only_when_assertions_pass(self):
        self.assertEqual(full_suite.assess_zk_rigor(zk_rigor_artifact()), "ok")
        self.assertEqual(full_suite.assess_zk_rigor({}), "gap")
        self.assertEqual(full_suite.assess_zk_rigor(None), "gap")
        self.assertEqual(
            full_suite.assess_zk_rigor(zk_rigor_artifact(all_passed=False)),
            "partial")

    def test_dropped_check_is_partial_despite_all_passed(self):
        # Regression (#706 review): any non-empty all-passed list was ok;
        # a dropped soundness check hid behind all_passed=true.
        data = zk_rigor_artifact()
        data["soundness"] = [c for c in data["soundness"]
                             if c["name"] != "fail_closed_empty"]
        self.assertEqual(full_suite.assess_zk_rigor(data), "partial")
        self.assertEqual(
            full_suite.assess_zk_rigor(
                zk_rigor_artifact(soundness=[{"passed": True}])),
            "partial")

    def test_wrong_repetition_count_is_partial(self):
        data = zk_rigor_artifact()
        data["prove"]["n"] = 1
        self.assertEqual(full_suite.assess_zk_rigor(data), "partial")


class TestMalformedArtifacts(unittest.TestCase):
    """Assessors must return partial/gap on malformed shapes, never raise
    (outer except would lose both modes with an opaque reason)."""

    def test_zk_network_malformed_shapes(self):
        for mutate in (
                lambda d: d.update(checks=["not-a-dict"]),
                lambda d: d.update(checks=[None]),
                lambda d: d.update(accept_timing=[1, 2]),
                lambda d: d.update(prove_timing="fast"),
                lambda d: d.update(end_to_end_timing=None),
                lambda d: d.update(accept_timing=None),
        ):
            data = zk_net_artifact()
            mutate(data)
            self.assertEqual(
                full_suite.assess_zk_network_mode(data, "wan", 80), "partial")
        self.assertEqual(
            full_suite.assess_zk_network_mode([], "wan", 80), "gap")
        self.assertEqual(
            full_suite.assess_zk_network_mode("junk", "wan", 80), "gap")

    def test_zk_rigor_malformed_shapes(self):
        for mutate in (
                lambda d: d.update(soundness=[42]),
                lambda d: d.update(prove=[30.0]),
                lambda d: d.update(verify=None),
        ):
            data = zk_rigor_artifact()
            mutate(data)
            self.assertEqual(full_suite.assess_zk_rigor(data), "partial")

    def test_timing_n_checked_on_all_timings(self):
        data = zk_net_artifact()
        data["prove_timing"]["n"] = 3
        self.assertEqual(
            full_suite.assess_zk_network_mode(data, "wan", 80), "partial")
        data = zk_net_artifact()
        data["end_to_end_timing"]["mean_ms"] = -1.0
        self.assertEqual(
            full_suite.assess_zk_network_mode(data, "wan", 80), "partial")


class TestFreshArtifact(unittest.TestCase):
    def test_stale_artifact_deleted_pre_run(self):
        # Regression (#706 review): bench exits 0 without writing -> stale
        # artifact assessed ok. Deleting pre-run makes missing = gap.
        import tempfile
        with tempfile.TemporaryDirectory() as td:
            artifact = Path(td) / "zk-net-wan-latest.json"
            artifact.write_text(json.dumps(zk_net_artifact()))
            full_suite._fresh_artifact(artifact)
            self.assertFalse(artifact.exists())
            full_suite._fresh_artifact(artifact)  # missing is fine




class TestSummarizeVariance(unittest.TestCase):
    def test_known_statistics_and_p90_convention(self):
        v = full_suite.summarize_variance([10, 20, 30, 40])
        self.assertEqual(v["n"], 4)
        self.assertEqual(v["min"], 10)
        self.assertEqual(v["median"], 25)
        self.assertEqual(v["max"], 40)
        self.assertEqual(v["p90"], 40)  # sorted[round(0.9*3)] = sorted[3]
        self.assertAlmostEqual(v["stdev"], statistics.stdev([10, 20, 30, 40]))

    def test_empty_is_n0_not_fabricated_zero(self):
        v = full_suite.summarize_variance([])
        self.assertEqual(v["n"], 0)
        for k in ("min", "median", "p90", "max", "stdev"):
            self.assertIsNone(v[k], k)

    def test_single_value_has_undefined_stdev(self):
        v = full_suite.summarize_variance([7])
        self.assertEqual(v["n"], 1)
        self.assertEqual(v["min"], 7)
        self.assertEqual(v["max"], 7)
        self.assertIsNone(v["stdev"])

    def test_non_finite_values_are_dropped(self):
        v = full_suite.summarize_variance([1, float("nan"), float("inf"), 3])
        self.assertEqual(v["n"], 2)
        self.assertEqual(v["min"], 1)
        self.assertEqual(v["max"], 3)


class TestABPerRepRetention(unittest.TestCase):
    def _args(self, virtual=100, rounds=3, reps=3):
        return SimpleNamespace(virtual=virtual, rounds=rounds, reps=reps)

    def test_per_rep_and_variance_emitted(self):
        with tempfile.TemporaryDirectory() as td:
            out = Path(td)
            (out / "rep-00.json").write_text(json.dumps(
                {"rep": 0, "status": "ok", "wall_seconds": 2.0}))
            (out / "rep-01.json").write_text(json.dumps(
                {"rep": 1, "status": "ok", "wall_seconds": 4.0}))
            report = {"n_ok": 2, "n_reps": 2,
                      "combined_throughput_nodes_per_second": {"median": 75.0}}
            r = full_suite._ab_condition(out, report, self._args(),
                                        "30ms/1%/100mbit", 2)
            self.assertEqual(r["status"], "ok")
            self.assertEqual([x["combined_tps"] for x in r["per_rep"]], [150.0, 75.0])
            self.assertEqual(r["variance"]["n"], 2)
            self.assertEqual(r["variance"]["min"], 75.0)
            self.assertEqual(r["variance"]["max"], 150.0)

    def test_partial_rep_is_partial_and_excluded_from_variance(self):
        with tempfile.TemporaryDirectory() as td:
            out = Path(td)
            (out / "rep-00.json").write_text(json.dumps(
                {"rep": 0, "status": "ok", "wall_seconds": 2.0}))
            (out / "rep-01.json").write_text(json.dumps(
                {"rep": 1, "status": "partial", "wall_seconds": 2.0}))
            report = {"n_ok": 1, "n_reps": 2,
                      "combined_throughput_nodes_per_second": {"median": 150.0}}
            r = full_suite._ab_condition(out, report, self._args(),
                                        "30ms/1%/100mbit", 2)
            self.assertEqual(r["status"], "partial")
            self.assertIsNone(r["per_rep"][1]["combined_tps"])
            self.assertEqual(r["variance"]["n"], 1)
            self.assertIsNone(r["variance"]["stdev"])

    def test_missing_per_rep_files_is_partial(self):
        with tempfile.TemporaryDirectory() as td:
            report = {"n_ok": 2, "n_reps": 2,
                      "combined_throughput_nodes_per_second": {"median": 100.0}}
            r = full_suite._ab_condition(Path(td), report, self._args(),
                                        "30ms/1%/100mbit", 2)
            self.assertEqual(r["status"], "partial")
            self.assertEqual(r["variance"]["n"], 0)


class TestSnapshotMetadata(unittest.TestCase):
    def test_fields_and_stale_after(self):
        f = full_suite._snapshot_fields(
            "abc123", "git", "2026-01-01T00:00:00+00:00", 24)
        self.assertEqual(f["commit"], "abc123")
        self.assertEqual(f["commit_source"], "git")
        self.assertEqual(f["snapshot_schema"], full_suite.SNAPSHOT_SCHEMA)
        self.assertEqual(f["snapshot_max_age_hours"], 24)
        self.assertEqual(f["stale_after_utc"], "2026-01-02T00:00:00+00:00")

    def test_resolve_commit_precedence_arg_over_env(self):
        args = SimpleNamespace(commit="deadbeef")
        with mock.patch.dict(os.environ, {"SMP_BENCH_COMMIT": "envsha"}):
            self.assertEqual(full_suite._resolve_commit(args), ("deadbeef", "arg"))

    def test_resolve_commit_env_over_git(self):
        args = SimpleNamespace(commit="")
        with mock.patch.dict(os.environ, {"SMP_BENCH_COMMIT": "envsha"}):
            self.assertEqual(full_suite._resolve_commit(args), ("envsha", "env"))

    def test_render_summary_includes_snapshot_only_with_schema(self):
        base = {
            "matrix": {}, "gaps": {},
            "generated_utc": "2026-01-01T00:00:00+00:00",
            "commit": "abc123", "commit_source": "git",
            "snapshot_schema": full_suite.SNAPSHOT_SCHEMA,
            "snapshot_max_age_hours": 24,
            "stale_after_utc": "2026-01-02T00:00:00+00:00",
        }
        rows = full_suite.render_summary_rows(base)
        self.assertEqual(rows[0], ["area", "status", "detail"])
        self.assertEqual(rows[1][0], "_snapshot")
        self.assertIn("commit=abc123", rows[1][1])
        old = {k: v for k, v in base.items() if k != "snapshot_schema"}
        self.assertFalse(any(r[0] == "_snapshot"
                             for r in full_suite.render_summary_rows(old)))


class TestRerunLogCommit(unittest.TestCase):
    def test_uses_commit_not_generated_utc(self):
        with tempfile.TemporaryDirectory() as td:
            log = Path(td) / "runs.jsonl"
            report = {"commit": "abc123",
                      "generated_utc": "2026-01-01T00:00:00Z",
                      "host_label": "test", "matrix": {"A": {"status": "ok"}}}
            with mock.patch.object(rerun_log, "LOG", log):
                rerun_log._record(report)
            rec = json.loads(log.read_text())
            self.assertEqual(rec["commit"], "abc123")
            self.assertNotEqual(rec["commit"], rec["generated_utc"])

    def test_missing_commit_is_empty_not_timestamp(self):
        with tempfile.TemporaryDirectory() as td:
            log = Path(td) / "runs.jsonl"
            report = {"generated_utc": "2026-01-01T00:00:00Z",
                      "host_label": "test", "matrix": {"A": {"status": "ok"}}}
            with mock.patch.object(rerun_log, "LOG", log):
                rerun_log._record(report)
            rec = json.loads(log.read_text())
            self.assertEqual(rec["commit"], "")
            self.assertNotEqual(rec["commit"], rec["generated_utc"])




def _fake_harness(virtual: int, rounds: int, reps: int, fmt: str, out: Path):
    """Write a realistic WAN report + rep-*.json into ``out`` (offline stub)."""
    out.mkdir(parents=True, exist_ok=True)
    reps_data = []
    tps = []
    for i in range(reps):
        wall = 2.0 + 0.5 * i
        rec = {"rep": i, "status": "ok", "wall_seconds": wall,
               "local": {"local_tps": 100 + i},
               "remote": {"remote_tps": 200 + i}}
        (out / f"rep-{i:02d}.json").write_text(json.dumps(rec))
        reps_data.append(rec)
        tps.append((virtual * rounds) / wall)
    report = {"n_ok": reps, "n_reps": reps,
              "combined_throughput_nodes_per_second": full_suite.summarize_variance(tps)}
    (out / "report.json").write_text(json.dumps(report))
    return report


def _fake_rigor(cmd, **kwargs):
    out = Path(cmd[cmd.index("-out") + 1])
    out.mkdir(parents=True, exist_ok=True)
    data = {
        "all_passed": True,
        "soundness": [{"name": n, "passed": True}
                      for n in sorted(full_suite.ZK_RIGOR_EXPECTED_CHECKS)],
        "prove": {"n": 7, "mean_ms": 30.0,
                  "samples_ms": [29.0, 30.0, 31.0, 30.5, 29.5, 30.2, 30.8]},
        "verify": {"n": 7, "mean_ms": 0.5,
                   "samples_ms": [0.4, 0.5, 0.6, 0.5, 0.45, 0.55, 0.52]},
    }
    (out / "zk-circuit-rigor-latest.json").write_text(json.dumps(data))
    return subprocess.CompletedProcess(cmd, 0, "", "")


def _fake_zk_net(cmd, **kwargs):
    net = cmd[cmd.index("-net") + 1]
    out = Path(cmd[cmd.index("-out") + 1])
    out.mkdir(parents=True, exist_ok=True)
    rtt = 0 if net == "lan" else 80
    data = {
        "net": net, "rtt_ms": rtt, "all_passed": True,
        "timing_scope": "accept_timing is transport+verify only",
        "accept_timing": {"n": 7, "mean_ms": 81.6,
                          "samples_ms": [80.0, 82.0, 81.0, 83.0, 81.5, 80.5, 82.5]},
        "prove_timing": {"n": 7, "mean_ms": 30.0,
                         "samples_ms": [29.0, 30.0, 31.0, 30.5, 29.5, 30.2, 30.8]},
        "end_to_end_timing": {"n": 7, "mean_ms": 111.6,
                             "samples_ms": [110.0, 112.0, 111.0, 113.0, 111.5, 110.5, 112.5]},
        "checks": [{"name": n, "passed": True}
                   for n in sorted(full_suite.ZK_NET_EXPECTED_CHECKS)],
    }
    (out / f"zk-net-{net}-latest.json").write_text(json.dumps(data))
    return subprocess.CompletedProcess(cmd, 0, "", "")


class TestVarianceWiring(unittest.TestCase):
    def test_netem_sweep_emits_per_rep_and_variance(self):
        with tempfile.TemporaryDirectory() as td:
            with mock.patch.object(full_suite, "ART", Path(td)), \
                    mock.patch.object(full_suite, "_tc_apply", return_value=True), \
                    mock.patch.object(full_suite, "_tc_clear", return_value=False), \
                    mock.patch.object(full_suite, "_run_harness",
                                      side_effect=_fake_harness):
                out = full_suite.test_netem_sweep(tc_args())
        self.assertEqual(out["status"], "ok")
        self.assertEqual(len(out["results"]), 4)
        for row in out["results"]:
            self.assertEqual(row["status"], "ok")
            self.assertEqual(len(row["per_rep"]), 3)
            self.assertEqual(row["variance"]["n"], 3)
            self.assertIsNotNone(row["variance"]["stdev"])

    def test_zk_rigor_emits_timing_variance(self):
        with tempfile.TemporaryDirectory() as td:
            with mock.patch.object(full_suite, "ART", Path(td)), \
                    mock.patch.object(full_suite.subprocess, "run",
                                      side_effect=_fake_rigor):
                out = full_suite.test_zk_circuit_rigor(tc_args())
        self.assertEqual(out["status"], "ok")
        self.assertEqual(out["timing_variance"]["prove"]["n"], 7)
        self.assertEqual(out["timing_variance"]["verify"]["n"], 7)

    def test_zk_network_emits_timing_variance_for_both_modes(self):
        with tempfile.TemporaryDirectory() as td:
            with mock.patch.object(full_suite, "ART", Path(td)), \
                    mock.patch.object(full_suite.subprocess, "run",
                                      side_effect=_fake_zk_net):
                out = full_suite.test_zk_network(tc_args())
        self.assertEqual(out["status"], "ok")
        self.assertEqual(set(out["modes"]), {"lan", "wan"})
        for mode in out["modes"].values():
            self.assertEqual(mode["variance"]["accept_timing"]["n"], 7)
            self.assertEqual(mode["variance"]["prove_timing"]["n"], 7)
            self.assertEqual(mode["variance"]["end_to_end_timing"]["n"], 7)


class TestSnapshotEndToEnd(unittest.TestCase):
    def test_main_writes_commit_and_staleness(self):
        with tempfile.TemporaryDirectory() as td:
            with mock.patch.object(full_suite, "ART", Path(td)), \
                    mock.patch.object(full_suite, "test_signing_bench",
                                      return_value={"area": "C_signing_bench",
                                                    "status": "ok", "note": "fake"}), \
                    mock.patch.object(sys, "argv",
                                      ["full_suite.py", "--only", "C_signing_bench",
                                       "--allow-partial"]), \
                    mock.patch.dict(os.environ, {"SMP_BENCH_COMMIT": ""}):
                rc = full_suite.main()
            self.assertEqual(rc, 0)
            rep = json.loads((Path(td) / "report.json").read_text())
            self.assertEqual(rep["commit"], full_suite._git_commit(full_suite.REPO))
            self.assertIn(rep["commit_source"], {"git", "arg", "env", "unknown"})
            if rep["commit"]:
                self.assertRegex(rep["commit"], r"^[0-9a-f]{40}$")
            self.assertEqual(rep["snapshot_schema"], full_suite.SNAPSHOT_SCHEMA)
            self.assertEqual(rep["snapshot_max_age_hours"], full_suite.DEFAULT_SNAPSHOT_MAX_AGE_HOURS)
            self.assertIn("stale_after_utc", rep)
            rows = (Path(td) / "summary.csv").read_text().splitlines()
            self.assertTrue(rows[1].startswith("_snapshot,commit="))


class TestEvidenceGateScope(unittest.TestCase):
    """#717: the gate covers WAN/zk-netem/adaptive per-rep evidence, not just
    full_suite, and must not fail on non-evidence files (logs/tc-state/README)."""

    def setUp(self):
        self._tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self._tmp.cleanup)
        self.artifacts = Path(self._tmp.name) / "artifacts"
        shutil.copytree(Path(__file__).resolve().parent.parent / "benchmarks" / "artifacts",
                        self.artifacts)

    def check(self):
        return check_benchmark_evidence.check_evidence(self.artifacts)

    def test_real_committed_artifacts_pass(self):
        self.assertEqual(self.check(), [])

    def test_wan_tamper_is_caught(self):
        rep = next(self.artifacts.glob("wan_distributed_*/report.json"))
        rep_file = next(rep.parent.glob("rep-00.json"))
        d = json.loads(rep_file.read_text())
        d["wall_seconds"] = d["wall_seconds"] * 2
        rep_file.write_text(json.dumps(d, indent=2))
        problems = self.check()
        self.assertTrue(
            any("wan_distributed" in p and ("combined_throughput" in p
                                           or "wall_seconds" in p or "summary.csv" in p)
                for p in problems),
            problems)

    def test_zk_netem_tamper_is_caught(self):
        # Use a phase with a numeric latency mean (partition has mean_ms=None).
        p = self.artifacts / "zk-netem-loss-partition/per-phase/loss_1pct.json"
        d = json.loads(p.read_text())
        d["latency"]["mean_ms"] = d["latency"]["mean_ms"] + 1.0
        p.write_text(json.dumps(d, indent=2))
        problems = self.check()
        self.assertTrue(any("zk-netem" in p and "per-phase" in p for p in problems),
                        problems)

    def test_adaptive_tamper_is_caught(self):
        p = next(self.artifacts.glob("adaptive_real/*_report.json"))
        d = json.loads(p.read_text())
        d["runs"][0]["final_accuracy"] = d["runs"][0]["final_accuracy"] + 0.01
        p.write_text(json.dumps(d, indent=2))
        problems = self.check()
        self.assertTrue(any("adaptive_real" in p and "summary" in p for p in problems),
                        problems)

    def test_wan_combined_tps_enforced_once_populated(self):
        # Pre-#725 the summary.csv combined_tps column is entirely empty; the
        # gate must not fail that. Once populated (the #725 writer fix), a
        # wrong value must fail and the right value must pass.
        rep = next(self.artifacts.glob("wan_distributed_*/report.json"))
        summ = rep.parent / "summary.csv"
        with summ.open(newline="") as fh:
            reader = csv.DictReader(fh)
            fields = reader.fieldnames
            rows = list(reader)
        repd = json.loads(rep.read_text())
        wl = repd["workload"]
        for row in rows:
            r = json.loads((rep.parent / f"rep-{int(row['rep']):02d}.json").read_text())
            row["combined_tps"] = str((wl["virtual_nodes"] * wl["rounds"]) / r["wall_seconds"])
        with summ.open("w", newline="") as fh:
            w = csv.DictWriter(fh, fieldnames=fields)
            w.writeheader()
            w.writerows(rows)
        self.assertEqual(self.check(), [])
        rows[0]["combined_tps"] = "1"
        with summ.open("w", newline="") as fh:
            w = csv.DictWriter(fh, fieldnames=fields)
            w.writeheader()
            w.writerows(rows)
        problems = self.check()
        self.assertTrue(any("combined_tps" in p for p in problems), problems)


if __name__ == "__main__":
    unittest.main()
