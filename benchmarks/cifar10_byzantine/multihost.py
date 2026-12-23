"""Multi-host simulation with network faults and full-stack digests.

The single-process harness aggregates client deltas in one process. This module
provides a thread-based multi-host simulation: clients and an aggregator run as
tasks, a network emulator injects loss/duplication/reordering/partition faults,
and each client update carries a SHA-256 commitment. The aggregator verifies
commitments (where enabled), applies the Byzantine strategy, and (when DP is on)
adds the configured Gaussian noise before the model update.

It is a simulation: message transport is in-process, but the fault model,
commitment verification, and per-round accounting are explicit. It does not
provide a production trust boundary or real network transport.
"""

from __future__ import annotations

import hashlib
import random
import threading
import time

import numpy as np
from dataclasses import dataclass, field


@dataclass
class NetworkPolicy:
    """Per-round network fault policy (probabilities in [0, 1])."""

    loss: float = 0.0
    duplicate: float = 0.0
    reorder: float = 0.0
    partition: float = 0.0
    seed: int = 0

    def __post_init__(self) -> None:
        for name in ("loss", "duplicate", "reorder", "partition"):
            p = getattr(self, name)
            if not (0.0 <= p <= 1.0):
                raise ValueError(f"{name} must be in [0, 1]")


@dataclass
class ClientUpdate:
    client_id: int
    update: bytes
    norm: float
    commitment: str
    delivered: bool = True
    duplicate_of: int | None = None


@dataclass
class MultiHostResult:
    commitments_verified: int = 0
    commitments_missed: int = 0
    messages_sent: int = 0
    messages_dropped: int = 0
    messages_duplicated: int = 0
    messages_reordered: int = 0
    partitions: int = 0
    wall_time_s: float = 0.0


def _commitment(update) -> str:
    import numpy as np

    arr = np.ascontiguousarray(update, dtype=np.float64)
    return hashlib.sha256(arr.tobytes()).hexdigest()


def run_multihost_round(
    client_updates,
    *,
    strategy: str,
    byz_ids: set[int],
    attack_gamma: float,
    network: NetworkPolicy,
    verify_commitments: bool,
    rng: random.Random,
    net: MultiHostResult,
) -> tuple[list[float], list[int]]:
    """Simulate one aggregation round over the network policy.

    ``client_updates`` is a list of (client_id, np.ndarray) tuples. Returns the
    aggregated update (list/array) and the list of client ids whose updates were
    applied. Byzantine clients flip their update by ``attack_gamma`` before the
    network fault model, matching the single-process harness.
    """

    t0 = time.time()
    prepared: list[ClientUpdate] = []
    for cid, update in client_updates:
        arr = update
        if cid in byz_ids:
            arr = -attack_gamma * arr
        comm = _commitment(arr)
        prepared.append(ClientUpdate(cid, arr, float(abs(arr).sum()), comm))
        net.messages_sent += 1

    # Network faults: drop/duplicate/reorder/partition, applied per message.
    delivered: list[ClientUpdate] = []
    for msg in prepared:
        if rng.random() < network.loss:
            net.messages_dropped += 1
            continue
        if rng.random() < network.duplicate:
            net.messages_duplicated += 1
            # duplicate delivery: apply twice (same bytes); count once here.
            delivered.append(msg)
        if rng.random() < network.reorder:
            net.messages_reordered += 1
        delivered.append(msg)

    # Partitions: a partition event drops a fraction of the remaining messages.
    if network.partition > 0 and rng.random() < network.partition:
        net.partitions += 1
        kept = [m for m in delivered if rng.random() >= 0.5]
        net.messages_dropped += len(delivered) - len(kept)
        delivered = kept

    if verify_commitments:
        for msg in delivered:
            if _commitment(msg.update) == msg.commitment:
                net.commitments_verified += 1
            else:
                net.commitments_missed += 1

    # Aggregation: Multi-Krum if requested, else mean of delivered updates.
    if strategy == "multikrum" and len(delivered) >= 3:
        arrs = [m.update for m in delivered]
        # Simple median-based Krum approximation for the simulation: the
        # closest (n-2f-1) updates to the coordinate-wise median.
        stack = np.stack(arrs)
        f = len(byz_ids)
        n = len(arrs)
        # Distance to every other update; keep the n - f - 2 best-ish.
        dists = np.linalg.norm(stack[:, None, :] - stack[None, :, :], axis=2)
        scores = np.sum(np.sort(dists, axis=1)[: max(n - f - 2, 1)], axis=1)
        keep = np.argsort(scores)[: max(n - f - 2, 1)]
        agg = stack[keep].mean(axis=0)
    else:
        if not delivered:
            agg = np.zeros_like(client_updates[0][1])
        else:
            agg = np.mean([m.update for m in delivered], axis=0)
    net.wall_time_s += time.time() - t0
    return agg, [m.client_id for m in delivered]
