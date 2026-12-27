#!/usr/bin/env python3
"""Validate the Grafana dashboards and recording rules against a live Prometheus.

This is the accuracy gate for the observability set. It exists because the v2
dashboards looked fine and were not: 34 of their 126 panel queries referenced
metrics or recording rules this build never emits, so a third of the panels were
silently empty and several showed a synthetic exporter's invented numbers as if
they were measurements.

What it checks, in order:

1. Structure — every dashboard file parses, carries a unique non-empty `uid` and
   title, and every data panel has a datasource and at least one `expr`.
2. Data — every panel expression returns at least one series from Prometheus.
   A panel with no data is a failure, not a warning: an empty panel is how a
   dashboard lies.
3. Provenance — a panel whose data comes from the synthetic exporter must say so
   in its title or description, so nobody cites it as a measurement.
4. Recording rules — every rule Prometheus has loaded either produces series or is
   listed in PENDING_EMITTER_RULES below (metrics this build registers but never
   increments). A new silently-empty rule fails the check.

Usage:
  python3 scripts/check_grafana_dashboards.py                     # live check
  PROMETHEUS_URL=http://host:9090 python3 scripts/check_grafana_dashboards.py
  python3 scripts/check_grafana_dashboards.py --offline           # structure only
"""

from __future__ import annotations

import argparse
import glob
import http.client
import json
import os
import pathlib
import re
import sys
import time
import urllib.error
import urllib.parse
import urllib.request

ROOT = pathlib.Path(__file__).resolve().parent.parent
DASHBOARD_GLOB = str(ROOT / "monitoring" / "grafana" / "dashboards" / "**" / "*.json")
DEFAULT_PROM = os.environ.get("PROMETHEUS_URL", "http://127.0.0.1:9090")

# Recording rules whose source metric is registered by internal/metrics but never
# incremented by this build (see the group comment in recording-rules.yml). They
# are expected to produce nothing; anything else that produces nothing fails.
PENDING_EMITTER_RULES = {
    "mohawk:fedavg_gradient_throughput:avg5m",
    "mohawk:thinker_clause:manual_review_threshold",
    "mohawk:migration_latency_ms:p95",
    "mohawk:migration_requests:rate1m",
    "mohawk:migration_requests:failure_rate_5m",
    "mohawk:authz_denials:rate5m",
    "mohawk:migration_signature_path:rate1m",
    "mohawk:federated_anomalies:increase5m",
    "mohawk:federated_high_anomalies:increase5m",
}

SYNTHETIC_JOB = "pyapi-exporter"
SYNTHETIC_MARKERS = ("synthetic", "fabricated")


def prom_query(base: str, expr: str, attempts: int = 3) -> list:
    """Query Prometheus, retrying a dropped connection.

    A single reset (Prometheus restarting, or a burst of parallel queries from
    another checker) must not fail the gate -- but a genuine parse error or an
    empty result must, so those are not retried.
    """
    url = f"{base}/api/v1/query?" + urllib.parse.urlencode({"query": expr})
    last: Exception | None = None
    for attempt in range(attempts):
        try:
            with urllib.request.urlopen(url, timeout=20) as resp:
                payload = json.load(resp)
        except (urllib.error.URLError, OSError, http.client.HTTPException) as exc:
            last = exc
            if attempt + 1 < attempts:
                time.sleep(1.5 * (attempt + 1))
            continue
        if payload.get("status") != "success":
            raise RuntimeError(f"prometheus error: {payload.get('error')}")
        return payload["data"]["result"]
    raise RuntimeError(f"prometheus unreachable after {attempts} attempts: {last}")


def expand_variables(expr: str, dashboard: dict) -> str:
    """Replace Grafana template variables with their "all" value.

    Panel expressions legitimately contain `$node` / `$instance`; Prometheus does
    not understand them, so a raw query would fail with a parse error and the
    panel would be reported as dead. Substituting `.*` reproduces what Grafana
    sends when the variable is set to All.
    """
    for v in (dashboard.get("templating") or {}).get("list", []) or []:
        name = v.get("name")
        if not name:
            continue
        all_value = v.get("allValue") or ".*"
        expr = re.sub(r"\$\{" + re.escape(name) + r"\}", all_value, expr)
        expr = re.sub(r"\[\[" + re.escape(name) + r"\]\]", all_value, expr)
        expr = re.sub(r"\$" + re.escape(name) + r"\b", all_value, expr)
    # Grafana's own interval variables.
    expr = re.sub(r"\$\{?__rate_interval\}?", "5m", expr)
    expr = re.sub(r"\$\{?__interval\}?", "1m", expr)
    expr = re.sub(r"\$\{?__range\}?", "6h", expr)
    return expr


