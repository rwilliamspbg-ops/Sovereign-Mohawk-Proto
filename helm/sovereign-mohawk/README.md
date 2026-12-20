# Sovereign Mohawk Helm Chart

Helm chart for deploying the Sovereign Mohawk **orchestrator** to Kubernetes.

> Scope: this chart renders the orchestrator Deployment, Service, persistent
> volume claim, optional PodDisruptionBudget, NetworkPolicy, and ServiceAccount/
> RBAC. Node-agent, IPFS, Prometheus, Grafana, and AlertManager values are
> declared in `values.yaml` but their templates are not shipped yet — see
> [Not rendered by this chart](#not-rendered-by-this-chart).

## Prerequisites

- Kubernetes 1.24+
- Helm 3.0+
- A PersistentVolume provisioner (StorageClass: `standard` or custom)
- A secret named `<fullname>-orchestrator-secrets` containing:
  - `ca.pem` — TPM/CA certificate
  - `orchestrator.pem` — orchestrator certificate
  - `orchestrator-key.pem` — orchestrator private key
  - `api-token` — admin/API token (mounted at `/run/secrets/api-token`)
- The orchestrator image must be pullable from the configured registry.

## Quick Start

### Install

```bash
# Create the namespace and the orchestrator secrets first
kubectl create namespace sovereign-mohawk

kubectl create secret generic sovereign-mohawk-orchestrator-secrets \
  -n sovereign-mohawk \
  --from-file=ca.pem=/path/to/ca.pem \
  --from-file=orchestrator.pem=/path/to/orchestrator.pem \
  --from-file=orchestrator-key.pem=/path/to/orchestrator-key.pem \
  --from-file=api-token=/path/to/api-token

# Install from the local chart directory
helm install sovereign-mohawk ./helm/sovereign-mohawk \
  --namespace sovereign-mohawk \
  --create-namespace
```

### Verify Installation

```bash
kubectl get pods -n sovereign-mohawk
kubectl get svc -n sovereign-mohawk
kubectl get pvc -n sovereign-mohawk
kubectl logs -n sovereign-mohawk -f deploy/sovereign-mohawk-orchestrator
```

### Upgrade

```bash
helm upgrade sovereign-mohawk ./helm/sovereign-mohawk \
  --namespace sovereign-mohawk \
  --reuse-values
```

### Uninstall

```bash
helm uninstall sovereign-mohawk --namespace sovereign-mohawk
```

This leaves the PVC and the orchestrator-secrets secret in place; delete them
explicitly if they should be removed.

## Configuration

### Key Parameters (rendered by this chart)

| Parameter | Default | Description |
|-----------|---------|-------------|
| `orchestrator.replicaCount` | 3 | Number of orchestrator replicas |
| `orchestrator.persistence.size` | 100Gi | Ledger storage size |
| `orchestrator.persistence.storageClass` | (cluster default) | StorageClass for the ledger PVC |
| `orchestrator.persistence.mountPath` | `/var/lib/mohawk` | Mount path for ledger state/audit |
| `orchestrator.service.type` | ClusterIP | Kubernetes service type |
| `orchestrator.service.port` | 80 | Service port for the API |
| `orchestrator.resources` | (values.yaml) | CPU/memory requests and limits |
| `orchestrator.podDisruptionBudget.enabled` | false | Render a PDB for the orchestrator |
| `rbac.create` | true | Create ServiceAccount, ClusterRole/Binding, and namespaced Role/Binding |
| `global.namespace` | `sovereign-mohawk` | Release namespace |

### Common Configurations

#### Production deployment

```bash
helm upgrade --install sovereign-mohawk ./helm/sovereign-mohawk \
  --namespace sovereign-mohawk --create-namespace \
  --set orchestrator.replicaCount=5 \
  --set orchestrator.persistence.size=500Gi \
  --set orchestrator.resources.limits.memory=4Gi
```

#### Development deployment

```bash
helm upgrade --install sovereign-mohawk ./helm/sovereign-mohawk \
  --namespace sovereign-mohawk-dev --create-namespace \
  --set orchestrator.replicaCount=1 \
  --set orchestrator.persistence.size=20Gi
```

> There are no shipped `values-prod.yaml` / `values-dev.yaml` files; use
> `--set` (or add your own values file) as shown above.

## Persistence and Backup

Orchestrator ledger data is persisted to the PVC mounted at
`orchestrator.persistence.mountPath` (default `/var/lib/mohawk`), containing
`state.json` and `audit.jsonl`.

### Backup

The orchestrator runs as a Deployment, so pod names are not stable. Use the
Deployment target and copy the PVC contents through a running pod:

```bash
kubectl exec -n sovereign-mohawk \
  deploy/sovereign-mohawk-orchestrator -- \
  tar czf - /var/lib/mohawk > backup.tar.gz
```

### Restore

1. Scale the deployment down: `kubectl scale deploy/sovereign-mohawk-orchestrator -n sovereign-mohawk --replicas=0`
2. Copy the archive into a pod and extract it over `/var/lib/mohawk`:
   ```bash
   kubectl cp backup.tar.gz <pod>:/tmp/backup.tar.gz -n sovereign-mohawk
   kubectl exec -n sovereign-mohawk <pod> -- tar xzf /tmp/backup.tar.gz -C /
   ```
3. Scale the deployment back up and verify ledger/audit integrity.

## Scaling

```bash
helm upgrade sovereign-mohawk ./helm/sovereign-mohawk \
  --namespace sovereign-mohawk \
  --set orchestrator.replicaCount=10
```

If `orchestrator.podDisruptionBudget.enabled=true`, the PDB constrains
voluntary disruptions during scaling/upgrade.

## Security

- **Pod Security Context** (from `orchestrator.securityContext`): non-root user,
  read-only root filesystem where configured, dropped Linux capabilities.
- **RBAC**: a ServiceAccount plus a ClusterRole granting cluster-wide reads of
  pods/pods/log, services/endpoints, configmaps, and secrets (get), and
  create/patch on events; a namespaced Role grants configmap read/write and
  lease access. The ClusterRole is cluster-scoped — for namespace-only least
  privilege, scope it in `templates/rbac.yaml`.
- **NetworkPolicies**: enabled by default (`networkPolicy.enabled`), segmenting
  the orchestrator from other components.

## Monitoring

This chart does **not** deploy Prometheus or Grafana. Scrape the orchestrator
Service's metrics port (`9091`, `/metrics`) and import dashboards from
`monitoring/grafana/dashboards/v2/` (see `monitoring/grafana/README.md`).

## Not rendered by this chart

The following `values.yaml` keys are reserved for future templates and are
**not** deployed by this chart: `nodeAgent.*`, `prometheus.*`, `grafana.*`,
`alertmanager.*`, `ipfs.*`, and any ingress values. There are no ingress,
node-agent, IPFS, or monitoring templates in `templates/`.

## Related Documentation

- [Main README](../../README.md)
- [Deployment Guide](../../docs/DEPLOYMENT.md)
- [Operations Runbook](../../docs/OPERATIONS_RUNBOOK.md)
- [Security Policy](../../SECURITY.md)
