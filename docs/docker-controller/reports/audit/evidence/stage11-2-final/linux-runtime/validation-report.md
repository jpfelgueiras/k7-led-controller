# Stage 11.2 Linux validation report

**Disposition: validation performed; no Gate approval.** This report covers the exact Distroless Static RC3 candidate on the Debian validation VM. No source, tests, Dockerfiles, repository history, Docker daemon configuration, image, host clock, or existing evidence was modified. No physical lamp/AP was contacted. Gates A–E remain NO-GO; Stage 12 is not authorized.

## Candidate and environment

- Source/runtime revision: `e801e7317f529deeb7a394838575a44f3ba3fa4f`; validation documentation revision: `c118ee1424313f462799f5cb5bce4142a702cf6d`.
- Image: `k7-controller:11.2.0-rc3`; OCI archive SHA-256 `3a5983154121ffe50b6b757d08d5fc41a47b6993cdbb1ff83e9d23ad19378b63`; nested index `sha256:11901e8c4c7510b19d9643c3ae218103a2c657eab1ccfccd5ee219b67ef1f795`.
- AMD64 manifest/config: `sha256:2f484f4147c046c5a4fde697aaab2aa5a900d963b31944e260a31cb4383414b9` / `sha256:f507ddf085bcf6035231ab19ee58c2e566f9c965cd217a3e7f2eef9b1cbf46bf`.
- ARM64 manifest/config: `sha256:a96b8f8cbd7bbfd37e1637bea7d6ae1f8e859dbc433e83bcb663595f44f71d02` / `sha256:075d8185d533b6db25054614bef64d385897afab90377f09494d28a677d29b02`.
- Build provenance retained in the committed audit evidence identifies the pinned base `gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5` and source revision e801.
- Host: Debian 13.8, kernel `6.12.121+deb13-amd64`, hostname `k7-controller`, management address `192.168.1.82/24` on `eth0`; Docker Engine 29.10.2. Buildx and its existing BuildKit worker responded at preflight and final checks. `wlp1s0` remained down.
- The c118 documentation worktree and e801 source worktree were clean at completion. No source or test files changed. The prior successful exact-image scans, unit/race suites and packaging tests were not repeated.

The raw identity, host/daemon snapshots and command records are in `run-20261213T0935Z/`. `command-index.md` maps test phases to logs and metadata. The evidence-root checksum manifest covers this report and all run files.

## Results

| Area | Result |
|---|---|
| Browser suite | Pass: 12/12 desktop and mobile cases on the clean exact e801 worktree. |
| AMD64 packaged runtime | Pass with the corrected exec-form Compose healthcheck. |
| ARM64 packaged runtime under QEMU | Starts healthy and serves authenticated API status; QEMU login latency exceeded the harness's 5-second deadline twice, then succeeded under a 30-second diagnostic deadline. |
| Standalone TLS/auth/CSRF | Pass on AMD64, including certificate validation, secure session flags, unauthenticated 401, invalid CSRF 403 and valid mutation 200. |
| Trusted proxy | Pass with a local TLS terminator and exact `127.0.0.1/32` trust; authentication remains required and forwarded identity headers do not authenticate. |
| Lamp-offline status and health | Pass: local liveness/readiness stayed 200 while the configured endpoint `127.0.0.1:1` refused connections; authenticated status reported disconnected/unknown output. |
| Persistence | Pass on AMD64 across graceful stop/start; a complete 24-row schedule and settings were read back after restart. |
| Clock | Normal read-only packaged status and focused deterministic clock tests passed. C-35 remains partial. |
| Isolated simulator networking | Pass for the documented veth topology: route/source selection, link loss and recovery, simulator read/reconciliation, fallback blocking, and rollback. |
| Physical lamp/AP | Not tested and not authorized. No traffic was sent to `192.168.4.1`; its drop counter remained zero. |

### Browser diagnosis

