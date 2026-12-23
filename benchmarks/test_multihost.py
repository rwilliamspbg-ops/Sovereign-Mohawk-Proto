"""Tests for the multi-host network-fault simulation."""

import os as _os
import sys as _sys

_sys.path.insert(0, _os.path.dirname(_os.path.abspath(__file__)))
_sys.path.insert(0, _os.path.join(_os.path.dirname(_os.path.abspath(__file__)), "cifar10_byzantine"))

import random
import unittest

import numpy as np

from multihost import (
    MultiHostResult,
    NetworkPolicy,
    run_multihost_round,
    select_poisson,
)


def _net(policy, verify=False):
    return MultiHostResult(), random.Random(7), policy, verify


def _run(updates, policy, *, verify=False, strategy="fedavg", byz_ids=None):
    net = MultiHostResult()
    agg, applied = run_multihost_round(
        updates,
        strategy=strategy,
        byz_ids=set() if byz_ids is None else byz_ids,
        attack_gamma=5.0,
        network=policy,
        verify_commitments=verify,
        rng=random.Random(7),
        net=net,
    )
    return agg, applied, net


class MultiHostNetworkTests(unittest.TestCase):
    def test_loss_counts(self):
        net, rng, policy, _ = _net(NetworkPolicy(loss=1.0, seed=1))
        updates = [(0, np.ones(4)), (1, np.ones(4) * 2), (2, np.ones(4) * 3)]
        agg, applied = run_multihost_round(
            updates, strategy="fedavg", byz_ids=set(), attack_gamma=5.0,
            network=policy, verify_commitments=False, rng=rng, net=net,
        )
        self.assertEqual(net.messages_sent, 3)
        self.assertEqual(net.messages_dropped, 3)
        self.assertEqual(len(applied), 0)
        self.assertEqual(len(agg), 4)

    def test_duplicate_and_reorder_counted(self):
        net, rng, policy, _ = _net(
            NetworkPolicy(duplicate=0.5, reorder=0.5, seed=2)
        )
        updates = [(0, np.ones(4)), (1, np.ones(4) * 2), (2, np.ones(4) * 3)]
        run_multihost_round(
            updates, strategy="fedavg", byz_ids=set(), attack_gamma=5.0,
            network=policy, verify_commitments=False, rng=rng, net=net,
        )
        self.assertGreater(net.messages_sent, 0)
        self.assertGreaterEqual(net.messages_duplicated, 0)
        self.assertGreaterEqual(net.messages_reordered, 0)

    def test_partition_counts(self):
        net, rng, policy, _ = _net(NetworkPolicy(partition=1.0, seed=3))
        updates = [(0, np.ones(4)), (1, np.ones(4) * 2), (2, np.ones(4) * 3)]
        run_multihost_round(
            updates, strategy="fedavg", byz_ids=set(), attack_gamma=5.0,
            network=policy, verify_commitments=False, rng=rng, net=net,
        )
        self.assertEqual(net.partitions, 1)

    def test_commitment_verification(self):
        net, rng, policy, _ = _net(NetworkPolicy(), verify=True)
        updates = [(0, np.ones(4)), (1, np.ones(4) * 2), (2, np.ones(4) * 3)]
        run_multihost_round(
            updates, strategy="fedavg", byz_ids=set(), attack_gamma=5.0,
            network=policy, verify_commitments=True, rng=rng, net=net,
        )
        self.assertEqual(net.commitments_verified, 3)
        self.assertEqual(net.commitments_rejected, 0)
        # Backwards-visible alias.
        self.assertEqual(net.commitments_missed, 0)

    def test_multikrum_with_byz(self):
        net, rng, policy, _ = _net(NetworkPolicy())
        updates = [
            (0, np.ones(4)),
            (1, np.ones(4) * 2),
            (2, np.ones(4) * 3),
            (3, np.ones(4) * 4),
            (4, np.ones(4) * 5),
            (5, np.ones(4) * -100.0),  # Byzantine
        ]
        agg, applied = run_multihost_round(
            updates, strategy="multikrum", byz_ids={5}, attack_gamma=5.0,
            network=policy, verify_commitments=False, rng=rng, net=net,
        )
        self.assertGreater(len(applied), 0)
        self.assertLess(float(np.max(np.abs(agg))), 50.0)

    def test_multikrum_precondition_violation(self):
        # n=4, f=1 violates n > 2f+2 and must fail loudly, not silently degrade.
        net, rng, policy, _ = _net(NetworkPolicy())
        updates = [(0, np.ones(4)), (1, np.ones(4) * 2), (2, np.ones(4) * 3),
                   (3, np.ones(4) * -100.0)]
        with self.assertRaises(ValueError):
            run_multihost_round(
                updates, strategy="multikrum", byz_ids={3}, attack_gamma=5.0,
                network=policy, verify_commitments=False, rng=rng, net=net,
            )


