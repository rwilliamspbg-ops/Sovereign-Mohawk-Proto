# Two-host LAN readiness evidence (2026-11-28)

- Repo commit: `fe01f3858` (main after PRs #458–#464)
- Host A: Windows 11 Zenbook (`Sovereign1`), 32 GB host RAM
- Host B: Ubuntu Desk-Mini (`Desk-Mini`), 14 GiB RAM
- Status: **network/readiness evidence only. No stack was launched, no agents
  were registered, no gradients were submitted.** See blockers below.

## Commands and real output

### Host identification

Host A:
```
powershell.exe -NoProfile -Command "Get-NetIPAddress -AddressFamily IPv4 ..."
Wi-Fi                        10.0.0.87      24
Npcap Loopback Adapter       169.254.114.200 16   (not a LAN address)
```
Host B:
```
ip -4 -o addr show scope global
3: wlp0s20f3 inet 10.0.0.29/24 ...
4: docker0   inet 172.17.0.1/16 ...
```

### Bidirectional reachability

A → B ICMP:
```
ping -n 2 10.0.0.29
Sent = 2, Received = 2, Lost = 0
Minimum = 9ms, Maximum = 58ms, Average = 33ms
```
A → B TCP:22, 20 fresh connects (Python `socket.create_connection`):
```
n 20  min 10.08  p50 31.1  p95 50.3  max 61.95  ms
```
B → A ICMP:
```
ping -c 2 -W 2 10.0.0.87
2 packets transmitted, 2 received, 0% packet loss
rtt min/avg/max/mdev = 7.288/18.523/29.759/11.235 ms
```
B → A TCP:445 timed out (Windows-smeb port not reachable from the LAN).
B → A TCP:9999 against a temporary Host A `python3 -m http.server` bound to
`0.0.0.0`, 20 fresh connects:
```
n 20  min 9.3  p50 11.12  p95 27.84  max 28.9  ms
```
The temporary server was stopped after the probe. A published Docker port
would be tested the same way; no Docker port was listening at probe time.

### Docker and image inventory

```
docker version                A: 29.9.3   B: 29.8.0
docker compose version        A: v5.7.1   B: v5.8.1
docker ps                     A: empty    B: empty
docker info (A)               Total Memory: 3.879GiB, OS Docker Desktop
B free -h                     total 14Gi, used 2.6Gi, available 12Gi
B /dev/tpm*                   /dev/tpm0, /dev/tpmrm0 present
```
Same-tag image IDs differ across hosts:
```
orchestrator:latest  A sha256:13aa5a52fea530afb09674c122c40ab71137f2c1e8aa940b06153d2b3b608d66
                     B sha256:6f37a6eb3360803a8461c6ea6ebc169a0160ee2bf332d8a185c24476aebc3fcb
node-agent-1:latest  A sha256:1c6afed25a78bf49c7f95ba4ae54200d19452b9450c1f5e2502da678a8268429
                     B sha256:188bda414c0d3d40c39613d6fffa38328fd581e085a822849f3167196890c5dd
```
This is the classic `:latest` trap: identical tags do not mean identical
bits. The plan requires `docker save`/`load` and ID verification before any
agent dials in.

## Blockers to launching (not worked around)

1. **Docker Desktop VM memory is 3.879 GiB**, not the 32 GB host RAM or the
   13.46 GiB used in the k8s scale evidence. A 50-agent run needs either a
   `.wslconfig` memory increase (operator action; requires `wsl --shutdown`)
   or a Phase-1-only trimmed profile. No host config was changed.
2. **Image ID mismatch** across hosts for the same tags — must be fixed first.
3. **No SAN-bearing orchestrator certificate for `10.0.0.87`** was present in
   the tracked checkout; the auto-generated leaf covers only Docker DNS names
   and `127.0.0.1`. Re-signing requires the shared CA and operator approval.
4. Windows `curl` cannot present separate PEM cert/key for mTLS checks; use
   Host B's curl, as the plan specifies.

## What this evidence establishes

Both hosts are on the same `10.0.0.0/24` LAN; ICMP and fresh-TCP paths work in
both directions with measured p50/p95 under 32 ms and 51 ms respectively;
Host B has a real TPM device and ~12 GiB available memory; both hosts have
usable Docker/Compose versions and the required images exist locally.

## What it does not establish

No orchestrator health, no agent registration, no mTLS handshake, no gradient
submission, no Multi-Krum decision, no stability window, no resource scaling
curve. All of those remain Phase 1–3 work. This is not WAN or multi-region
evidence, and it says nothing about the formal model-vs-runtime gap (matrix
rows 1/43/48, `COMMITTEE_SELECTION_AUDIT.md`,
`MULTIKRUM_SELECTION_BIAS_OBSTRUCTION.md`).
