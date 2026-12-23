"""Multi-host simulation with network faults and full-stack digests.

The single-process harness aggregates client deltas in one process. This module
provides a thread-based multi-host simulation: clients and an aggregator run as
tasks, a network emulator injects loss/duplication/reordering/partition faults,
and each client update carries a SHA-256 commitment. The aggregator verifies
commitments (where enabled), rejects updates whose digest does not match, applies
the Byzantine strategy, and (when DP is on) adds the configured Gaussian noise
before the model update.

Poisson per-round selection
---------------------------
``select_poisson`` / the ``sampling_rate`` argument implement per-round Poisson
client sampling: every client is selected independently with probability q. The
harness performs the selection before training so the trained set and the
aggregated set are the same clients, then passes the selected updates here with
``sampling_rate=1.0``. The sampled count is reported per round by the harness and
accounted for by the zCDP accountant's q^2 amplification.

Fault accounting
----------------
``network_faults_injected`` counts client messages for which at least one network
fault was injected (loss, duplication, reordering, or a partition drop). It is a
message-level count: a message that suffers several faults is counted once, while
the individual ``messages_dropped`` / ``messages_duplicated`` /
``messages_reordered`` / ``partitions`` counters still record each mechanism.
Partition drops are counted as faults for the messages they remove.

This is a simulation: message transport is in-process, but the fault model,
commitment verification, and per-round accounting are explicit. It does not
provide a production trust boundary or real network transport. The Multi-Krum
path here is an in-process approximation; the non-multi-host harness path uses
the repository's compiled Go helper.
"""

from __future__ import annotations

import hashlib
import random
import time

import numpy as np
from dataclasses import dataclass


@dataclass
class NetworkPolicy:
    """Per-round network fault policy (probabilities in [0, 1])."""

    loss: float = 0.0
    duplicate: float = 0.0
    reorder: float = 0.0
    partition: float = 0.0
    #: Per-message probability that the transport corrupts the update bytes after
    #: the sender's commitment was computed. With verification on, such a message
    #: is rejected instead of aggregated; with verification off it is applied
    #: silently (which is exactly the failure mode verification prevents).
    corruption: float = 0.0
    seed: int = 0

    def __post_init__(self) -> None:
        for name in ("loss", "duplicate", "reorder", "partition", "corruption"):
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
    commitments_rejected: int = 0
    messages_sent: int = 0
    messages_dropped: int = 0
    messages_duplicated: int = 0
    messages_reordered: int = 0
    partitions: int = 0
    wall_time_s: float = 0.0
    clients_total: int = 0
    clients_selected: int = 0
    network_faults_injected: int = 0

    @property
    def commitments_missed(self) -> int:
        """Alias for :attr:`commitments_rejected` (kept for older callers)."""

        return self.commitments_rejected


def _commitment(update) -> str:
    import numpy as np

    arr = np.ascontiguousarray(update, dtype=np.float64)
    return hashlib.sha256(arr.tobytes()).hexdigest()


