# Linux host networking and simulator acceptance

Run the candidate on Debian or Ubuntu with native Docker Engine. Docker Desktop uses a different network namespace and cannot establish native Linux route, source, firewall or Wi-Fi recovery behavior. After the Stage 11.1 Proxmox migrations, the Debian guest uses kernel `6.12.121+deb13-amd64`; its passed-through RTL8821CE `[10ec:c821]` is bound to `rtw_8821ce`. The owner reported that the physical lamp AP is visible. `wlp1s0` remained disconnected throughout validation; no association or lamp command was made. On candidate `8daee57846960dc84d6e6a4dd614b0ad30976c6b`, the simulator-only veth procedure passed route selection, management LAN coexistence, scoped firewall, live link loss/recovery, fallback-route blocking, schedule reconciliation and rollback. This is native Linux virtual-routing evidence only; it does not establish physical Wi-Fi or lamp compatibility. See the [execution register](reports/audit/08-execution-register.md) and [Stage 11.1 report](reports/audit/11-validation-remediation.md).

## Host setup

Reserve the Ethernet address for `HTTP_HOST`. For a physical two-host rehearsal, configure Wi-Fi only for an isolated **simulator** AP, with a static address or DHCP reservation, automatic reassociation and no default gateway or DNS on that link. Configure both IP families. With NetworkManager use `ipv4.never-default yes`, `ipv4.ignore-auto-dns yes`, and corresponding `ipv6` properties on the dedicated profile. Confirm the effective routes and resolvers after association. Do not select or associate with a physical lamp AP under this Stage 11.1 authorization. A source-IP bind selects the local address of a socket. The routing table still determines its egress interface.

Under Linux host networking the controller shares the host's listening sockets and routes. There are no Compose port mappings. Reserve TCP `HTTP_PORT` for exactly the selected address. On the host input chain allow local loopback for health checks, retain established connections and permit the specific UI destination and port only on the management interface from approved administrative peers. Deny other sources and lamp-side ingress to this port, including traffic to the Ethernet IP arriving via Wi-Fi. Apply equivalent IPv6 policy when enabled. For a local proxy use a loopback backend. For a remote proxy permit only its private source at the backend plus the local probe. Apply restrictions in the active host firewall, before broader accept rules. Restrict simulator traffic to the dedicated source/device/peer/port. Inspect the active rules and test from both sides. Leave unrelated SSH and host rules intact. Keep this service off the WAN and disable router port forwarding to it. Do not bridge the links or enable NAT/forwarding for this service.

## Simulator-only Linux namespace topology

This procedure uses a Linux network namespace and a veth pair to simulate a second, isolated interface without using Wi-Fi or an AP. It does not establish physical Wi-Fi, USB passthrough, or lamp compatibility. The Stage 11.1 VM has a passed-through wireless adapter, but it remained disconnected and was not part of the test. **The procedure passed on candidate `8daee57846960dc84d6e6a4dd614b0ad30976c6b`.** For a repeat, confirm the VM is available, preserve SSH on the existing management interface, and record current routes/firewall rules. The controller must target only the simulator address below; do not use `192.168.4.1` as the simulator endpoint.

The host-side `k7lab0` address represents the controller's isolated lamp-side source. The peer namespace has no default route and runs the loopback-only repository simulator behind a scoped TCP relay. A temporary nftables table permits UID 10001 to contact only the simulator TCP port over `k7lab0`, drops traffic to the simulator subnet if route selection falls back to another interface, and drops the real lamp endpoint. The table and links are removed by the rollback below.

Before changing anything, capture `ip -br address`, `ip route show table main`, `ip rule show`, `sudo nft list ruleset`, and `ss -lnt`. Check that `198.18.47.0/30`, `k7lab0`, and namespace `k7-sim` are unused. Keep the existing SSH session open and verify a second SSH session remains available before continuing. Save the captured state with the run evidence.

