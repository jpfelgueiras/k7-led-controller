# Linux host networking and simulator acceptance

Run the candidate on Debian or Ubuntu with native Docker Engine. A Debian/Ubuntu VM with Ethernet and a passed-through dedicated USB Wi-Fi adapter can exercise these interfaces. Docker Desktop uses a different network namespace and cannot establish the host's route, source, firewall or Wi-Fi recovery behavior. C-23 remains open. [Evidence record](reports/08-native-linux-and-operator-evidence.md)

## Host setup

Reserve the Ethernet address for `HTTP_HOST`. Configure Wi-Fi on the host using its normal network manager, exactly one isolated **simulator** AP, a static address or DHCP reservation, automatic reassociation and no default gateway or DNS on that link. Configure both IP families. With NetworkManager use `ipv4.never-default yes`, `ipv4.ignore-auto-dns yes`, and corresponding `ipv6` properties on the dedicated profile. Confirm the effective routes and resolvers after association. A source-IP bind selects the local address of a socket. The routing table still determines its egress interface.

Under Linux host networking the controller shares the host's listening sockets and routes. There are no Compose port mappings. Reserve TCP `HTTP_PORT` for exactly the selected address. On the host input chain allow local loopback for health checks, retain established connections and permit the specific UI destination and port only on the management interface from approved administrative peers. Deny other sources and lamp-side ingress to this port, including traffic to the Ethernet IP arriving via Wi-Fi. Apply equivalent IPv6 policy when enabled. For a local proxy use a loopback backend. For a remote proxy permit only its private source at the backend plus the local probe. Apply restrictions in the active host firewall, before broader accept rules. Restrict simulator traffic to the dedicated source/device/peer/port. Inspect the active rules and test from both sides. Leave unrelated SSH and host rules intact. Keep this service off the WAN and disable router port forwarding to it. Do not bridge the links or enable NAT/forwarding for this service.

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
