#!/usr/bin/env python3
"""Convert the HuggingFace FL FEMNIST parquet into LEAF-style train/test JSON.

The ``flwrlabs/femnist`` dataset is the LEAF FEMNIST data (814,277 images,
3,597 writers, 62 classes) distributed as a single parquet split.  LEAF's
canonical form is ``<split>/all_data.json`` with ``users`` / ``num_samples`` /
``user_data``; this script writes one JSON object per writer under ``train/``
and ``test/``, which the harness loader accepts and concatenates.

The HF release has a single train split, so a deterministic writer-disjoint
test split is created here: distinct writers are sorted by their first
appearance (the parquet is writer-ordered) and every ``--test-every``-th writer
goes to test.  Train and test writers never overlap, which keeps the
evaluation writer-disjoint (the natural FEMNIST non-i.i.d. setting).

Usage:
    python3.12 femnist_from_hf.py --out-dir data/femnist

Requires: pyarrow, pillow, huggingface_hub (see
requirements-femnist-data.txt).  The benchmark runtime itself needs only
torch/numpy; this is a one-time data-preparation tool.
"""

from __future__ import annotations

import argparse
import hashlib
import json
import os
import sys
import time
from io import BytesIO

import numpy as np
import pyarrow.parquet as pq
from PIL import Image

DEFAULT_REPO = "flwrlabs/femnist"
DEFAULT_FILENAME = "data/train-00000-of-00001.parquet"
# Pinned snapshot used for the committed conversion instructions.  Override with
# --revision if the upstream revision changes intentionally.
DEFAULT_REVISION = "df739a2b09df2b5cc1ec93107659b9a9a8566487"


def _sha256_file(path: str) -> str:
    h = hashlib.sha256()
    with open(path, "rb") as fh:
        for chunk in iter(lambda: fh.read(1024 * 1024), b""):
            h.update(chunk)
    return h.hexdigest()


def _manifest(files: list[tuple[str, str]]) -> str:
    """Same manifest rule as harness._load_leaf_files: name + NUL + sha256."""
    h = hashlib.sha256()
    for name, sha in sorted(files):
        h.update(name.encode("utf-8"))
        h.update(b"\0")
        h.update(sha.encode("ascii"))
    return h.hexdigest()


def _decode_image(payload: bytes) -> list[int]:
    img = Image.open(BytesIO(payload)).convert("L")
    if img.size != (28, 28):
        img = img.resize((28, 28), Image.Resampling.LANCZOS)
    return np.asarray(img, dtype=np.uint8).ravel().tolist()


def _write_user_json(
    path: str, writer: str, xs: list[list[int]], ys: list[int]
) -> None:
    obj = {
        "users": [writer],
        "num_samples": [len(ys)],
        "user_data": {writer: {"x": xs, "y": ys}},
    }
    tmp = path + ".tmp"
    with open(tmp, "w", encoding="utf-8") as fh:
        json.dump(obj, fh, separators=(",", ":"))
    os.replace(tmp, path)


def _iter_parquet(path: str, batch_size: int):
    pf = pq.ParquetFile(path)
    for batch in pf.iter_batches(
        batch_size=batch_size, columns=["image", "writer_id", "character"]
    ):
        d = batch.to_pydict()
        for payload, writer, label in zip(d["image"], d["writer_id"], d["character"]):
            yield writer, payload["bytes"], int(label)