class PoissonSelectionTests(unittest.TestCase):
    def test_q1_is_identity_and_does_not_consume_rng(self):
        rng = random.Random(0)
        before = rng.getstate()
        self.assertEqual(select_poisson(range(10), 1.0, rng), list(range(10)))
        self.assertEqual(rng.getstate(), before)

    def test_expected_selection_rate(self):
        rng = random.Random(123)
        counts = [len(select_poisson(range(100), 0.3, rng)) for _ in range(2000)]
        self.assertAlmostEqual(sum(counts) / len(counts), 30.0, delta=1.5)

    def test_validation(self):
        with self.assertRaises(ValueError):
            select_poisson(range(3), 0.0, random.Random(0))
        with self.assertRaises(ValueError):
            select_poisson(range(3), 1.5, random.Random(0))


class FaultAccountingTests(unittest.TestCase):
    def test_faults_injected_counts_each_dropped_message_once(self):
        policy = NetworkPolicy(loss=1.0, seed=1)
        updates = [(i, np.ones(4) * (i + 1)) for i in range(5)]
        _, applied, net = _run(updates, policy)
        self.assertEqual(net.messages_sent, 5)
        self.assertEqual(net.messages_dropped, 5)
        self.assertEqual(net.network_faults_injected, 5)
        self.assertEqual(applied, [])

    def test_corruption_rejected_when_verifying(self):
        policy = NetworkPolicy(corruption=1.0, seed=4)
        updates = [(i, np.ones(4) * (i + 1)) for i in range(4)]
        _, applied, net = _run(updates, policy, verify=True)
        self.assertEqual(net.messages_sent, 4)
        self.assertEqual(net.commitments_verified, 0)
        self.assertEqual(net.commitments_rejected, 4)
        self.assertEqual(applied, [])

    def test_corruption_applied_when_not_verifying(self):
        # Without verification the tampered update is still aggregated: the
        # failure mode the commitment check exists to prevent.
        policy = NetworkPolicy(corruption=1.0, seed=4)
        updates = [(i, np.ones(4) * (i + 1)) for i in range(4)]
        _, applied, net = _run(updates, policy, verify=False)
        self.assertEqual(len(applied), 4)
        self.assertEqual(net.commitments_verified, 0)
        self.assertEqual(net.commitments_rejected, 0)

    def test_mixed_policy_injects_faults_within_sent_bound(self):
        policy = NetworkPolicy(
            loss=0.2, duplicate=0.1, reorder=0.1, partition=0.1,
            corruption=0.05, seed=9,
        )
        total_faults = 0
        total_sent = 0
        for _ in range(20):
            updates = [(i, np.ones(8) * (i + 1)) for i in range(20)]
            _, _, net = _run(updates, policy)
            total_faults += net.network_faults_injected
            total_sent += net.messages_sent
        self.assertGreater(total_faults, 0)
        self.assertLessEqual(total_faults, total_sent)

    def test_partition_drop_counts_as_fault(self):
        policy = NetworkPolicy(partition=1.0, seed=3)
        updates = [(i, np.ones(4) * (i + 1)) for i in range(6)]
        _, applied, net = _run(updates, policy)
        self.assertEqual(net.partitions, 1)
        # Every partition drop is a fault, and the only drops here are partition drops.
        self.assertGreater(net.messages_dropped, 0)
        self.assertEqual(net.network_faults_injected, net.messages_dropped)
        self.assertEqual(len(applied), 6 - net.messages_dropped)


if __name__ == "__main__":
    unittest.main()