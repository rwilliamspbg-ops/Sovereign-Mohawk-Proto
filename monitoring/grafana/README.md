# Sovereign Mohawk Grafana Dashboards

This directory contains production Grafana provisioning for the Sovereign Mohawk ecosystem.

## Purpose

These dashboards provide a role-based observability model:

- Operations Command: platform health, availability, and incident velocity.
- Security and Compliance: PQC posture, policy enforcement, and authorization pressure.
- Engineering Diagnostics: latency, node-agent behavior, and migration control-plane behavior.
- Executive Reporting: concise reliability and throughput KPIs with status at a glance.

## Provisioning Model

- Dashboards are loaded from `monitoring/grafana/dashboards`.
- Prometheus datasource is provisioned in `monitoring/grafana/provisioning/datasources/prometheus.yml`.
- Datasource UID is pinned to `grafana` to match dashboard references.

## Dashboard Set (v2)

- `v2-00-start-here.json`: Mission-control landing page and role navigation.
- `v2-10-ops-overview.json`: Golden signals and service-level health trends.
- `v2-11-ops-incidents.json`: Triage-first incident timeline and impact scope.
- `v2-13-ops-router-command-center.json`: Dedicated router throughput, reliability, and provenance forensics.
- `v2-14-ops-mrc-transport.json`: MRC transport path health, gradient throughput, and accelerator proxy telemetry.
- `v2-12-security-pqc-compliance.json`: Security policy and PQC enforcement posture.
- `v2-20-eng-latency-drilldown.json`: Latency percentile and bottleneck drilldown.
- `v2-21-eng-node-agents.json`: Node-agent fleet status and quality metrics.
- `v2-22-eng-migration-control-plane.json`: Migration reliability and operational safety.
- `v2-15-live-multikrum-federated.json`: Live Multi-Krum federated view.
- `v2-30-exec-summary.json`: Executive KPI summary for service owners.

Legacy finance/performance/verification dashboards remain provisioned under `dashboards/v2/` for reference and comparability; the role-based v2 tree is the operational default.

## Router Signals

Cross-vertical federated router metrics are tracked directly in v2 dashboards:

- Router operations command center in `v2-13-ops-router-command-center.json`
- Throughput and rejection ratio in `v2-10-ops-overview.json`
- Route-block and proof-failure timelines in `v2-11-ops-incidents.json`
- Provenance ledger growth and policy pressure in `v2-12-security-pqc-compliance.json`

Primary recorded series:

- `mohawk:router_requests:rate1m`
- `mohawk:router_requests:failure_rate_5m`
- `mohawk:router_blocked_routes:rate5m`
- `mohawk:router_proof_failures:rate5m`
- `mohawk_router_provenance_records`

## Operating Guidance

- Use `v2-00-start-here.json` as the default home view.
- During incidents, move from `v2-10` to `v2-11`, then hand off to `v2-12` or engineering dashboards as needed.
- Anchor response actions to [`docs/OPERATIONS_RUNBOOK.md`](../../docs/OPERATIONS_RUNBOOK.md).

## Quality Expectations

- Titles should be concise and audience-oriented.
- Panel descriptions should explain intent and decision value.
- Thresholds should map to SLOs and alerting rules in Prometheus.
