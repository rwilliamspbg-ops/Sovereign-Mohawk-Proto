#!/usr/bin/env python3
"""Generate the Grafana dashboards under monitoring/grafana/dashboards/v3/.

The dashboards are generated from the spec below rather than hand-edited, so the
panel set is reviewable as a small, structured diff and cannot drift silently:
`--check` fails when the committed JSON differs from the spec.

Every panel expression in this file was validated against a live Prometheus
(`scripts/check_grafana_dashboards.py` re-runs that validation, and fails on any
panel that returns no series). Metric ownership matters here: the `mohawk_*`
metrics are registered in every service through internal/metrics, so a naive
query returns one series per scrape target with five meaningless zeros. Panels
therefore pin `job`/`instance` to the service that actually owns the metric, and
the ones fed by the synthetic pyapi-metrics-exporter say so in the panel
description.

Usage:
  python3 scripts/generate_grafana_dashboards.py           # write the files
  python3 scripts/generate_grafana_dashboards.py --check   # fail on drift
"""

from __future__ import annotations

import argparse
import json
import pathlib
import sys

ROOT = pathlib.Path(__file__).resolve().parent.parent
OUT_DIR = ROOT / "monitoring" / "grafana" / "dashboards" / "v3"
DS = {"type": "prometheus", "uid": "prometheus-main"}

# ---------------------------------------------------------------- panel helpers

STAT = "stat"
TS = "timeseries"
TABLE = "table"
TEXT = "text"


def _field(
    unit=None, decimals=None, mappings=None, thresholds=None, minv=None, maxv=None, color_mode=None
):
    cfg = {}
    if unit:
        cfg["unit"] = unit
    if decimals is not None:
        cfg["decimals"] = decimals
    if mappings:
        cfg["mappings"] = mappings
    if minv is not None or maxv is not None:
        cfg["min"] = minv
        cfg["max"] = maxv
    if thresholds:
        cfg["thresholds"] = {"mode": "absolute", "steps": thresholds}
    if color_mode:
        cfg["color"] = {"mode": color_mode}
    return {"defaults": cfg, "overrides": []}


def stat(
    pid,
    title,
    expr,
    x,
    y,
    w=6,
    h=5,
    unit=None,
    desc="",
    thresholds=None,
    mappings=None,
    instant=True,
    decimals=None,
    legend="",
):
    return {
        "id": pid,
        "type": STAT,
        "title": title,
        "description": desc,
        "datasource": DS,
        "gridPos": {"h": h, "w": w, "x": x, "y": y},
        "fieldConfig": _field(
            unit=unit, decimals=decimals, mappings=mappings, thresholds=thresholds
        ),
        "options": {
            "reduceOptions": {"calcs": ["lastNotNull"], "fields": "", "values": False},
            "colorMode": "value",
            "graphMode": "area",
            "justifyMode": "auto",
            "orientation": "auto",
            "textMode": "auto",
            "wideLayout": True,
        },
        "targets": [
            {
                "datasource": DS,
                "expr": expr,
                "instant": instant,
                "range": not instant,
                "legendFormat": legend or "__auto",
                "refId": "A",
            }
        ],
    }


def timeseries(
    pid,
    title,
    targets,
    x,
    y,
    w=12,
    h=8,
    unit=None,
    desc="",
    stack=False,
    fill=8,
    thresholds=None,
    decimals=None,
    legend_calcs=("lastNotNull", "max"),
):
    field = _field(unit=unit, decimals=decimals, thresholds=thresholds, minv=0)
    # Drawing options belong in fieldConfig.defaults.custom for Grafana 9+; at the
    # panel root they are ignored and every panel falls back to the defaults.
    field["defaults"]["custom"] = {
        "drawStyle": "line",
        "lineInterpolation": "linear",
        "lineWidth": 2,
        "fillOpacity": fill,
        "gradientMode": "opacity",
        "showPoints": "never",
        "spanNulls": False,
        "pointSize": 5,
        "stacking": {"mode": "normal" if stack else "none"},
        "axisPlacement": "auto",
        "axisLabel": "",
        "scaleDistribution": {"type": "linear"},
        "hideFrom": {"legend": False, "tooltip": False, "viz": False},
    }
    return {
        "id": pid,
        "type": TS,
        "title": title,
        "description": desc,
        "datasource": DS,
        "gridPos": {"h": h, "w": w, "x": x, "y": y},
        "fieldConfig": field,
        "options": {
            "legend": {
                "displayMode": "table",
                "placement": "bottom",
                "showLegend": True,
                "calcs": list(legend_calcs),
            },
            "tooltip": {"mode": "multi", "sort": "desc"},
        },
        "targets": [
            {"datasource": DS, "expr": expr, "legendFormat": legend, "refId": chr(65 + i)}
            for i, (expr, legend) in enumerate(targets)
        ],
    }


