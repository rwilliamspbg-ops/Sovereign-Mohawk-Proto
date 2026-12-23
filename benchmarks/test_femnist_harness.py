"""Tests for the LEAF FEMNIST path in benchmarks/cifar10_byzantine.

The pure loader/partition tests run with numpy only (harness imports torch
behind a guard). The end-to-end harness smoke and the parquet conversion test
skip when their optional runtime/data-prep dependencies are unavailable.
"""

from __future__ import annotations

import importlib.util
import io
import json
import math
import os
import subprocess
import sys
import tempfile
import unittest

import numpy as np

BENCHMARKS = os.path.dirname(os.path.abspath(__file__))
HARNESS_DIR = os.path.join(BENCHMARKS, "cifar10_byzantine")
if HARNESS_DIR not in sys.path:
    sys.path.insert(0, HARNESS_DIR)

import harness  # torch is optional inside harness


def _write_leaf_json(
    path: str, users: dict[str, tuple[list[list[int]], list[int]]]
) -> None:
    obj = {
        "users": list(users),
        "num_samples": [len(users[u][1]) for u in users],
        "user_data": {u: {"x": users[u][0], "y": users[u][1]} for u in users},
    }
    with open(path, "w", encoding="utf-8") as fh:
        json.dump(obj, fh, separators=(",", ":"))


def _images(labels: list[int], seed: int = 0) -> list[list[int]]:
    rng = np.random.default_rng(seed)
    out = []
    for y in labels:
        a = np.zeros((28, 28), dtype=np.uint8)
        a[y % 28, y // 28] = 255
        a[(y + 1) % 28, (y + 3) % 28] = 128
        if rng.random() < 0.5:
            a[(y + 2) % 28, (y + 5) % 28] = 64
        out.append(a.ravel().tolist())
    return out


def _make_fixture(
    root: str,
    n_train: int = 8,
    n_test: int = 2,
    per_user: int = 20,
    classes: int = 10,
) -> str:
    train, test = {}, {}
    for i in range(n_train):
        ys = np.random.default_rng(100 + i).integers(0, classes, size=per_user).tolist()
        train[f"train_u{i}"] = (_images(ys, 1000 + i), ys)
    for i in range(n_test):
        ys = np.random.default_rng(200 + i).integers(0, classes, size=per_user).tolist()
        test[f"test_u{i}"] = (_images(ys, 2000 + i), ys)
    os.makedirs(os.path.join(root, "train"))
    os.makedirs(os.path.join(root, "test"))
    _write_leaf_json(os.path.join(root, "train", "all_data.json"), train)
    _write_leaf_json(os.path.join(root, "test", "all_data.json"), test)
    return root


def _have_pyarrow_pil() -> bool:
    try:
        import pyarrow.parquet  # noqa: F401
        from PIL import Image  # noqa: F401

        return True
    except ImportError:
        return False


def _load_conversion_module():
    path = os.path.join(HARNESS_DIR, "femnist_from_hf.py")
    spec = importlib.util.spec_from_file_location("femnist_from_hf", path)
    assert spec is not None and spec.loader is not None
    mod = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(mod)
    return mod


class FemnistLoaderTests(unittest.TestCase):
    def setUp(self) -> None:
        self._tmp = tempfile.TemporaryDirectory()
        self.root = _make_fixture(self._tmp.name)

    def tearDown(self) -> None:
        self._tmp.cleanup()

    def test_load_femnist_shapes_shards_and_scaling(self) -> None:
        ds = harness.load_femnist(self.root)
        self.assertEqual(ds.name, "FEMNIST")
        self.assertEqual(ds.Xtr.shape, (160, 1, 28, 28))
        self.assertEqual(ds.Xte.shape, (40, 1, 28, 28))
        self.assertEqual(ds.num_classes, 10)
        self.assertEqual(ds.train_total, 160)
        self.assertEqual(ds.test_total, 40)
        self.assertEqual(len(ds.user_shards), 8)
        self.assertEqual(sum(len(s) for s in ds.user_shards), 160)
        all_idx = np.concatenate(ds.user_shards)
        self.assertEqual(len(np.unique(all_idx)), 160)
        self.assertTrue(all_idx.min() >= 0 and all_idx.max() < 160)
        self.assertEqual(float(ds.Xtr.min()), 0.0)
        self.assertLessEqual(float(ds.Xtr.max()), 1.0)

        limited = harness.load_femnist(self.root, train_limit=50, test_limit=17, seed=3)
        self.assertEqual(len(limited.ytr), 50)
        self.assertEqual(len(limited.yte), 17)
        self.assertEqual(sum(len(s) for s in limited.user_shards), 50)
        self.assertEqual(limited.train_total, 160)
        self.assertEqual(limited.test_total, 40)

        dispatched = harness.load_dataset("femnist", self.root)
        self.assertEqual(dispatched.name, "FEMNIST")
        self.assertEqual(dispatched.Xtr.shape, ds.Xtr.shape)
        with self.assertRaises(ValueError):
            harness.load_dataset("not-a-dataset", self.root)

    def test_partitions_cover_all_indices(self) -> None:
        y = np.repeat(np.arange(10), 20)  # 200 labels
        iid = harness.iid_partition(len(y), 4, 7)
        self.assertEqual(len(iid), 4)
        self.assertEqual(sum(len(s) for s in iid), 200)
        self.assertEqual(len(np.unique(np.concatenate(iid))), 200)

        d = harness.dirichlet_partition(y, 4, 1.0, 7)
        self.assertEqual(len(d), 4)
        self.assertEqual(sum(len(s) for s in d), 200)
        self.assertEqual(len(np.unique(np.concatenate(d))), 200)


@unittest.skipUnless(
    harness.HAVE_TORCH, "torch required for the end-to-end harness smoke"
)
class FemnistHarnessSmokeTests(unittest.TestCase):
    def test_harness_emits_femnist_artifact_and_report(self) -> None:
        if not os.path.exists(harness.HELPER):
            self.skipTest(f"Multi-Krum helper not built: {harness.HELPER}")
        with tempfile.TemporaryDirectory() as tmp:
            root = _make_fixture(tmp, n_train=8, n_test=2, per_user=20, classes=10)
            out = os.path.join(tmp, "femnist.json")
            cmd = [
                sys.executable,
                os.path.join(HARNESS_DIR, "harness.py"),
                "--dataset",
                "femnist",
                "--data-dir",
                root,
                "--partition",
                "leaf",
                "--clients",
                "8",
                "--byz-frac",
                "0.2",
                "--rounds",
                "2",
                "--train-subset",
                "100000",
                "--test-subset",
                "100000",
                "--local-epochs",
                "1",
                "--configs",
                "all",
                "--out-json",
                out,
            ]
            proc = subprocess.run(cmd, check=False, capture_output=True, text=True)
            self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)

            with open(out, encoding="utf-8") as fh:
                a = json.load(fh)
            self.assertEqual(a["task"], "T-02b")
            self.assertEqual(a["dataset"]["name"], "FEMNIST")
            self.assertEqual(a["dataset"]["partition"], "leaf")
            self.assertEqual(a["config"]["clients"], 8)
            self.assertEqual(a["config"]["requested_clients"], 8)
            self.assertEqual(
                set(a["results"]),
                {
                    "baseline_fedavg_clean",
                    "fedavg_byzantine_negative_control",
                    "multikrum_byzantine",
                    "multikrum_dp_byzantine",
                    "full_stack_byzantine",
                },
            )
            for result in a["results"].values():
                self.assertTrue(math.isfinite(result["final_accuracy"]))
                self.assertTrue(math.isfinite(result["best_accuracy"]))
                self.assertTrue(result["per_round_accuracy"])

            md = out + ".md"
            subprocess.run(
                [
                    sys.executable,
                    os.path.join(HARNESS_DIR, "render_report.py"),
                    out,
                    md,
                ],
                check=True,
            )
            with open(md, encoding="utf-8") as fh:
                text = fh.read()
            self.assertIn("# FEMNIST Byzantine-Ablation Result (T-02b)", text)
            self.assertIn("--dataset femnist", text)
            self.assertIn("LEAF FEMNIST", text)


