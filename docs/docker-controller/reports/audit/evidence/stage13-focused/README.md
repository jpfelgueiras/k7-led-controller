# Stage 13 focused validation evidence

This evidence tree records the authorized Stage 13 software preflight of disposable VM 114 only.

## What was performed

- Read-only VM, snapshot, network-isolation and exact RC3 archive identity checks.
- Two zero-mode kernel-status queries using the constrained test helper.
- Read-only Docker image/container inventory checks.
- Evidence retrieval, checksum verification and the owner-provided snapshot rollback.
- Read-only post-restore checks for VM access, helper absence, Docker inventory, route and archive hash.

Both kernel queries returned state 5/status 0x40 (TIME_ERROR/STA_UNSYNC) with guest NTP disabled and no default route. The baseline was therefore invalid for D1/D3. No status mutation, clock synchronization, RC3 image load, controller run, simulator setup, network change or lamp communication occurred. This is a precondition failure, not a C-35 or D3 validation result.

The VM was restored to snapshot baseline-isolated after the evidence was retrieved. The exact RC3 archive remains unloaded. D17 is required before any clock synchronization method or alternative disposition; D3 also remains blocked.

The detailed preflight evidence and its own checksum manifest are in d1-preflight/. The root SHA256SUMS covers this README, all preflight evidence, and the nested manifests; SHA256SUMS.sidecar pins the root manifest. These checksums establish evidence integrity only.