def table(
    pid,
    title,
    targets,
    x,
    y,
    w=12,
    h=8,
    desc="",
    unit=None,
    transformations=None,
    overrides=None,
    instant=True,
):
    return {
        "id": pid,
        "type": TABLE,
        "title": title,
        "description": desc,
        "datasource": DS,
        "gridPos": {"h": h, "w": w, "x": x, "y": y},
        "fieldConfig": {"defaults": ({"unit": unit} if unit else {}), "overrides": overrides or []},
        "options": {
            "showHeader": True,
            "cellHeight": "sm",
            "footer": {"show": False, "reducer": ["sum"], "countRows": False, "fields": ""},
        },
        "targets": [
            {
                "datasource": DS,
                "expr": expr,
                "legendFormat": legend,
                "instant": instant,
                "range": not instant,
                "format": "table",
                "refId": chr(65 + i),
            }
            for i, (expr, legend) in enumerate(targets)
        ],
        "transformations": transformations or [],
    }


def text(pid, title, content, x, y, w=12, h=6):
    return {
        "id": pid,
        "type": TEXT,
        "title": title,
        "datasource": DS,
        "gridPos": {"h": h, "w": w, "x": x, "y": y},
        "options": {
            "mode": "markdown",
            "code": {"language": "plaintext", "showLineNumbers": False, "showMiniMap": False},
            "content": content,
        },
    }


def row(pid, title, y):
    return {
        "id": pid,
        "type": "row",
        "title": title,
        "collapsed": False,
        "gridPos": {"h": 1, "w": 24, "x": 0, "y": y},
        "panels": [],
    }


def dashboard(uid, title, tags, panels, description="", templating=None, links=None):
    return {
        "uid": uid,
        "title": title,
        "description": description,
        "tags": tags,
        "timezone": "browser",
        "schemaVersion": 39,
        "version": 1,
        "refresh": "30s",
        "editable": True,
        "graphTooltip": 1,
        "time": {"from": "now-6h", "to": "now"},
        "templating": {"list": templating or []},
        "links": links or [],
        "panels": panels,
    }


def var(name, query, label=None, multi=True, include_all=True, current="$__all"):
    return {
        "name": name,
        "label": label or name,
        "type": "query",
        "datasource": DS,
        "query": {"query": query, "refId": "StandardVariableQuery"},
        "refresh": 2,
        "multi": multi,
        "includeAll": include_all,
        "allValue": ".*",
        "current": {"selected": True, "text": current, "value": current},
        "options": [],
        "skipUrlSync": False,
        "sort": 1,
    }


NAV = """**Sovereign Mohawk observability — v3**

| Dashboard | Audience | Answers |
|---|---|---|
| [Admin overview](/d/smp-v3-admin-overview) | operator / exec | is the network up, is attestation working, is policy enforced |
| [Architect: protocol](/d/smp-v3-architect-protocol) | architect / auditor | what the protocol actually proves and emits |
| [Engineer: runtime](/d/smp-v3-engineer-runtime) | engineer / on-call | per-service resource use, scrape health, where the load is |
| [Drilldown: node & round](/d/smp-v3-drilldown-node-round) | engineer | one node, one instance, round by round |

Every panel is validated against a live Prometheus by
`scripts/check_grafana_dashboards.py`; a panel that returns no series fails that check.
The v2 dashboard set was retired with this change: 34 of its 126 panel queries
referenced metrics or recording rules this build never emits.
"""

PROVENANCE = """**Where each number comes from**

| Source (`job`) | Real or synthetic | Notes |
|---|---|---|
| `orchestrator` (:9091) | **real** | rounds, per-node gradient receipts, quotes, attestation verifications, liveness, PQC policy |
| `node-agents` (:9100) | **real** | per-node attestation verifications, IPFS operations, ZK setup provenance, aggregation workers |
| `federated-router` (:8088) | **real** | publish/provenance counters, per-endpoint request outcomes, attestation verifications |
| `pyapi-exporter` (:9104) | **synthetic** | `emitSyntheticHybridAndCompression` fabricates accelerator/proof/compression samples on a timer. Panels fed by it are labelled SYNTHETIC and belong in the engineer view only. |
| `tpm-metrics` (:9102) | real, process-only | Go/process metrics; the TPM metric families are filtered to the `mohawk_` prefix |

**Metrics that exist but are not emitted by this build** (they read 0, which is not
evidence of absence of activity):

- `mohawk_orchestrator_multikrum_selected`, `mohawk_orchestrator_multikrum_filtered_total`,
  `mohawk_orchestrator_multikrum_batches_total` — the live aggregation path never
  completes a batch here: `batch_size=10` (`MOHAWK_LIVE_BATCH_SIZE`) while the
  baseline profile runs 3 node agents, so no Multi-Krum decision is ever taken
  (`docker logs orchestrator | grep -c "multikrum decision"` = 0).
- `mohawk_utility_coin_*` — the ledger metrics are registered but not updated by the
  orchestrator; the only non-zero series comes from the synthetic exporter.
- `mohawk_migration_*`, `mohawk_authz_denials_total`, `mohawk_thinker_clause_config`,
  `mohawk_fedavg_gradient_throughput_per_sec`, `sov_mohawk_federated_*` — no code path
  increments them; the recording rules that depend on them are grouped under
  `mohawk_pending_emitters` and produce nothing.
"""