def iter_panels(panels):
    for p in panels or []:
        if p.get("type") == "row":
            yield from iter_panels(p.get("panels"))
            continue
        yield p


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--offline", action="store_true", help="structure checks only (no Prometheus)")
    ap.add_argument("--prometheus", default=DEFAULT_PROM)
    args = ap.parse_args()

    failures: list[str] = []
    files = sorted(glob.glob(DASHBOARD_GLOB, recursive=True))
    if not files:
        print("no dashboard files found", file=sys.stderr)
        return 1

    seen_uids: dict[str, str] = {}
    checked = 0

    for path in files:
        name = os.path.relpath(path, ROOT)
        try:
            dash = json.loads(pathlib.Path(path).read_text(encoding="utf-8"))
        except json.JSONDecodeError as exc:
            failures.append(f"{name}: invalid JSON: {exc}")
            continue

        uid = dash.get("uid") or ""
        title = dash.get("title") or ""
        if not uid:
            failures.append(f"{name}: missing uid")
        elif uid in seen_uids:
            failures.append(f"{name}: duplicate uid {uid!r} (also in {seen_uids[uid]})")
        else:
            seen_uids[uid] = name
        if not title:
            failures.append(f"{name}: missing title")

        for p in iter_panels(dash.get("panels")):
            ptype = p.get("type", "?")
            ptitle = p.get("title", "(untitled)")
            if ptype == "text":
                continue
            if not p.get("datasource"):
                failures.append(f"{name}: panel {ptitle!r} has no datasource")
            if ptype == "timeseries":
                # Grafana 9+ ignores drawing options placed at the panel root, so a
                # panel written that way silently loses its stacking/fill/line width.
                if "custom" in p:
                    failures.append(f"{name}: panel {ptitle!r} has drawing options at the panel "
                                    f"root; they belong in fieldConfig.defaults.custom")
                elif "custom" not in (p.get("fieldConfig", {}).get("defaults") or {}):
                    failures.append(f"{name}: panel {ptitle!r} is a timeseries without "
                                    f"fieldConfig.defaults.custom (drawing options would fall back to defaults)")
            targets = [t for t in (p.get("targets") or []) if t.get("expr")]
            if not targets:
                failures.append(f"{name}: panel {ptitle!r} has no query")
                continue
            if args.offline:
                continue
            for t in targets:
                expr = expand_variables(t["expr"], dash)
                checked += 1
                try:
                    result = prom_query(args.prometheus, expr)
                except (urllib.error.URLError, RuntimeError, OSError, TimeoutError) as exc:
                    failures.append(f"{name}: panel {ptitle!r}: prometheus unreachable/error: {exc}")
                    continue
                if not result:
                    failures.append(f"{name}: panel {ptitle!r} returned no series: {expr}")
                blob = f"{ptitle} {p.get('description','')}".lower()
                if f'job="{SYNTHETIC_JOB}"' in expr and not any(m in blob for m in SYNTHETIC_MARKERS):
                    failures.append(
                        f"{name}: panel {ptitle!r} uses the synthetic {SYNTHETIC_JOB} source "
                        f"but does not label it as such (title/description needs one of {SYNTHETIC_MARKERS})")

    rules_checked = 0
    if not args.offline:
        try:
            with urllib.request.urlopen(f"{args.prometheus}/api/v1/rules?type=record", timeout=20) as resp:
                payload = json.load(resp)
        except (urllib.error.URLError, TimeoutError) as exc:
            failures.append(f"could not read recording rules: {exc}")
            payload = {"data": {"groups": []}}
        for group in payload["data"]["groups"]:
            for rule in group["rules"]:
                rules_checked += 1
                rname = rule["name"]
                if rule.get("health") not in (None, "ok"):
                    failures.append(f"recording rule {rname!r} unhealthy: {rule.get('lastError')}")
                    continue
                if prom_query(args.prometheus, rname):
                    continue
                if rname in PENDING_EMITTER_RULES:
                    continue
                failures.append(
                    f"recording rule {rname!r} produces no series and is not in PENDING_EMITTER_RULES "
                    f"(either fix its source metric or declare it)")

    print(f"dashboards: {len(files)} files, {checked} panel queries checked"
          + ("" if args.offline else f", {rules_checked} recording rules checked"))
    if failures:
        print(f"\n{len(failures)} failure(s):", file=sys.stderr)
        for f in failures:
            print(f"  - {f}", file=sys.stderr)
        return 1
    print("grafana dashboard check passed")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
