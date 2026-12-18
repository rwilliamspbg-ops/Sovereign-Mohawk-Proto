# BFT Bounds Baseline — Windows + Desk-Mini

Date: 2026-12-18 (America/Vancouver)
Base commit: `38f2f71cbdadade3c409147cfb3222b1cc4c12d9`; this branch adds the `cmd/bftbench` runtime fields, the peak-RSS/CPU probes, and the wire benchmark artifacts.
Binary SHA-256 (`bftbench`):

- Windows: `910d4d5d8fa7d98f56213fb5a29913066d5a7d85213e8b64a5e938bef8f2a0d8`
- Linux: `08863abc403c534fbd99840d663874cb92a7e7fa43fd89ccdf9bcba2a2948e66`

The wire command is separate; its binaries are `bftnetbench.exe` / `bftnetbench-linux`.

## Workload

Same compiled benchmark on both hosts:

- Tiers: 3
- Committees per tier: 6
- Nodes per committee: 27
- Total nodes: 486
- Gradient dimension: 4 float64
- Rounds: **5000**
- Modeled bytes/round: 62,336
- Modeled bytes total: **311,680,000**
- Chernoff bound (`T=18`, `c=27`, `k=13`, `p=0.1`, `z=2`): `0.028806139580932533`
- Energy: unavailable on both hosts; no joules were fabricated.

The bytes are the explicit workload model, not wire bytes:
`nodes * (dimension*8*2 + 64) + 128`.

The 5000-round workload is roughly 2.4–2.5 s wall on both hosts and produces
324–340 GCs, so the timing and GC count are no longer dominated by process or
OS timer granularity.

## Host facts

| Metric | Windows machine (`Sovereign1`) | Desk-Mini |
|---|---|---|
| OS | Windows 11 Home, build 26300 | Ubuntu 7.0.0-48-generic |
| CPU | AMD Ryzen AI 7 350 w/ Radeon 860M | Intel(R) N97 |
| Cores / threads | 8 / 16 | 4 / 4 |
| Clock | max/current 2000 MHz | max 3600 MHz, current ~2898 MHz |
| Governor / power | n/a (Windows power plan) | powersave |
| RAM | 23.62 GiB total, 4.81 GiB free at collection | 14.86 GiB total, 12.25 GiB available |
| Network | Wi-Fi, MediaTek MT7922, 84-9E-56-D7-07-15, 10.0.0.87/24, Native 802.11, 866.7 Mbps PHY | wlp0s20f3, 74:13:ea:91:cf:58, 10.0.0.29/24, Wi-Fi 5 GHz 80 MHz, 433.3 Mbps negotiated, signal -30 dBm |
| MTU | 1500 | 1500 |
| Go binary | go1.27.5 windows/amd64 | go1.27.5 linux/amd64 (host toolchain go1.26.8) |
| GOMAXPROCS | 16 | 4 |
| Energy | `/sys/class/powercap` absent | RAPL exists (`package-0`) but `energy_uj` is root-only; read denied |
| Perf | n/a | `perf_event_paranoid=4`; energy/perf event access denied |

The link-speed/media fields are recorded specifically to explain the TCP
ceiling: Desk-Mini negotiates 433.3 Mbps over Wi-Fi, while Windows reports an
866.7 Mbps PHY link. TCP throughput is below both PHY rates because of
single-stream, Wi-Fi, and host conditions.

## BFT runtime results (10 runs each, 5000 rounds)

### Windows

| Metric | Min | Median | P90 | Max |
|---|---:|---:|---:|---:|
| Workload wall (ms) | 2369.2852 | 2393.6644 | 2419.9485 | 2452.3785 |
| ns/round | 473,857.04 | 478,732.88 | 483,989.7 | 490,475.7 |
| Process wall (s, includes startup) | 2.391 | 2.4145 | 2.441 | 2.479 |
| Process CPU (s, user+kernel) | 2.703125 | 2.8203125 | 2.921875 | 3.109375 |
| Heap alloc (bytes) | 864,176 | 2,169,968 | 3,099,040 | 3,291,176 |
| Peak RSS (bytes) | 17,780,736 | 21,483,520 | 24,383,488 | 29,556,736 |
| GC count | 334 | 336.5 | 339 | 340 |

Windows `time` files capture wall time only in this environment; the JSON
`process_cpu_seconds` and `peak_rss_bytes` are the authoritative process CPU
and peak-working-set values. The JSON `elapsed_ns` is the measured workload
only; process wall includes startup.

### Desk-Mini

| Metric | Min | Median | P90 | Max |
|---|---:|---:|---:|---:|
| Workload wall (ms) | 2465.37863 | 2474.6035615 | 2479.820258 | 2482.456739 |
| ns/round | 493,075.726 | 494,920.7123 | 495,964.0516 | 496,491.3478 |
| Process wall (s, includes startup) | 2.47 | 2.475 | 2.48 | 2.48 |
| Process CPU (s, user+kernel) | 2.66 | 2.67 | 2.68 | 2.68 |
| Heap alloc (bytes) | 622,488 | 1,713,924 | 3,046,568 | 3,277,496 |
| Peak RSS (bytes) | 14,790,656 | 15,210,496 | 15,327,232 | 15,343,616 |
| GC count | 324 | 326 | 329 | 329 |

Desk-Mini `/usr/bin/time` files also report user/system CPU and max RSS; the
JSON values are the authoritative process CPU and peak RSS. The 10 ms `time`
resolution does not limit the JSON workload timing.

