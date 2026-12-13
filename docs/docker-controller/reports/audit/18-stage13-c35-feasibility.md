# Stage 13 — C-35 Exact-RC3 Kernel Validation Feasibility

**Disposition:** The approved method is technically feasible only after a genuinely valid kernel-clock starting state is established. The owner approved D1/D14 subject to all isolation and preflight checks. VM 114 was provisioned and passed identity, isolation, snapshot and archive checks; two read-only helper queries returned state 5/status 0x40 (`TIME_ERROR`/`STA_UNSYNC`) with guest NTP disabled. D1 stopped before injection. The baseline snapshot was restored. No image was loaded, no RC3 controller or simulator ran, and no clock fault or wall-clock operation occurred. D17 is required before any synchronization method or alternative disposition.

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

1. Use the already provisioned disposable Debian 13 VM 114 and its `baseline-isolated` snapshot. Its only NIC is attached to isolated `vmbr7`; it has no default route, Wi-Fi, PCI/USB passthrough or route to the physical lamp/home LAN. Keep the Proxmox host, its clock, its network and the existing controller VM untouched.
2. Verify archive SHA-256 `3a5983154121ffe50b6b757d08d5fc41a47b6993cdbb1ff83e9d23ad19378b63`; verify AMD64 or ARM64 manifest and config against the Stage 12 evidence. Load the retained image only; do not rebuild or retag it as a new candidate. Record `docker image inspect` identity and security settings.
3. Start the exact packaged controller with the production UID/GID, read-only root, no added capabilities, and an isolated mock K7 TCP endpoint. Use a deterministic valid-time schedule with a nonzero output row so suppression and recovery are observable. The mock records received commands and deliberately does not acknowledge brightness writes; write receipt must never be treated as lamp acknowledgement.
4. Read guest kernel status immediately before any injection and record it. Proceed only if zero-mode `adjtimex` reports a valid synchronized state (status does not contain `STA_UNSYNC` or `STA_CLOCKERR` and the controller observes valid time). Confirm the nonzero desired output and simulator read-state. The VM's actual preflight failed this requirement twice: it reported state 5/status 0x40. Therefore none of the later steps was executed. Do not claim a simulated write is acknowledged.
5. From a separate helper process running with only the guest privileges needed to issue `ADJ_STATUS`, read and save the complete pre-test status, OR in `STA_UNSYNC`, verify the kernel retained it, and hold it for a short bounded interval (maximum 10 seconds). Do not set `STA_CLOCKERR`, time, offset, frequency or adjustment modes. The helper must have a guaranteed restore path on normal exit and handled signals; retain an external watchdog/cleanup instruction and the disposable VM snapshot as the final rollback.
6. While the flag is active, collect controller status/health and mock-server trace. The controller should mark time invalid, withhold new time-derived outputs and send no fabricated off/zero command. Liveness/local readiness remain independent of lamp/clock state.
7. Restore the exact saved status immediately and verify readback. The controller should mark time valid and reconcile the currently appropriate nonzero output once, without replaying missed intermediate outputs. Verify resulting data against the mock trace.
8. Re-read kernel status and guest wall-clock before/after. The test passes only if the flag is restored and no wall-clock value was set or stepped by the helper. If restoration/readback fails, stop and revert/discard the disposable guest snapshot; do not reuse it.

The prior helper source is preserved as historical evidence and is not reused unchanged: it exposes `STA_CLOCKERR` and arbitrary restoration, permits 30-second holds, and can exit successfully after restoration failure. The constrained helper at `stage13-support/c35-clock-status-helper.go` was source-reviewed and cross-compiled for Linux AMD64 with Go 1.27.5 and CGO disabled. Its read-only query was transferred to VM 114, verified against the prepared SHA-256, and run twice. It reported the invalid baseline described above. The helper is deliberately outside the controller image. The approved bounded fault injection was not run. No controller code, Dockerfile, Compose file, image or approved runtime artifact changed.

## Environment and permissions

- Disposable Debian 13 VM 114, isolated `vmbr7`, the stopped-state-created `baseline-isolated` snapshot, and the documented shutdown/rollback/start sequence; all were checked and the baseline was restored after the failed preflight.
- Exact RC3 image/archive and independent simulator, with no route to a physical lamp.
- Guest helper privilege limited to its one `ADJ_STATUS` operation. The controller keeps its current non-root UID/GID, read-only root, dropped capabilities, seccomp and no-new-privileges settings.
- The operator records guest status and controls emergency guest shutdown/revert. This is not a host clock change, but remains an explicitly authorized kernel-status manipulation.
- No changes to the shared VM, Proxmox host, host clock, NTP service or physical networking. If an isolated clone cannot be provided without shared infrastructure changes, do not run the test.

## Objective result

**Pass:** after a valid clock baseline is separately established, exact image and runtime controls match; the kernel accepts and exposes the real `STA_UNSYNC` transition; RC3 detects it within its documented polling bound; no output command is sent while invalid; no off/zero command is fabricated; restoring the saved status makes RC3 valid and produces a bounded current-state reconcile to the nonzero mock state; there is no stale replay, duplicate/unbounded traffic, wall-clock change, false ACK claim, or failure to restore the prior kernel status.

**Fail / stop:** the baseline is already invalid (as observed in VM 114); archive or platform identity differs; the kernel masks the requested flag; container privileges differ from the approved configuration; status is not detected within the documented bound; any time-dependent command is sent while invalid; output is falsely called acknowledged; recovery fails or replays stale points; the prior status cannot be restored; wall-clock time is changed; or the simulator reports unexpected traffic. Capture evidence and revert the disposable guest. An invalid starting state or failed/masked test does not close C-35.

## If the method cannot run

The guest and helper were available, but the VM began in `STA_UNSYNC`. No valid synchronization source exists within the current D1 limits. The prepared D17 register asks the owner to keep the prohibition/defer, specifically authorize a guest-114-only trusted synchronization path, provide a different isolated guest with a valid synchronized kernel clock, or request a risk-disposition proposal. Those choices require an explicit owner decision. Do not set or clear status bits directly, change host/VM 111 time, or perform further clock operations or fault injection until then. Gate A remains NO-GO and the criterion remains unchanged.
