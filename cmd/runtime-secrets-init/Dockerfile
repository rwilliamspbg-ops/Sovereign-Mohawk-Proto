# Non-root runtime-secrets initializer.
# openssl is installed at build time (so the container needs no root `apk add`
# at runtime) and the process runs as uid 10001. The init writes the TPM CA
# + leaves and tokens to the /run/secrets bind mount; the directory is owned by
# 10001 via scripts/ensure_runtime_secrets.sh (guarded chown) on Linux, and
# Docker Desktop/Windows UID mapping grants access without the chown.
FROM alpine:3.21
RUN apk add --no-cache openssl \
 && adduser -D -u 10001 -G users secretsinit
USER 10001