def build() -> dict[str, dict]:
    dashboards: dict[str, dict] = {}

    # ---------------------------------------------------------------- start here
    dashboards["v3-00-start-here.json"] = dashboard(
        "smp-v3-start-here",
        "Sovereign Mohawk | Start Here",
        ["sovereign-mohawk", "v3", "index"],
        [
            text(1, "Observability map", NAV, 0, 0, w=12, h=11),
            text(2, "Data provenance and known gaps", PROVENANCE, 12, 0, w=12, h=11),
            row(3, "Live pulse", 11),
            stat(
                4,
                "Services reporting",
                "mohawk:services_up:count",
                0,
                12,
                w=6,
                desc='`sum(up{job=~"orchestrator|tpm-metrics|node-agents|pyapi-exporter|federated-router"})` — 7 with the full baseline up (node-agents contributes 3). Prometheus, Grafana and ops-assistant are not part of this count.',
                thresholds=[
                    {"color": "red", "value": None},
                    {"color": "orange", "value": 5},
                    {"color": "green", "value": 7},
                ],
            ),
            stat(
                5,
                "Node agents reporting",
                "mohawk:node_agents_up:count",
                6,
                12,
                w=6,
                thresholds=[
                    {"color": "red", "value": None},
                    {"color": "orange", "value": 2},
                    {"color": "green", "value": 3},
                ],
            ),
            stat(
                6,
                "Rounds received (orchestrator)",
                'max(mohawk_orchestrator_last_round{job="orchestrator"})',
                12,
                12,
                w=6,
                desc="Highest round the orchestrator has accepted an update for.",
            ),
            stat(
                7,
                "Attestation success ratio",
                'sum(mohawk_tpm_verifications_total{result="success"}) / clamp_min(sum(mohawk_tpm_verifications_total), 1)',
                18,
                12,
                w=6,
                unit="percentunit",
                decimals=3,
                desc="Across every verifier (orchestrator, router, node agents).",
                thresholds=[{"color": "red", "value": None}, {"color": "green", "value": 0.99}],
            ),
        ],
        description="Navigation, data provenance and the metrics this build does not emit.",
    )

    # ---------------------------------------------------------------- admin
    dashboards["v3-10-admin-overview.json"] = dashboard(
        "smp-v3-admin-overview",
        "Sovereign Mohawk | Admin Overview",
        ["sovereign-mohawk", "v3", "admin"],
        [
            row(1, "Is the network up?", 0),
            stat(
                2,
                "Services reporting",
                "mohawk:services_up:count",
                0,
                1,
                w=4,
                desc="Seven is a fully healthy baseline (orchestrator, tpm-metrics, 3 node agents, pyapi-exporter, federated-router).",
                thresholds=[
                    {"color": "red", "value": None},
                    {"color": "orange", "value": 5},
                    {"color": "green", "value": 7},
                ],
            ),
            stat(
                3,
                "Node agents reporting",
                "mohawk:node_agents_up:count",
                4,
                1,
                w=4,
                thresholds=[
                    {"color": "red", "value": None},
                    {"color": "orange", "value": 2},
                    {"color": "green", "value": 3},
                ],
            ),
            stat(
                4,
                "Router publishing",
                "mohawk:router_up",
                8,
                1,
                w=4,
                mappings=[
                    {
                        "type": "value",
                        "options": {
                            "0": {"text": "DOWN", "color": "red", "index": 0},
                            "1": {"text": "UP", "color": "green", "index": 1},
                        },
                    }
                ],
            ),
            stat(
                5,
                "Rounds received",
                'max(mohawk_orchestrator_last_round{job="orchestrator"})',
                12,
                1,
                w=4,
                desc="Highest round with an accepted update.",
            ),
            stat(
                6,
                "Gradients accepted",
                'sum(mohawk_orchestrator_gradients_received_total{job="orchestrator"})',
                16,
                1,
                w=4,
                desc="Sum over nodes of updates the orchestrator accepted.",
            ),
            stat(
                7,
                "Provenance records",
                "max(mohawk_router_provenance_records)",
                20,
                1,
                w=4,
                desc="Router provenance entries written (published attestation records).",
            ),
            row(8, "Trust and policy", 6),
            stat(
                9,
                "Attestation success ratio",
                'sum(mohawk_tpm_verifications_total{result="success"}) / clamp_min(sum(mohawk_tpm_verifications_total), 1)',
                0,
                7,
                w=4,
                unit="percentunit",
                decimals=4,
                thresholds=[{"color": "red", "value": None}, {"color": "green", "value": 0.99}],
            ),
            stat(
                10,
                "Attestation failures (total)",
                'sum(mohawk_tpm_verifications_total{result!="success"}) or vector(0)',
                4,
                7,
                w=4,
                desc="Replay rejections, expired epochs, identity mismatches. `or vector(0)` so a healthy stack reads 0 instead of an empty panel.",
                thresholds=[{"color": "green", "value": None}, {"color": "orange", "value": 1}],
            ),
            stat(11, "Attestation quotes issued", "sum(mohawk_tpm_quotes_total)", 8, 7, w=4),
            stat(
                12,
                "PQC policy enforced",
                "mohawk:pqc_policy_enforced:min",
                12,
                7,
                w=4,
                desc="min() over migration_enabled / lock_legacy_transfers / require_crypto_after_epoch. 1 = every policy on.",
                mappings=[
                    {
                        "type": "value",
                        "options": {
                            "0": {"text": "NOT ENFORCED", "color": "red", "index": 0},
                            "1": {"text": "ENFORCED", "color": "green", "index": 1},
                        },
                    }
                ],
            ),
            stat(
                13,
                "Liveness success probability",
                'mohawk_liveness_success_prob{scope="orchestrator"}',
                16,
                7,
                w=4,
                unit="percentunit",
                decimals=3,
            ),
            stat(
                14,
                "Aggregation workers",
                "mohawk:aggregation_workers:avg5m",
                20,
                7,
                w=4,
                desc="Average parallel aggregation workers observed over 5m.",
            ),
            row(15, "Traffic", 12),
            timeseries(
                16,
                "Gradient receipts per node",
                [
                    (
                        'sum by (node) (increase(mohawk_orchestrator_gradients_received_total{job="orchestrator"}[5m]))',
                        "{{node}}",
                    )
                ],
                0,
                13,
                w=12,
                h=8,
                desc="Accepted updates per node, 5-minute increase. Flat at zero means the agents stopped submitting.",
            ),
            timeseries(
                17,
                "Attestation verifications by result",
                [
                    (
                        'sum by (result) (rate(mohawk_tpm_verifications_total{result="success"}[5m]))',
                        "success",
                    ),
                    (
                        'sum by (result) (rate(mohawk_tpm_verifications_total{result!="success"}[5m])) or vector(0)',
                        "failure",
                    ),
                ],
                12,
                13,
                w=12,
                h=8,
                desc="Quotes verified per second across every verifier. The failure line is forced to 0 when the selector matches nothing, so an empty panel never has to be interpreted.",
            ),
            timeseries(
                18,
                "Router publishes",
                [
                    (
                        'sum by (result) (rate(mohawk_router_requests_total{endpoint="publish",result="success"}[5m]))',
                        "publish ok",
                    ),
                    (
                        'sum by (result) (rate(mohawk_router_requests_total{endpoint="publish",result="failure"}[5m]))',
                        "publish failed",
                    ),
                ],
                0,
                21,
                w=12,
                h=7,
            ),
            timeseries(
                19,
                "Provenance records growth",
                [("rate(mohawk_router_provenance_records[5m])", "records/s")],
                12,
                21,
                w=12,
                h=7,
            ),
            row(20, "Service availability", 28),
            table(
                21,
                "Scrape targets",
                [("up", "{{job}} {{instance}}"), ("scrape_duration_seconds", "{{job}} scrape")],
                0,
                29,
                w=24,
                h=9,
                desc="Every Prometheus target and whether it is up. A target that is down is a blind spot, not a metric.",
                overrides=[
                    {
                        "matcher": {"id": "byName", "options": "Value"},
                        "properties": [
                            {"id": "custom.cellOptions", "value": {"type": "color-background"}}
                        ],
                    }
                ],
            ),
            text(
                22,
                "How to read this dashboard",
                (
                    "Counters here are cumulative and monotonic; panels show `increase()` or `rate()` over 5m so a flat line "
                    "means no activity, not a broken query. `mohawk_*` families are registered in every service, so each panel "
                    "pins the owning `job` — otherwise you would see six series and five zeros.\n\n"
                    "**Do not read zeros as absence of activity** for `mohawk_orchestrator_multikrum_*` or "
                    "`mohawk_utility_coin_*`: see *Start Here → Data provenance and known gaps* for the metrics this build "
                    "does not emit."
                ),
                0,
                38,
                w=24,
                h=5,
            ),
        ],
        description="Operator view: availability, trust, policy, traffic.",
        links=[
            {
                "title": "Protocol (architect)",
                "url": "/d/smp-v3-architect-protocol",
                "type": "link",
                "icon": "doc",
            },
            {
                "title": "Runtime (engineer)",
                "url": "/d/smp-v3-engineer-runtime",
                "type": "link",
                "icon": "doc",
            },
            {
                "title": "Drilldown",
                "url": "/d/smp-v3-drilldown-node-round",
                "type": "link",
                "icon": "doc",
            },
        ],
    )

    # ---------------------------------------------------------------- architect
    dashboards["v3-20-architect-protocol.json"] = dashboard(
        "smp-v3-architect-protocol",
        "Sovereign Mohawk | Architect: Protocol",
        ["sovereign-mohawk", "v3", "architect", "protocol"],
        [
            row(1, "Attestation", 0),
            stat(
                2,
                "Quotes issued",
                "sum(mohawk_tpm_quotes_total)",
                0,
                1,
                w=4,
                desc="Quotes minted by the orchestrator's attestation authority.",
            ),
            stat(
                3,
                "Quotes verified",
                'sum(mohawk_tpm_verifications_total{result="success"})',
                4,
                1,
                w=4,
            ),
            stat(
                4,
                "Verification failures",
                'sum(mohawk_tpm_verifications_total{result!="success"}) or vector(0)',
                8,
                1,
                w=4,
                desc="Zero is the expected steady state; `or vector(0)` keeps the panel readable when the selector matches nothing.",
            ),
            stat(
                5,
                "Verifiers reporting",
                "count(count by (job) (mohawk_tpm_verifications_total))",
                12,
                1,
                w=4,
                desc="Attestation is verified in three processes: orchestrator, federated router, node agents.",
            ),
            stat(
                6,
                "Liveness success probability",
                'mohawk_liveness_success_prob{scope="orchestrator"}',
                16,
                1,
                w=4,
                unit="percentunit",
                decimals=3,
                desc="Modelled liveness estimate the orchestrator publishes.",
            ),
            stat(7, "Aggregation workers", "mohawk:aggregation_workers:avg5m", 20, 1, w=4),
            timeseries(
                8,
                "Quotes issued vs verified",
                [
                    ("sum(rate(mohawk_tpm_quotes_total[5m]))", "quotes/s"),
                    (
                        'sum(rate(mohawk_tpm_verifications_total{result="success"}[5m]))',
                        "verifications/s",
                    ),
                ],
                0,
                6,
                w=12,
                h=8,
            ),
            timeseries(
                9,
                "Verifications per verifier",
                [
                    (
                        'sum by (job) (rate(mohawk_tpm_verifications_total{result="success"}[5m]))',
                        "{{job}}",
                    )
                ],
                12,
                6,
                w=12,
                h=8,
            ),
            timeseries(
                10,
                "Verification failures per verifier",
                [
                    (
                        'sum by (job) (rate(mohawk_tpm_verifications_total{result!="success"}[5m])) or vector(0)',
                        "failures/s (any verifier)",
                    )
                ],
                0,
                14,
                w=12,
                h=7,
                desc="Replay rejections, expired epochs and identity mismatches land here. Any sustained non-zero rate is a finding.",
            ),
            timeseries(
                11,
                "Router request outcomes by reason",
                [
                    (
                        "sum by (reason, result) (rate(mohawk_router_requests_total[5m]))",
                        "{{reason}} {{result}}",
                    )
                ],
                12,
                14,
                w=12,
                h=7,
                desc="The router's own reason labels: `none` (accepted), `invalid_json`, `validation`. The recording rules that asked for `route_blocked`/`proof_verification` never matched and were removed.",
            ),
            row(12, "Proof system", 21),
            table(
                13,
                "ZK setup provenance",
                [("mohawk_zk_setup_provenance_info", "{{circuit}}")],
                0,
                22,
                w=12,
                h=8,
                desc="`production_safe=false` means the circuit was set up with a single-party development key. This is the honest label for the current deployment; do not read a green dashboard as a production ZK claim.",
            ),
            timeseries(
                14,
                "Proof verifications (real, node agents)",
                [
                    (
                        'sum(rate(mohawk_proof_verifications_total{job="node-agents",result="success"}[5m]))',
                        "verified/s",
                    )
                ],
                12,
                22,
                w=12,
                h=8,
                desc="Node-agent proof verifications. The `pyapi-exporter` series of the same name is SYNTHETIC — see the engineer dashboard.",
            ),
            row(15, "Policy and provenance", 30),
            table(
                16,
                "PQC policy state",
                [
                    ("mohawk_pqc_policy_enabled", "{{policy}}"),
                    ("mohawk_pqc_policy_mode_info", "{{policy}}={{mode}}"),
                ],
                0,
                31,
                w=12,
                h=7,
                desc="Post-quantum migration policy as the orchestrator reports it: 1 = on.",
            ),
            stat(
                17,
                "Migration epoch (unix seconds)",
                "mohawk_pqc_policy_epoch_unix",
                12,
                31,
                w=4,
                desc="Unix timestamp after which crypto is mandatory. Rendered as a raw number on purpose: a duration unit would misread it.",
            ),
            stat(18, "Provenance records", "max(mohawk_router_provenance_records)", 16, 31, w=4),
            stat(
                19,
                "Router publishes accepted",
                'sum(mohawk_router_requests_total{endpoint="publish",result="success"})',
                20,
                31,
                w=4,
            ),
            text(
                20,
                "Protocol invariants and gaps",
                (
                    "**What this dashboard does not show, and why**\n\n"
                    "- **Multi-Krum selection/filtering is not observable here.** `mohawk_orchestrator_multikrum_selected` and "
                    "`_filtered_total` exist but read 0 because no decision is ever taken: `MOHAWK_LIVE_BATCH_SIZE=10` while the "
                    "baseline profile runs 3 node agents, so a batch never fills "
                    "(`docker logs orchestrator | grep -c 'multikrum decision'` = 0). Updates are accepted per round and counted; "
                    "they are never aggregated into a decision.\n"
                    "- **Hardware TPM is not in play.** Every verification is `MOHAWK_ATTESTATION_BACKEND=software` with "
                    "`hasHardwareTPMBuild()=false`; the quotes are XMSS-signed by a software CA, not TPM-bound.\n"
                    "- **DP/RDP budget and reputation counters** are registered but not emitted by this build.\n"
                    "- Byzantine behaviour, replay rejection reasons and committee liveness are covered by the adversarial "
                    "artifacts under `results/go-live/evidence/adversarial-*/`, not by Prometheus."
                ),
                0,
                38,
                w=24,
                h=8,
            ),
        ],
        description="Protocol-level view: attestation, proof provenance, policy.",
        links=[
            {
                "title": "Admin overview",
                "url": "/d/smp-v3-admin-overview",
                "type": "link",
                "icon": "doc",
            },
            {
                "title": "Drilldown",
                "url": "/d/smp-v3-drilldown-node-round",
                "type": "link",
                "icon": "doc",
            },
        ],
    )

    # ---------------------------------------------------------------- engineer
    dashboards["v3-30-engineer-runtime.json"] = dashboard(
        "smp-v3-engineer-runtime",
        "Sovereign Mohawk | Engineer: Runtime",
        ["sovereign-mohawk", "v3", "engineer", "runtime"],
        [
            row(1, "Scrape health", 0),
            stat(
                2,
                "Targets up",
                "count(up == 1)",
                0,
                1,
                w=4,
                desc="Targets Prometheus is successfully scraping. Compare with `count(up)`.",
            ),
            stat(
                3,
                "Targets down",
                "count(up == 0) or vector(0)",
                4,
                1,
                w=4,
                desc="A target that is configured but not scraped is a blind spot, not an absent metric. `or vector(0)` so an all-up stack reads 0 rather than an empty panel.",
                thresholds=[{"color": "green", "value": None}, {"color": "orange", "value": 1}],
            ),
            stat(
                4,
                "Slowest scrape (s)",
                "max(scrape_duration_seconds)",
                8,
                1,
                w=4,
                unit="s",
                decimals=3,
            ),
            stat(5, "Total samples scraped", "sum(scrape_samples_scraped)", 12, 1, w=4),
            stat(
                6,
                "Average samples per target",
                "sum(scrape_samples_scraped) / clamp_min(count(up), 1)",
                16,
                1,
                w=4,
            ),
            stat(7, "Scrape jobs", "count(count by (job) (up))", 20, 1, w=4),
            timeseries(
                8,
                "Scrape health by job",
                [("up", "{{job}} {{instance}}")],
                0,
                6,
                w=12,
                h=7,
                thresholds=[{"color": "red", "value": None}, {"color": "green", "value": 1}],
            ),
            timeseries(
                9,
                "Scrape duration by job",
                [("max by (job) (scrape_duration_seconds)", "{{job}}")],
                12,
                6,
                w=12,
                h=7,
                unit="s",
            ),
            row(10, "Service resources", 13),
            timeseries(
                11,
                "Goroutines per service",
                [("go_goroutines", "{{job}} {{instance}}")],
                0,
                14,
                w=12,
                h=8,
            ),
            timeseries(
                12,
                "Resident memory per service",
                [("process_resident_memory_bytes", "{{job}} {{instance}}")],
                12,
                14,
                w=12,
                h=8,
                unit="bytes",
            ),
            timeseries(
                13,
                "CPU per service",
                [
                    (
                        "sum by (job, instance) (rate(process_cpu_seconds_total[5m]))",
                        "{{job}} {{instance}}",
                    )
                ],
                0,
                22,
                w=12,
                h=8,
                unit="percentunit",
                desc="Cores used, as a fraction: 1.0 = one full core.",
            ),
            timeseries(
                14,
                "Heap in use per service",
                [("go_memstats_heap_inuse_bytes", "{{job}} {{instance}}")],
                12,
                22,
                w=12,
                h=8,
                unit="bytes",
            ),
            row(15, "Workload", 30),
            timeseries(
                16,
                "Gradient receipts per node",
                [
                    (
                        'sum by (node) (increase(mohawk_orchestrator_gradients_received_total{job="orchestrator"}[5m]))',
                        "{{node}}",
                    )
                ],
                0,
                31,
                w=12,
                h=8,
            ),
            timeseries(
                17,
                "IPFS operations per node",
                [
                    (
                        'sum by (instance, operation) (rate(mohawk_ipfs_operations_total{job="node-agents"}[5m]))',
                        "{{instance}} {{operation}}",
                    )
                ],
                12,
                31,
                w=12,
                h=8,
            ),
            timeseries(
                18,
                "Router requests by endpoint",
                [
                    (
                        "sum by (endpoint, result) (rate(mohawk_router_requests_total[5m]))",
                        "{{endpoint}} {{result}}",
                    )
                ],
                0,
                39,
                w=12,
                h=7,
            ),
            timeseries(
                19,
                "Attestation verifications per verifier",
                [("sum by (job) (rate(mohawk_tpm_verifications_total[5m]))", "{{job}}")],
                12,
                39,
                w=12,
                h=7,
            ),
            row(20, "Synthetic sources (not measurements)", 46),
            timeseries(
                21,
                "SYNTHETIC — pyapi-exporter fabricated samples",
                [
                    (
                        'sum(rate(mohawk_proof_verifications_total{job="pyapi-exporter"}[5m]))',
                        "proof verifications (fabricated)",
                    ),
                    (
                        'sum(rate(mohawk_accelerator_ops_total{job="pyapi-exporter"}[5m]))',
                        "accelerator ops (fabricated)",
                    ),
                    (
                        'sum(rate(mohawk_utility_coin_tx_count{job="pyapi-exporter"}[5m]))',
                        "coin tx (fabricated)",
                    ),
                ],
                0,
                47,
                w=24,
                h=8,
                desc="These series come from `emitSyntheticHybridAndCompression`, which invents accelerator, proof and "
                "compression samples on a timer. They are useful for exercising the dashboards and alert rules and "
                "useless as evidence: never cite them for a latency, throughput or privacy claim.",
            ),
            text(
                22,
                "Drilldown pointers",
                (
                    "- Per node and per instance: **Drilldown: node & round** (variables select the node and the scrape target).\n"
                    "- Node-agent logs: `docker logs node-agent-1 | grep 'Gradient: sent'`\n"
                    "- Orchestrator decisions: `docker logs orchestrator | grep -E 'gradient received|multikrum decision'`\n"
                    "- Router rejections: `docker logs federated-router | grep -E 'rejected|publish error'`\n"
                    "- Attestation state files: `runtime-secrets/node-agent-state/*.identity`, `runtime-secrets/xmss-state/*`\n"
                    "- Validating this dashboard set: `python3 scripts/check_grafana_dashboards.py`"
                ),
                0,
                55,
                w=24,
                h=6,
            ),
        ],
        description="Runtime view: scrape health, resources, workload, and the synthetic sources to ignore.",
        links=[
            {
                "title": "Admin overview",
                "url": "/d/smp-v3-admin-overview",
                "type": "link",
                "icon": "doc",
            },
            {
                "title": "Protocol (architect)",
                "url": "/d/smp-v3-architect-protocol",
                "type": "link",
                "icon": "doc",
            },
        ],
    )

    # ---------------------------------------------------------------- drilldown
    dashboards["v3-40-drilldown-node-round.json"] = dashboard(
        "smp-v3-drilldown-node-round",
        "Sovereign Mohawk | Drilldown: Node & Round",
        ["sovereign-mohawk", "v3", "drilldown"],
        [
            row(1, "Selection", 0),
            text(
                2,
                "Use the variables above",
                (
                    "`node` comes from the orchestrator's per-node gradient counters; `instance` comes from every scrape target. "
                    "Both default to all. The panels below follow the selection."
                ),
                0,
                1,
                w=24,
                h=4,
            ),
            row(3, "Node progress", 5),
            stat(
                4,
                "Rounds received (network)",
                'max(mohawk_orchestrator_last_round{job="orchestrator"})',
                0,
                6,
                w=4,
            ),
            stat(
                5,
                "Updates accepted ($node)",
                'sum(mohawk_orchestrator_gradients_received_total{job="orchestrator",node=~"$node"})',
                4,
                6,
                w=4,
            ),
            stat(
                6,
                "Updates in the last 5m ($node)",
                'sum(increase(mohawk_orchestrator_gradients_received_total{job="orchestrator",node=~"$node"}[5m]))',
                8,
                6,
                w=4,
                desc="Zero for 5m+ while the network round advances means this node stopped submitting.",
            ),
            stat(
                7,
                "Verifications for $instance",
                'sum(mohawk_tpm_verifications_total{instance=~"$instance"})',
                12,
                6,
                w=4,
            ),
            stat(
                8,
                "Failed verifications for $instance",
                'sum(mohawk_tpm_verifications_total{instance=~"$instance",result!="success"}) or vector(0)',
                16,
                6,
                w=4,
                desc="Zero is the expected steady state.",
                thresholds=[{"color": "green", "value": None}, {"color": "orange", "value": 1}],
            ),
            stat(
                9,
                "Target up ($instance)",
                'min(up{instance=~"$instance"})',
                20,
                6,
                w=4,
                mappings=[
                    {
                        "type": "value",
                        "options": {
                            "0": {"text": "DOWN", "color": "red", "index": 0},
                            "1": {"text": "UP", "color": "green", "index": 1},
                        },
                    }
                ],
            ),
            timeseries(
                10,
                "Updates accepted per node (5m increase)",
                [
                    (
                        'sum by (node) (increase(mohawk_orchestrator_gradients_received_total{job="orchestrator",node=~"$node"}[5m]))',
                        "{{node}}",
                    )
                ],
                0,
                11,
                w=12,
                h=8,
            ),
            timeseries(
                11,
                "Verifications by result for $instance",
                [
                    (
                        'sum by (result) (rate(mohawk_tpm_verifications_total{instance=~"$instance",result="success"}[5m]))',
                        "success",
                    ),
                    (
                        'sum by (result) (rate(mohawk_tpm_verifications_total{instance=~"$instance",result!="success"}[5m])) or vector(0)',
                        "failure",
                    ),
                ],
                12,
                11,
                w=12,
                h=8,
            ),
            row(12, "Per-node detail", 19),
            table(
                13,
                "Every node the orchestrator has seen",
                [('mohawk_orchestrator_gradients_received_total{job="orchestrator"}', "{{node}}")],
                0,
                20,
                w=12,
                h=8,
                desc="Cumulative accepted updates per node id. A node that stops advancing here is no longer contributing.",
            ),
            table(
                14,
                "Every scrape target in scope",
                [
                    ('up{instance=~"$instance"}', "{{job}} {{instance}}"),
                    ('scrape_duration_seconds{instance=~"$instance"}', "scrape s"),
                    ('scrape_samples_scraped{instance=~"$instance"}', "samples"),
                ],
                12,
                20,
                w=12,
                h=8,
            ),
            timeseries(
                15,
                "Resources for $instance",
                [
                    ('go_goroutines{instance=~"$instance"}', "{{instance}} goroutines"),
                    ('process_resident_memory_bytes{instance=~"$instance"}', "{{instance}} RSS"),
                ],
                0,
                28,
                w=12,
                h=8,
                desc="Two units in one panel by design: goroutines are a count, RSS is bytes — read the legend, not the axis.",
            ),
            timeseries(
                16,
                "Router outcomes for $instance",
                [
                    (
                        'sum by (endpoint, reason) (rate(mohawk_router_requests_total{instance=~"$instance"}[5m]))',
                        "{{endpoint}} {{reason}}",
                    )
                ],
                12,
                28,
                w=12,
                h=8,
            ),
            text(
                17,
                "Round-by-round evidence",
                (
                    "Prometheus keeps counters, not decisions. For the decision-level record use the artifacts and logs:\n\n"
                    "```\ndocker logs orchestrator | grep 'gradient received' | tail -20\ndocker logs node-agent-1 | grep -E 'Gradient: sent|attestation'\n"
                    "docker logs federated-router | grep -E 'rejected|publish error' | tail -20\n"
                    "ls runtime-secrets/node-agent-state | head   # per-(nodeID, signature index) enrollment records\n```\n"
                    "The per-round accept/reject record for a configured run lives under "
                    "`results/go-live/evidence/evidence-gap-suite-2026-12-25/` (one directory per run, `meta.json` + `run-summary.json`)."
                ),
                0,
                36,
                w=24,
                h=7,
            ),
        ],
        description="Per-node and per-target drilldown.",
        templating=[
            var(
                "node",
                'label_values(mohawk_orchestrator_gradients_received_total{job="orchestrator"}, node)',
                "Node",
            ),
            var("instance", "label_values(up, instance)", "Instance"),
        ],
        links=[
            {
                "title": "Admin overview",
                "url": "/d/smp-v3-admin-overview",
                "type": "link",
                "icon": "doc",
            },
            {
                "title": "Runtime (engineer)",
                "url": "/d/smp-v3-engineer-runtime",
                "type": "link",
                "icon": "doc",
            },
        ],
    )
    return dashboards


def render(d: dict) -> str:
    return json.dumps(d, indent=2, sort_keys=True, ensure_ascii=False) + "\n"


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--check", action="store_true", help="fail if the committed files differ")
    args = ap.parse_args()

    dashboards = build()
    drift = []
    OUT_DIR.mkdir(parents=True, exist_ok=True)
    for name, d in sorted(dashboards.items()):
        path = OUT_DIR / name
        rendered = render(d)
        if args.check:
            # Compare with newlines normalised: core.autocrlf=true rewrites the
            # working copy to CRLF on this host, and a CRLF checkout is not drift.
            current = (
                path.read_text(encoding="utf-8").replace("\r\n", "\n") if path.exists() else ""
            )
            if current != rendered.replace("\r\n", "\n"):
                drift.append(name)
        else:
            path.write_text(rendered, encoding="utf-8", newline="\n")
    if args.check:
        if drift:
            print("dashboard drift detected in: " + ", ".join(drift), file=sys.stderr)
            print("run: python3 scripts/generate_grafana_dashboards.py", file=sys.stderr)
            return 1
        print(f"grafana dashboards up to date ({len(dashboards)} files)")
        return 0
    print(f"wrote {len(dashboards)} dashboards to {OUT_DIR}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
