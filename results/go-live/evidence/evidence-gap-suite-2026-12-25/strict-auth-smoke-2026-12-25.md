# Strict auth smoke — 2026-12-25

**Status: PASS.**

**Command (Desk-Mini, `/home/ryan/Sovereign-Mohawk-Proto` at `347ffecf7`):**

```bash
CGO_ENABLED=1 go build -buildmode=c-shared -o /tmp/libmohawk-glibc.so ./internal/pyapi/
python3 scripts/strict_auth_smoke.py \
  --lib-path /tmp/libmohawk-glibc.so \
  --token-file /home/ryan/multihost/certs/mohawk_api_token
```

**Result (also in `strict-auth-smoke-2026-12-25.json`):**

```json
{"ok": true, "results": {"mint": true, "transfer": true, "hybrid": true, "wrong_role_blocked": true, "wrong_token_blocked": true, "wrong_role_error": "unauthorized: role mismatch for token-bound principal", "wrong_token_error": "unauthorized: invalid API token"}}
```

**Environment:** Linux x86_64, Python 3.14.4, gcc 15.2.0, Go 1.27.5.
The library is a glibc CGO build on Desk-Mini, not the Alpine/musl
`libmohawk.so` baked into the node-agent image; the smoke loads the glibc
library directly. The token is the existing Desk-Mini multihost token; its
value is not copied into the repository.

**What it proves:** in this checkout, the strict file/token auth path admits
admin mint/transfer and hybrid proof verification, and rejects a guest role
and a wrong token with `unauthorized` errors. This closes the internal strict
auth smoke item (T10).

**What it does not prove:** an external pentest, a production API gateway,
hardware attestation, or the Host A Windows path. The node image's musl
library is a different artifact and was not used for this smoke.