```sh
sudo ip netns add k7-sim
sudo ip link add k7lab0 type veth peer name sim0
sudo ip link set sim0 netns k7-sim
sudo ip address add 198.18.47.1/30 dev k7lab0
sudo ip link set k7lab0 up
sudo ip -n k7-sim address add 198.18.47.2/30 dev sim0
sudo ip -n k7-sim link set lo up
sudo ip -n k7-sim link set sim0 up

sudo nft add table inet k7_stage11
sudo nft 'add chain inet k7_stage11 output { type filter hook output priority filter; policy accept; }'
sudo nft add rule inet k7_stage11 output meta skuid 10001 ip daddr 198.18.47.2 tcp dport 8266 oifname "k7lab0" counter accept
sudo nft add rule inet k7_stage11 output ip daddr 198.18.47.0/30 counter drop
sudo nft add rule inet k7_stage11 output meta skuid 10001 ip daddr 192.168.4.1 tcp dport 8266 counter drop
sudo nft add rule inet k7_stage11 output meta skuid 10001 oifname != "lo" counter drop

ip route get 198.18.47.2 from 198.18.47.1 uid 10001
ip route get 192.168.1.1
sudo ip -n k7-sim route show
sudo nft list table inet k7_stage11
```

The first lookup must select `k7lab0` with source `198.18.47.1`; the management gateway must remain on the existing management interface. The namespace must show only loopback and the connected `/30`, with no default route. Start the repository simulator inside `k7-sim`, bound to loopback as in the two-host procedure below, and expose its ephemeral loopback port using `socat` bound to `198.18.47.2:8266`. The existing simulator source and byte-level tests remain authoritative; do not add response or ACK behavior to the fixture.

Run the controller with Docker host networking, `K7_BIND_IP=198.18.47.1`, `K7_HOST=198.18.47.2`, and `K7_PORT=8266`. Keep `HTTP_HOST` on the existing management IP and use an approved HTTPS or trusted-proxy mode. Before starting the simulator, verify offline startup, lamp-independent health, and authenticated status. Then verify current-state read and reconciliation against the simulator. `ip route get 198.18.47.2 from 198.18.47.1` and packet capture on `k7lab0` must agree on route, source, destination, and port. Keep the explicit output drop for `192.168.4.1`; do not generate traffic to that address or associate with its AP.

For live interface-loss/recovery, keep the controller running. Bring `k7lab0` down, verify the controller reports the simulator as unavailable while health remains independent, and confirm the management route and SSH stay available. Restore `k7lab0` and verify reconnection and reconciliation of the latest persisted state, with no stale Preview replay. The controller's reconnect probe may back off up to 60 seconds; an explicit supported `GET /api/lamp/read` can request a current read without inventing a write. Separately test route-loss containment while the controller runs by deleting only the connected `198.18.47.0/30` route while retaining `198.18.47.1` on `k7lab0`. Confirm `ip route get 198.18.47.2 from 198.18.47.1 uid 10001` selects the management default route and that the scoped nftables drop counter increments for blocked simulator-destination traffic. Restore the exact connected route before continuing. Never generate a packet to the physical lamp network.

### Stage 11.1 executed results

The coordinator ran this procedure on Debian 13.8 / kernel `6.12.121+deb13-amd64` at candidate `8daee57846960dc84d6e6a4dd614b0ad30976c6b`, using a host-network controller container as UID 10001 and a loopback repository simulator behind a relay in `k7-sim`. The namespace had no default route. Route lookup for the controller source selected `k7lab0`; the management gateway remained on `eth0`. Taking `k7lab0` down left readiness healthy, retained the latest master setting and caused no simulator write. Restoring the link reconnected the app and delivered the latest desired output after the bounded retry; output remained unacknowledged and actual output unknown.

For route-fallback containment, deleting only the connected `/30` route made UID 10001 traffic select `eth0`; the scoped nftables rule dropped two packets and simulator write count remained unchanged. Restoring the route and issuing `GET /api/lamp/read` reconciled the current 24-row schedule. The current target matched the last attempt; output remained unknown/unacknowledged and no stale or redundant write was replayed. The real-lamp-address drop counter remained zero. Cleanup removed the test container, simulator/relay, namespace, veth and dedicated nftables table; `eth0` routing was intact and `wlp1s0` remained disconnected. Evidence: `reports/audit/evidence/stage11-1/network/network-veth-validation-final-8daee58.log` and `reports/audit/evidence/stage11-1/network/network-veth-validation-attempt5-link-recovery-fallback.log`. No physical AP association or lamp traffic occurred. C-23's simulator-only virtual routing validation is complete; physical Wi-Fi and lamp behavior remain outside this evidence.

