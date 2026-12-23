"""Tests for the multi-host network-fault simulation."""

import random
import unittest

import numpy as np

from multihost import MultiHostResult, NetworkPolicy, run_multihost_round


def _net(policy, verify=False):
    return MultiHostResult(), random.Random(7), policy, verify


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
        self.assertEqual(net.commitments_missed, 0)

    def test_multikrum_with_byz(self):
        net, rng, policy, _ = _net(NetworkPolicy())
        updates = [
            (0, np.ones(4)),
            (1, np.ones(4) * 2),
            (2, np.ones(4) * 3),
            (3, np.ones(4) * -100.0),  # Byzantine
        ]
        agg, applied = run_multihost_round(
            updates, strategy="multikrum", byz_ids={3}, attack_gamma=5.0,
            network=policy, verify_commitments=False, rng=rng, net=net,
        )
        self.assertGreater(len(applied), 0)
        self.assertLess(float(np.max(np.abs(agg))), 50.0)


if __name__ == "__main__":
    unittest.main()
