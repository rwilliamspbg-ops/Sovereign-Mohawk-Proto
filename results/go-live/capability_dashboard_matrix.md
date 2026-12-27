# Capability-to-Dashboard Verification Matrix

Release evidence artifact mapping protocol capabilities to observable dashboard panels.
Regenerate with `python3 scripts/generate_capability_dashboard_matrix.py`. Every mapped panel
lives in the v3 dashboard set and is validated against a live Prometheus by
`scripts/check_grafana_dashboards.py`; rows whose metric this build does not emit say so.

| Capability | Source | Metric / Recording Rule | Dashboard | Verification Panel |
| --- | --- | --- | --- | --- |
| PQC transport enforcement | MOHAWK_TRANSPORT_KEX_MODE + runtime mode metrics | mohawk_pqc_policy_mode_info{policy="transport_kex"} | v3-20-architect-protocol.json | Panel: PQC policy state |
| TPM identity signature mode | MOHAWK_TPM_IDENTITY_SIG_MODE | mohawk_pqc_policy_mode_info{policy="tpm_identity_sig_mode"} | v3-20-architect-protocol.json | Panel: PQC policy state |
| Migration enable/lock/epoch controls | MOHAWK_PQC_MIGRATION_* | mohawk_pqc_policy_enabled + mohawk_pqc_policy_epoch_unix | v3-20-architect-protocol.json | Panels: PQC policy state, Migration epoch (unix seconds) |
| Migration API reliability | Orchestrator /ledger/migration/* handlers | mohawk_migration_requests_total + mohawk_migration_request_latency_ms (not emitted) | none | No panel: the metric is registered in internal/metrics but never incremented by this build, so it cannot evidence anything. Its recording rule is declared inert under mohawk_pending_emitters. |
| Migration signature path integrity | Dual-crypto vs legacy control migration flow | mohawk_migration_signature_path_total (not emitted) | none | No panel: the metric is registered in internal/metrics but never incremented by this build, so it cannot evidence anything. Its recording rule is declared inert under mohawk_pending_emitters. |
| Admin endpoint auth hardening | Bearer token enforcement for protected endpoints | mohawk_authz_denials_total (not emitted) | none | No panel: the metric is registered in internal/metrics but never incremented by this build, so it cannot evidence anything. Its recording rule is declared inert under mohawk_pending_emitters. |
| Thinker-clause governance policy | capabilities.json thinker_clauses | mohawk_thinker_clause_config (not emitted) | none | No panel: the metric is registered in internal/metrics but never incremented by this build, so it cannot evidence anything. Its recording rule is declared inert under mohawk_pending_emitters. |
| Proof and utility coin performance SLOs | Runtime proof and utility coin control paths | mohawk:proof_latency_ms:p95, mohawk:utility_coin_transfers:rate1m (both fed by the synthetic pyapi-exporter) | v3-30-engineer-runtime.json | Panel: SYNTHETIC -- pyapi-exporter fabricated samples (explicitly not a measurement; do not cite it as an SLO) |
| Byzantine and liveness resilience | Consensus + straggler runtime conditions | mohawk_liveness_success_prob, mohawk:gradient_submit:failure_rate_5m | v3-20-architect-protocol.json, v3-10-admin-overview.json | Panels: Liveness success probability, Verification failures per verifier, Gradient receipts per node |
| Attestation and enrollment integrity | Software XMSS CA + per-node enrollment state | mohawk_tpm_verifications_total{result}, mohawk_tpm_quotes_total | v3-20-architect-protocol.json, v3-10-admin-overview.json | Panels: Quotes issued vs verified, Verifications per verifier, Attestation success ratio |
| Published-record provenance | Router provenance ledger | mohawk_router_provenance_records | v3-10-admin-overview.json | Panel: Provenance records / Provenance records growth |

## Validation Notes

1. Ensure Prometheus rules are loaded and dashboard JSONs provisioned.
2. Validate each listed metric has non-empty data during synthetic or live traffic.
3. Treat missing series for critical capabilities as release blockers until resolved.

