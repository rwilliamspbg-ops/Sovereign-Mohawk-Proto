# 1,024 virtual-node simulator run

- Command: `python3 examples/flower_integrated/local_simulator.py --virtual-nodes 1024 --rounds 3 --ci`
- Host/platform: Sovereign1 / Windows-11-10.0.26300-SP0
- Python: 3.14.9
- Result: 1024 virtual nodes, 3 rounds, 0.948s, throughput 3240.4 nodes/s.
- This is the local `mohawk-local` simulator loop, not a real federation, network, Byzantine behavior, or production scale.
