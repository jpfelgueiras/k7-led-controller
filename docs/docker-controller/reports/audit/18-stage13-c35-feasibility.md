# Stage 13 — C-35 Exact-RC3 Kernel Validation Feasibility

**Disposition:** Technically feasible in an isolated disposable Linux guest using the retained RC3 image and a separate privileged helper. No such validation was run during Stage 13 planning. No host clock or kernel status was changed.

## Criterion and evidence gap

The Gate A criterion requires the exact packaged non-root RC3 controller to observe a valid kernel clock state, an actual kernel `STA_UNSYNC` transition, suppression of time-dependent output without inventing an off command, then recovery and reconciliation to the current desired state. The controller must keep its read-only clock access and must not gain `CAP_SYS_TIME` or another clock-changing capability.

Stage 11.1 evidence has a different executable. Stage 11.2 RC3 evidence read a valid kernel state and covers injected `STA_UNSYNC`, `STA_CLOCKERR` and query-error application cases, but did not induce a kernel-level transition on the exact RC3 image. The previous kernel masked `STA_CLOCKERR`; that and syscall query-error remain kernel coverage limitations, not requirements to add production capabilities.

## Feasibility basis

The retained Stage 11.1 evidence contains `clock-linux/kernel_transition_probe.go`. It calls Linux `syscall.Adjtimex` in two modes:

- Read mode uses a zero-mode query and reports status/state.
- The bounded test mode calls `ADJ_STATUS` to set or restore the `STA_UNSYNC` status bit. It does not set time, frequency or offset.

The prior Debian guest accepted the `STA_UNSYNC` flag, reported status `0x40` / state 5 during the transition and restored status `0x0` / state 0. `STA_CLOCKERR` was masked. Stage 11.2 confirms that RC3's packaged read-only provider still obtains the guest kernel status. The remaining gap is exact binary execution during that real kernel transition, not an identified source or image change.

Linux makes the kernel time-status flag visible to processes sharing that guest kernel. A separate guest-side helper with the required `CAP_SYS_TIME` can set only `ADJ_STATUS`, while the RC3 controller remains non-root, read-only and without that capability. The status flag is distinct from changing `CLOCK_REALTIME`; nevertheless, it is a clock-control operation and must only be run in the separately authorized disposable guest described below.

## Proposed isolated method (not executed)

1. Create a disposable snapshot/clone of a Debian 13 Linux guest with Docker and the approved RC3 archive available. Use a host-only or otherwise isolated virtual network; do not attach the physical lamp Wi-Fi adapter, USB passthrough or stocked-aquarium network. Keep the physical host's Ethernet/default route and clock untouched.
2. Verify archive SHA-256 `3a5983154121ffe50b6b757d08d5fc41a47b6993cdbb1ff83e9d23ad19378b63`; verify AMD64 or ARM64 manifest and config against the Stage 12 evidence. Load the retained image only; do not rebuild or retag it as a new candidate. Record `docker image inspect` identity and security settings.
3. Start the exact packaged controller with the production UID/GID, read-only root, no added capabilities, and an isolated mock K7 TCP endpoint. Use a deterministic valid-time schedule with a nonzero output row so suppression and recovery are observable. The mock records every received command and can acknowledge only the documented test command.
4. Read the guest kernel status immediately before the test and record it. Confirm the controller status is valid, the desired nonzero state is acknowledged by the mock, and the same kernel state is visible from inside the container.
5. From a separate helper process running with only the guest privileges needed to issue `ADJ_STATUS`, read and save the complete pre-test status, OR in `STA_UNSYNC`, verify the kernel retained it, and hold it for a short bounded interval (maximum 10 seconds). Do not set `STA_CLOCKERR`, time, offset, frequency or adjustment modes. The helper must have a guaranteed restore path on normal exit and handled signals; retain an external watchdog/cleanup instruction and the disposable VM snapshot as the final rollback.
6. While the flag is active, collect controller status/health and mock-server trace. The controller should mark time invalid, withhold new time-derived outputs and send no fabricated off/zero command. Liveness/local readiness remain independent of lamp/clock state.
7. Restore the exact saved status immediately and verify readback. The controller should mark time valid and reconcile the currently appropriate nonzero output once, without replaying missed intermediate outputs. Verify resulting data against the mock trace.
8. Re-read kernel status and guest wall-clock before/after. The test passes only if the flag is restored and no wall-clock value was set or stepped by the helper. If restoration/readback fails, stop and revert/discard the disposable guest snapshot; do not reuse it.

The prior helper source is preserved as historical evidence. Reuse requires a separate owner approval and source review. If a distinct helper is prepared, it must be test-only, stored outside the controller image, source-reviewed, checksummed and discarded/reverted after the test. No controller code, Dockerfile, Compose file, image or approved runtime artifact changes are part of this method.

## Environment and permissions

- Disposable Debian 13 guest, preferably an isolated clone/snapshot; virtualization operator approval and a clean revert path.
- Exact RC3 image/archive and independent simulator, with no route to a physical lamp.
- Guest helper privilege limited to its one `ADJ_STATUS` operation. The controller keeps its current non-root UID/GID, read-only root, dropped capabilities, seccomp and no-new-privileges settings.
- A separate operator records guest status and controls emergency guest shutdown/revert. This is not a host clock change, but remains an explicitly authorized kernel-status manipulation.
- No changes to the shared VM, Proxmox host, host clock, NTP service or physical networking. If an isolated clone cannot be provided without shared infrastructure changes, do not run the test.

## Objective result

**Pass:** exact image and runtime controls match; the kernel accepts and exposes the real `STA_UNSYNC` transition; RC3 detects it within its documented polling bound; no output command is sent while invalid; no off/zero command is fabricated; restoring the saved status makes RC3 valid and produces one bounded current-state reconcile to the nonzero mock output; there is no stale replay, duplicate/unbounded traffic, wall-clock change, or failure to restore the prior kernel status.

**Fail / stop:** archive or platform identity differs; the kernel masks the requested flag; container privileges differ from the approved configuration; status is not detected within the documented bound; any time-dependent command is sent while invalid; output is falsely called acknowledged; recovery fails or replays stale points; the prior status cannot be restored; wall-clock time is changed; or the simulator reports unexpected traffic. Capture evidence and revert the disposable guest. A failed/masked test does not close C-35.

## If the method cannot run

The technical assessment is feasible, but actual acceptance depends on a suitable disposable guest, permission to use a guest-only `ADJ_STATUS` helper, and a passing exact-image run. If the owner cannot provide those conditions or the exact RC3 test fails, preserve the current criterion and Gate A NO-GO. Prepare a risk-disposition proposal containing the remaining exact-candidate limitation, older-binary supporting evidence, kernel masking behavior, safety controls, exposure, compensating simulator/injected tests and consequences for Gates A–E. Only the owner may accept that risk or approve a criteria change; this document makes no such change.
