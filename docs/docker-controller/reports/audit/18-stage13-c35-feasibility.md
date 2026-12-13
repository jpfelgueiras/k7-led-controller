# Stage 13 — C-35 Exact-RC3 Kernel Validation Feasibility

**Disposition:** D1/D14 passed the exact-RC3 `STA_UNSYNC` suppression/restoration/current-output criterion on recovered records. D3/D14 also passed the full 60-second nonzero simulator outage/recovery on exact RC3; the 20-to-10 Siesta transition occurred while disconnected and RC3 attempted current 10 after reconnect. The simulator does not ACK. D1 raw API/kernel captures lost in the power outage remain disclosed. VM 114 was restored to `baseline-isolated`. C-35 remains partial because kernel-level `STA_CLOCKERR` and query-error are unverified; Gate A remains NO-GO.

## Criterion and evidence gap

The Gate A criterion requires the exact packaged non-root RC3 controller to observe a valid kernel clock state, an actual kernel `STA_UNSYNC` transition, suppression of time-dependent output without inventing an off command, then recovery and reconciliation to the current desired state. The controller must keep its read-only clock access and must not gain `CAP_SYS_TIME` or another clock-changing capability.

Stage 11.1 evidence has a different executable. Stage 11.2 RC3 evidence read a valid kernel state and covers injected `STA_UNSYNC`, `STA_CLOCKERR` and query-error application cases, but did not induce a kernel-level transition on the exact RC3 image. The previous kernel masked `STA_CLOCKERR`; that and syscall query-error remain kernel coverage limitations, not requirements to add production capabilities.

## Feasibility basis

The retained Stage 11.1 evidence contains `clock-linux/kernel_transition_probe.go`. It calls Linux `syscall.Adjtimex` in two modes:

- Read mode uses a zero-mode query and reports status/state.
- The bounded test mode calls `ADJ_STATUS` to set or restore the `STA_UNSYNC` status bit. It does not set time, frequency or offset.

The prior Debian guest accepted the `STA_UNSYNC` flag, reported status `0x40` / state 5 during the transition and restored status `0x0` / state 0. `STA_CLOCKERR` was masked. Stage 11.2 confirms that RC3's packaged read-only provider still obtains the guest kernel status. The remaining gap is exact binary execution during that real kernel transition, not an identified source or image change.

Linux makes the kernel time-status flag visible to processes sharing that guest kernel. A separate guest-side helper with the required `CAP_SYS_TIME` can set only `ADJ_STATUS`, while the RC3 controller remains non-root, read-only and without that capability. The status flag is distinct from changing `CLOCK_REALTIME`; nevertheless, it is a clock-control operation and must only be run in the separately authorized disposable guest described below.

## Executed isolated method

1. Use the already provisioned disposable Debian 13 VM 114 and its `baseline-isolated` snapshot. Its only NIC is attached to isolated `vmbr7`; it has no default route, Wi-Fi, PCI/USB passthrough or route to the physical lamp/home LAN. Keep the Proxmox host, its clock, its network and the existing controller VM untouched.
2. Verify archive SHA-256 `3a5983154121ffe50b6b757d08d5fc41a47b6993cdbb1ff83e9d23ad19378b63`; verify AMD64 or ARM64 manifest and config against the Stage 12 evidence. Load the retained image only; do not rebuild or retag it as a new candidate. Record `docker image inspect` identity and security settings.
3. Start the exact packaged controller with the production UID/GID, read-only root, no added capabilities, and an isolated mock K7 TCP endpoint. Use a deterministic valid-time schedule with a nonzero output row so suppression and recovery are observable. The mock records received commands and deliberately does not acknowledge brightness writes; write receipt must never be treated as lamp acknowledgement.
4. The read-only query initially reported state 5/status 0x40, with maxerror and esterror at 16,000,000 microseconds. The approved D17 helper set only `ADJ_MAXERROR=0`, then cleared only `STA_UNSYNC`. It reached state 0/status 0; wall-clock delta was zero and other fields were preserved.
5. The separate constrained helper set only `ADJ_STATUS|STA_UNSYNC` for eight seconds. It checked the kernel every 100 ms and logged status samples about once per second; all logged samples reported state 5/status 0x40. It restored the saved status to state 0/status 0 with matching eight-second wall and monotonic elapsed deltas.
6. During the invalid interval, RC3 performed only a state read; the simulator recorded no output-changing, persistent schedule, mode, preview or time-sync command. After restoration, RC3 attempted current nonzero output `[9,0,0,0,0,0]` within one application tick. Later scheduled attempts were current outputs, not stale replay. The simulator intentionally does not acknowledge writes.
7. The contemporaneous authenticated API observation was reported as clock-valid, model-matched and output-unknown/unacknowledged, but its raw JSON was lost during the power outage and is not included as checksummed evidence. The later kernel sample was also lost. These limitations are explicit in report 32 and the evidence README.
8. The controller stayed at its production non-root UID/GID with no clock capability. The helper ran separately under the approved bounded privilege boundary. No wall-clock, frequency, offset or `STA_CLOCKERR` operation occurred. The exact image was not modified or rebuilt.

