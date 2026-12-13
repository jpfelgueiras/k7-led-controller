# Stage 13 focused execution plan

**State:** D1/D14 C-35 and D3/D14 nonzero simulator recovery are complete on the unchanged exact RC3 image. D1 passed on recovered sanitized records; its raw authenticated API JSON and later kernel sample were lost during a power outage, as disclosed in report 32. D3 passed the full 60-second isolated veth outage across a nonzero Siesta transition, with current value 10 attempted after reconnect; see report 33. The outage began about nine seconds before the boundary rather than the nominal 30 seconds. VM 114 has been restored to `baseline-isolated` and reverified. No physical validation or gate decision was authorized.

## Immutable candidate and scope

- Runtime source: `e801e7317f529deeb7a394838575a44f3ba3fa4f`.
- Stage 12 documentation/evidence baseline: `0b94e3cbc3930697e7851f8a727b033dca3b6e09`.
- RC3 archive SHA-256: `3a5983154121ffe50b6b757d08d5fc41a47b6993cdbb1ff83e9d23ad19378b63`.
- AMD64 manifest/config: `2f484f4147c046c5a4fde697aaab2aa5a900d963b31944e260a31cb4383414b9` / `f507ddf085bcf6035231ab19ee58c2e566f9c965cd217a3e7f2eef9b1cbf46bf`.
- The controller image is loaded from the retained archive only. No rebuild, image mutation, new tag, publication or runtime source change is allowed.

The current work is test-harness and protocol preparation. It does not change the acceptance criteria, accept risk, advance a gate, or authorize lamp access. The existing `k7-controller` VM at `192.168.1.82`, its physical Wi-Fi settings and the Proxmox host must remain untouched.

## D1/D14 — exact-RC3 C-35

1. Receive the owner/Proxmox operator's guest IP/user, Debian version/kernel, interface and routing inventory, Docker status, snapshot ID and rollback instructions.
2. Read-only verify the new guest is disposable, AMD64, on the required snapshot, has no Wi-Fi/USB passthrough, no route or interface to the physical AP `K7_Pro54538`, no lamp IP route, and no shared/production data volume. Verify the management route is independent from the simulator-only link. If any condition is unclear, stop before fault injection.
3. Verify the retained `.oci` archive SHA-256, load only that archive, and verify the running container image config digest equals the approved AMD64 config digest. Inspect the active container for UID/GID 10001, read-only root, all capabilities dropped, no `CAP_SYS_TIME`, no privileged mode and no added device.
4. Create only the approved disposable guest-local veth/netns simulator topology; preserve the management NIC/default route and block simulator destination fallback outside its veth. Do not bridge, forward, NAT, scan or join the physical lamp network.
5. Seed the disposable data directory with a complete valid K7 Pro schedule and a nonzero current output. Start the retained image and the protocol simulator. Verify liveness/readiness, known schedule/model, valid kernel clock and expected nonzero desired output. Wait for a successful initial state read and a bounded baseline output attempt; record that it is unacknowledged.
6. Establish the synthetic baseline using the separately reviewed D17 helper: one `ADJ_MAXERROR=0`, then one `STA_UNSYNC` clear, with the helper's exact preservation and readback checks. Then run the separately reviewed C-35 helper as a transient service with only `CAP_SYS_TIME`, `NoNewPrivileges=yes`, `PrivateNetwork=yes`, read-only system paths and the verified 12-second service bound. Its only fault mutation is `ADJ_STATUS` with `STA_UNSYNC`; the approved hold is eight seconds. D1 completed this sequence; do not repeat it unless needed for D3's separate snapshot.
7. Preserve helper JSONL, transient unit properties/journal, kernel read-only status samples, controller status/logs and simulator command log. Confirm actual kernel state/status acceptance and restoration. While invalid, the simulator must receive no output-changing commands or `SYNC_TIME`; read-only state probes may continue. After restore, expect one bounded current nonzero reconcile attempt, reported as unacknowledged.
8. Re-read status and system clock, verify no wall-clock step over the helper's one-second detection threshold, inspect the controller still has no clock capability, then preserve evidence and revert the disposable VM to its pre-test snapshot.

