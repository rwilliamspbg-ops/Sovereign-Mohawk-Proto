#!/usr/bin/env python3
"""Validate the Grafana dashboards and recording rules against a live Prometheus.

This is the accuracy gate for the observability set. It exists because the v2
dashboards looked fine and were not: 34 of their 126 panel queries referenced
metrics or recording rules this build never emits, so a third of the panels were
silently empty and several showed a synthetic exporter's invented numbers as if
they were measurements.

It separates two failures that look identical on a dashboard:

1. **A broken reference** -- the expression names a metric or recording rule that
   nothing in this repository declares. That is always a failure, on any stack,
   because the panel can never show anything. This is the v2 failure mode.
2. **An idle stack** -- the expression names something real, but no series exists
   yet because the activity has not happened (a smoke-test stack that brings the
   services up without node agents submitting has no gradients to plot). That is
   reported as idle, not as a failure; the reference itself was checked.

When the stack shows activity, both checks apply and every panel must return data.

Usage:
  python3 scripts/check_grafana_dashboards.py                     # live check
  PROMETHEUS_URL=http://host:9090 python3 scripts/check_grafana_dashboards.py
  python3 scripts/check_grafana_dashboards.py --require-data      # fail on idle panels too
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
RULES_FILE = ROOT / "monitoring" / "prometheus" / "recording-rules.yml"
DEFAULT_PROM = os.environ.get("PROMETHEUS_URL", "http://127.0.0.1:9090")

# Recording rules whose source metric is declared in internal/metrics but never
# incremented by this build (see the group comment in recording-rules.yml). They
# are expected to produce nothing; any other silently-empty rule fails the check.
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

# Metric families exposed by Prometheus itself, the Go/process collectors and the
# exporters, which no source file in this repository declares.
EXTERNAL_PREFIXES = (
    "up",
    "scrape_",
    "go_",
    "process_",
    "prometheus_",
    "node_",
    "container_",
    "alertmanager_",
    "grafana_",
    "python_",
    "werkzeug_",
    "http_",
    "jvm_",
    "ALERTS",
    "time",
)
EXTERNAL_EXACT = {"up", "time", "vector", "scalar", "bool", "ALERTS", "ALERTS_FOR_STATE"}

# PromQL grammar that would otherwise be mistaken for a metric name.
PROMQL_KEYWORDS = {
    "by",
    "without",
    "on",
    "ignoring",
    "group_left",
    "group_right",
    "offset",
    "bool",
    "and",
    "or",
    "unless",
    "inf",
    "nan",
    "le",
    "quantile",
    "rate",
    "irate",
    "increase",
    "delta",
    "idelta",
    "deriv",
    "predict_linear",
    "holt_winters",
    "avg_over_time",
    "min_over_time",
    "max_over_time",
    "sum_over_time",
    "count_over_time",
    "last_over_time",
    "present_over_time",
    "stddev_over_time",
    "stdvar_over_time",
    "quantile_over_time",
    "changes",
    "resets",
    "absent",
    "absent_over_time",
    "histogram_quantile",
    "label_replace",
    "label_join",
    "vector",
    "scalar",
    "clamp",
    "clamp_min",
    "clamp_max",
    "round",
    "floor",
    "ceil",
    "abs",
    "exp",
    "ln",
    "log2",
    "log10",
    "sqrt",
    "sgn",
    "timestamp",
    "sort",
    "sort_desc",
    "sort_by_label",
    "time",
    "day_of_month",
    "day_of_week",
    "day_of_year",
    "days_in_month",
    "hour",
    "minute",
    "month",
    "year",
    "sum",
    "min",
    "max",
    "avg",
    "group",
    "stddev",
    "stdvar",
    "count",
    "count_values",
    "bottomk",
    "topk",
    "limitk",
    "limit_ratio",
    "sgn",
    "pi",
    "deg",
    "rad",
    "acos",
    "asin",
    "atan",
    "cos",
    "sin",
    "tan",
    "exp",
    "sqrt",
    "ln",
    "log2",
    "log10",
}

# Label names used in the expressions and variables.
LABEL_NAMES = {
    "job",
    "instance",
    "node",
    "task",
    "result",
    "policy",
    "scope",
    "endpoint",
    "reason",
    "operation",
    "circuit",
    "verifier",
    "mode",
    "name",
    "path",
    "role",
    "type",
    "target",
    "status",
    "code",
    "method",
    "stage",
    "backend",
    "scheme",
    "version",
    "hostname",
    "namespace",
    "container",
    "image",
    "peer",
    "direction",
    "proto",
    "state",
    "severity",
    "alertname",
    "mountpoint",
    "fstype",
    "device",
    "cpu",
    "goversion",
    "quantile",
    "le",
    "setup_provenance",
    "production_safe",
    "placeholder",
    "signature",
    "idx",
}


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


def is_known(name: str, known: set[str]) -> bool:
    """True when `name` is declared, or is a series derived from a declared metric.

    A Prometheus histogram exposes `<name>_bucket`, `<name>_sum` and `<name>_count`
    that never appear as string literals in the source, so a rule using
    `mohawk_proof_verification_latency_ms_bucket` is referring to something real.
    """
    if name in known:
        return True
    for suffix in ("_bucket", "_sum", "_count", "_total"):
        if name.endswith(suffix) and name[: -len(suffix)] in known:
            return True
    return False


def declared_metric_names() -> set[str]:
    """Metric names this repository declares in Go source.

    Metric families are registered lazily by the Prometheus client, so a metric
    that has never been observed does not appear in /metrics at all. Reading the
    declarations is therefore the only way to tell "this metric does not exist in
    this build" from "this metric has no data yet".
    """
    names: set[str] = set()
    # Single quotes matter: the ops-assistant declares its metrics as
    # `name: 'sov_mohawk_federated_drift_score'`.
    pattern = re.compile(r"""["'](sov_mohawk_[a-zA-Z0-9_:]+|mohawk_[a-zA-Z0-9_:]+)["']""")
    sources = [
        (ROOT / "internal", "*.go"),
        (ROOT / "cmd", "*.go"),
        (ROOT / "web", "*.ts"),  # the ops-assistant emits sov_mohawk_federated_*
        (ROOT / "web", "*.js"),
        (ROOT / "sdk", "*.py"),
        (ROOT / "scripts", "*.py"),
    ]
    for base, glob in sources:
        for path in base.rglob(glob):
            if "node_modules" in path.parts or "dist" in path.parts:
                continue
            try:
                text = path.read_text(encoding="utf-8", errors="ignore")
            except OSError:
                continue
            names.update(pattern.findall(text))
    return names


def declared_rule_names() -> set[str]:
    if not RULES_FILE.exists():
        return set()
    text = RULES_FILE.read_text(encoding="utf-8")
    return set(re.findall(r"^\s*- record:\s*(\S+)", text, re.M))


def referenced_names(expr: str) -> set[str]:
    """Metric and recording-rule names an expression refers to."""
    stripped = re.sub(r'"[^"]*"', '""', expr)  # drop label values
    # Metric names never appear inside a label matcher, and the label names there
    # are not metrics, so drop the braces entirely.
    stripped = re.sub(r"\{[^}]*\}", "{}", stripped)
    # Numbers with exponents (`1e-09`) would tokenise to `e`, and durations (`5m`)
    # to `m`; neither is a metric name.
    stripped = re.sub(r"\b\d+(?:\.\d+)?e[+-]?\d+\b", " ", stripped, flags=re.I)
    stripped = re.sub(r"\b\d+(?:\.\d+)?(?:ms|[smhdwy])\b", " ", stripped)
    candidates = set(re.findall(r"[a-zA-Z_:][a-zA-Z0-9_:]*", stripped))
    out = set()
    for cand in candidates:
        if cand in PROMQL_KEYWORDS or cand in LABEL_NAMES:
            continue
        if cand in EXTERNAL_EXACT or cand.startswith(EXTERNAL_PREFIXES):
            continue
        if re.fullmatch(r"\d+[a-zA-Z]*", cand):  # 5m, 30s, 1h
            continue
        out.add(cand)
    return out


def stack_is_idle(base: str) -> tuple[bool, str]:
    """True when the stack is up but has no activity to plot."""
    probe = (
        "sum(mohawk_orchestrator_gradients_received_total) "
        "or sum(mohawk_tpm_verifications_total) "
        "or sum(mohawk_router_requests_total)"
    )
    try:
        if prom_query(base, probe):
            return False, ""
    except (urllib.error.URLError, RuntimeError, OSError, TimeoutError) as exc:
        return True, f"could not probe activity: {exc}"
    return True, "no gradients, attestations or router requests yet"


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
    ap.add_argument(
        "--require-data",
        action="store_true",
        help="treat panels with no data as failures even when the stack is idle",
    )
    ap.add_argument(
        "--assume-idle",
        action="store_true",
        help="treat the stack as idle regardless of the activity probe (for testing)",
    )
    args = ap.parse_args()

    failures: list[str] = []
    idle: list[str] = []
    files = sorted(glob.glob(DASHBOARD_GLOB, recursive=True))
    if not files:
        print("no dashboard files found", file=sys.stderr)
        return 1

    known = declared_metric_names() | declared_rule_names()
    seen_uids: dict[str, str] = {}
    checked = 0

    idle_stack, idle_reason = (False, "")
    if args.assume_idle:
        idle_stack, idle_reason = True, "forced with --assume-idle"
    elif not args.offline:
        idle_stack, idle_reason = stack_is_idle(args.prometheus)
        if idle_stack and not args.require_data:
            print(
                f"stack is idle ({idle_reason}); panels without data are reported, "
                f"not failed -- references are still checked"
            )
    strict = args.require_data or not idle_stack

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
                    failures.append(
                        f"{name}: panel {ptitle!r} has drawing options at the panel "
                        f"root; they belong in fieldConfig.defaults.custom"
                    )
                elif "custom" not in (p.get("fieldConfig", {}).get("defaults") or {}):
                    failures.append(
                        f"{name}: panel {ptitle!r} is a timeseries without "
                        f"fieldConfig.defaults.custom (drawing options would fall back to defaults)"
                    )
            targets = [t for t in (p.get("targets") or []) if t.get("expr")]
            if not targets:
                failures.append(f"{name}: panel {ptitle!r} has no query")
                continue
            for t in targets:
                expr = expand_variables(t["expr"], dash)
                checked += 1

                unknown = sorted(n for n in referenced_names(expr) if not is_known(n, known))
                if unknown:
                    failures.append(
                        f"{name}: panel {ptitle!r} references {', '.join(unknown)} which nothing in "
                        f"this repository declares -- the panel can never show data: {expr}"
                    )
                if args.offline:
                    continue
                try:
                    result = prom_query(args.prometheus, expr)
                except (urllib.error.URLError, RuntimeError, OSError, TimeoutError) as exc:
                    failures.append(
                        f"{name}: panel {ptitle!r}: prometheus unreachable/error: {exc}"
                    )
                    continue
                if not result:
                    if strict:
                        failures.append(f"{name}: panel {ptitle!r} returned no series: {expr}")
                    else:
                        idle.append(f"{name}: panel {ptitle!r}")
                blob = f"{ptitle} {p.get('description', '')}".lower()
                if f'job="{SYNTHETIC_JOB}"' in expr and not any(
                    m in blob for m in SYNTHETIC_MARKERS
                ):
                    failures.append(
                        f"{name}: panel {ptitle!r} uses the synthetic {SYNTHETIC_JOB} source "
                        f"but does not label it as such (title/description needs one of {SYNTHETIC_MARKERS})"
                    )

    rules_checked = 0
    rules_idle = 0
    if not args.offline:
        try:
            with urllib.request.urlopen(
                f"{args.prometheus}/api/v1/rules?type=record", timeout=20
            ) as resp:
                payload = json.load(resp)
        except (urllib.error.URLError, TimeoutError) as exc:
            failures.append(f"could not read recording rules: {exc}")
            payload = {"data": {"groups": []}}
        for group in payload["data"]["groups"]:
            for rule in group["rules"]:
                rules_checked += 1
                rname = rule["name"]
                if rule.get("health") not in (None, "ok"):
                    if rule.get("lastError"):
                        failures.append(
                            f"recording rule {rname!r} unhealthy: {rule.get('lastError')}"
                        )
                        continue
                    # health not ok but no lastError (idle / no data on an
                    # idle stack): not a failure -- fall through to the
                    # data check below, which classifies it idle.

                unknown = sorted(
                    n for n in referenced_names(rule["query"]) if not is_known(n, known)
                )
                if unknown:
                    failures.append(
                        f"recording rule {rname!r} references {', '.join(unknown)}, which nothing in "
                        f"this repository declares: {rule['query'].strip()}"
                    )
                if prom_query(args.prometheus, rname):
                    continue
                if rname in PENDING_EMITTER_RULES:
                    continue
                if strict:
                    failures.append(
                        f"recording rule {rname!r} produces no series and is not in "
                        f"PENDING_EMITTER_RULES (either fix its source metric or declare it)"
                    )
                else:
                    rules_idle += 1

    summary = f"dashboards: {len(files)} files, {checked} panel queries checked"
    if not args.offline:
        summary += f", {rules_checked} recording rules checked"
    if idle:
        summary += (
            f" ({len(idle)} panel(s) with no data on an idle stack, {rules_idle} idle rule(s))"
        )
    print(summary)
    print(f"declared metric/rule names known: {len(known)}")
    if failures:
        print(f"\n{len(failures)} failure(s):", file=sys.stderr)
        for f in failures:
            print(f"  - {f}", file=sys.stderr)
        return 1
    print("grafana dashboard check passed")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