### Cross-host read

Desk-Mini is about 3.4% slower on workload wall time in this run (median
2474.6 ms vs 2393.7 ms) and about 3.4% slower per round (494,921 vs 478,733
ns/round). This is not a controlled A/B: different CPUs, RAM, and `GOMAXPROCS`
(16 vs 4), and the process CPU includes different thread scheduling. The
useful result is that both hosts produce a stable ~2.4 s / ~5000-round workload
with hundreds of GCs, rather than a 20-round/~12 ms timer artifact.

## Wire serialized baseline (`cmd/bftnetbench`)

Separate from the compute simulator. This runs one 27-node, 4-dimensional
committee over a real TCP loopback connection, serializes the gradients,
deserializes them, and runs `internal.MultiKrumSelect`. It then runs five
independent wire fault levels: clean, link loss, corruption, duplicate traffic,
and node-offline. 200 rounds per level.

| Fault level | Windows success/failed | Windows serialized bytes/round | Windows ns/round | Desk-Mini success/failed | Desk-Mini serialized bytes/round | Desk-Mini ns/round |
|---|---:|---:|---:|---:|---:|---:|
| none | 200 / 0 | 2065 | 562,100 | 200 / 0 | 2065 | 231,147 |
| link_loss | 0 / 200 | 2065 | 435,822 | 0 / 200 | 2065 | 159,930 |
| corruption | 0 / 200 | 2065 | 438,872 | 0 / 200 | 2065 | 153,842 |
| duplicate | 200 / 0 | 4130 | 550,662 | 200 / 0 | 4130 | 231,553 |
| node_offline | 0 / 200 | 2065 | 292,644 | 0 / 200 | 2065 | 78,312 |

Modeled bytes/round for this 27-node/4-dim committee is 3,584. Actual JSON
serialized bytes are 2,065 (duplicate is 4,130 because both copies are
counted); the JSON encoding is not a production wire format and is smaller
than the modeled gradient/signature/proof budget. Loss/corruption/offline
rounds fail by design; clean/duplicate rounds complete.

This is a **loopback transport benchmark**, not a full 486-node LAN BFT
deployment. It isolates wire/serialization behavior and fault accounting. The
separate LAN TCP probe below measures bulk transfer; a full distributed BFT
wire benchmark is a follow-up once the production transport is wired for
multi-node rounds.

## Network baseline (LAN TCP, not BFT)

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
measurement. The ~21–25 MiB/s range is consistent with the recorded Wi-Fi
link rates and single-stream behavior.

## Caveats / what was not measured

- **No joules.** Windows has no RAPL/sysfs power counter in this environment.
  Desk-Mini has RAPL but the counter is root-only and `perf_event_paranoid=4`
  blocks energy events. Enabling read access (or passwordless sudo for a
  dedicated measurement agent) is required for true Joules.
- **No CPU cycles/instructions/cache events.** `perf` is restricted on
  Desk-Mini; Windows has no equivalent here. Process CPU time is captured from
  `GetProcessTimes`/proc accounting, not hardware PMU events.
- **BFT compute workload is local/in-process.** It is not a network-distributed
  BFT run. The wire benchmark is one committee over loopback; the network
  baseline is separate TCP traffic. A full 486-node LAN BFT wire benchmark is
  not wired yet.
- **Bytes are modeled**, not wire counts. For wire counts, use NIC counters or
  packet capture; the model excludes protocol framing. The wire JSON is a
  serialized test message, not the production gradient envelope.
- **Different hardware and GOMAXPROCS** (16 vs 4) mean this is a two-host
  baseline, not a controlled A/B speedup claim.
- The binaries were built from the branch working tree, not a clean release
  commit. Record the commit/dirty state with any result.

## Reproduction

From the repo root:

```bash
go build -o /tmp/bftbench.exe ./cmd/bftbench
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o /tmp/bftbench-linux ./cmd/bftbench

# Windows: 10 runs; use a wrapper because /usr/bin/time is not present here.
python3 - <<'PY'
import os, subprocess, time
exe = os.path.join(os.environ['USERPROFILE'], 'AppData/Local/Temp/bftbench.exe')
root = 'test-results/baselines/windows'
for i in range(1, 11):
    out = os.path.join(root, f'run{i}.json')
    t0 = time.perf_counter()
    subprocess.run([exe, '-iterations', '5000', '-out', out], check=True,
                   stdout=subprocess.DEVNULL)
    open(os.path.join(root, f'time{i}.txt'), 'w').write(
        f'{time.perf_counter()-t0:.3f} 0 0\n')
PY
```

On Desk-Mini, copy `bftbench-linux`, then:

```bash
for i in $(seq 1 10); do
  /usr/bin/time -f "%e %U %S %M" -o time${i}.txt \
    /tmp/bftbench-linux -iterations 5000 -out run${i}.json
done
```

Wire baseline:

```bash
go run ./cmd/bftnetbench -rounds 200 -out test-results/baselines/windows/wire.json
# and the Linux build on Desk-Mini, then copy wire.json back
```

Network probe:

```bash
# Desk-Mini server
python3 /tmp/net_throughput.py server --bind 0.0.0.0 --port 9000 --bytes 134217728

# Windows client
python3 scripts/net_throughput.py client --host 10.0.0.29 --port 9000 --bytes 134217728
```

Raw artifacts are under `test-results/baselines/{windows,deskmini,network}/`;
wire reports are `wire.json` in each host directory.