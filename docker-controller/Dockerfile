# syntax=docker/dockerfile:1.7.1@sha256:a57df69d0ea827fb7266491f2813635de6f17269be881f696fbfdf2d83dda33e
ARG SOURCE_DATE_EPOCH

FROM --platform=$BUILDPLATFORM golang:1.27.1-bookworm@sha256:8d48e12ec56735e9358640898b9d9b9fcca110612ed8a5567438c0a1baa24e66 AS build

ARG SOURCE_DATE_EPOCH
ARG TARGETOS
ARG TARGETARCH
ARG VERSION
ARG SOURCE_REVISION
ARG SOURCE_DATE
WORKDIR /src/docker-controller

COPY docker-controller/go.mod ./
RUN go mod download
COPY docker-controller/cmd/ ./cmd/
COPY docker-controller/internal/ ./internal/
COPY shared-ui/ /asset-check/shared-ui/
COPY community-presets/index.json /asset-check/community-presets/index.json
COPY pc-bridge/internal/bridge/presets.json /asset-check/presets.json
RUN test -n "${SOURCE_DATE_EPOCH}" && test -n "${VERSION}" && test -n "${SOURCE_REVISION}" && test -n "${SOURCE_DATE}" \
    && test -s /asset-check/shared-ui/index.html \
    && test -s /asset-check/shared-ui/mobile.html \
    && test -s /asset-check/shared-ui/vendor/bootstrap.min.css \
    && test -s /asset-check/community-presets/index.json \
    && test -s /asset-check/presets.json \
    && mkdir -m 0750 -p /out/data \
    && CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH} \
    go build -trimpath -buildvcs=false -ldflags="-s -w -X main.version=${VERSION} -X main.revision=${SOURCE_REVISION}" \
    -o /out/k7-controller ./cmd/k7-controller

# Keep only the canonical UI and reviewed local preset inputs in the image.
FROM scratch AS assets
COPY shared-ui/ /usr/share/k7-controller/shared-ui/
COPY community-presets/index.json /usr/share/k7-controller/community-presets/index.json
COPY pc-bridge/internal/bridge/presets.json /usr/share/k7-controller/presets.json

FROM debian:13.8-slim@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0 AS runtime

ARG SOURCE_DATE_EPOCH
ARG VERSION
ARG SOURCE_REVISION
ARG SOURCE_DATE
LABEL org.opencontainers.image.title="K7 LED Controller" \
      org.opencontainers.image.description="Standalone Linux controller for Noo-Psyche K7 aquarium lamps" \
      org.opencontainers.image.source="https://github.com/bitbarista/k7-led-controller" \
      org.opencontainers.image.licenses="MIT" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${SOURCE_REVISION}" \
      org.opencontainers.image.created="${SOURCE_DATE}"

ENV PATH="/usr/local/bin:${PATH}"
COPY --from=build /out/k7-controller /usr/local/bin/k7-controller
COPY --from=assets /usr/share/k7-controller/shared-ui/ /usr/share/k7-controller/shared-ui/
COPY --from=assets /usr/share/k7-controller/community-presets/index.json /usr/share/k7-controller/community-presets/index.json
COPY --from=assets /usr/share/k7-controller/presets.json /usr/share/k7-controller/presets.json
COPY LICENSE /usr/share/licenses/k7-controller/LICENSE
COPY --from=build /usr/local/go/LICENSE /usr/share/licenses/k7-controller/Go-LICENSE
COPY --from=build /usr/local/go/PATENTS /usr/share/licenses/k7-controller/Go-PATENTS

# DATA_DIR is an external persistent mount; the image's fallback directory is
# owned by the runtime user but existing mounted ownership is never changed.
COPY --from=build --chown=10001:10001 /out/data/ /data/

USER 10001:10001
WORKDIR /
VOLUME ["/data"]

EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/k7-controller"]