The previous sign-in/logout timeout was not present in the retained browser log or the aborted 23:49 Codex session, so its original cause cannot be established. The prior archived browser log records 12 passes. On this run, direct Playwright invocation with the supported existing Chromium cache path passed all 12 exact-e801 tests twice, including an instrumented trace run. Traces summarize 856 HTTP responses: 776×200, 38×401, 36×503, 2×403 and 4×400. These include the suite's expected offline/mutation cases. The traces recorded zero console errors; controller stderr contained only the explicit insecure-development warning. The browser test timeout was not changed and assertions were not weakened. No browser product defect reproduced.

Trace archives contain temporary test session material and are kept under the private run directory. The raw network traces, summarized statuses and controller stderr are retained there.

### Exact packaged runtime

Both platform identities match the supplied manifest and config digests. Native AMD64 and QEMU ARM64 ran as UID/GID 10001 with a read-only root filesystem, all capabilities dropped, `no-new-privileges`, and only the Compose-specified `/tmp` tmpfs. Docker inspect and host-side `/proc` showed zero effective/bounding capabilities and `NoNewPrivs: 1`. The executable `/usr/local/bin/k7-controller healthcheck` returned 0; no shell or other utility was invoked inside the image.

On AMD64, certificate-validated HTTPS live/ready endpoints returned 200. Authentication/session/CSRF checks passed. Lamp status remained disconnected; `acknowledgements_verified=false`, `actual_known=false`, and output stayed unknown. The admin password, session state and 24-row schedule survived graceful stop/start. The lamp target was loopback port 1 only and was observed closed.

On ARM64, the container reached healthy status and HTTPS liveness/readiness returned 200. The read-only authenticated status check succeeded after allowing up to 30 seconds; the five-second host client deadline timed out during login twice. The successful diagnostic completed in about eight seconds overall, so this is recorded as emulated-runtime latency rather than a confirmed application defect. The persistent schedule remained 24 rows, lamp status remained disconnected/unknown, and clock status was valid. ARM64 native hardware performance is not established by QEMU.

### Persistent directory mode observation

The first two named volumes were initialized to owner 10001:10001 and mode 0750, but Docker's first mount of each empty volume presented `/data` as mode 0755, matching volume copy-up behavior from the image. Files created by the application were owner 10001:10001 and mode 0600. The controller accepted 0755 because it is not group/other writable; this did not prove that the requested runtime directory mode was preserved.

A focused follow-up created a uniquely named volume, initialized it to 10001:10001/0750 and placed a 0600 initialization marker before the first mount. On the exact image, the directory remained 0750 during and after startup; liveness and the executable healthcheck passed. This demonstrates the intended mode can be retained when an initialized volume is nonempty at first mount. The three volumes are retained and listed below. No app-side chmod/chown occurred.

### Trusted proxy

The local TLS terminator bound only `127.0.0.1:18443`; the controller backend bound only `127.0.0.1:18081`, with `TRUSTED_PROXY_CIDRS=127.0.0.1/32`. Proxied HTTPS login succeeded, cookies were `Secure`, `HttpOnly`, `SameSite=Lax`, unauthenticated access remained 401, invalid CSRF returned 403, valid CSRF returned 200, and forged `X-Forwarded-User` remained unauthenticated. Forwarded HTTPS metadata was accepted only through the configured trusted peer. No remote proxy peer was tested because the rehearsal was loopback-only.

### Clock

The packaged controller's Linux provider uses `syscall.Adjtimex` with zero modes (read-only). Authenticated status from both platform runs reported `clock.validity=valid`; no host clock, kernel status flag or time service was changed. The focused `go test ./cmd/k7-controller -run 'TestClockStatus|TestSystemClock|TestReadKernelClock' -count=1 -v` passed, including injected `STA_UNSYNC`, `STA_CLOCKERR` and query-error cases; those injected cases are not kernel-level evidence.