Rollback only the objects introduced for this rehearsal, then recapture state and confirm the management path:

```sh
docker compose --env-file "$DEPLOY/controller.env" -f docker-controller/docker-compose.yml stop k7-controller
sudo nft delete table inet k7_stage11
sudo ip link delete k7lab0
sudo ip netns delete k7-sim
ip -br address
ip route show table main
sudo nft list ruleset
```

Do not delete or flush Docker's tables, change the management route, or modify Proxmox host networking. Record all commands, routes, firewall counters, logs, simulator frames, exit statuses, candidate commit, and image identity. A failed/missing namespace, missing firewall rule, route fallback, or uncertainty about rollback is a stop condition; do not continue to the physical two-host rehearsal until resolved.

## Reproducible two-host rehearsal

Use an isolated, unstocked network with **no lamp or lamp AP present**. Use console access to a disposable controller VM. The second host provides a private lab AP (or connects to it) and runs the peer below. Keep the controller's Ethernet attached to a separate management network with an allowed client and an untrusted client. Use a fresh private data directory for each run. Obtain the exact integrated candidate tree on both hosts. Install Go (at least the version in `docker-controller/go.mod`) and socat on the simulator host. On the controller host install iproute2, iw, ethtool, usbutils, tcpdump and the utilities for the active firewall, resolver and time service. The following example lab allocation uses simulator 198.18.47.1/24, controller Wi-Fi 198.18.47.2/24, TCP 18266. First confirm these test addresses are unused on both hosts and reachable exclusively on the isolated link.

### Simulator host

From the repository root, create a temporary launcher for the repository's loopback-only fixture. The foreground socat process exposes only the simulator-facing IP and accepts only the controller's designated source. It logs connecting source addresses. The launcher records received frames. The fixture returns static read responses and omits control responses. Its event channel can drop events under load, so use packet capture as an independent record.

```sh
lab=$(mktemp -d)
cat > "$lab/peer.go" <<'GO'
package main

import (
    "fmt"
    "os"
    "github.com/bitbarista/k7-led-controller/docker-controller/tests/simulator"
)

func main() {
    rows := make([][8]byte, 24)
    for i := range rows { rows[i][0] = byte(i) }
    events := make(chan []byte, 256)
    peer, err := simulator.Start(simulator.Options{
        Name: "K7Mini", AutoMode: true, Schedule: rows, RequestEvents: events,
    })
    if err != nil { panic(err) }
    fmt.Println(peer.Addr())
    for frame := range events { fmt.Fprintf(os.Stderr, "%x\n", frame) }
}
GO
go -C docker-controller build -o "$lab/peer" "$lab/peer.go"
"$lab/peer" >"$lab/address" 2>"$lab/frames" &
peer_pid=$!
while test ! -s "$lab/address" && kill -0 "$peer_pid" 2>/dev/null; do sleep 0.1; done
target=$(cat "$lab/address")
test -n "$target" && socat -d -d TCP4-LISTEN:18266,bind=198.18.47.1,range=198.18.47.2/32,reuseaddr,fork "TCP4:$target"
```

Register the simulator host's identity, isolated AP and source of every session. Stop the foreground relay with Ctrl-C to simulate an outage. Restart the last socat command to restore it. When finished use `kill "$peer_pid"` and retain the frame log for review.

### Controller host

Set shell variables `LAN_IF`, `WIFI_IF`, `LAN_IP`, `WIFI_IP`, `SIM_IP`, `PORT` to the actual interfaces/addresses and UI port. Set `HTTP_HOST=$LAN_IP`, `HTTP_PORT=$PORT`, `K7_BIND_IP=$WIFI_IP`, `K7_HOST=$SIM_IP`, and `K7_PORT=18266` in the deployment env file using literal values. Complete the standalone steps in the [operator guide](../../docker-controller/README.md). Capture the following before launch and after each network change.

