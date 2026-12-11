# syntax=docker/dockerfile:1

FROM --platform=$BUILDPLATFORM golang:1.22.12-bookworm AS build

ARG TARGETOS
ARG TARGETARCH
WORKDIR /src/docker-controller

# Keep module downloads in their own layer and build a static, reproducible
# binary so the runtime image needs no compiler or shell.
COPY docker-controller/go.mod ./
RUN go mod download
COPY docker-controller/ ./
RUN CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH} \
    go build -trimpath -buildvcs=false -ldflags="-s -w" \
    -o /out/k7-controller ./cmd/k7-controller

# Keep the canonical UI and reviewed community preset index in the image so
# the application can inject local filesystems and operate without Internet.
FROM scratch AS assets
COPY shared-ui/ /usr/share/k7-controller/shared-ui/
COPY community-presets/index.json /usr/share/k7-controller/community-presets/index.json
COPY pc-bridge/internal/bridge/presets.json /usr/share/k7-controller/presets.json

FROM debian:12.9-slim AS runtime

ENV PATH="/usr/local/bin:${PATH}"
COPY --from=build /out/k7-controller /usr/local/bin/k7-controller
COPY --from=build /usr/share/zoneinfo /usr/share/zoneinfo
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=assets /usr/share/k7-controller/shared-ui/ /usr/share/k7-controller/shared-ui/
COPY --from=assets /usr/share/k7-controller/community-presets/index.json /usr/share/k7-controller/community-presets/index.json
COPY --from=assets /usr/share/k7-controller/presets.json /usr/share/k7-controller/presets.json

# DATA_DIR is a bind-mounted host directory. Its owner is prepared by the
# operator so the process can stay unprivileged.
RUN mkdir -p /data && chown 10001:10001 /data
RUN test -s /usr/share/k7-controller/shared-ui/index.html \
    && test -s /usr/share/k7-controller/shared-ui/mobile.html \
    && test -s /usr/share/k7-controller/shared-ui/vendor/bootstrap.min.css \
    && test -s /usr/share/k7-controller/community-presets/index.json \
    && test -s /usr/share/k7-controller/presets.json
USER 10001:10001
WORKDIR /
VOLUME ["/data"]

EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/k7-controller"]