The genuine Stage 11.1 `STA_UNSYNC` transition used the same Debian guest kernel (`6.12.121+deb13-amd64`), the same relevant clock provider/decision source (no diff in the clock status files between 8daee and e801), and the same non-root/no-capability runtime assumptions. It is valid supporting evidence for that unchanged clock code. The complete Stage 11.1 executable is not the exact RC3 binary, and this run did not induce a kernel transition. The prior kernel masked `STA_CLOCKERR`, and syscall query errors remain covered only by injected tests. C-35 therefore remains partial.

### Simulator-only network loss/recovery

The documented namespace/veth procedure used only `k7lab0`/`k7-sim` and `198.18.47.0/30`. Route lookup selected `198.18.47.1` via `k7lab0` for simulator `198.18.47.2:8266`; management default routing stayed on `eth0`. The app bound its UI to loopback. A loopback-only repository K7 Mini simulator returned a 24-row schedule. During veth loss, local liveness/readiness stayed 200 and output remained explicitly unknown; after the failed probe, the lamp was reported disconnected. Link restoration plus supported `GET /api/lamp/read` reconnected and reread the current 24-row schedule. The simulator used zero-valued rows, so reconciliation evidence is limited to the current zero desired output; no nonzero schedule recovery case was exercised. ACK/actual output remained unverified.

For fallback containment, deleting only the temporary connected `/30` route made the UID 10001 route lookup select `eth0`; the scoped nftables drop count rose from 14 to 16. An `eth0` capture saw zero packets to the simulator destination. The simulator's frames did not change during that blocked attempt. The physical-lamp-address drop counter remained zero. Cleanup removed the test container, simulator/relay, custom nftables table, veth pair and namespace. Final inspection showed the original `eth0` default route intact, no `198.18.47.0/30` route or temporary nftables table, and `wlp1s0` still down.

## Daemon and prior API errors

Current Docker API operations, including Compose, inspect, logs, healthcheck, stop and removal, worked without daemon errors. The retained old Codex logs do not include the earlier reported API failure, so it cannot be classified retrospectively as a stopped-container exec/logging issue versus a daemon issue. This run did reproduce one Distroless-specific invocation error: Docker CLI shell-form healthcheck attempted `/bin/sh`; the contract's exec-form Compose healthcheck passed. Other early failures were host harness permission/attribute mistakes or a reverse-proxy harness bug, all preserved and corrected. Full details are in `run-20261213T0935Z/prior-session-diagnosis.md`.

## Resources and cleanup

Test containers created and removed: `k7s112rc3-amd64-20261213`, `k7s112rc3-arm64-20261213`, `k7s112rc3-proxy-20261213`, `k7s112rc3-sim-20261213`, and `k7s112rc3-data750-20261213`. The initial manually created AMD64 container with the same unique name was also removed before its corrected Compose recreation. The temporary Docker network `k7s112rc3-net-20261213` was removed. Temporary veth, namespace and nftables state was removed.

Retained named volumes, all labeled for this run:

- `k7s112rc3-data-20261213` — owner 10001:10001, mode 0755 after Docker's empty-volume copy-up; persistent files mode 0600.
- `k7s112rc3-sim-data-20261213` — owner 10001:10001, mode 0755 after first mount; persistent files mode 0600.
- `k7s112rc3-data750-20261213` — owner 10001:10001, mode 0750 with its 0600 initialization marker.

Images and pre-existing Docker resources were retained. No validation container remains. The final host/daemon/resource snapshots are in the run directory.

## Overall assessment

The exact RC3 image passes the exercised browser, packaged runtime, standalone security, trusted-proxy, offline health, restart persistence and simulator-only Linux networking checks, subject to the recorded QEMU latency and initial empty-volume mode behavior. The simulated lamp only confirms transport/protocol interaction with the documented fixture; it does not prove command acknowledgement or hardware behavior. The RC3 candidate remains under validation, physical compatibility is unverified, C-35 remains partial, and no gate or Stage 12 transition is approved.


Checksum verification note: initial manifest-generation and verification attempts hit host-side file-permission and working-directory mistakes; those failed artifacts are retained. The final evidence-root manifest is `checksums-final-release.sha256` with a SHA-256 sidecar, and it is verified from the evidence root.
