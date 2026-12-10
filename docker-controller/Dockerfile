# syntax=docker/dockerfile:1

FROM --platform=$BUILDPLATFORM golang:1.22.12-bookworm AS build

ARG TARGETOS
ARG TARGETARCH
WORKDIR /src

# Keep module downloads in their own layer and build a static, reproducible
# binary so the runtime image needs no compiler or shell.
COPY go.mod ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH} \
    go build -trimpath -buildvcs=false -ldflags="-s -w" \
    -o /out/k7-controller ./cmd/k7-controller

FROM debian:12.9-slim AS runtime

ENV PATH="/usr/local/bin:${PATH}"
COPY --from=build /out/k7-controller /usr/local/bin/k7-controller
COPY --from=build /usr/share/zoneinfo /usr/share/zoneinfo
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt

# DATA_DIR is a bind-mounted host directory. Its owner is prepared by the
# operator so the process can stay unprivileged.
RUN mkdir -p /data && chown 10001:10001 /data
USER 10001:10001
WORKDIR /
VOLUME ["/data"]

EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/k7-controller"]
