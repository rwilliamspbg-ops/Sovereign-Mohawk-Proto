# BFT Bounds Baseline — Windows + Desk-Mini

Date: 2026-12-18 (America/Vancouver)
Base commit: `38f2f71cbdadade3c409147cfb3222b1cc4c12d9`; this branch adds the `cmd/bftbench` runtime fields and the baseline artifacts.
Binary SHA-256:
- Windows: `859536f8a8f634734aa70ec9a0bc6076157fcadf4927389dee9a94739f75cb14`
- Linux: `3467ab1096eff7ce6a9c61e0ac6ec07e990c56a5c334c73a39628b17044fb0cf`

## Workload

Same compiled benchmark on both hosts:

- Tiers: 3
- Committees per tier: 6
- Nodes per committee: 27
- Total nodes: 486
- Gradient dimension: 4 float64
- Rounds: 20
- Modeled bytes/round: 62,336
- Modeled bytes total: 1,246,720
- Chernoff bound (`T=18`, `c=27`, `k=13`, `p=0.1`, `z=2`): `0.028806139580932533`
- Energy: unavailable on both hosts; no joules were fabricated.

The bytes are the explicit workload model, not wire bytes:
`nodes * (dimension*8*2 + 64) + 128`.

## Host facts

| Metric | Windows machine (`Sovereign1`) | Desk-Mini |
|---|---|---|
| OS | Windows 11 Home, build 26300 | Ubuntu 7.0.0-48-generic |
| CPU | AMD Ryzen AI 7 350 w/ Radeon 860M | Intel(R) N97 |
| Cores / threads | 8 / 16 | 4 / 4 |
| Clock | max/current 2000 MHz | max 3600 MHz, current ~2898 MHz |
| Governor | n/a | powersave |
| RAM | 23.62 GiB total, 4.81 GiB free at collection | 14.86 GiB total, 12.25 GiB available |
| Network | Wi-Fi, 84-9E-56-D7-07-15, 10.0.0.87/24, 866.7 Mbps link | wlp0s20f3, 74:13:ea:91:cf:58, 10.0.0.29/24 |
| MTU | 1500 | 1500 |
| Go binary | go1.27.5 windows/amd64 | go1.27.5 linux/amd64 (host toolchain go1.26.8) |
| GOMAXPROCS | 16 | 4 |
| Energy | `/sys/class/powercap` absent | RAPL exists (`package-0`) but `energy_uj` is root-only; read denied |
| Perf | n/a | `perf_event_paranoid=4`; energy/perf event access denied |

## BFT runtime results (10 runs each)

### Windows

| Metric | Min | Median | P90 | Max |
|---|---:|---:|---:|---:|
| Workload wall (ms) | 11.1566 | 11.61135 | 12.1965 | 12.7763 |
| ns/round | 557,830 | 580,567.5 | 609,825 | 638,815 |
| Process wall (s, includes startup) | 0.074 | 0.076 | 0.079 | 0.082 |
| Process user CPU (s) | 0.000 | 0.015 | 0.015 | 0.031 |
| Process sys CPU (s) | 0.030 | 0.039 | 0.047 | 0.077 |
| Heap alloc (bytes) | 2,365,752 | 2,617,612 | 2,653,624 | 2,653,864 |
| GC count | 1 | 1 | 1 | 1 |

Windows `/usr/bin/time` equivalent (bash `time`) includes process startup; the JSON
`elapsed_ns` is the measured workload only. Windows peak RSS was not captured.

### Desk-Mini

| Metric | Min | Median | P90 | Max |
|---|---:|---:|---:|---:|
| Workload wall (ms) | 13.2104 | 13.37947 | 13.51525 | 13.922571 |
| ns/round | 660,518.4 | 668,973.5 | 675,762.5 | 696,128.55 |
| Process wall (s, 10 ms resolution) | 0.01 | 0.01 | 0.01 | 0.01 |
| Process user CPU (s) | 0.01 | 0.01 | 0.01 | 0.01 |
| Process sys CPU (s) | 0.00 | 0.00 | 0.00 | 0.00 |
| Max RSS (KB) | 11,700 | 12,148 | 12,276 | 12,276 |
| Heap alloc (bytes) | 1,989,464 | 2,132,320 | 2,223,496 | 2,342,248 |
| GC count | 1 | 1 | 1 | 1 |

