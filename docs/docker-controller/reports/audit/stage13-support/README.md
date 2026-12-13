# Stage 13 focused validation support

This directory contains test-only preparation artifacts outside the production controller tree. They do not modify the RC3 image or its source. A read-only guest preflight was performed on VM 114: the helper queried kernel status twice and returned TIME_ERROR/STA_UNSYNC. No fault injection, image load, controller run, simulator/network setup or lamp communication occurred. The guest snapshot was restored. The current tool sources and this README are covered by SHA256SUMS; its root digest is in SHA256SUMS.sidecar.

## C-35 helper

`c35-clock-status-helper.go` is a constrained Linux helper for the owner-approved disposable-guest exercise. It has only two operations:

- `read`: a zero-mode, read-only `adjtimex` status query.
- `hold-unsync 1s..10s`: requires effective `CAP_SYS_TIME` in the disposable guest; saves the baseline, sets only `ADJ_STATUS` with `STA_UNSYNC`, samples that the kernel retains the flag, then restores and verifies the exact prior status on normal exit or HUP/INT/TERM.

It has no option for `STA_CLOCKERR`, arbitrary status values, wall-clock setting, frequency adjustment, or offset adjustment. Restoration/readback/evidence-write error produces nonzero exit. The controller container must not receive `CAP_SYS_TIME`.

Prepared offline using Go `go1.27.5 darwin/arm64`, cross-compiling `linux/amd64` with CGO disabled. `file` identified `/tmp/k7-stage13-c35-clock-helper` as a statically linked ELF 64-bit x86-64 executable; `go version -m` confirmed `GOOS=linux`, `GOARCH=amd64`, `CGO_ENABLED=0`, and `-trimpath`. This compile did not execute the helper. Hashes:

- Helper source: `4cb5dd95db6fb1bf55eeddebe280fd50549d419c203b7af2cb9b6d9806f23291`
- Prepared binary in the local temporary directory: `7a76aa4e041e3a79cda12e88e073ad8b8728488cf5f2c694a95286c974973d5b`

The compiled helper is not committed here. Before transfer, verify the binary hash again. If it is unavailable, rebuild from the committed source and record the builder/toolchain and resulting hash. Do not copy it into the controller image.

Equivalent reproducible build command from this directory:

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -buildvcs=false -ldflags='-s -w' -o c35-clock-helper c35-clock-status-helper.go
sha256sum c35-clock-helper
```

Record the compiled helper's hash and copy it read-only into the disposable guest only after identity/isolation/snapshot preflight. Do not copy it into the controller image.

Use a private systemd transient unit as a second boundary: `User=<unprivileged test account>`, `CapabilityBoundingSet=CAP_SYS_TIME`, `AmbientCapabilities=CAP_SYS_TIME`, `NoNewPrivileges=yes`, `PrivateNetwork=yes`, `ProtectSystem=strict`, `ProtectHome=yes`, `RuntimeMaxSec=12s`, and `TimeoutStopSec=3s`. The approved run holds for eight seconds; the helper's hard maximum is 10 seconds. Capture unit stdout/stderr and unit properties. A handled HUP/INT/TERM restores then exits nonzero; a separate supervisor must observe the service and issue `systemctl stop` at the bounded deadline. If graceful restoration cannot be confirmed, stop the guest and revert its pre-test snapshot. Do not retry in that snapshot.

The unit policy is a proposal for the disposable guest. Verify systemd's effective unit properties before execution; if any capability/network/filesystem boundary differs, stop. The owner must provide the snapshot restore method in advance. The transient helper itself is not a substitute for VM rollback after SIGKILL or guest failure.

## Nonzero simulator

`nonzero-k7-simulator.py` binds only to an explicitly selected simulator address. It answers the K7 model echo and a deterministic 24-row Pro fixture to `read_all`; it records command frames but deliberately sends no write acknowledgement. This preserves the controller's unknown/unacknowledged output semantics.

Run it only inside the new disposable guest's simulator network namespace, for example on `198.18.47.2:8266` paired to a controller-facing `198.18.47.1/30` veth. `d3-netns.sh` is a prepared, unexecuted helper that creates only the named namespace, veth and scoped outbound TCP/8266 nftables guard after explicit hostname/virtualization/owner-confirmation checks. It verifies the simulator route and requires IPv4 forwarding off. The example is private to the disposable test topology. Do not create or alter any interface, route, firewall, or Wi-Fi setting on the existing controller VM or Proxmox host.

Pass the same six channel values for `--before` and `--after` when a stable nonzero baseline is needed. Example values must first be reviewed against the scenario and model mapping; they are controller command values and make no optical-safety claim. The output log's `command_received` rows are write attempts, not ACKs. Do not simulate ACKs.

`read-only-k7-probe.py` is a separate, one-shot preparation tool for a future, explicitly authorized read-only physical phase. It sends exactly one `READ_ALL` frame (`AA A5 10 08 BB`), never starts the controller's automation loop, accepts only a specific IPv4 literal, has a single overall 1–5 second deadline, retries nothing, rejects partial schedules, and can write a new mode-0600 JSON backup without overwriting an existing file. It reports generic model identity and raw response bytes but cannot identify firmware, hardware revision, serial number, or physical channel mapping. It has not been run against any lamp.

## Required pre-execution verification

1. Verify the archive SHA-256, OCI index, AMD64 manifest and config against the Stage 12 evidence. The controller must report/build from exact RC3; never rebuild it.
2. Verify the new guest's Debian release, architecture, unique identity, snapshot ID and tested revert route.
3. Verify that only the test simulator namespace and disposable guest are connected. Keep physical Wi-Fi, the existing `k7-controller` VM, management LAN routing and Proxmox unchanged.
4. Verify controller UID/GID 10001, read-only root, no capabilities, `NoNewPrivileges`, persistent test-only data path and loopback-only management binding.
5. Capture before/after route, firewall, VM and snapshot metadata. Abort on any identity or isolation mismatch.
6. After each scenario, verify status/configuration, stop the VM and restore the authorized clean snapshot. Keep C-35 and D3 evidence in separate directories.

The supplied VM 114 isolation, snapshot and archive checks passed, but its kernel clock was already unsynchronized. No C-35 fault injection or D3 schedule validation may start until the owner resolves D17, a legitimate valid-clock baseline is established and read-only kernel status verifies it. Do not directly alter time-status flags, host/VM 111 clock state, or physical infrastructure.