@unittest.skipUnless(
    _have_pyarrow_pil(), "pyarrow/PIL required for the conversion test"
)
class FemnistConversionTests(unittest.TestCase):
    def test_convert_tiny_parquet_then_load(self) -> None:
        import pyarrow as pa
        import pyarrow.parquet as pq
        from PIL import Image

        mod = _load_conversion_module()
        with tempfile.TemporaryDirectory() as tmp:
            parquet = os.path.join(tmp, "tiny.parquet")
            rows = []
            for w in range(4):
                for i in range(10):
                    label = (w * 3 + i) % 10
                    a = np.zeros((28, 28), dtype=np.uint8)
                    a[label % 28, label // 28] = 255
                    buf = io.BytesIO()
                    Image.fromarray(a, mode="L").save(buf, format="PNG")
                    rows.append(
                        {
                            "image": {"bytes": buf.getvalue(), "path": ""},
                            "writer_id": f"w{w}",
                            "hsf_id": i,
                            "character": label,
                        }
                    )
            pq.write_table(pa.Table.from_pylist(rows), parquet)

            out = os.path.join(tmp, "out")
            meta = mod.convert(parquet, out, 2, 0, 0, "rev", "repo", "file.parquet")
            self.assertEqual(meta["rows"], 40)
            self.assertEqual(meta["writers"], 4)
            self.assertEqual(meta["train_writers"], 2)
            self.assertEqual(meta["test_writers"], 2)
            self.assertEqual(meta["train_images"], 20)
            self.assertEqual(meta["test_images"], 20)

            ds = harness.load_femnist(out)
            self.assertEqual(ds.train_total, 20)
            self.assertEqual(ds.test_total, 20)
            self.assertEqual(len(ds.user_shards), 2)
            self.assertEqual(ds.num_classes, 10)


if __name__ == "__main__":
    unittest.main()
