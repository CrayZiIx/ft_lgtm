FROM golang:1.25-bookworm AS build

WORKDIR /src
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
RUN CGO_ENABLED=0 go build -trimpath -o /out/lgtm-backend ./cmd

FROM rust:1.99.1-slim-bookworm

ARG TARGETARCH
ARG WASMTIME_VERSION=51.0.0

RUN apt-get update \
    && apt-get install -y --no-install-recommends bwrap ca-certificates curl xz-utils \
    && rm -rf /var/lib/apt/lists/* \
    && rustup target add wasm32-wasip1

RUN set -eu; \
    case "$TARGETARCH" in \
      amd64) wasmtime_arch=x86_64 ;; \
      arm64) wasmtime_arch=aarch64 ;; \
      *) echo "Unsupported architecture: $TARGETARCH" >&2; exit 1 ;; \
    esac; \
    archive="wasmtime-v${WASMTIME_VERSION}-${wasmtime_arch}-linux.tar.xz"; \
    curl -fsSL "https://github.com/bytecodealliance/wasmtime/releases/download/v${WASMTIME_VERSION}/${archive}" -o "/tmp/${archive}"; \
    tar -xJf "/tmp/${archive}" -C /tmp; \
    install -m 0755 "/tmp/${archive%.tar.xz}/wasmtime" /usr/local/bin/wasmtime; \
    rm -rf "/tmp/${archive}" "/tmp/${archive%.tar.xz}"

COPY --from=build /out/lgtm-backend /usr/local/bin/lgtm-backend
COPY backend/scripts/check-sandbox.sh /usr/local/bin/check-sandbox
RUN chmod 0755 /usr/local/bin/check-sandbox

USER 10001:10001
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/lgtm-backend"]