**C-35 pass:** the exact retained AMD64 RC3 image observes valid -> actual kernel `STA_UNSYNC` invalid -> valid; invalidity appears within two seconds; no lighting, schedule-write or time-sync command is received while invalid; no fabricated zero/off command appears; restore is verified to the exact baseline status; within two seconds of restoration the current nonzero desired value is attempted once (no stale replay or unbounded retry); output remains explicitly unknown/unacknowledged; the wall clock is not stepped; controller liveness remains available. A missing status transition, status restore mismatch, unexpected command, identity/configuration mismatch or timeout is a fail/stop. A fail preserves evidence, allows read-only diagnosis only, and leaves C-35 and Gate A open.

The timed helper cannot guarantee recovery after `SIGKILL`, guest crash or VM failure. The systemd runtime limit first sends a handled termination; if restoration cannot be proven, do not repeat or repair by another injection. Save evidence, then revert/discard the disposable snapshot.

## D3/D14 — nonzero simulator recovery

Use a **separate clean snapshot** from D1. With one guest, restore and verify the pre-D1 snapshot before setup. Use the same exact archive/platform verification and guest-local namespace/veth/nftables isolation. The simulator fixture serves a complete K7 Pro state and records commands, but deliberately sends no write acknowledgement.

For the full-duration run, establish the D3 synthetic valid baseline once and start the approved helper that writes only `ADJ_MAXERROR=0` every ten seconds for no more than 120 seconds. It must not change status bits, wall time, frequency or offset. Keep the existing 60-second outage duration unchanged. Stop the helper immediately after recovery evidence; restore the snapshot after capturing and checksumming all evidence.

The seeded schedule uses white-channel output `[5,0,0,0,0,0]` before the next `Europe/Lisbon` hourly boundary and `[10,0,0,0,0,0]` for the one-hour interval beginning at that boundary. The other five channel values stay zero. `master_brightness=100`, all modifiers are disabled, and output values are test protocol bytes, not optical claims. Do not attach this simulator to a lamp.

Run only when the next boundary is at least two minutes after startup. Establish the initial desired/attempted value, interrupt only the simulator namespace peer's veth across the schedule boundary, observe bounded failure and continued liveness, then restore the peer. Allow up to 15 seconds for link detection and current-state reconciliation. Confirm the first post-recovery output attempt is `[10,0,0,0,0,0]`, not the missed `[5,0,0,0,0,0]`; no zero/off command is fabricated; no `0x1007` persistent schedule write occurs; attempts remain within the implementation's three-per-minute/five-second limits; and output/ACK remains unknown. Health/readiness and API state must remain lamp-independent. Preserve raw controller, simulator and namespace/firewall logs, then revert the clean disposable snapshot.

**D3 pass:** link loss/recovery is isolated to the veth; the engine uses the current schedule point after the transition, produces no stale missed command or zero output, reconciles bounded nonzero values, never calls a simulator receipt an ACK, and leaves host management routing and the existing controller VM unchanged. If only stale or zero values are observed, preserve evidence and stop. No physical Wi-Fi or lamp interaction is part of D3.

## Deferred and separately pending items

D4 packaged DST, D5 QEMU latency, D6 volume reproduction, D7 browser timeout, D8 SLSA policy, D9 comprehensive feature parity and D10–D13 physical-bench preparation beyond documentation are deferred as instructed. Source review was limited to the safety controls used by the proposed bench. Full parity remains open. D15 physical Gate A authorization and D16 post-observation gate decision remain pending and require separate decisions.

## Stop conditions

Stop before execution if the supplied environment cannot satisfy the isolation, snapshot, identity, privilege or rollback requirements. During either run, stop on a new High/Critical finding, artifact mismatch, failure to restore kernel status, unexpected simulator traffic, host route change, unexpected controller state, or need for shared-infrastructure or physical-hardware work. Preserve evidence and follow D2; no additional fault injection or criterion change is implied.