def convert(
    parquet: str,
    out_dir: str,
    test_every: int,
    max_per_train_user: int,
    max_per_test_user: int,
    revision: str,
    repo: str,
    filename: str,
) -> dict:
    train_dir = os.path.join(out_dir, "train")
    test_dir = os.path.join(out_dir, "test")
    os.makedirs(train_dir, exist_ok=True)
    os.makedirs(test_dir, exist_ok=True)
    # Never mix a previous conversion with a new one (the loader globs all JSON).
    for d in (train_dir, test_dir):
        for name in os.listdir(d):
            if name.endswith(".json"):
                os.remove(os.path.join(d, name))

    train_files: list[tuple[str, str]] = []
    test_files: list[tuple[str, str]] = []
    counts = {
        "train_images": 0,
        "test_images": 0,
        "train_writers": 0,
        "test_writers": 0,
    }
    writer_index = -1
    current_writer: str | None = None
    current_split: str | None = None
    xs: list[list[int]] = []
    ys: list[int] = []

    def flush_user() -> None:
        nonlocal current_writer, current_split, xs, ys
        if current_writer is None:
            return
        cap = max_per_train_user if current_split == "train" else max_per_test_user
        if cap and len(xs) > cap:
            # Deterministic stride cap; the harness also supports global limits.
            step = max(1, len(xs) // cap)
            xs = xs[::step][:cap]
            ys = ys[::step][:cap]
        target = train_dir if current_split == "train" else test_dir
        # A stable filename derived from the writer order; the JSON key keeps
        # the real LEAF writer id.
        name = f"{writer_index:06d}.json"
        path = os.path.join(target, name)
        _write_user_json(path, current_writer, xs, ys)
        sha = _sha256_file(path)
        if current_split == "train":
            train_files.append((name, sha))
            counts["train_writers"] += 1
            counts["train_images"] += len(ys)
        else:
            test_files.append((name, sha))
            counts["test_writers"] += 1
            counts["test_images"] += len(ys)
        current_writer, current_split = None, None
        xs, ys = [], []

    t0 = time.time()
    for writer, payload, label in _iter_parquet(parquet, batch_size=50_000):
        if writer != current_writer:
            flush_user()
            writer_index += 1
            current_writer = writer
            current_split = "test" if writer_index % test_every == 0 else "train"
            xs, ys = [], []
        xs.append(_decode_image(payload))
        ys.append(label)
    flush_user()

    train_files = [
        (n, _sha256_file(os.path.join(train_dir, n)))
        for n in sorted(os.listdir(train_dir))
        if n.endswith(".json")
    ]
    test_files = [
        (n, _sha256_file(os.path.join(test_dir, n)))
        for n in sorted(os.listdir(test_dir))
        if n.endswith(".json")
    ]

    meta = {
        "source": f"hf://{repo}",
        "revision": revision,
        "filename": filename,
        "parquet_sha256": _sha256_file(parquet),
        "rows": counts["train_images"] + counts["test_images"],
        "writers": counts["train_writers"] + counts["test_writers"],
        "train_images": counts["train_images"],
        "test_images": counts["test_images"],
        "train_writers": counts["train_writers"],
        "test_writers": counts["test_writers"],
        "split": (
            f"writer-disjoint; every {test_every}th distinct writer (parquet order) "
            "goes to test"
        ),
        "test_every": test_every,
        "max_per_train_user": max_per_train_user,
        "max_per_test_user": max_per_test_user,
        "train_json_manifest": _manifest(train_files),
        "test_json_manifest": _manifest(test_files),
        "train_json_files": len(train_files),
        "test_json_files": len(test_files),
        "converted_utc": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()),
        "elapsed_s": round(time.time() - t0, 1),
    }
    with open(
        os.path.join(out_dir, "conversion_meta.json"), "w", encoding="utf-8"
    ) as fh:
        json.dump(meta, fh, indent=2, sort_keys=True)
        fh.write("\n")
    return meta


def main() -> int:
    here = os.path.dirname(os.path.abspath(__file__))
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--out-dir", default=os.path.join(here, "data", "femnist"))
    ap.add_argument("--repo", default=DEFAULT_REPO)
    ap.add_argument("--filename", default=DEFAULT_FILENAME)
    ap.add_argument("--revision", default=DEFAULT_REVISION)
    ap.add_argument(
        "--parquet", default=None, help="use a local parquet instead of downloading"
    )
    ap.add_argument(
        "--test-every", type=int, default=10, help="every Nth writer goes to test"
    )
    ap.add_argument("--max-per-train-user", type=int, default=0, help="0 = all")
    ap.add_argument("--max-per-test-user", type=int, default=0, help="0 = all")
    args = ap.parse_args()
    if args.test_every <= 0:
        ap.error("--test-every must be positive")

    parquet = args.parquet
    if parquet is None:
        try:
            from huggingface_hub import hf_hub_download
        except ImportError as exc:  # pragma: no cover
            print(f"FATAL: huggingface_hub is required: {exc}", file=sys.stderr)
            return 2
        print(
            f"downloading {args.repo}/{args.filename} @ {args.revision}",
            file=sys.stderr,
        )
        parquet = hf_hub_download(
            repo_id=args.repo,
            filename=args.filename,
            repo_type="dataset",
            revision=args.revision,
        )
    print(f"parquet: {parquet}", file=sys.stderr)
    meta = convert(
        parquet,
        args.out_dir,
        args.test_every,
        args.max_per_train_user,
        args.max_per_test_user,
        args.revision,
        args.repo,
        args.filename,
    )
    print(
        "wrote {out}: {tw} train writers/{ti} images, {sw} test writers/{si} images "
        "in {el}s".format(
            out=args.out_dir,
            tw=meta["train_writers"],
            ti=meta["train_images"],
            sw=meta["test_writers"],
            si=meta["test_images"],
            el=meta["elapsed_s"],
        ),
        file=sys.stderr,
    )
    print(
        f"train_json_manifest={meta['train_json_manifest']} "
        f"test_json_manifest={meta['test_json_manifest']}",
        file=sys.stderr,
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
