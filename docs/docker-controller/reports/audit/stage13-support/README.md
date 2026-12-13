# Stage 13 focused validation support

This directory contains test-only support artifacts outside the production controller tree. They do not modify the RC3 image or its source. D1/D14 exact-RC3 C-35 validation passed its `STA_UNSYNC` suppression, restoration and current nonzero reconciliation criterion; see report 32 and `evidence/stage13-focused/d1-execution/`. The raw authenticated API JSON and later kernel sample were lost during a power outage and are not represented as retained evidence. D3/D14's full 60-second nonzero simulator recovery remains approved but unrun. VM 114 must be restored to and verified at `baseline-isolated` before D3. A one-shot status-only clear had reverted; Linux 6.12 review and 21 read-only samples showed maxerror saturated at 16,000,000 microseconds. The kernel increments maxerror by 500 microseconds per second (not 500,000), so maxerror reaches the 16,000,000-microsecond threshold from zero in about 32,000 seconds. D1 used the approved one-shot `ADJ_MAXERROR=0` plus one `STA_UNSYNC` clear. D3's approved helper writes only `ADJ_MAXERROR=0` every ten seconds for no more than 120 seconds. Neither procedure changes wall time, frequency, offset or other status flags. The retained RC3 image and source remain unchanged.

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

## Synthetic clock baseline

`clock-baseline-establish.go` is the D1 one-shot operation. It reads the original state, requires either valid state or TIME_ERROR with STA_UNSYNC and no STA_CLOCKERR, sets only ADJ_MAXERROR=0, then clears only STA_UNSYNC if needed. It verifies the returned TIME_OK state, unchanged status bits except STA_UNSYNC and unchanged esterror, and a bounded maxerror. On any failure after a mutation it restores the original maxerror and status and verifies them. It never writes wall time, frequency, offset or other status flags.

`clock-maxerror-maintainer.go` is only for D3. It first requires TIME_OK with neither STA_UNSYNC nor STA_CLOCKERR, then sets only ADJ_MAXERROR=0 at start and every 10 seconds for at most 120 seconds. It verifies after each operation that status and esterror did not change and maxerror remains at or below 1 second. It never writes status, wall time, frequency or offset. The corresponding systemd unit is `clock-maxerror-maintainer.service`; its effective properties must be verified before start. Both services run separately from the controller with only CAP_SYS_TIME, a private network, NoNewPrivileges, a dynamic unprivileged user and read-only protections. The controller retains UID/GID 10001, all capabilities dropped and no clock capability.

At 500 microseconds per second, maxerror rises from zero to the 16,000,000-microsecond limit in about 32,000 seconds, absent other kernel updates. D1's baseline was one-shot; the eight-second `STA_UNSYNC` hold and current-state recovery completed well within the test. D3 uses the separate 10-second maxerror-only keeper for the unchanged 60-second outage and recovery. No repeated status clear is used to maintain D3. Stop the keeper immediately after D3 evidence is complete. If any helper writes a forbidden field, status becomes invalid outside the intentional D1 hold, or the effective systemd boundary differs, stop, preserve evidence and restore the snapshot.

## Nonzero simulator

`nonzero-k7-simulator.py` binds only to an explicitly selected simulator address. It answers the K7 model echo and a deterministic 24-row Pro fixture to `read_all`; it records command frames but deliberately sends no write acknowledgement. This preserves the controller's unknown/unacknowledged output semantics.

Run it only inside VM 114's simulator network namespace on `198.18.47.2:8266`, paired to the controller-facing `198.18.47.1/30` veth. `d3-netns.sh up` has been executed only inside the verified disposable guest; it created the named namespace, veth and scoped outbound TCP/8266 nftables guard, verified the simulator route and required IPv4 forwarding off. `run-d3-outage.sh HH:MM` is a bounded guest-local runner for a Europe/Lisbon local-minute transition: it starts at boundary minus 30 seconds, disables only `k7-sim0`, holds it down for 60 seconds, and restores it with a signal/exit recovery trap. For the adjusted D3 fixture, the target is `20:25`, produced by the enabled Siesta modifier. It logs events under `/var/log/k7-stage13`; it refuses to run without the guest guard, marker, namespace and expected preconditions. Neither the simulator, controller, synthetic baseline nor D3 outage has run yet. These helpers must never be copied to or run on Proxmox or the existing controller VM.

Pass the same six channel values for `--before` and `--after` when a stable nonzero baseline is needed. Example values must first be reviewed against the scenario and model mapping; they are controller command values and make no optical-safety claim. The output log's `command_received` rows are write attempts, not ACKs. Do not simulate ACKs.

`read-only-k7-probe.py` is a separate, one-shot preparation tool for a future, explicitly authorized read-only physical phase. It sends exactly one `READ_ALL` frame (`AA A5 10 08 BB`), never starts the controller's automation loop, accepts only a specific IPv4 literal, has a single overall 1–5 second deadline, retries nothing, rejects partial schedules, and can write a new mode-0600 JSON backup without overwriting an existing file. It reports generic model identity and raw response bytes but cannot identify firmware, hardware revision, serial number, or physical channel mapping. It has not been run against any lamp.

## Required pre-execution verification

1. Verify the archive SHA-256, OCI index, AMD64 manifest and config against the Stage 12 evidence. The controller must report/build from exact RC3; never rebuild it.
2. Verify the new guest's Debian release, architecture, unique identity, snapshot ID and tested revert route.
3. Verify that only the test simulator namespace and disposable guest are connected. Keep physical Wi-Fi, the existing `k7-controller` VM, management LAN routing and Proxmox unchanged.
4. Verify controller UID/GID 10001, read-only root, no capabilities, `NoNewPrivileges`, persistent test-only data path and loopback-only management binding.
5. Capture before/after route, firewall, VM and snapshot metadata. Abort on any identity or isolation mismatch.
6. After each scenario, retrieve evidence and verify checksums before restoring the authorized clean snapshot. Keep C-35 and D3 evidence in separate directories.

The guest's synthetic baseline is not evidence of genuine NTP synchronization. Record kernel status, maxerror and esterror. The owner-approved D1/D3 procedures do not alter the wall clock, frequency, offset, STA_CLOCKERR, host/VM 111 time, controller capabilities or physical infrastructure.
