# Stage 13 — Nonzero simulator recovery preparation

**Status:** D1/D14 passed the exact-RC3 `STA_UNSYNC` suppression/recovery case; see report 32. D3/D14's full 60-second nonzero simulator outage/recovery remains approved but unrun. VM 114 was rolled back to and verified at `baseline-isolated` before setup. Use the approved D3 maxerror-only keeper for up to 120 seconds; do not shorten the outage or alter the acceptance criteria. The current simulator logs writes but deliberately sends no ACK.

## Prepared artifacts

- `stage13-support/nonzero-k7-simulator.py`: small TCP fixture implementing the reviewed command lengths and K7 Pro read-state response. It logs every received command and marks only `0x1007` as persistent. It returns a complete deterministic 24-row state for `0x1008`; it sends no write ACK. A write receipt in this fixture is not a lamp acknowledgement.
- `stage13-support/make-simulator-snapshot.py`: emits a complete schema-1 snapshot for a disposable data directory. It selects model `k7pro` (RC3's `domain.ModelPro` value), `Europe/Lisbon`, a valid 24-row schedule and neutral master brightness. The original hour-21 fixture was validated with unchanged RC3 `domain.Snapshot.Validate()`. For the earlier D3 run, the fixture alone is adjusted to constant base channels `[20,0,0,0,0,0]`, with Siesta enabled at `20:25` for 30 minutes at 50% reduction, producing a nonzero scheduled transition from 20 to 10. RC3 evaluates Siesta transitions at local minute boundaries. This changes only the simulator fixture, not controller code or the D3 current-state recovery criterion. Values are controller command values, not optical measurements or safety ceilings.
- `stage13-support/read-controller-status.py`: authenticated read-only HTTPS client. It uses a supplied private password file and pinned local certificate, prints selected state only, and never prints credentials, cookies or CSRF tokens.

The mock wire map follows RC3 `internal/transport/protocol.go` and the source-derived upstream command IDs: sync time `0x1003`, mode `0x1004`, hand luminance `0x1005`, preview `0x1006`, persistent all-set `0x1007`, read-all `0x1008`. The fixture supports exact framing and full schedule parsing, but is not physical firmware and does not model proprietary ACK semantics.

## Disposable-guest topology, to be verified before use

Use a new guest-local network namespace only. The prepared `stage13-support/d3-netns.sh` uses simulator namespace `k7-sim`, simulator address `198.18.47.2/30`, host veth `k7-ctl0` at `198.18.47.1/30`, lamp port `8266`, `K7_HOST=198.18.47.2`, and `K7_BIND_IP=198.18.47.1`. The namespace has no default route. A narrow guest nftables output guard drops TCP port 8266 if the output interface is not `k7-ctl0` or the destination is not `198.18.47.2`; both drop rules have counters. IP forwarding stays disabled. Keep the existing management default route on the guest's management interface. Do not attach the physical Wi-Fi adapter, bridge the namespace to any physical LAN, route/NAT the AP, or use SSID `K7_Pro54538`.

These are guest-local values, not commands to run on Proxmox or on `192.168.1.82`. `d3-netns.sh up` has been run only inside verified VM 114; its route/source selection and no-default-route/no-forwarding conditions were checked. The `down` cleanup remains pending after D3 evidence is captured. Verify before/after state and clean up only inside the disposable VM.

## Bounded run sequence

1. The clean snapshot has been restored and VM 114 passed isolation checks. Verify the exact archive SHA-256 and AMD64 manifest/config digest from the retained evidence. Verify running container config digest, `linux/amd64`, image config, UID/GID 10001, read-only root, no capabilities, no devices, no privileged mode and host networking only inside the disposable guest.
2. Use the preinitialized mode-0750, UID/GID-10001 data directory with file mode 0600. The valid snapshot fixture was created and accepted by unchanged RC3 domain validation; preserve a copy of the input snapshot outside `/data`.
3. Start the mock bound only to `198.18.47.2`. Start the exact RC3 controller with `TZ=Europe/Lisbon`, `K7_HOST=198.18.47.2`, `K7_BIND_IP=198.18.47.1`, correct port/timeouts, specific unicast management `HTTP_HOST`, HTTPS and authentication. Do not enable bridge, forwarding, NAT, permissive HTTP or any new capability.
4. Establish the approved synthetic valid baseline, then start the maxerror-only keeper. Confirm simulator state reads as K7 Pro, clock valid, model matched, schedule known, initial desired output A=`[20,0,0,0,0,0]` and an initial nonzero write attempt. It remains `unknown`/unacknowledged by design.
5. At `20:24:30 Europe/Lisbon`, disable only the simulator namespace veth peer. Keep the outage across the Siesta schedule transition at `20:25`. Confirm no physical route is used and liveness/readiness remain local. Record API state and failed communication timing.
6. Restore only that veth peer at `20:25:30 Europe/Lisbon`. Capture the first successful simulator state read and all subsequent write attempts for 15 seconds. The first output must be current B=`[10,0,0,0,0,0]`; no stale A after recovery, no zero/off output, no `0x1007` schedule persistence write, no false ACK and no retry storm.
7. Verify attempts are bounded by source behavior (minimum five seconds between reassertions and at most three in a minute), capture selected API state, route/firewall and process logs, then stop local test processes and revert the clean D3 snapshot after evidence preservation.

**Objective pass:** only the disposable veth fails/reconnects for a full 60 seconds; the controller remains alive; the Siesta transition occurs during the outage; the first recovered output attempt is current nonzero tuple B; no missed schedule values are replayed; no all-set persistent command is issued; no fabricated off/zero command, unbounded attempts or false acknowledgement is observed; route/firewall state is restored or the guest snapshot is reverted.

**Stop/fail:** unexpected egress, access to the physical AP/lamp, any output other than A/B, a zero/off command, stale A after successful recovery, persistent schedule write, duplicate burst outside the documented bound, false ACK/known-output claim, or failure of cleanup. Preserve evidence and use the D2 read-only diagnosis rule; do not rerun without owner approval.

## Limitations

This verifies the exact controller binary against a deterministic protocol fixture, not a physical K7, physical Wi-Fi behavior, real lamp output, persistent lamp schedule behavior, or ACK meaning. Nonzero controller channel values are not a measured irradiance. D3 is not Gate A exit evidence by itself and cannot advance any gate.