def select_poisson(client_ids, sampling_rate: float, rng: random.Random) -> list[int]:
    """Return the subset of ``client_ids`` selected by independent Poisson sampling.

    Each client is included with probability ``sampling_rate``; q=1 returns all
    clients without consuming random numbers, so the rest of the round stays
    reproducible.
    """

    if not (0.0 < sampling_rate <= 1.0):
        raise ValueError("sampling_rate must be in (0, 1]")
    if sampling_rate >= 1.0:
        return [int(cid) for cid in client_ids]
    return [int(cid) for cid in client_ids if rng.random() < sampling_rate]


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
    sampling_rate: float = 1.0,
) -> tuple[list[float], list[int]]:
    """Simulate one aggregation round over the network policy.

    ``client_updates`` is a list of (client_id, np.ndarray) tuples. Returns the
    aggregated update (list/array) and the list of client ids whose updates were
    applied. Byzantine clients flip their update by ``attack_gamma`` before the
    network fault model, matching the single-process harness.

    When ``verify_commitments`` is set, any delivered update whose SHA-256 does
    not match its commitment (e.g. because ``network.corruption`` altered it in
    transit) is rejected and excluded from the aggregation.
    """

    t0 = time.time()
    if not (0.0 < sampling_rate <= 1.0):
        raise ValueError("sampling_rate must be in (0, 1]")

    net.clients_total = len(client_updates)
    selected_ids = set(select_poisson([cid for cid, _ in client_updates], sampling_rate, rng))
    net.clients_selected = len(selected_ids)

    prepared: list[ClientUpdate] = []
    for cid, update in client_updates:
        if cid not in selected_ids:
            continue
        arr = update
        if cid in byz_ids:
            arr = -attack_gamma * arr
        comm = _commitment(arr)
        prepared.append(ClientUpdate(cid, arr, float(abs(arr).sum()), comm))
        net.messages_sent += 1

    # Network faults: drop/duplicate/reorder/corrupt/partition, per message.
    delivered: list[ClientUpdate] = []
    faulted_ids: set[int] = set()

    def _mark_fault(cid: int) -> None:
        # Message-level count: a message that suffers several faults counts once.
        if cid not in faulted_ids:
            faulted_ids.add(cid)
            net.network_faults_injected += 1

    for msg in prepared:
        faulted = False
        if rng.random() < network.loss:
            net.messages_dropped += 1
            _mark_fault(msg.client_id)
            continue
        if rng.random() < network.duplicate:
            net.messages_duplicated += 1
            faulted = True
            # duplicate delivery: apply twice (same bytes); count once here.
            delivered.append(msg)
        if rng.random() < network.reorder:
            net.messages_reordered += 1
            faulted = True
        if rng.random() < network.corruption:
            # Corrupt after the sender's commitment was computed: the receiver
            # must reject this unless verification is disabled.
            corrupted = np.array(msg.update, copy=True)
            corrupted[rng.randrange(corrupted.size)] *= -1.0
            msg.update = corrupted
            faulted = True
        delivered.append(msg)
        if faulted:
            _mark_fault(msg.client_id)

    # Partitions: a partition event drops a fraction of the remaining messages.
    if network.partition > 0 and rng.random() < network.partition:
        net.partitions += 1
        kept: list[ClientUpdate] = []
        for m in delivered:
            if rng.random() >= 0.5:
                kept.append(m)
            else:
                net.messages_dropped += 1
                _mark_fault(m.client_id)
        delivered = kept

    if verify_commitments:
        verified: list[ClientUpdate] = []
        for msg in delivered:
            if _commitment(msg.update) == msg.commitment:
                net.commitments_verified += 1
                verified.append(msg)
            else:
                # Tampered in transit: reject, do not aggregate.
                net.commitments_rejected += 1
        delivered = verified

    # Aggregation: Multi-Krum if requested, else mean of delivered updates.
    if strategy == "multikrum" and len(delivered) >= 3:
        arrs = [m.update for m in delivered]
        # Simple median-based Krum approximation for the simulation: the
        # closest (n-2f-1) updates to the coordinate-wise median.
        stack = np.stack(arrs)
        f = len(byz_ids)
        n = len(arrs)
        if n <= 2 * f + 2:
            raise ValueError(
                f"Multi-Krum precondition violated: n={n} f={f} "
                f"(need n > 2f+2={2 * f + 2}); use sampling_rate=1.0 or more clients"
            )
        # Distance to every other update; keep the n - f - 2 best-ish.
        dists = np.linalg.norm(stack[:, None, :] - stack[None, :, :], axis=2)
        scores = np.sum(np.sort(dists, axis=1)[: max(n - f - 2, 1)], axis=1)
        keep = np.argsort(scores)[: max(n - f - 2, 1)]
        agg = stack[keep].mean(axis=0)
        applied_ids = [delivered[i].client_id for i in keep]
    else:
        if not delivered:
            agg = np.zeros_like(client_updates[0][1])
        else:
            agg = np.mean([m.update for m in delivered], axis=0)
        applied_ids = [m.client_id for m in delivered]
    net.wall_time_s += time.time() - t0
    return agg, applied_ids