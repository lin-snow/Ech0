# syntax=docker/dockerfile:1

# Runtime image only. The static binary is built outside the image (CI, or
# `just build` in this directory) with the SPA already embedded, so no Go or
# Node toolchain is involved here:
#
#   docker build -f build/Dockerfile .

FROM alpine:latest

ARG TARGETOS
ARG TARGETARCH

# The server only writes under /app/data (SQLite, uploads, generated keys) and
# binds the unprivileged port 6277, so it never needs root.
RUN apk add --no-cache ca-certificates su-exec \
    && addgroup -S -g 10001 ech0 \
    && adduser -S -D -H -G ech0 -h /app -u 10001 ech0 \
    && mkdir -p /app/data \
    && chown 10001:10001 /app/data

WORKDIR /app

COPY --chown=10001:10001 bin/ech0-${TARGETOS}-${TARGETARCH} /app/ech0
COPY --chmod=0755 build/entrypoint.sh /app/entrypoint.sh

EXPOSE 6277

HEALTHCHECK --interval=30s --timeout=3s --start-period=10s --retries=3 \
    CMD wget -qO- "http://127.0.0.1:${ECH0_SERVER_HTTP_PORT:-6277}/healthz" >/dev/null || exit 1

USER root

ENTRYPOINT ["/app/entrypoint.sh"]