`/usr/bin/time` has 10 ms resolution, so its CPU time is coarse. The JSON
workload wall time is the more precise BFT timing.

## Network baseline

TCP single-stream, 128 MiB payload, Python `scripts/net_throughput.py`,
Windows `10.0.0.87` ↔ Desk-Mini `10.0.0.29` over Wi-Fi.

| Direction | Client time | Client throughput | Server time | Server throughput |
|---|---:|---:|---:|---:|
| Desk-Mini → Windows | 5.1980 s | 24.625 MiB/s | 5.1197 s | 25.001 MiB/s |
| Windows → Desk-Mini | 6.0851 s | 21.035 MiB/s | 5.3331 s | 24.001 MiB/s |

ICMP, 20 packets each direction:

| Direction | Loss | Min | Average | Max | Mdev |
|---|---|---:|---:|---:|---:|
| Windows → Desk-Mini | 0% | 11 ms | 14 ms | 30 ms | n/a |
| Desk-Mini → Windows | 0% | 8.845 ms | 13.066 ms | 23.386 ms | 3.056 ms |

Interface counter deltas (payload was 134,217,728 bytes = 128 MiB):

| Direction | Interface | Bytes moved | Packets | Errors/drops |
|---|---|---:|---:|---:|
| Desk-Mini → Windows | Desk-Mini `wlp0s20f3` tx | 134,389,094 | 2,172 | 0 / 0 |
| Desk-Mini → Windows | Windows Wi-Fi rx | 136,367,393 | n/a (API exposed bytes only) | n/a |
| Windows → Desk-Mini | Windows Wi-Fi tx | 140,396,944 | n/a | n/a |
| Windows → Desk-Mini | Desk-Mini `wlp0s20f3` rx | 140,348,910 | 92,756 | 0 / 0 |

The Windows counters include other background traffic; Desk-Mini deltas are
cleaner for this transfer. The 128 MiB payload plus TCP/IP/link overhead explains
the extra bytes. The asymmetry between directions is consistent with a
single-stream Python client/server and Wi-Fi conditions, not a BFT protocol
measurement.

## Caveats / what was not measured

- **No joules.** Windows has no RAPL/sysfs power counter in this environment.
  Desk-Mini has RAPL but the counter is root-only and `perf_event_paranoid=4`
  blocks energy events. Enabling read access (or passwordless sudo for a
  dedicated measurement agent) is required for true Joules.
- **No CPU cycles/instructions/cache events.** `perf` is restricted on
  Desk-Mini; Windows has no equivalent here. CPU time is from `time`/process
  accounting.
- **BFT workload is local/in-process.** It is not a network-distributed BFT
  run. The network baseline is separate TCP traffic.
- **Bytes are modeled**, not wire counts. For wire counts, use NIC counters or
  packet capture; the model excludes protocol framing.
- **Different hardware and GOMAXPROCS** (16 vs 4) mean this is a two-host
  baseline, not a controlled A/B speedup claim.
- Process CPU on Windows includes startup; the JSON workload time excludes it.
  Desk-Mini `/usr/bin/time` is 10 ms resolution.
- The binaries were built from the dirty working tree, not a clean release
  commit. Record the commit/dirty state with any result.

## Reproduction

From the repo root:

```bash
go build -o .tmp/bft-baseline/bftbench.exe ./cmd/bftbench
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o .tmp/bft-baseline/bftbench-linux ./cmd/bftbench

for i in $(seq 1 10); do
  TIMEFORMAT='%3R %3U %3S'
  { time ./.tmp/bft-baseline/bftbench.exe -iterations 20 \
      -out "test-results/baselines/windows/run${i}.json"; } \
    2> "test-results/baselines/windows/time${i}.txt"
done
```

On Desk-Mini, copy `bftbench-linux`, then:

```bash
for i in $(seq 1 10); do
  /usr/bin/time -f "%U %S %e %M" -o time${i}.txt \
    /tmp/bftbench-linux -iterations 20 -out run${i}.json
done
```

Network probe:

```bash
# Desk-Mini server
python3 /tmp/net_throughput.py server --bind 0.0.0.0 --port 9000 --bytes 134217728

# Windows client
python3 scripts/net_throughput.py client --host 10.0.0.29 --port 9000 --bytes 134217728
```

Raw artifacts are under `test-results/baselines/{windows,deskmini,network}/`.