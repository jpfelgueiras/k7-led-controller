# K7 Linux Controller (Docker)

This package runs the Go controller as a foreground Linux service. It uses
host networking to reach the lamp through the host-managed Wi-Fi route and
serves the UI on one explicitly configured host LAN address. The UI and
application liveness do not depend on the lamp being online.

The runtime entry point is `cmd/k7-controller/main.go`; the image builds it
as `/usr/local/bin/k7-controller`. The Docker image targets Linux AMD64 and
Linux ARM64 using Go's corresponding static build targets. Other OS and CPU
targets are not declared or validated.

Compose builds from the repository root so the image can include the canonical
`shared-ui/` tree and local community preset index alongside the Go module. The
root `.dockerignore` limits that context to those required inputs; there is no
module-local ignore file because Docker uses the ignore file at the context
root.

## Requirements

- Docker Engine and the Docker Compose plugin on Linux.
- Host Ethernet for the home LAN and host-managed Wi-Fi associated with the
  lamp access point. The controller does not configure Wi-Fi or routes.
- A specific LAN IP assigned to the host for `HTTP_HOST`.
- A host data directory writable by UID/GID `10001`.

Docker host networking is Linux-specific. Docker Desktop on macOS/Windows uses
a VM network namespace and does not provide the Linux host-network behavior
described here; it is not a supported deployment target in this configuration.

## Configure and start

From this directory, copy `.env.example` to `.env` and set `HTTP_HOST` to the
host's intended LAN address. Set `K7_BIND_IP` when the lamp TCP connection must
use a particular host source address; it must already be assigned to the host.
The kernel route still determines the egress interface, so source binding does
not replace host route configuration.

Create the persistent directory with the runtime user's ownership, then
validate and start the service:

```sh
cp .env.example .env
# Edit .env and set HTTP_HOST to a specific LAN IP on this host.
mkdir -p data
sudo chown 10001:10001 data
docker compose config
docker compose up -d --build
docker compose ps
docker compose logs -f k7-controller
```

The Compose service binds HTTP to exactly `HTTP_HOST:HTTP_PORT`. It has no
published port mapping because host networking exposes that socket directly
on the host. `HTTP_HOST` is required; an unset value causes Compose validation
to fail. Do not select `0.0.0.0` or an address not assigned to the host.

`DATA_PATH` selects the host directory mounted at `/data`; it defaults to
`./data` beside this Compose file. Keep this directory when replacing or
upgrading the container. `DATA_DIR` inside the application is always `/data`.
Back it up while the service is stopped or using an application-consistent
backup procedure.

The service restarts after failures and host reboot unless explicitly stopped.
Compose gives the process 20 seconds to handle SIGTERM and shut down. Logs go
to stdout/stderr and can be inspected with `docker compose logs`.

## Configuration

The application validates these values at startup. Invalid values, missing
`HTTP_HOST`, unavailable persistent storage or failure to bind the configured
HTTP address prevent startup. Lamp unavailability does not.

| Variable | Default | Description |
| --- | --- | --- |
| `TZ` | `Europe/Lisbon` | IANA timezone used for schedule interpretation. |
| `K7_HOST` | `192.168.4.1` | Lamp unicast IP address. |
| `K7_PORT` | `8266` | Lamp TCP port, 1–65535. |
| `K7_BIND_IP` | unset | Optional host source IP for lamp connections. |
| `K7_CONNECT_TIMEOUT` | `500ms` | TCP connect timeout; positive Go duration up to one minute. |
| `K7_RESPONSE_TIMEOUT` | `5s` | Full lamp state response timeout; positive Go duration up to one minute. |
| `HTTP_HOST` | required | Specific unicast host LAN address to bind. |
| `HTTP_PORT` | `8080` | HTTP port, 1–65535. |
| `DATA_DIR` | `/data` | Persistent application data directory in container. |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn`, or `error`. |

Compose-only `DATA_PATH` controls the host side of the persistent bind mount.
Do not put Wi-Fi passwords or lamp credentials in this environment file; the
host owns Wi-Fi authentication.

## Network setup and security

Configure the Linux host's network manager (NetworkManager, systemd-networkd,
netplan or another supported host tool) to:

- Keep Ethernet as the default route for home LAN/Internet traffic.
- Associate Wi-Fi with the lamp AP and provide only a connected lamp subnet
  route; do not install a competing default gateway or DNS on that interface.
- Reconnect Wi-Fi after lamp/AP or host network restarts.
- Assign the chosen `HTTP_HOST` address locally and, if used, assign
  `K7_BIND_IP` locally.

Check route selection before deployment with `ip route get <lamp-ip>` and
confirm the selected source address and output device. A source bind does not
create a route. Do not add IP forwarding, NAT, a bridge between Wi-Fi and
Ethernet, or container-managed Wi-Fi configuration.

If the home network and lamp AP use overlapping subnets (for example both use
`192.168.4.0/24`), routing to the lamp is ambiguous. Change the home LAN subnet
or configure an explicit host-specific route through the lamp-facing Wi-Fi
connection. Do not add a broad route or automatic NAT workaround.

Host networking removes Docker's port-mapping and network-namespace isolation.
The controller's HTTP API is an unauthenticated control interface, so restrict
inbound TCP on `HTTP_PORT` to trusted home LAN clients with the host firewall
(for example, nftables, ufw or firewalld). Do not forward the port from the
Internet. Review existing host firewall policy because Docker host networking
does not provide an isolated published-port rule. Restrict outbound access to
the lamp address and port where practical. The container requests no
privileged mode, extra Linux capabilities, Docker socket or routing changes.

The API/UI remains available during lamp outages. Docker health runs
`k7-controller healthcheck`, which checks only `GET /health/live`; it does not
check readiness or lamp reachability. Readiness is available separately at
`/health/ready` and application/connection diagnostics at
`/api/controller/status`.

## Offline operation and upgrades

The image includes the canonical `shared-ui/` assets and the repository's
reviewed `community-presets/index.json` at
`/usr/share/k7-controller/shared-ui/` and
`/usr/share/k7-controller/community-presets/index.json`. The executable must
inject these local directories/files into the API and community-preset service;
the UI and local preset API must not depend on the UI's public Internet
fallback. The controller and its UI then run without Internet access at
runtime. Download/build the image while connected, then retain host access to
the controller LAN address. Host clock and timezone configuration remain
important to time-based lighting behavior.

To upgrade, preserve `.env` and `DATA_PATH`, obtain the new source/image, then
run `docker compose up -d --build`. To stop, use `docker compose down`; this
leaves the bind-mounted data directory intact. Removing that host directory
deletes controller state.

## Validation notes

The executable implementation is integrated sequentially after the parallel
workstreams. Until `cmd/k7-controller` and its HTTP handlers are present, the
Docker image cannot be built and runtime health, SIGTERM, persistence and lamp
offline behavior cannot be exercised end-to-end. The image build also checks
that the packaged UI entry points, vendor CSS and local preset index are
present. Validate Compose with a configured `.env`; host networking behavior
must be validated on the target Linux host, not inferred from Docker Desktop.
