# Stage 13 D1 preflight evidence

**Result:** Precondition not met; no fault injection or RC3 execution. This evidence records only the read-only baseline query, artifact identity and environment checks.

## What was observed

The exact retained archive hash matched the approved Stage 12 digest. It remained unloaded. The helper's zero-mode `adjtimex` read returned `TIME_ERROR` (state 5) and `STA_UNSYNC` (status `0x40`) twice. Guest `timedatectl` reported `NTP=no` and `NTPSynchronized=no`. Although guest and trusted UTC readings were close, displayed time does not satisfy the required valid kernel state.

No `STA_UNSYNC` fault was injected. No wall-clock, frequency, offset, kernel status, controller capability, image, Docker, route, bridge, host, or VM 111 state was changed. The D1 test and D3 schedule-recovery test did not run.

## Evidence files

- `kernel-status.jsonl`: raw helper JSON lines returned through QEMU Guest Agent.
- `environment-observations.md`: read-only isolation, clock and helper-placement findings.
- `archive-identity.txt`: exact OCI archive SHA-256 from the guest.
- `docker-image-list.txt` and `docker-container-list.txt`: empty listings before validation.

The host and guest access path was read-only Proxmox SSH plus QEMU Guest Agent. The helper was transferred to the disposable guest and verified before the first read; it was not run with a capability. After checksum verification, the approved snapshot rollback restored the clean baseline; the helper is absent and RC3 remains unloaded. See rollback-and-postrestore.txt. These are preparation/preflight observations, not a C-35 pass or D3 validation result.