The historical helper remains unsuitable for reuse unchanged: it exposes `STA_CLOCKERR` and arbitrary restoration, permits 30-second holds, and can exit successfully after restoration failure. The constrained helper at `stage13-support/c35-clock-status-helper.go` was source-reviewed, cross-compiled for Linux AMD64 with Go 1.27.5 and CGO disabled, hash-verified on VM 114 and run within the approved systemd boundary. Sanitized recovered records are in `evidence/stage13-focused/d1-execution/`; the originals are preserved outside the repository with restrictive permissions. No controller code, Dockerfile, Compose file, image or approved runtime artifact changed.

## Environment and permissions

- Disposable Debian 13 VM 114, isolated `vmbr7`, the stopped-state-created `baseline-isolated` snapshot, and the documented shutdown/rollback/start sequence were used. A power outage interrupted documentation/evidence transfer after D1; VM 114 must be rolled back to the baseline before D3.
- Exact RC3 image/archive and independent simulator, with no route to a physical lamp.
- Guest helper privilege limited to its one `ADJ_STATUS` operation. The controller keeps its current non-root UID/GID, read-only root, dropped capabilities, seccomp and no-new-privileges settings.
- The operator records guest status and controls emergency guest shutdown/revert. This is not a host clock change, but remains an explicitly authorized kernel-status manipulation.
- No changes to the shared VM, Proxmox host, host clock, NTP service or physical networking. If an isolated clone cannot be provided without shared infrastructure changes, do not run the test.

## Objective result

**D1 result: pass for the executed `STA_UNSYNC` criterion.** The exact image and runtime controls matched; the kernel exposed the transition; RC3 detected it within the observed polling interval; no output command or fabricated off/zero command was sent while invalid; restoring status produced a bounded current-state attempt for the nonzero mock state; no stale replay, unbounded traffic, wall-clock change, false ACK claim or restore failure was recorded. Kernel `STA_CLOCKERR` and query-error cases remain unverified and C-35 is still partial.

**Fail / stop:** the baseline is already invalid (as observed in VM 114); archive or platform identity differs; the kernel masks the requested flag; container privileges differ from the approved configuration; status is not detected within the documented bound; any time-dependent command is sent while invalid; output is falsely called acknowledged; recovery fails or replays stale points; the prior status cannot be restored; wall-clock time is changed; or the simulator reports unexpected traffic. Capture evidence and revert the disposable guest. An invalid starting state or failed/masked test does not close C-35.

## Remaining limits

D1's result does not establish genuine NTP synchronization, physical lamp behavior, write acknowledgement, kernel-level `STA_CLOCKERR`, or kernel query-error handling. D3 uses a separate approved helper that writes only `ADJ_MAXERROR=0` every ten seconds for no more than 120 seconds; it does not clear status or adjust any other clock field. Preserve D1's evidence gap, use a separate clean snapshot, and keep the unchanged 60-second D3 outage criterion.
