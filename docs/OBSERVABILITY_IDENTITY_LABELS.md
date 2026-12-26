# Observability identity labels

Some Mohawk metric label names intentionally carry per-entity identity: they let
an operator attribute a series to a node, task, endpoint, policy, scope,
scenario, tier, or verifier. None of them is secret material — no key, quote,
nonce, or proof hash is ever used as a label — but each one makes series
cardinality grow with the number of entities, so they are deliberate and are
allowlisted here.

`scripts/ci/check_metric_identity_labels.py` scans the label names declared in
`internal/metrics/metrics.go` and fails when an **identity-shaped** label (a
node/task/client/user identity, an endpoint/policy/scope/scenario/tier/verifier
selector, or an explicit `*_id`) is present but absent from the table below.
Adding a new identity-shaped label is therefore a visible, reviewable change to
this file, not a silent pass. If a label does not need per-entity identity,
replace it with a coarse class (for example `result`, `backend`, `scheme`)
instead of extending this allowlist.

| Label | Scope note |
|---|---|
| `node` | Per-node identity on the live orchestrator gradient path; one series per node, used to attribute accepted gradients and Multi-Krum decisions. |
| `task` | Per-task identity on the live orchestrator gradient path; one series per task id for the submitted workload. |
| `endpoint` | Per-API-endpoint selector (migration, authz, router); bounded by the fixed set of served routes. |
| `policy` | Per-policy-control selector (PQC enforcement knobs); bounded by the small fixed set of named controls. |
| `scope` | Per-scope selector (shard/round) for formal, BFT, and DP metrics; bounded by the number of active scopes. |
| `scenario` | Per-benchmark-scenario selector for the FedAvg scaling metrics; bounded by the named benchmark scenarios. |
| `tier` | Per-tier selector for DP and FedAvg metrics; bounded by the configured privacy/service tiers. |
| `verifier` | Per-zk-verifier identity for setup-provenance metrics; bounded by the set of compiled verifiers. |
