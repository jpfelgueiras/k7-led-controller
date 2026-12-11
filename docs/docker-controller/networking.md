# Docker Controller Networking Analysis

## Host network model

The Linux host owns the physical Ethernet and Wi-Fi devices, credentials, association, IP addressing, routing, DNS and reconnect behavior. The controller only opens TCP to the configured lamp address and serves HTTP on a configured LAN address/port. It must not manage Wi-Fi, enable forwarding/NAT or bridge the lamp subnet to the home LAN.

Expected topology:

```text
Home LAN ─ Ethernet ─ Linux host ─ Docker controller
                              └── Wi-Fi station ─ K7 lamp AP
```

Keep Ethernet as the default route. Configure the lamp Wi-Fi route as a connected/subnet route without a competing default gateway or DNS. The ESP32 currently uses `192.168.4.200/24` with AP gateway/DNS `192.168.4.1` (`arduino/src/main.cpp::connectSta`); Linux must not copy that static address or interface assumption. The documented lamp endpoint is `192.168.4.1:8266` (`Config.h`, `pc-bridge/internal/k7tcp/client.go`).

## Container networking choice

**Initial candidate: Docker host networking on Linux**, as required by project guidance, because it exposes host routes and source addresses directly and avoids an extra bridge route to an isolated lamp subnet. The application still must bind its HTTP server to an explicit LAN address where practical. Validate that Go socket dialing can bind to `K7_BIND_IP` (source IP) and that `HTTP_HOST`/`HTTP_PORT` do not conflict with host services.

Host networking has no Docker port mapping/isolation and makes the app share the host network namespace. The host firewall controls exposure. Phase 0.6 resolves `HTTP_HOST` as a required specific unicast IP; wildcard binding is rejected. A bind error is fatal. If the LAN address is dynamic, reserve it with DHCP or update the configuration before starting the service.

Alternative bridge networking is not the first choice: container routing may not select the Wi-Fi interface correctly, and standard bridge NAT can obscure source address/interface selection. Macvlan/ipvlan can place a container on an interface but add deployment and host reachability complexity. Reconsider only if host networking cannot meet binding/security needs or on a non-Linux Docker host. Docker Desktop VM networking is not equivalent to Linux host networking and is outside the initial target unless separately assessed.

## Configuration proposal

Use the approved names, implemented and validated by `docker-controller/internal/config`:

| Setting | Meaning | Initial expected value / behavior |
| --- | --- | --- |
| `TZ` | IANA schedule timezone | `Europe/Lisbon` |
| `K7_HOST` | Lamp IP literal | `192.168.4.1` |
| `K7_PORT` | Integer TCP port, 1–65535 | `8266` |
| `K7_BIND_IP` | Optional unicast source IP literal; kernel route selection when unset | unset |
| `K7_CONNECT_TIMEOUT` | Go duration, >0 through 1 minute | `500ms` |
| `K7_RESPONSE_TIMEOUT` | Go duration, >0 through 1 minute; bounds the full state response | `5s` |
| `HTTP_HOST` | Required specific host IP; set to Ethernet/LAN IP, not wildcard | no default |
| `HTTP_PORT` | Integer TCP port, 1–65535 | `8080` |
| `DATA_DIR` | Absolute writable path | `/data` |
| `LOG_LEVEL` | `debug`, `info`, `warn`, or `error` | `info` |

`HTTP_HOST` is required so startup cannot accidentally expose the UI on every host interface. Configure it to the host's Ethernet/LAN IP and reserve that address where DHCP is used. The application binds only `HTTP_HOST:HTTP_PORT`; a missing local address or occupied port is a clear startup error. The runtime process uses UID/GID 10001 in Docker, creates a missing data directory with mode `0750`, and requires the mounted directory to be writable by that identity. Full validation and endpoint semantics are in `interface-contracts.md`. Do not use environment variables to configure host routes or Wi-Fi credentials.

The entry point is `docker-controller/cmd/k7-controller/main.go`, executable `k7-controller`. Build from repository root with `go -C docker-controller build -trimpath -buildvcs=false -o build/k7-controller ./cmd/k7-controller`. This yields `docker-controller/build/k7-controller`; the container installs it at `/usr/local/bin/k7-controller`.

## Source routing and subnet conflicts

- Without `K7_BIND_IP`, the kernel chooses a route from destination and route metrics. Verify with `ip route get <lamp-ip>` and check source address/egress device.
- With source binding, validate address ownership and bind before connect; report bind failures clearly. A source IP does not itself create a route; correct host route and interface configuration remain necessary.
- If home LAN and lamp AP overlap (for example both claim `192.168.4.0/24`), destination lookup is ambiguous. Change the home LAN subnet or configure a host-specific route with an explicit Wi-Fi device/source. Do not add broad routes, NAT or forwarding as an automatic fix.
- Lamp AP gateway should not replace Ethernet default route. For a directly connected lamp subnet, use a link route and no default gateway on Wi-Fi. DNS should remain from Ethernet; lamp communication uses an IP literal unless operator configures a hostname.
- Do not assume interface names (`eth0`, `wlan0`) or network manager. Host administrators may use NetworkManager, systemd-networkd, netplan or VM passthrough.

## LAN access and firewall

Allow inbound TCP only to the configured controller HTTP port from the trusted home LAN. Restrict outbound TCP to the lamp host/port where host firewall policy supports it. Do not forward the controller port from the Internet. Host networking means Docker's normal port publishing/firewall isolation should not be assumed; document nftables/ufw/firewalld considerations for the chosen host platform. Keep the lamp SSID isolated and do not enable IP forwarding between Ethernet and Wi-Fi.

The existing PC Bridge is unauthenticated, but Docker must not reuse that security boundary. Approved D-1 requires standalone HTTPS with built-in application authentication, authenticated trusted-proxy mode with forwarding trusted only from configured peer CIDRs, and explicit loopback-only insecure development. Only minimal health probes are unauthenticated; all `/api/*` routes require authentication. Host firewalling remains required with host networking, and direct backend exposure in proxy mode must be prevented and documented.

## Recovery behavior

Host networking makes the app observe interface and route changes without container recreation, but open TCP sockets can fail during Wi-Fi or host network restart. Transport should use finite deadlines, one command owner, bounded exponential backoff and observable connection state. When connectivity returns, recompute desired channel output at the current clock instant and reconcile once; do not replay queued stale schedule ticks. Web/API and automation process continue while lamp network is unavailable.

## Deployment validation checklist (implementation phase)

1. Verify Ethernet default route and Wi-Fi connected route before starting controller.
2. Verify lamp destination route, source IP and egress interface with host tools.
3. Start with lamp absent; confirm web/API bind to the configured LAN IP, `/health/live` remains 200, readiness reports local runtime state, and `/api/controller/status` reports the lamp disconnected/unknown.
4. Restore lamp AP and confirm reconnect and one current-state reconciliation.
5. Disconnect Ethernet; confirm controller remains operational locally and recovers LAN access later.
6. Restart Wi-Fi/host routes and container independently; confirm no stale output replay.
7. Test a conflicting subnet in a lab network and document remediation.
8. Inspect listening sockets and firewall exposure; confirm no Internet ingress, forwarding, NAT, privileged mode or unnecessary capabilities.

No live network or lamp tests were conducted during Phase 0.
