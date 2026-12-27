# Sovereign Mohawk Grafana Dashboards

Grafana provisioning for the Sovereign Mohawk observability stack.

## Dashboard Set (v3)

Five dashboards, split by the question they answer. Files live in
`monitoring/grafana/dashboards/v3/` and are **generated** — do not hand-edit them.

| File | Dashboard | Audience |
|---|---|---|
| `v3-00-start-here.json` | Start Here | everyone — navigation, data provenance per `job`, and the metrics this build does not emit |
| `v3-10-admin-overview.json` | Admin Overview | operator / exec — availability, rounds, gradients accepted, attestation ratio, policy enforcement |
| `v3-20-architect-protocol.json` | Architect: Protocol | architect / auditor — quotes vs verifications, failures per verifier, ZK setup provenance, PQC policy, router outcomes by reason |
| `v3-30-engineer-runtime.json` | Engineer: Runtime | engineer / on-call — scrape health, per-service resources, workload, synthetic sources |
| `v3-40-drilldown-node-round.json` | Drilldown: Node & Round | engineer — `$node` / `$instance` variables, per-node progress, logs and artifact pointers |

### Generating and validating

```bash
python3 scripts/generate_grafana_dashboards.py           # write the JSON from the spec
python3 scripts/generate_grafana_dashboards.py --check   # fail on drift (CI)
python3 scripts/check_grafana_dashboards.py              # validate against a live Prometheus
```

`check_grafana_dashboards.py` is the accuracy gate and the reason this set exists in
generated form. It separates two failures that look identical on screen:

1. **A broken reference** — the expression names a metric or recording rule that
   nothing in the repository declares (metric names are read from the Go, TypeScript
   and Python sources, plus the recording rules, and histogram `_bucket`/`_sum`/`_count`
   series are resolved to their base metric). Always a failure, on any stack, because
   the panel can never show anything. **This is the v2 failure mode** — it hit 34 of
   126 panels, several of them citing `mohawk_migration_*` / `mohawk_authz_denials_total`
   / `sov_mohawk_federated_*` families.
2. **An idle stack** — the expression names something real but no series exists yet
   because the activity has not happened. Reported as idle, not as a failure, with a
   count in the summary. When the stack shows activity (probe:
   `sum(mohawk_orchestrator_gradients_received_total) or sum(mohawk_tpm_verifications_total)
   or sum(mohawk_router_requests_total)`), the data requirement is enforced and every
   panel must return data. `--require-data` forces the strict mode.

It also enforces structure (unique `uid`, a datasource and a query per panel, timeseries
drawing options under `fieldConfig.defaults.custom`), requires a panel reading the
synthetic `pyapi-exporter` to say SYNTHETIC, and requires every loaded recording rule to
produce series or be declared in `PENDING_EMITTER_RULES`.

> Note on CI: the `Grafana and Prometheus Smoke` workflow brings the services up without
> node agents, so its stack is idle and the activity-derived panels are reference-checked
> but not data-checked there. Run the checker against a live stack (as this change did)
> for the full check.

## Provisioning Model

- Provider config: `monitoring/grafana/provisioning/dashboards/dashboards.yml`, path
  `/var/lib/grafana/dashboards/v3`, folder `v3`, `disableDeletion: false` — deleting a
  JSON file removes its dashboard from Grafana on the next scan.
- Datasource: `monitoring/grafana/provisioning/datasources/prometheus.yml`, name
  `Prometheus`, **uid `prometheus-main`**, default, proxy to `http://prometheus:9090`.
  Dashboards reference that uid explicitly.

## Panel conventions

- **Pin the owning `job`.** The `mohawk_*` metric families are registered in every
  service through `internal/metrics`, so an unqualified query returns one series per
  scrape target and five meaningless zeros. Panels name the service that actually
  emits the metric.
- **Failure panels use `or vector(0)`.** `result!="success"` matches nothing in a
  healthy stack; without the fallback the panel reads "No data" instead of 0.
- **Synthetic data is labelled.** `pyapi-exporter` fabricates accelerator, proof and
  compression samples on a timer (`emitSyntheticHybridAndCompression`). It is useful
  for exercising alerts and useless as evidence — its panels say so.
- **Zeros are not evidence of absence.** `Start Here` lists the families that read 0
  because nothing increments them yet (Multi-Krum counters, utility-coin ledger,
  migration/authz metrics).

## Router signals

- `mohawk:router_requests:rate1m`, `mohawk:router_requests:failure_rate_5m`
- `mohawk:router_rejections:rate5m`, `mohawk:router_publish_failures:rate5m`
  (replaced `mohawk:router_blocked_routes:rate5m` / `mohawk:router_proof_failures:rate5m`,
  which selected `reason` values the router never emits — `none`, `invalid_json` and
  `validation` are the only ones it produces)
- `mohawk_router_provenance_records`, `mohawk_router_requests_total{endpoint,reason,result}`

## Operating guidance

- Home view: `smp-v3-start-here` (`/d/smp-v3-start-here`).
- Incident flow: Admin Overview → the failing pillar (Architect for attestation/policy,
  Engineer for runtime) → Drilldown for the specific node or target.
- Response actions: [`docs/OPERATIONS_RUNBOOK.md`](../../docs/OPERATIONS_RUNBOOK.md).
- Recording rules: `monitoring/prometheus/recording-rules.yml`; rules whose source
  metric is never emitted are grouped under `mohawk_pending_emitters` and are listed as
  expected-empty in the checker.
