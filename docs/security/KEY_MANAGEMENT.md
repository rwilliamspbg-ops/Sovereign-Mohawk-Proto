# Key Management and Rotation

Policy for the key material in Sovereign Mohawk deployments.

## Key Classes

| Key | Purpose | Rotation |
|-----|---------|----------|
| TPM CA certificate/key | Issues/verifies node and orchestrator attestation certificates | Re-issue CA and re-enroll nodes; CA rotation is a controlled, audited operation |
| Orchestrator certificate/key | mTLS identity for the orchestrator | Rotate via the rekey tooling; re-enroll clients that pin the old certificate |
| Node client certificates | Node mTLS/attestation identity | Re-enroll on expiry; certificate pool size must cover replicas |
| XMSS signing keys | Hash-based PQC identity | Rollover per the PQC migration schedule; old identities remain verifiable until the epoch cutover |
| Service/API tokens | Admin and service authentication | Rotate on a schedule and on suspicion of compromise |

## Automation Status

- Certificate rotation is **documented but not fully automated**: there is no
  CI-driven rotation schedule yet. The rekey helper is library-only; operators
  drive rotation manually with audit logging.
- Automated cert rotation is an open item tracked in
  `docs/security/SUPPLY_CHAIN_SECURITY.md` §5.

## Rotation Procedure (Orchestrator mTLS)

1. Generate/issue the new certificate and key; keep the old key available for
   overlap.
2. Update the orchestrator secret (`<fullname>-orchestrator-secrets`) and roll
   the deployment.
3. Update clients that pin the old certificate; verify mTLS handshakes.
4. Remove the old certificate after the overlap window; record the rotation in
   the audit log.

## XMSS Rollover

Follow the PQC migration epoch schedule. Keep old verification keys valid for
the cutover window, then retire them. Do not reuse XMSS key material across
epochs.

## Secrets Handling

See `SECRETS_HANDLING.md` for storage, permissions, and runtime secret rules.
