# Multi-stage Dockerfile for custom AdGuard Home with automatic A/AAAA -> PTR
# reverse DNS generation and instant client hostname resolution.
#
# Build directly on Synology NAS or cross-build for linux/amd64 or linux/arm64:
#   docker build -t adguardhome-autoptr:latest .

# Stage 1: Build the SolidJS frontend (client_v2 -> /src/build).
FROM --platform=$BUILDPLATFORM node:22-alpine AS frontend
WORKDIR /src

COPY client_v2/package.json client_v2/package-lock.json ./client_v2/
RUN npm --prefix client_v2 ci --quiet --no-progress

COPY .twosky.json ./
COPY client_v2 ./client_v2
COPY build ./build
RUN npm --prefix client_v2 run build-prod

# Stage 2: Build the static Go binary with embedded frontend assets.
FROM --platform=$BUILDPLATFORM golang:1.25-alpine AS backend
WORKDIR /src

ARG TARGETOS=linux
ARG TARGETARCH=amd64
ARG VERSION=v1.0.3-autoptr
ARG CHANNEL=release

ENV GOTOOLCHAIN=auto \
    CGO_ENABLED=0 \
    GOOS=${TARGETOS} \
    GOARCH=${TARGETARCH}

RUN apk --no-cache add git

COPY go.mod go.sum ./
RUN go mod download

COPY . .
COPY --from=frontend /src/build ./build

RUN go build \
    --trimpath \
    --ldflags="-s -w -X github.com/AdguardTeam/AdGuardHome/internal/version.version=${VERSION} -X github.com/AdguardTeam/AdGuardHome/internal/version.channel=${CHANNEL}" \
    -o /out/AdGuardHome \
    .

# Stage 3: Minimal Alpine runtime image matching upstream AdGuard Home layout.
FROM alpine:3.23

LABEL \
    org.opencontainers.image.title="AdGuard Home (Auto-PTR Custom Build)" \
    org.opencontainers.image.description="AdGuard Home v1.0.3 patched with automatic PTR reverse DNS generation for A/AAAA rewrites" \
    org.opencontainers.image.licenses="GPL-3.0"

RUN apk --no-cache add ca-certificates libcap tzdata && \
    mkdir -p /opt/adguardhome/conf /opt/adguardhome/work && \
    chown -R nobody: /opt/adguardhome

COPY --from=backend --chmod=0755 --chown=nobody:nogroup /out/AdGuardHome /opt/adguardhome/AdGuardHome

RUN setcap 'cap_net_bind_service=+eip' /opt/adguardhome/AdGuardHome

EXPOSE 53/tcp 53/udp \
    67/udp \
    68/udp \
    80/tcp \
    443/tcp 443/udp \
    853/tcp 853/udp \
    3000/tcp 3000/udp \
    5443/tcp 5443/udp \
    6060/tcp

WORKDIR /opt/adguardhome/work

ENTRYPOINT ["/opt/adguardhome/AdGuardHome"]

CMD [ \
    "--no-check-update", \
    "-c", "/opt/adguardhome/conf/AdGuardHome.yaml", \
    "-w", "/opt/adguardhome/work" \
]
