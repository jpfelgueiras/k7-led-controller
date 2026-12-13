# Stage 13 — C-35 helper and harness review

**Status:** Source prepared and reviewed; one static cross-build for Linux AMD64 was performed on the Mac with Go 1.27.5. The helper's read-only zero-mode query was executed twice in isolated VM 114 and returned TIME_ERROR/state 5, STA_UNSYNC status 0x40. No status mutation or RC3 execution occurred. The helper was outside `docker-controller/` and not in the image. VM 114 was restored to its clean snapshot after the preflight.

## Historical helper disposition

`evidence/stage11-1/clock-linux/kernel_transition_probe.go` is historical evidence only. It correctly used zero-mode `Adjtimex` reads, `ADJ_STATUS` writes, saved the full prior status and restored it on normal exit/caught HUP/INT/TERM. It is not safe to reuse unchanged: it exposes `STA_CLOCKERR`, arbitrary `restore-status`, a 30-second hold, and a restore-error path that can return success; defer cannot handle `SIGKILL` or a guest crash.

## Prepared constrained helper

Source: `stage13-support/c35-clock-status-helper.go`.

- Commands are restricted to `read` and `hold-unsync <1s..10s>`; no arbitrary flag or restore value is accepted.
- `read` invokes `Adjtimex` with zero mode. The only write constructs a `Timex` with `Modes=ADJ_STATUS` and the saved status OR `STA_UNSYNC` (or saved status on restoration).
- It checks effective `CAP_SYS_TIME` from `/proc/self/status`; it does not require the controller to have any capability. The exact RC3 container must keep `CapAdd` empty, `CapDrop=ALL`, UID/GID 10001 and read-only root.
- Before mutation it records the complete baseline status/state and refuses a preexisting `STA_UNSYNC` state. It verifies the active bit immediately and samples it every 100ms during the bounded hold, with one-second JSONL samples.
- A deferred restore writes the exact saved status, performs readback and returns nonzero on any restore/readback mismatch. It handles HUP/INT/TERM. It records wall-clock versus monotonic elapsed and fails if the difference exceeds one second.
- It contains no code path for `STA_CLOCKERR`, clock setting, frequency, offset, `ADJ_SETOFFSET`, or any other adjustment mode. It writes no files and opens no network sockets.

## Privilege and watchdog envelope

The prepared source was cross-built with `go1.27.5 darwin/arm64`, `CGO_ENABLED=0`, targeting `linux/amd64`. `file` identified a statically linked ELF 64-bit x86-64 binary; `go version -m` confirmed `GOOS=linux`, `GOARCH=amd64`, `CGO_ENABLED=0` and `-trimpath`. Source SHA-256 is `4cb5dd95db6fb1bf55eeddebe280fd50549d419c203b7af2cb9b6d9806f23291`; temporary binary SHA-256 is `7a76aa4e041e3a79cda12e88e073ad8b8728488cf5f2c694a95286c974973d5b`. Recheck both before transfer/execution. Install the binary root-owned and non-writable. Launch it as an unprivileged test user through a transient systemd service granting only `CapabilityBoundingSet=CAP_SYS_TIME` and `AmbientCapabilities=CAP_SYS_TIME`, with `NoNewPrivileges=yes`, `PrivateNetwork=yes`, `ProtectSystem=strict`, `ProtectHome=yes`, and a 12-second maximum runtime/3-second stop timeout. Do **not** set `ProtectClock=yes`; it would block the intentionally permitted status syscall. The approved hold is eight seconds and must not exceed ten seconds. A handled signal restores status but exits nonzero so it cannot be confused with normal timer completion. Capture unit properties and journal output.

If the service watchdog times out, restoration cannot be read back, the guest crashes, or the helper returns an error, preserve logs and revert the disposable guest snapshot. Do not issue a second restore command and do not run the test again without separate authorization. A clean snapshot reversion is the final recovery for an untrusted guest clock-status state.

## Review checklist before execution

1. Compare source hash against the version approved in this report and manually inspect the only `Adjtimex` call sites.
2. Build for Linux AMD64 with `CGO_ENABLED=0`; record Go version, exact command and binary hash. Do not add it to the Docker context or image.
3. Verify the transient unit has only `CAP_SYS_TIME`, has private networking, no persistent unit file and a bounded stop timer.
4. Verify the disposable VM snapshot ID and restore procedure before starting the controller.
5. Verify the container exact config digest, absence of clock capability, valid status and stable nonzero simulator baseline.
6. Start the external watchdog first. One C-35 injection only. Preserve all output and do not retry on failure. This step is blocked until D17 is resolved and the valid-clock prerequisite passes.

The read-only preflight report records the guest result, helper identity, archive identity and verified rollback. The approved injection was not run because the valid-clock precondition failed. Do not perform further clock operations or injection until D17 is resolved; C-35 remains an open Gate A entry criterion.
