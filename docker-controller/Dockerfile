# syntax=docker/dockerfile:1.7.1@sha256:a57df69d0ea827fb7266491f2813635de6f17269be881f696fbfdf2d83dda33e
ARG SOURCE_DATE_EPOCH

FROM --platform=$BUILDPLATFORM golang:1.27.5-bookworm@sha256:d4287285014a0f2664e06158c254c19ac707abbdc2120e66cf6a5b6b6d29ed8f AS build

ARG SOURCE_DATE_EPOCH
ARG TARGETOS
ARG TARGETARCH
ARG VERSION
ARG SOURCE_REVISION
ARG SOURCE_DATE
ARG DEBIAN_SNAPSHOT=20261212T000000Z
WORKDIR /src/docker-controller

COPY docker-controller/go.mod ./
RUN go mod download
COPY docker-controller/cmd/ ./cmd/
COPY docker-controller/internal/ ./internal/
COPY docker-controller/tools/runtime-sbom/ ./tools/runtime-sbom/
COPY docker-controller/runtime-package-roots.txt /src/runtime-package-roots.txt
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
    -o /out/k7-controller ./cmd/k7-controller \
    && go run ./tools/runtime-sbom/main.go \
        -packages /src/runtime-package-roots.txt \
        -snapshot "${DEBIAN_SNAPSHOT}" \
        -created "${SOURCE_DATE}" \
        -output /out/runtime-inputs.spdx.json

# Keep only the canonical UI and reviewed local preset inputs in the image.
FROM scratch AS assets
COPY shared-ui/ /usr/share/k7-controller/shared-ui/
COPY community-presets/index.json /usr/share/k7-controller/community-presets/index.json
COPY pc-bridge/internal/bridge/presets.json /usr/share/k7-controller/presets.json

FROM --platform=$BUILDPLATFORM debian:13.8-slim@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0 AS debian-rootfs

ARG TARGETARCH
ARG DEBIAN_SNAPSHOT=20261212T000000Z
ARG MMDEBSTRAP_VERSION=1.5.7-1+deb13u1
ARG ARCH_TEST_VERSION=0.22-1
COPY docker-controller/runtime-package-roots.txt /tmp/runtime-package-roots.txt

# Run the package bootstrap natively while resolving the target architecture.
# This avoids running apt's status-fd hook under QEMU. Build tooling and the
# unrelated essential rootfs remain outside the final runtime.
RUN sed -i \
        -e "s|http://deb.debian.org/debian-security|http://snapshot.debian.org/archive/debian-security/${DEBIAN_SNAPSHOT}|g" \
        -e "s|http://deb.debian.org/debian|http://snapshot.debian.org/archive/debian/${DEBIAN_SNAPSHOT}|g" \
        -e "s|http://security.debian.org/debian-security|http://snapshot.debian.org/archive/debian-security/${DEBIAN_SNAPSHOT}|g" \
        /etc/apt/sources.list.d/debian.sources \
    && apt-get -o Acquire::Check-Valid-Until=false update \
    && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends \
        "mmdebstrap=${MMDEBSTRAP_VERSION}" \
        "arch-test=${ARCH_TEST_VERSION}" \
    && rm -rf /var/lib/apt/lists/* \
    && root_packages="$(paste -sd, /tmp/runtime-package-roots.txt)" \
    && mmdebstrap --mode=root --variant=essential --architectures="${TARGETARCH}" \
        --include="${root_packages}" \
        --aptopt='Acquire::Check-Valid-Until "false"' \
        --aptopt='APT::Install-Recommends "false"' \
        --setup-hook="rm -f \$1/etc/apt/sources.list.d/debian.sources; printf '%s\n' 'deb http://snapshot.debian.org/archive/debian/${DEBIAN_SNAPSHOT} trixie main' 'deb http://snapshot.debian.org/archive/debian/${DEBIAN_SNAPSHOT} trixie-updates main' 'deb http://snapshot.debian.org/archive/debian-security/${DEBIAN_SNAPSHOT} trixie-security main' > \$1/etc/apt/sources.list" \
        trixie /rootfs "http://snapshot.debian.org/archive/debian/${DEBIAN_SNAPSHOT}/" \
    && mkdir -p /runtime-data/etc/ssl/certs /runtime-data/usr/share/zoneinfo \
        /runtime-data/usr/share/doc/ca-certificates /runtime-data/usr/share/doc/tzdata \
        /runtime-data/usr/share/licenses/k7-controller \
    && cp /rootfs/etc/ssl/certs/ca-certificates.crt /runtime-data/etc/ssl/certs/ca-certificates.crt \
    && ln -s certs/ca-certificates.crt /runtime-data/etc/ssl/cert.pem \
    && cp -a /rootfs/usr/share/zoneinfo/. /runtime-data/usr/share/zoneinfo/ \
    && cp -a /rootfs/etc/localtime /runtime-data/etc/localtime \
    && cp /rootfs/usr/share/doc/ca-certificates/copyright /runtime-data/usr/share/doc/ca-certificates/copyright \
    && cp /rootfs/usr/share/doc/tzdata/copyright /runtime-data/usr/share/doc/tzdata/copyright \
    && { printf 'Debian snapshot: %s\n' "${DEBIAN_SNAPSHOT}"; \
         dpkg-query --admindir=/rootfs/var/lib/dpkg -W -f='${binary:Package}=${Version}\n' ca-certificates tzdata | sort; } \
         > /runtime-data/usr/share/licenses/k7-controller/debian-runtime-packages.txt

FROM scratch AS runtime
COPY --from=debian-rootfs /runtime-data/ /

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
COPY --from=build /out/runtime-inputs.spdx.json /usr/share/k7-controller/runtime-inputs.spdx.json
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
