# D1 preflight observations

These are read-only observations from disposable VM 114, hostname `k7-controller-validation`, on 2026-12-13. No clock status was changed.

- Guest: Debian 13, kernel `6.12.121+deb13-amd64`, x86_64; isolated interface `vmbr7`, guest `10.247.114.2/24`.
- Guest has no IPv4 or IPv6 default route; route to lamp address `192.168.4.1` is unreachable. IPv4 forwarding is disabled. Proxmox bridge has no host IP or physical port; VM has no physical Wi-Fi or PCI/USB passthrough. Autostart is disabled.
- Proxmox host UTC reading: `2026-12-13T17:44:03Z`; host reported NTP synchronized. A later guest UTC reading was `2026-12-13T17:46:01Z` versus the reference clock `2026-12-13 17:45:59 UTC` (about 2 seconds difference). Guest displays UTC, but `NTP=no` and `NTPSynchronized=no`. The time agreement does not establish a valid kernel synchronization state.
- The helper's zero-mode `adjtimex` read returned kernel state 5 (`TIME_ERROR`) and status `0x40` (`STA_UNSYNC`) twice. This is an invalid starting state for the approved valid-to-invalid C-35 transition.
- Helper transfer hash matched `7a76aa4e041e3a79cda12e88e073ad8b8728488cf5f2c694a95286c974973d5b`; mode/owner were `root:root 0555`. It was first placed in `/run`, whose mount is `noexec`; execution was denied. Read-only mount inspection showed `/opt` on the guest's executable ext4 root filesystem. The same hash was moved to `/opt/k7-stage13/c35-clock-helper` and the read-only query then succeeded. No capability was granted during either query.
- Exact retained OCI archive hash matches the Stage 12 identity. Docker image and container listings were empty; the image was not loaded or executed.
- The only guest filesystem changes were the test helper in `/opt/k7-stage13` and its temporary compressed transfer files in `/run`. No Docker, network, clock, service, or snapshot setting was changed.

The initial VM read-only verification confirmed snapshot `baseline-isolated` was current. After preserving and checksumming this evidence, the authorized shutdown/rollback/start sequence restored `baseline-isolated`. Post-restore read-only checks confirmed the guest is running, the helper path is absent, no image is loaded, the default IPv4 route is absent, the archive SHA-256 is unchanged, and the QEMU Guest Agent responds. See `rollback-and-postrestore.txt`.
