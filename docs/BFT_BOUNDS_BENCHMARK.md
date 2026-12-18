# BFT Bounds Benchmark: Bytes and Joules

`cmd/bftbench` measures BFT simulation rounds and reports two things:

1. **Bytes per round** from an explicit workload model.
2. **Joules per round** from a hardware energy counter when one is available.

The byte model is:

```
bytes_per_round = nodes * (dimension * 8 * 2 + 64) + 128
```

where `dimension * 8` is one float64 gradient element, `* 2` counts upload and
download, `64` is a fixed signature/VRF payload, and `128` is fixed proof
overhead. This is a workload model, not a packet capture. It is suitable for
scaling comparisons, not for certifying a production wire count.

## Energy measurement

On Linux, `internal/energy` reads `intel-rapl:0/energy_uj` around the measured
rounds and reports package energy in Joules. The counter is read before and
after the work; a wrap is treated conservatively. If the counter is unavailable
or unreadable, the report has `energy_source: "unavailable"` and omits
`joules_per_round` rather than reporting zero.

On platforms without a portable RAPL interface, the same JSON schema is
produced with `energy_source: "unavailable"`. Windows hosts do not get a
fabricated joule number from this harness.

## Run

```bash
go run ./cmd/bftbench -iterations 5000
go run ./cmd/bftbench -iterations 5000 -out test-results/bft-bounds/bft-bounds.json
```

Or use the script:

```bash
./scripts/bench_bft_bounds.sh test-results/bft-bounds/bft-bounds.json
```

`scripts/bench_bft_bounds.sh` prints `bytes/op`, `ns/op`, the Chernoff bound,
and either measured `joules/op` plus `bytes/joule` or an explicit unavailable
marker.

## Wire serialized baseline

`cmd/bftnetbench` is deliberately separate from `cmd/bftbench`. It serializes one committee's gradients over a real TCP loopback connection, deserializes them, and runs `internal.MultiKrumSelect`; it then injects independent wire faults: clean, link loss, corruption, duplicate traffic, and node-offline. It uses a 27-node committee and 4-dimensional gradients, not the full 486-node topology, so the wire numbers isolate transport/serialization rather than simulating the whole BFT tree.

```bash
go run ./cmd/bftnetbench -rounds 200 -out test-results/bftnetbench.json
```

The report records serialized bytes per round, modeled bytes per round, success/failure counts, and elapsed time. Clean and duplicate rounds complete; lossy, corrupting, and offline rounds fail by design and are counted rather than hidden. This is a loopback transport benchmark, not a LAN BFT deployment; the separate LAN TCP probe below measures bulk transfer, not BFT rounds.

## Tests

`cmd/bftbench/main_test.go` checks the report schema, the byte model, round
count, and the Chernoff bound. `internal/hbft/bft_energy_bench_test.go` provides
Go benchmarks for `RunRound` and `ChernoffFailureBound`; the round benchmark
reports `bytes/op` and, when a RAPL counter is usable, `joules/op`.

## Limits

- The energy measurement is host/package energy for the measured interval, not
  a marginal per-round cost or a production power model.
- RAPL may be unavailable in containers, VMs, or on non-Intel CPUs.
- The simulation is deterministic for a fixed seed but not a formal BFT
  guarantee; Chernoff bounds and simulation results are separate evidence.
- The byte model must be replaced or validated against a packet/telemetry
  trace before it is used for production cost claims.

## Host and network baseline

`cmd/bftbench` records Go version, GOOS/GOARCH, `GOMAXPROCS`, hostname, Go heap statistics, GC count, peak RSS, and process CPU time alongside the BFT result. Peak RSS uses `/proc/self/status` `VmHWM` on Linux and `GetProcessMemoryInfo` on Windows; it is unavailable explicitly rather than reported as zero. The harness still reports joules only when a usable hardware counter exists; otherwise it explicitly says `energy_source=unavailable`.

For a two-host LAN baseline, `scripts/net_throughput.py` provides a minimal single-stream TCP probe (server/client, exact byte count, MiB/s). It is useful for a directional throughput and interface-counter baseline, but it is not a BFT protocol or energy measurement. Report host hardware, CPU governor/power plan, link speed and media (Wi-Fi vs GbE), `GOMAXPROCS`, network interface/MTU/route, clock source, and the exact binary hash with any result. The measured Wi-Fi link speeds explain the ~25 MiB/s single-stream ceiling: 433.3 Mbps negotiated on Desk-Mini and 866.7 Mbps PHY on Windows, with TCP throughput well below the PHY rate. RAPL/perf access is often root-only or restricted; if Joules or CPU events are required, grant a dedicated measurement account rather than inferring energy from wall time.