```sh
date -u
cat /etc/os-release
uname -srmo
git rev-parse HEAD
docker version
docker compose version
ip -br address
ip route show table main
ip -6 route show default
ip rule show
ip route get "$SIM_IP" from "$WIFI_IP"
iw dev "$WIFI_IF" link
ethtool -i "$WIFI_IF"
lsusb
resolvectl status
sudo nft list ruleset
ss -lnt
```

If systemd-resolved or nftables is absent, capture the active resolver and firewall configuration from the host's manager. Record names and versions of the VM/hypervisor, passed-through adapter, chipset, driver, firmware, Docker security profile and image ID. Capture only lab traffic using the following bounded command in a second terminal while opening `/api/lamp/read` in a new tab at the authenticated controller origin. This GET forces a fresh read. The response reflects local state and preserves an existing saved schedule. Use a new directory to observe initial adoption. The capture records endpoints and packet counts.

```sh
sudo timeout 20 tcpdump -n -i "$WIFI_IF" -c 20 "host $SIM_IP and tcp port 18266"
```

| Check | Expected observation and recovery |
|---|---|
| Route and source | Default route remains on Ethernet. Destination lookup shows the Wi-Fi device. Packet capture and relay log agree on the Wi-Fi source and peer. Unexpected route/source stops the run before further requests. |
| Listener and firewall | `ss -lnt` shows exactly the configured UI socket. From an allowed LAN client use `curl --noproxy '*' --cacert "$CA" --max-time 3 -sS -o /dev/null -w '%{http_code}\n' "$ORIGIN/health/live"` and obtain 200. Repeat from an untrusted LAN client and simulator-side host routed to the same IP. Expect denied TCP access. Confirm denied attempts reach the host using firewall counters or a capture. A missing route or certificate error alone cannot prove denial. Try the Wi-Fi address and expect no TCP listener. Record origin, interface and response separately for each test. |
| Offline bootstrap | With relay stopped, start the controller. Check 200 live/ready, 401 unauthenticated status, authenticated status with disconnected/unknown, and UI access. Start the relay, request a complete read and inspect the detected Mini model and 24 hourly rows. |
| Loss and recovery | Stop the relay, then interrupt and reconnect only the dedicated Wi-Fi profile from the VM console. Observe attempts and timestamps, inspect readiness and current status. Restore relay and check source and complete read. Restart the container, network manager and VM separately. Check persisted config/current output after each. Disconnect Ethernet with console access and check the process/available lamp route locally, then restore Ethernet and verify the HTTPS address. Do not expect remote UI during Ethernet loss. |
| Overlap | In a disposable clone, arrange an overlapping LAN link route on an isolated test subnet. Inspect destination route before running the controller. Prefer non-overlapping addressing. For an unambiguous single peer, use a temporary specific route e.g. `sudo ip route add "$SIM_IP/32" dev "$WIFI_IF" src "$WIFI_IP"` when no existing /32 needs replacement. Verify packet capture and LAN default route. Remove only the test route with `sudo ip route del "$SIM_IP/32" dev "$WIFI_IF"`. Address collisions with an essential LAN host/gateway require renumbering or isolation before proceeding. |
| Clock and commands | Execute the clock checks in [troubleshooting](troubleshooting.md). Use a known low simulator schedule and matched model. Record all 24 rows and modifier settings before disconnecting. Inspect status and timestamped capture across loss/recovery. Require current desired output only, no stale Preview or routine ALL_SET (10 07), no fabricated ACK/actual. If clock remains blocked, record the missing evidence. |
| Repeatability | Repeat the complete outage/reconnect cycle at least twice and record elapsed times, errors, prior/current command and endpoint evidence for both. Compare effective routes and firewall to pre-test snapshots. Retain failed runs and restart reasons. |

For the longer recovery and clock runs, capture the complete simulator exchange in a protected file. For example, use `sudo timeout 300 tcpdump -n -i "$WIFI_IF" -s 0 -w "$CAPTURE" "host $SIM_IP and tcp port 18266"` with a fresh private path writable by the capture process. Restart the capture after interface recreation. Record the start/end times and verify zero packet drops before using absence of traffic as evidence.

Record observed results, candidate hash, image ID, date, operator and limitations in a new dated report alongside the [Task 08 record](reports/08-native-linux-and-operator-evidence.md). Treat the table above as expected observations until the native hosts supply them.
