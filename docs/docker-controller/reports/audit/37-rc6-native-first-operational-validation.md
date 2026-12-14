# RC6 Native-First Operational Validation

**Date:** 2026-12-14
**Runtime:** `07769f2949dac4f04552c5cac5dd2e9349fed45b`
**Status:** Permanent RC6 deployment is running. Initial native-first checks passed. Unattended readiness is not declared.

## Deployment

VM 111 now runs RC6 from `/etc/k7-controller/compose.yml`, pinned to image config `sha256:93ce7c6d9cae41f586994a947e2c9d40cd8022d9bfe25e869bbec5c2a3679f61`. Compose validation passed. The service uses host networking, UID/GID 10001, a read-only root filesystem, dropped capabilities, persistent `/data`, and `restart: unless-stopped`. Docker and NetworkManager are enabled.

The RC6 data copy under `/var/lib/k7-controller/data` is byte-identical to the prior RC6 validation data (three files, mode 0600, UID/GID 10001). The original RC6 data, RC5 image, and separate RC5 data remain intact. The temporary RC6 container is stopped. No relay process was listening; the permanent controller connects directly to the lamp.

The persistent Wi-Fi profile was created with the Gate A `nmcli passwd-file` mechanism. The existing NetworkManager credential file was unchanged. The profile uses the previously validated WPA2 AP BSSID, disables IPv6 and DHCP routes/DNS, and cannot install a Wi-Fi default route. The lamp subnet routes through Wi-Fi while the Ethernet default route remains in place.

Source review of the deployed RC6 confirms native policy blocks ordinary lighting dispatch and schedule pushes; Preview and controller-managed manual/timed effects are rejected. The separate explicit physical schedule-publication operation remains available behind schedule-digest and confirmation checks; it was not invoked.

## Verification

- An authenticated physical schedule read reported Auto mode, K7 Pro, all 24 rows, and an exact match to the persisted schedule and previous supervised readback.
- After an unexpected controller process exit, Docker restarted the container automatically. It returned healthy, reconnected to the lamp, and retained its persistent data. The 1.25-second restart capture contained one 5-byte `READ_STATE` command, zero time, mode, manual, preview, or schedule-write commands, and zero unknown command frames; tcpdump reported no dropped packets. Capture: `/var/lib/k7-controller/evidence/rc6-unexpected-exit.pcap`.
- A separate steady-state capture spanned 61.188 seconds. It contained two outbound 5-byte `READ_STATE` frames and no time, mode, manual, preview, schedule-write, or unknown command frames; tcpdump reported zero dropped packets. Capture: `/var/lib/k7-controller/evidence/rc6-routine-60s.pcap`.
- Authenticated `/api/controller/status` after restart reported policy `native`, intended and observed physical modes `auto`, and lamp connection `connected`. Liveness and readiness returned 200. The application reports acknowledgements as unverified, output as unknown, and no last output attempt; these states are preserved rather than overstated.
- Persistent files remained byte-identical to the RC6 source copy. The RC5 rollback image and data were not modified.

No lighting, schedule, mode, or clock write was intentionally issued. Together the captures support the no-write claim for the observed startup/recovery and 61-second routine-monitoring window. They do not prove lamp firmware ACK semantics or extended unattended behavior. A guest reboot and long-duration soak were not tested.

Evidence SHA256: restart capture `c7da16c761c37d78b4bd95dc552a78d106bccd85b0d2dd45acaf206439633028`; routine capture `27a3dd145910fab6682fd31dbf98260a589f8f0ca9339643bf7cb876e61f6633`; Compose file `8996d75b913e5161831e3eed06477225b28e6d19be8da9c67c7ab7cf38a6465d`.

## Remaining Limits

C-35 remains partial: native-first validation is accepted with this limitation, while genuine kernel `STA_CLOCKERR` and time-query-failure behavior remain unverified for future controller-managed operation. Protocol acknowledgements remain unverified.

The active self-signed HTTPS certificate expires at **2026-12-14 22:47:45 UTC**. The container health check validates TLS, so the certificate must be replaced with a locally trusted certificate containing the configured LAN IP SAN before continued unattended operation. A CSR and its private key are prepared on VM 111; the active certificate has not been changed. Until renewal and a longer observation period, unattended operational readiness is not established.
