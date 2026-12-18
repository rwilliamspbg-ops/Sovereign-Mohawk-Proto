#!/usr/bin/env python3
"""One-shot TCP throughput probe for a two-host LAN baseline.

On the receiving host:
  python3 net_throughput.py server --port 9000 --bytes 134217728

On the sending host:
  python3 net_throughput.py client --host 10.0.0.29 --port 9000 --bytes 134217728

The server sends exactly --bytes and the client consumes exactly --bytes. The
probe is intentionally simple: it measures TCP byte transfer time, not
application protocol overhead or BFT message timing.
"""

import argparse
import json
import socket
import sys
import time


def run_server(args):
    with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as srv:
        srv.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
        srv.bind((args.bind, args.port))
        srv.listen(1)
        conn, addr = srv.accept()
        with conn:
            conn.setsockopt(socket.IPPROTO_TCP, socket.TCP_NODELAY, 1)
            remaining = args.bytes
            started = time.perf_counter()
            chunk = bytearray(min(1024 * 1024, max(4096, args.bytes)))
            while remaining:
                n = min(len(chunk), remaining)
                conn.sendall(chunk[:n])
                remaining -= n
            elapsed = time.perf_counter() - started
    print(
        json.dumps(
            {
                "role": "server",
                "bind": args.bind,
                "port": args.port,
                "peer": addr[0],
                "bytes": args.bytes,
                "seconds": elapsed,
                "mib_per_second": (
                    args.bytes / elapsed / (1024 * 1024) if elapsed > 0 else None
                ),
            },
            separators=(",", ":"),
        )
    )


def run_client(args):
    with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as srv:
        srv.settimeout(args.timeout)
        srv.connect((args.host, args.port))
        srv.setsockopt(socket.IPPROTO_TCP, socket.TCP_NODELAY, 1)
        remaining = args.bytes
        received = 0
        started = time.perf_counter()
        while remaining:
            chunk = srv.recv(min(1024 * 1024, remaining))
            if not chunk:
                raise SystemExit("connection closed early")
            received += len(chunk)
            remaining -= len(chunk)
        elapsed = time.perf_counter() - started
    if received != args.bytes:
        raise SystemExit(f"received {received} bytes, expected {args.bytes}")
    print(
        json.dumps(
            {
                "role": "client",
                "host": args.host,
                "port": args.port,
                "bytes": received,
                "seconds": elapsed,
                "mib_per_second": (
                    received / elapsed / (1024 * 1024) if elapsed > 0 else None
                ),
            },
            separators=(",", ":"),
        )
    )


def main():
    parser = argparse.ArgumentParser()
    sub = parser.add_subparsers(dest="mode", required=True)

    server = sub.add_parser("server")
    server.add_argument("--bind", default="0.0.0.0")
    server.add_argument("--port", type=int, default=9000)
    server.add_argument("--bytes", type=int, default=128 * 1024 * 1024)
    server.set_defaults(func=run_server)

    client = sub.add_parser("client")
    client.add_argument("--host", required=True)
    client.add_argument("--port", type=int, default=9000)
    client.add_argument("--bytes", type=int, default=128 * 1024 * 1024)
    client.add_argument("--timeout", type=float, default=30.0)
    client.set_defaults(func=run_client)

    args = parser.parse_args()
    if args.bytes <= 0:
        parser.error("--bytes must be positive")
    args.func(args)


if __name__ == "__main__":
    main()
