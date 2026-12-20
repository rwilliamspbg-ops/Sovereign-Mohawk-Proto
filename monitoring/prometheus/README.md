# Prometheus Configuration

Operational Prometheus configs for Sovereign Mohawk.

## Files

| File | Purpose |
|------|--------|
| `prometheus.yml` | Base scrape/config for the local or single-host stack. |
| `prometheus-phase3.yml` | Phase-3 staging profile (additional scrape targets/labels). |
| `alerting-rules.yml` | Alerting rules (router throughput, health, error rates). |
| `recording-rules.yml` | Recording rules, including `mohawk:router_requests:rate1m` referenced by the Grafana dashboards. |

## Usage

Point Prometheus at the orchestrator metrics port (`9091/metrics`) and any
node-agent targets, then load the rules:

```bash
prometheus --config.file=prometheus.yml
```

For the phase-3 profile, use `prometheus-phase3.yml` in the staging environment.

## Rule Names

Dashboards and runbooks reference recording/alerting rule names such as
`mohawk:router_requests:rate1m`; keep `recording-rules.yml` in sync with the
metrics defined in `internal/metrics/metrics.go`.

See also `monitoring/grafana/README.md` and
`docs/OPERATIONS_RUNBOOK.md` for alert routing and response.
