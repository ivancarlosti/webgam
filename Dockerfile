# =============================================================================
#  webgam — Docker image
#
#  GAM is a PyInstaller binary: it is dynamically linked against glibc, so the
#  runtime image is Debian slim (Alpine/musl cannot run it). The build chooses
#  the release asset whose glibc requirement is satisfied by this image, verifies
#  the sha256 digest published by GitHub and smoke-tests `gam version` before the
#  binary is allowed into the final stage.
#
#  The SPA is built first and embedded into the Go binary, so the runtime needs
#  neither Node nor the web sources.
# =============================================================================
# syntax=docker/dockerfile:1.7

ARG NODE_IMAGE=node:24-bookworm-slim
ARG GO_IMAGE=golang:1.27.3-bookworm
ARG RUNTIME_IMAGE=debian:bookworm-slim

# -----------------------------------------------------------------------------
# 1. SPA
# -----------------------------------------------------------------------------
FROM ${NODE_IMAGE} AS web
WORKDIR /src
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build

# -----------------------------------------------------------------------------
# 2. Go binary (with the SPA embedded)
# -----------------------------------------------------------------------------
FROM ${GO_IMAGE} AS build
WORKDIR /src
ENV CGO_ENABLED=0
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/dist ./web/dist

ARG VERSION=dev
ARG COMMIT=unknown
RUN go build -buildvcs=false -trimpath \
    -ldflags "-s -w \
      -X github.com/ivancarlosti/webgam/internal/version.Version=${VERSION} \
      -X github.com/ivancarlosti/webgam/internal/version.Commit=${COMMIT}" \
    -o /out/webgam ./cmd/server

# -----------------------------------------------------------------------------
# 3. GAM
# -----------------------------------------------------------------------------
FROM ${RUNTIME_IMAGE} AS gamfetch
ARG GAM_VERSION=latest
ARG GAM_REPO=GAM-team/GAM
ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update \
 && apt-get install -y --no-install-recommends ca-certificates python3 xz-utils \
 && rm -rf /var/lib/apt/lists/*
COPY scripts/gamfetch.py scripts/gamfetch_lib.py /usr/local/lib/gamfetch/
RUN cd /usr/local/lib/gamfetch \
 && python3 gamfetch.py --version "${GAM_VERSION}" --repo "${GAM_REPO}" --dest /opt/gam

# -----------------------------------------------------------------------------
# 4. Runtime
# -----------------------------------------------------------------------------
FROM ${RUNTIME_IMAGE}

ARG VERSION=dev
ARG COMMIT=unknown

LABEL org.opencontainers.image.title="webgam" \
      org.opencontainers.image.description="A web GUI for GAM, the Google Workspace admin CLI" \
      org.opencontainers.image.source="https://github.com/ivancarlosti/webgam" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${COMMIT}" \
      org.opencontainers.image.licenses="MIT"

ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update \
 && apt-get install -y --no-install-recommends ca-certificates libgcc-s1 gosu \
 && rm -rf /var/lib/apt/lists/* \
 && groupadd --gid 10001 webgam \
 && useradd --uid 10001 --gid 10001 --home-dir /data/gam --no-create-home --shell /usr/sbin/nologin webgam \
 && mkdir -p /data/gam /opt/gam \
 && chown -R 10001:10001 /data/gam

COPY --from=gamfetch /opt/gam /opt/gam
COPY --from=build /out/webgam /app/webgam
# The entrypoint takes ownership of a data volume that is not owned by 10001 and
# drops to UID 10001 before the application starts.
COPY --chmod=0755 docker-entrypoint.sh /usr/local/bin/docker-entrypoint.sh

ENV APP_PORT=3000 \
    APP_URL=http://localhost:3000 \
    GAM_CONFIG_DIR=/data/gam \
    GAM_BIN=/opt/gam/current/gam \
    HOME=/data/gam

EXPOSE 3000
# No `USER 10001`: the entrypoint needs root to take ownership of a root-owned
# volume and drops to 10001 before exec'ing the application. The published
# compose file pins `user: "10001:10001"` and prepares the volume with its
# one-shot data-init service, so there the app never starts as root.
WORKDIR /app

# The data volume holds gam.cfg, credentials, work directories and runtime
# installs. Declaring it keeps `docker run --read-only` usable without an
# explicit --mount; compose still uses its own named volume.
VOLUME ["/data/gam"]

# The probe only needs the HTTP port; `webgam healthcheck` exits 1 on a non-200.
# It calls the binary directly, so it never needs the entrypoint's chown.
HEALTHCHECK --interval=30s --timeout=10s --start-period=30s --retries=3 \
  CMD ["/app/webgam", "healthcheck"]

ENTRYPOINT ["/usr/local/bin/docker-entrypoint.sh"]
