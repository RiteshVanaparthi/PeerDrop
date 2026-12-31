# syntax=docker/dockerfile:1

# Build the static React application from the locked dependency graph.
FROM node:24.13.1-bookworm-slim@sha256:a81a03dd965b4052269a57fac857004022b522a4bf06e7a739e25e18bce45af2 AS web-build

WORKDIR /web

COPY apps/web/package.json apps/web/package-lock.json ./
RUN npm ci --no-audit --no-fund

COPY apps/web/ ./
RUN npm run build

# Build Caddy 2.11.9 from source with the pinned Go 1.27.5 toolchain and
# patched transitive modules. The official 2.11.9-alpine image (built with Go
# 1.27.3, golang.org/x/net v0.60.0, klauspost/compress v1.20.1) reports eight
# fixable HIGH CVEs in a Trivy scan; this build resolves them without waiting
# for an upstream image rebuild. Only stock Caddy modules are included.
FROM golang:1.27.5-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS caddy-build

RUN apk add --no-cache git
RUN git clone --depth 1 --branch v2.11.9 https://github.com/caddyserver/caddy.git /src

WORKDIR /src

RUN go get golang.org/x/net@v0.64.0 github.com/klauspost/compress@v1.20.2 \
    && CGO_ENABLED=0 go build -trimpath \
       -ldflags="-s -w -X github.com/caddyserver/caddy/v2.CustomVersion=v2.11.9+peerdrop.1" \
       -o /out/caddy ./cmd/caddy

# Minimal runtime: Alpine 3.24 with patched base packages and CA roots only.
FROM alpine:3.24@sha256:f59abe656b692d901e184be3445e084786602108599d2a51d229c0f5a48c71bf AS runtime

RUN apk upgrade --no-cache \
    && apk add --no-cache ca-certificates \
    && mkdir -p /data /config

COPY --from=caddy-build /out/caddy /usr/bin/caddy
COPY deploy/caddy/Caddyfile /etc/caddy/Caddyfile
COPY --from=web-build /web/dist /srv

ENV XDG_CONFIG_HOME=/config \
    XDG_DATA_HOME=/data

EXPOSE 80 443 443/udp

CMD ["caddy", "run", "--config", "/etc/caddy/Caddyfile", "--adapter", "caddyfile"]
