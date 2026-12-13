# Gate A0 runner

A0 performs one read of the default K7 endpoint. The runner reuses the historical Stage 13 request and state validation. It also recognizes the observed 17-byte wire name field, accepting only up to 11 name bytes followed by zero padding. Backups preserve the exact received stream. See the [transport protocol notes](../../docs/docker-controller/implementation/01-transport.md#physical-k7-pro-iv-read_all-observation). The physical entry point has no address override, arbitrary command, RC3 startup, clock-set path, or output-changing mode.

## Safe entry points

```sh
tools/gate-a/k7-gate-a plan
python3 -B tools/gate-a/test_a0.py
tools/gate-a/k7-gate-a simulate --root "$PRIVATE_SIM_ROOT" --port "$LOCAL_FIXTURE_PORT"
```

The simulator command requires a private evidence directory and connects only to IPv4 loopback. Use a known fixture listener. The included test creates its own listeners and private evidence. To verify the kernel guard and watchdog on a Linux test host using synthetic links:

```sh
sudo unshare --net -- python3 -B tools/gate-a/test_linux_isolation.py "$ABSENT_PRIVATE_EVIDENCE_ROOT"
sudo unshare --net -- python3 -B tools/gate-a/test_linux_isolation.py "$DHCP_ABSENT_PRIVATE_EVIDENCE_ROOT" dhcp
sudo python3 -B tools/gate-a/test_watchdog.py "$ANOTHER_ABSENT_PRIVATE_EVIDENCE_ROOT"
```

The first test refuses to run outside a fresh namespace. The second runs the worker and stop hook in systemd private network namespaces and stubs NetworkManager/iw, with real nftables and link changes confined to the synthetic namespaces. Both require Linux root and kernel/tool support. Do not use VM 114 without separate authorization.

## Physical approval and invocation

The previous D15-A0 authorization is consumed. After separate approval, use the reviewed root-owned deployment containing `k7-gate-a` and the historical `read-only-k7-probe.py` next to it. The physical evidence root is `/var/lib/k7-gate-a` (root:root 0700). The approved sheet is a root-owned 0600 JSON file beneath root-controlled, non-writable parent directories. The one-use approval reference is recorded in that evidence root before a run is created. Preserve the approval records during upgrades.

| Private sheet keys | Required values |
|---|---|
| `approved`, `approval_ref`, `expires_utc` | `D15-A0` after the actual owner decision, its unique recorded reference, and an offset-qualified expiry at most 30 minutes from execution. |
| `machine_id`, `boot_id`, `wifi`, `ifindex`, `management` | Reviewed VM 111 guest and boot identifiers, dedicated RTL8821CE interface and index, and Ethernet management interface. |
| `ssid`, `bssid`, `source`, `host`, `port` | Owner-corroborated SSID and lowercase associated BSSID, `"dhcp"` or a verified static source in `192.168.4.0/24`, fixed host `192.168.4.1` and integer port `8266`. |
| `security`, `password_file` | `open` with JSON `null`, or `wpa-psk` with an absolute path to a root-owned 0600 NetworkManager password file. Its entry is `802-11-wireless-security.psk:<secret>`. No secret belongs in the JSON file. Other authentication requires reviewing the setup before a run. |
| `operator`, `baseline`, `recovery`, `startup_review` | Owner presence and current OEM/visible baseline, accessible cutoff and recovery, reviewed guest firewall/startup inventory and any required preventive steps. Keep device identifiers and configuration private. |
| `source_revision`, `runner_sha256`, `probe_sha256` | Exact reviewed Git source and both deployed file digests. |

For DHCP, the guard permits only DHCP on the dedicated interface while the address is acquired. The temporary profile ignores DHCP routes and DNS and requests a lease for up to 65 seconds within the existing worker deadline. The runner requires one dynamic IPv4 address on the approved interface, with matching address and mask options from the lamp DHCP server. It validates the direct lamp route, checks that Ethernet routes and DNS match baseline, and inserts source-specific TCP rules with the permit still closed. It rechecks the lease immediately before the one-shot query. A lease is used only for the current association. If activation runs out of time, cleanup ends the run without retry.

Use the reviewed deployment path on VM 111. Record an explicit positive baseline before start, then record the owner's lighting observation after verified cleanup. The owner remains present and can abort throughout. After activation and network verification, the runner uses the existing authorization to send at most one read. It disconnects immediately after the attempt or a failed prerequisite.

```sh
a0() { sudo -n /usr/bin/python3 -I -B "$REVIEWED_RUNNER" physical-read --root /var/lib/k7-gate-a "$@"; }
run=$(a0 prepare --sheet /var/lib/k7-gate-a/approved.json)
a0 observe "$run" baseline PASS "$baseline"
a0 start "$run"
a0 status "$run"
a0 observe "$run" restored "$result" "$observation"
a0 status "$run"
```

DHCP uses a 65-second NetworkManager lease timeout. The runner submits activation once and polls the exact profile and device for up to 90 seconds; the static limit is 25 seconds. The worker has 240 seconds overall and requires at least nine seconds before opening the seven-second TCP permit. The socket attempt retains its 500 ms connect, 500 ms write and five-second response budgets within six seconds. There are no application retries.

Run `a0 abort "$run"` on a stop condition. The VM-local service has a 250-second runtime limit and a 20-second stop timeout. Even allowing separate 20-second intervals for stopping and executing the stop hook, the budget is 290 seconds against the 300-second supervised cap. Cleanup gets its own 15-second attempt and cuts Wi-Fi first. If automatic cleanup fails, run `a0 recover "$run"` after the unit unloads. The recovery command only tears down the run's network changes. If disconnection, temporary profile removal, or management routing and DNS cannot be verified, keep the guard and investigate. A stalled kernel or hardware can prevent software cleanup. Use the independent cutoff if lighting becomes unsafe.

For evidence review, read the pcap through inherited stdin (`sudo sh -c 'tcpdump -nn -S -tt -xx -r - < "$1"' sh "$PCAP"`). Verify the connection count and reassemble outbound TCP payload by sequence, including any retransmissions. Confirm the only application data equals the documented literal, correlate raw replies with the structured journal, check capture loss and guard counters, and examine each observation. The socket journal distinguishes attempted and completed sends. It cannot alone prove what was on the wire. The runner records a worker result and cleanup, while Codex assesses final A0 acceptance from the packet evidence and operator observations. Copy and hash raw evidence in a second private persistent location before publishing any sanitized summary.

See the [A0 protocol and acceptance criteria](../../docs/docker-controller/reports/audit/31-stage13-layered-physical-validation-proposal.md).
