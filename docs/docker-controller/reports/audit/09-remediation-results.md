# Stage 10 — Remediation Results and Remaining Validation

- **Run date:** 2026-12-12 (Europe/Lisbon)
- **Branch:** feature/docker-controller
- **Runtime candidate evaluated:** 71bffdc4400a2fd7060f97be1631d573218cc884
**Result:** Available macOS process, unit, race, browser, packaging-static, and cross-build checks pass. Docker Desktop's selected Engine socket does not answer, so image builds, packaged-container acceptance, and exact-image scanning could not run. Native Linux and physical-lamp evidence remain pending. Gates A–E remain **NO-GO**.

The worktree was clean at the candidate commit before validation. Validation used no physical lamp or lamp access point. No image was published, no change was pushed, and no worktree was deleted. The commands below distinguish macOS process tests, cross-compilation, Docker Desktop configuration checks, and native Linux work that is still required.

## Validation performed

| Command or procedure | Execution surface | Result |
|---|---|---|
| make check | Native macOS arm64 | Passed: formatting, vet, Go tests, packaging suite, and local executable build. Packaging result was 15 passed and one Docker-dependent skip. |
| go -C docker-controller test -count=1 ./... | Native macOS arm64, uncached | Passed across all Go packages. |
| go -C docker-controller test -count=1 -race ./... | Native macOS arm64, uncached race instrumentation | Passed across all Go packages. |
| go -C docker-controller test -race -count=50 -run '^TestClockSyncRequiresTrustedTimeAndUsesCommandOwner$' ./internal/app | Native macOS arm64, race instrumentation | Passed 50 repetitions. |
| npm test -- --reporter=line, from docker-controller/tests/browser | Native macOS Chromium, desktop and mobile | Passed 12/12. Cases cover Mini/Pro channel preferences, offline output, protected mutations, unknown/unacknowledged output presentation, and Preview cancellation timing. Some successful Preview and unacknowledged-output cases are explicitly mocked; this is not lamp evidence. |
| make packaging-test | Native macOS process and static packaging tests | 16 tests: 15 passed, one skipped because the Docker daemon did not answer within five seconds. The skip is test_buildkit_applies_root_ignore_rules_to_context. |
| GOOS=linux GOARCH=amd64 and GOARCH=arm64 go build | Cross-compilation on macOS arm64; binaries were not executed | Both passed. The generated ELF executable SHA-256 values were AMD64 db3a3f60990f91a1fac6fcb8743053b95e1a72b06270b61e296c4df05327789b and ARM64 12b8f66b8a5135daf486f595fc23e2c01183b754ed369cfc2f4e2e414cdb3024. These are binary hashes, not image identifiers. |
| Native executable process acceptance tests in packaging_test.py | Native macOS process, loopback-only | Passed standalone HTTPS login and authenticated status, healthcheck, secret persistence without plaintext, slow-body timeout, SIGTERM shutdown, login across process replacement without the bootstrap file, fail-closed missing bootstrap, TLS mismatch rejection, bootstrap permission/size rejection, trusted-proxy login, and warned loopback insecure-development login. This does not test a Linux container or UID 10001. |
| Local offline asset process check using docker-controller/build/k7-controller | Native macOS process, loopback-only, K7_HOST=127.0.0.1 and K7_PORT=1 | Liveness, readiness, UI root and favicon returned HTTP 200. Unauthenticated presets returned 401; after login, built-in presets returned 8 entries and local community presets returned 24 entries. Controller status returned 200. SIGTERM exited 0. No external network or physical lamp was contacted. The first sampled lamp state was unknown, so this check does not claim a settled disconnected state. |
| Docker Compose v2.39.4-desktop.1 config --quiet with standalone, trusted-proxy, and insecure-development env | Docker Desktop CLI/configuration only, current candidate | Passed all three renderings with loopback HTTP_HOST. These checks validate Compose interpolation only; process-level security behavior is covered separately and no container ran. |

The native macOS process tests used the host account UID 501/GID 20, not the image's configured UID/GID 10001. Application tests cover safe data-directory creation, owner/mode validation, symlinks, and persistence faults; the root-only foreign-owner branch and Linux bind-mount identity mapping require the native procedure below.

## Docker Desktop and image results

The host is Darwin 27.2.0 arm64. Docker CLI 28.4.0 reports the client, and the active context is desktop-linux at unix:///Users/josepedrofelgueiras/.docker/run/docker.sock. Docker Compose v2.39.4-desktop.1 responds. The Engine API does not:

| Probe or build | Result |
|---|---|
| docker info --format '{{.ServerVersion}} {{.OSType}} {{.Architecture}}' with a 10-second bound | Timed out. |
| curl --unix-socket ~/.docker/run/docker.sock --max-time 3 http://localhost/_ping | Timed out with no HTTP response. |
| docker buildx ls with a 12-second bound | Timed out. |
| make image-oci IMAGE_ARCHES=linux/amd64,linux/arm64 | Failed before BuildKit could build. Docker reported that the selected Engine socket's /_ping did not answer. |
| Separate AMD64 and ARM64 Buildx attempts | Both failed before image creation because the Engine request timed out or was canceled. |
| make image-scan | Exited 2: trivy is not installed and no OCI archive exists. |

**Image identifiers and image architectures:** none were produced. There is no OCI archive, image digest, local image ID, container ID, runtime architecture result, or vulnerability report to record. The cross-compiled binary hashes above do not substitute for these artifacts. No ARM64 emulation or container execution took place.

The packaging test's BuildKit-context case remains skipped; it was not treated as passing. The static tests confirm the Dockerfile and Compose declare multi-architecture bases, local shared UI and preset assets, user 10001:10001, host networking, read-only root, dropped capabilities, no-new-privileges, persistent /data, and the liveness command. Those declarations do not prove the built image's behavior.

## Security, persistence, offline UI, and runtime acceptance

The process suite exercises all three supported security modes, but only on the native macOS executable:

- **Standalone:** HTTPS, authentication, healthcheck, authentication-state persistence across process replacement, fail-closed bootstrap, rejected certificate/key mismatch, and slow request-body timeout passed.
- **Trusted proxy:** login and authenticated status passed using the process test's local proxy metadata. A real external proxy, Linux peer address, firewall boundary, and deployed TLS hop remain untested.
- **Insecure development:** explicit loopback configuration, unconditional startup warning, authentication, and authenticated status passed. No external listener was tested.
- **Non-root:** the macOS binary ran as UID 501/GID 20. The configured image UID/GID 10001 and capability/seccomp behavior were not executed.
- **Persistent data and authentication:** process tests retained the auth verifier across process replacement without the bootstrap file. They did not recreate a container or test a Linux bind mount. Linux ownership, mode, durability, and foreign-owner override behavior remain pending.
- **Offline UI and presets:** the macOS process served the UI and both local catalogs while the lamp target was an unused loopback port. Browser acceptance also confirmed responsive offline output status. The exact image's embedded assets were not exercised.
- **Health and readiness:** macOS process and browser tests confirmed local health/readiness with an unavailable lamp target. Docker's healthcheck executable was not run in a container.
- **Graceful shutdown:** SIGTERM exit was clean for the macOS process suite and manual process check. Docker stop grace-period behavior remains untested.

Do not treat these results as Docker Desktop runtime acceptance. Docker Desktop did not supply an Engine response, so every container-dependent acceptance case remains pending.

## Reconciliation of all consolidated findings

The Stage 8 register contains 36 findings: 12 High, 17 Medium, and 7 Low. The rows below reconcile each entry against the integrated candidate and today's available evidence. “Software correction tested” describes source/test evidence; it does not imply the original finding is closed for a gate if its acceptance criteria require Linux, a packaged image, broader parity, or physical hardware. Original detail, severity, and gate mapping remain in 04-consolidated-findings.md.

| Finding | Current disposition and remaining evidence |
|---|---|
| C-01 — Unauthenticated LAN control and cross-origin request exposure | Auth, Origin/CSRF checks, secure modes, and protected mutation paths are implemented and covered by API, process, and browser tests. Native Linux listener/firewall and packaged deployment evidence remain pending. |
| C-02 — Unbounded HTTP work, slow bodies and lamp-command waiters | Handler, request-body, login-work, and command-wait bounds are implemented. The process suite passed the slow-body case and API/race suites passed. Container resource behavior remains untested. |
| C-03 — Unbounded profile count and persistent snapshot growth | Profile and snapshot quotas are implemented with tests. Disk-full and Linux-volume behavior remain in the storage acceptance run. |
| C-04 — Existing DATA_DIR owner and write permissions are not validated | Fail-closed path, owner, mode, symlink, write, and durability checks plus the owner-only override are implemented. macOS tests passed where applicable; native UID/GID mapping, foreign ownership, read-only mount, and filesystem durability remain pending. |
| C-05 — Stale mutable image bases and missing exact-image vulnerability evidence | Digest-pinned build inputs, metadata, SBOM/provenance build options, and scan targets are present. No image was built or scanned, so exact-image vulnerabilities and reproducible artifact identity remain unknown. |
| C-06 — Invalid host time can bypass acclimation and send full output | The evaluator withholds time-dependent output unless clock trust is valid; deterministic tests pass. Production Linux clock-provider behavior is tracked separately under C-35 and remains unverified. |
| C-07 — K7 Mini unused channels can be persisted while API reports success | Mini-specific channel invariants are checked before mutation and tested. No physical Mini output was tested. |
| C-08 — Unknown output is suppressed using the last attempted write | Current-state reconciliation and truthful unknown/unacknowledged status are implemented and covered by simulator, app, and browser tests. Lamp application/ACK semantics remain unknown under C-22. |
| C-09 — Lunar one-shot outputs can race newer persisted state | Generation-aware serialized Lunar transitions are implemented and covered by deterministic and race tests. Firmware/physical results remain unverified. |
| C-10 — Preview bypasses state-aware command ownership | Preview is serialized through the command owner with generation-aware cancellation. Browser tests cover cancellation order and offline denial; successful hardware Preview behavior remains unknown. |
| C-11 — Wall-clock steps can change timed-mode duration and cached evaluation | Timed-mode expiry uses monotonic duration and current-state reevaluation. Unit/race tests pass; host clock transition behavior still needs native validation. |
| C-12 — Snapshot rename durability ignores directory-sync failure | Atomic persistence propagates file and directory durability errors and fault-injection tests pass. Native filesystem guarantees remain pending. |
| C-13 — API persistence failures do not consistently change readiness/diagnostics | Persistence errors are reflected in API/readiness and tested. Container volume failure behavior has not been exercised. |
| C-14 — Automatic Lunar entry in Manual mode may wait nearly an hour | Eligibility polling and minute-boundary behavior are covered by source-derived tests. Physical Lunar output remains unverified. |
| C-15 — Shared UI hides or overstates unknown output and lamp status | Desktop/mobile distinguish desired, attempted, and unknown actual output; the offline browser cases pass. Hardware-confirmed output remains unavailable under C-22. |
| C-16 — Schedule warnings are empty despite an ESP32 analyzer | Warning calculation and UI/API status are implemented and tested. Wider ESP32 schedule-combination comparison remains part of C-20. |
| C-17 — Repeated same-mode start resets Feed/Maintenance expiry | Same-mode activation is idempotent and expiry tests pass. Power-loss and physical mode behavior remain unknown. |
| C-18 — Persisted model can disagree with detected lamp model | Model mismatch prevents model-dependent writes, and mismatch/reconciliation tests pass. Physical model identity still requires a lamp. |
| C-19 — Seasonal status reports zero rather than effective shift | Shared Seasonal calculation is used by evaluation and status; deterministic tests pass. Physical effect remains unverified. |
| C-20 — Three golden cases do not establish feature parity breadth | The original consumer-test accusation is separately rejected at C-33, but the breadth gap is real. More source-derived combination fixtures and integrated UI/API coverage are still required; full parity is not established. |
| C-21 — Protocol implementation is duplicated without shared conformance vectors | Shared protocol vectors and both client suites are integrated and pass. Hardware response meaning is not covered by vectors. |
| C-22 — Lamp behavior, acknowledgements and recovery remain hardware-dependent | Open. No lamp or lamp AP was contacted. ACK meaning, output application/retention, power-loss behavior, firmware variation, and optical output remain unknown and require a separately authorized bench test after Gate A. |
| C-23 — Native Linux Wi-Fi routing/source binding is unvalidated | Open. Docker Desktop/macOS cannot prove Linux host routes, source selection, Wi-Fi recovery, or firewall behavior. Run the simulator-only Linux procedure below. |
| C-24 — No assembled browser-level shared UI contract suite | Corrected for the covered desktop/mobile scenarios: 12 Playwright cases passed. The suite does not cover every route or claim hardware behavior. |
| C-25 — Build artifact lacks source revision identity | Revision and reproducible build metadata wiring are present; local executable builds passed. The exact image labels and artifact digests remain unverified because no image built. |
| C-26 — Host network/firewall setup guidance is incomplete | Networking and operator instructions now cover host-managed links, source routing, firewall scope, recovery, and verification commands. Native firewall/listener/recovery observations remain pending. |
| C-27 — Backup, upgrade and rollback procedures are incomplete | Backup, restore, migration, rollback, and corrupt-data instructions exist; the Task 08 disposable macOS process/data drill passed. Cross-image and Linux bind-mount rehearsal remains pending. |
| C-28 — README retains pre-assembly claims | The operator README was corrected. Its security modes, volume behavior, and health commands still need confirmation against the actual Linux image. |
| C-29 — Go tests and fixtures enter Docker build context | Ignore rules and static context tests pass. The BuildKit materialization test was skipped because the daemon did not answer; actual context filtering remains pending. |
| C-30 — Runtime image omits repository license notice | Dockerfile includes the license notice as a runtime asset and static packaging test passes. The produced image has not been inspected. |
| C-31 — Runtime lacks optional read-only filesystem and capability hardening | Compose declares read-only root, dropped capabilities, non-root UID/GID, and no-new-privileges; static tests pass. Runtime enforcement has not been inspected in a container. |
| C-32 — Channel preference and model-specific UI parity is partial | D-7 keeps channel preferences UI-local. Browser tests establish current desktop/mobile behavior; cross-session/controller preference parity remains intentionally incomplete and full UI parity is open. |
| C-33 — Audit 01 claim that no fixture-consumer test exists is false | Rejected as a false positive: production-consumed ESP32 golden fixtures exist and their consumer tests pass. This does not close C-20's independent parity-breadth gap. |
| C-34 — Login password-derivation work lacks a global budget | The global concurrency and rate budget is implemented with bounded rejection. API tests, repeated concurrency coverage, full uncached race tests, and process authentication tests pass. |
| C-35 — Production executable does not provide trusted clock status | The Linux read-only adjtimex provider is wired into the production executable; unit tests and Linux cross-builds pass. It has not been executed in a non-root packaged Linux container. Valid/unsynchronized/error/recovery behavior remains a blocker. |
| C-36 — Time synchronization bypassed clock trust and command ownership | Corrected by serialized, generation-aware, clock-trust-gated sync. The named regression passed 50 race-enabled repetitions and independent source review found no remaining code defect. Physical lamp-clock effects remain under C-22. |

## Acceptance gate disposition

| Gate | Decision | Outstanding blockers |
|---|---|---|
| A — Safe isolated bench | **NO-GO** | C-35 packaged non-root clock transitions; C-23 native Linux route/source/firewall and recovery evidence; exact-image runtime evidence; independent review; written isolated bench protocol; and separate explicit authorization. Hardware semantics under C-22 remain unknown until a bench is separately authorized. |
| B — Supervised aquarium | **NO-GO** | Gate A has not passed. Exact lamp/firmware output behavior, model/channel mapping, recovery, and a supervised qualification period remain unverified. |
| C — Unattended production | **NO-GO** | Gate B prerequisites, exact-image hardening/security evidence, native Linux data ownership/durability/network recovery, backup/rollback on the target image, and monitored endurance remain open. |
| D — Public release | **NO-GO** | No AMD64/ARM64 OCI artifact, identifiers, SBOM/provenance evidence, or vulnerability scan exists. C-05 release criteria, independent release/security review, and operator validation against the exact image remain open. |
| E — Full ESP32 parity | **NO-GO** | C-20 parity breadth and integrated feature coverage remain incomplete; C-22 physical semantics are unknown; C-32 channel preference parity is partial. No feature is Hardware verified. |

These are independent decisions. A Docker image, simulator pass, browser pass, or later native Linux pass will not alone close every gate.

## Exact remaining native Linux procedure

Use a disposable Debian or Ubuntu host with Docker Engine, Compose v2, Buildx, and a dedicated simulator-only Wi-Fi link. Use a second host or isolated AP for the TCP simulator and separate allowed/untrusted management clients. There must be no lamp or lamp AP in this test network. Do not change the clock or firewall on a production host. The full simulator fixture and host-network details are in networking.md; operator deployment, security modes, and data recovery are in docker-controller/README.md and backup-and-recovery.md.

### 1. Capture the target and build exact images

Run from the clean candidate checkout. Preserve the command output and do not use a remote registry or publish the images.

~~~sh
date -u
cat /etc/os-release
uname -srmo
git rev-parse HEAD
git status --porcelain
docker version
docker compose version
docker buildx version
trivy --version
go -C docker-controller test -count=1 -v -run '^TestReadKernelClockStatusIsAvailableWithoutClockWriteAccess$' ./cmd/k7-controller
make check
make image-oci VERSION=stage10-candidate IMAGE_ARCHES=linux/amd64,linux/arm64
sha256sum docker-controller/build/k7-controller.oci
tar -xOf docker-controller/build/k7-controller.oci index.json | jq -r '.manifests[] | [.platform.os, .platform.architecture, .digest] | @tsv'
make image-scan IMAGE_ARCHIVE=docker-controller/build/k7-controller.oci
~~~

Record each manifest digest and architecture, OCI archive SHA-256, source revision, Docker/Buildx and Trivy versions, scan output, and disposition. The scan target fails on HIGH or CRITICAL findings. Do not weaken the threshold to obtain a pass. If this host is AMD64, the AMD64 runtime is native; ARM64 execution is emulated unless repeated on ARM64 hardware. Record that distinction. Build success alone is not runtime evidence.

Load the exact OCI archive for runtime testing and record the selected platform and local image ID. If this engine cannot load the OCI output, stop and use the exact archive with a compatible OCI runtime; do not silently rebuild a different image.

~~~sh
docker load --platform linux/amd64 --input docker-controller/build/k7-controller.oci
docker image inspect k7-controller:stage10-candidate --format '{{.Id}} {{.Os}}/{{.Architecture}} {{index .Config.Labels "org.opencontainers.image.revision"}}'
~~~

On an ARM64 host, select linux/arm64 instead. If testing an architecture different from the host, identify and record the emulation layer; do not describe that run as native execution.

### 2. Verify host networking before starting the service

Set LAN_IF, WIFI_IF, LAN_IP, WIFI_IP, SIM_IP, SIM_PORT, and HTTP_PORT to the actual isolated lab values. Use the normal host network manager to associate Wi-Fi to the simulator AP, with no default gateway or DNS on that link. Retain the Ethernet default route. Follow the firewall policy in networking.md and record the actual rule set before and after each probe.

~~~sh
ip -br address
ip route show table main
ip -6 route show default
ip rule show
ip route get "$SIM_IP" from "$WIFI_IP"
ip route get 1.1.1.1
iw dev "$WIFI_IF" link
ethtool -i "$WIFI_IF"
resolvectl status
sudo nft list ruleset
ss -lnt
~~~

Expected: the default route remains on Ethernet, the simulated lamp peer resolves through the dedicated Wi-Fi device using WIFI_IP, and the Wi-Fi link contributes no default route or DNS. If the real lab uses another firewall/resolver, record that tool instead of claiming an nftables result. Resolve subnet overlap before continuing; use the specific route procedure in networking.md only inside the isolated lab.

Start the simulator from the exact candidate's tests/simulator package using the launcher in networking.md. Record the simulator address, source peer, received frames, and timestamps. Do not use the documented real lamp address.

### 3. Start the exact image and validate identity, security, persistence, and offline behavior

Follow the operator README to create a private deployment directory, the correctly owned 0750 data directory, secret files, certificate, and a mode-specific environment file. Set K7_HOST/K7_PORT/K7_BIND_IP only to the simulator. Use a separate data directory for each security mode. Keep the rootful UID mapping assumption explicit; for rootless or userns-remap deployments follow backup-and-recovery.md and calculate the mapped host IDs.

Set source build metadata from the checked-out candidate and render Compose before start. Use a Compose override pointing to the exact loaded stage10-candidate image and run with no build or pull. The service must remain host-networked and run as 10001:10001.

~~~sh
export SOURCE_REVISION="$(git rev-parse --verify HEAD)"
export SOURCE_DATE_EPOCH="$(git log -1 --format=%ct)"
export SOURCE_DATE="$(git log -1 --format=%cI)"
cat > "$DEPLOY/image.yml" <<'YAML'
services:
  k7-controller:
    image: k7-controller:stage10-candidate
YAML
dc() { docker compose --env-file "$DEPLOY/controller.env" -f docker-controller/docker-compose.yml -f "$DEPLOY/image.yml" "$@"; }
dc config --quiet
dc up -d --no-build --pull never --wait --wait-timeout 90
dc ps
dc exec -T k7-controller /usr/local/bin/k7-controller healthcheck
curl --noproxy '*' --cacert "$CA" --max-time 5 --fail "$ORIGIN/health/live"
curl --noproxy '*' --cacert "$CA" --max-time 5 --fail "$ORIGIN/health/ready"
curl --noproxy '*' --cacert "$CA" --max-time 5 -sS -o /dev/null -w '%{http_code}\n' "$ORIGIN/api/controller/status"
cid="$(dc ps -q k7-controller)"
docker inspect --format '{{.Id}} {{.Image}} {{.Config.User}} {{.HostConfig.NetworkMode}} {{.HostConfig.ReadonlyRootfs}} {{.HostConfig.CapDrop}} {{.HostConfig.SecurityOpt}}' "$cid"
pid="$(docker inspect --format '{{.State.Pid}}' "$cid")"
sudo grep -E '^(Uid|Gid|CapEff|NoNewPrivs|Seccomp):' "/proc/$pid/status"
sudo stat -c '%u:%g %a %F %n' "$DEPLOY/data"
sudo find "$DEPLOY/data" -maxdepth 1 -printf '%y %U:%G %m %p\n'
~~~

Set DEPLOY and the paths in controller.env using docker-controller/README.md. The override selects the exact loaded image; no BuildKit rebuild or pull is allowed in this runtime pass. Record the actual ID, platform, process identity, capabilities, mount source, state, exit code, logs, and host source IP.

For an unavailable simulator, require the local healthcheck and both public health endpoints to remain successful. An unauthenticated controller-status request must return 401; after same-origin login the authenticated request must return 200. Run three separate mode cases:

1. **Standalone:** use a trusted CA and an IP-SAN certificate for HTTP_HOST. Verify anonymous GET /health/live and GET /health/ready return 200, anonymous GET /api/controller/status returns 401, a valid same-origin login works, and an authenticated status read succeeds. Confirm wrong-origin mutations fail. Recreate the container using the same data directory with the old bootstrap file unavailable; the existing password must still work and auth.json must remain private.
2. **Trusted proxy:** configure a local proxy and the narrowest possible TRUSTED_PROXY_CIDRS. Verify the external HTTPS login and authenticated status, then test direct backend access and forged forwarding headers from a non-proxy peer. The backend must reject the untrusted peer. Record proxy and backend TLS boundaries.
3. **Insecure development:** use only HTTP_HOST=127.0.0.1, a fresh data directory, no port mapping, and no proxy/tunnel. Verify the unconditional warning, authenticated status, and that a second host cannot reach the listener.

For each mode, verify local readiness and Docker health with the simulator stopped or unavailable. Authenticate in the browser and request /, /api/presets, /api/community-presets, and /api/controller/status. Require local assets and both local preset catalogs to load while lamp connectivity is unavailable. The UI and readiness must remain available, and status must show the lamp/output as disconnected or unknown without inventing an acknowledgement.

Exercise persistent schedule and auth state with a disposable configuration. Check modes and ownership both before and after the operation: the directory is 0750, controller/auth files are 0600, and ownership matches the process identity or documented mapping. On a copied disposable directory, test foreign owner, unsafe mode, symlink, read-only mount, and DATA_DIR_ALLOW_FOREIGN_OWNER=true. The override may permit only expected-owner mismatch; it must not permit unsafe mode, symlink, unwritable storage, invalid files, or failed durability. Preserve the original valid snapshot and confirm a rejected startup does not alter it.

### 4. Validate shutdown and native Linux routing/recovery

Use the simulator only. Save packet captures and relay logs outside the application data directory. On the management LAN, test the allowed administrative peer and at least one untrusted peer. Test from the simulator-facing side as well. A failed route or certificate handshake alone does not prove a firewall deny; capture firewall counters or packets for each denied attempt. Check that the listener exists only on HTTP_HOST:HTTP_PORT.

~~~sh
ss -lntp "sport = :$HTTP_PORT"
sudo nft list ruleset -a
sudo timeout 20 tcpdump -n -i "$WIFI_IF" -c 20 "host $SIM_IP and tcp port $SIM_PORT"
~~~

Run tcpdump in one terminal and request signed-in GET /api/lamp/read from the browser in another. From the allowed management client, the authenticated HTTPS health probe should return 200:

~~~sh
curl --noproxy '*' --cacert "$CA" --max-time 3 -sS -o /dev/null -w '%{http_code}\n' "$ORIGIN/health/live"
~~~

From an untrusted LAN client and then a simulator-side client, run the same probe and confirm the TCP connection is denied. Inspect firewall counters after each attempt. A failed route or certificate handshake alone is not proof of a firewall deny.

Repeat the reconnect test at least twice: stop/restart the simulator relay, disconnect/reassociate only the dedicated Wi-Fi profile, restart the container, restart the host network manager, and reboot the disposable VM. Use console access for operations that can interrupt management. Confirm Ethernet remains the default route, only current desired output is reconciled, retries are bounded, no stale Preview or missed command is replayed, and persistent configuration survives. Test Ethernet loss only with host console access and record that remote UI access is expected to stop while Ethernet is down. Record the selected route and source address after each change.

~~~sh
docker compose --env-file "$DEPLOY/controller.env" -f docker-controller/docker-compose.yml -f "$DEPLOY/image.yml" stop --timeout 20 k7-controller
docker inspect --format '{{.State.Status}} {{.State.ExitCode}} {{.State.OOMKilled}} {{.State.FinishedAt}}' "$cid"
docker compose --env-file "$DEPLOY/controller.env" -f docker-controller/docker-compose.yml -f "$DEPLOY/image.yml" up -d --no-build --pull never --wait --wait-timeout 90
~~~

Run the backup, cold restore, upgrade, rollback, corrupt-data, migration, and recovery-time procedures in backup-and-recovery.md against disposable copies and distinct exact candidate images. Do not overwrite the only valid volume. Keep the failed snapshot and logs for any rejection. These are simulator-only tests.

### 5. C-35 native clock trust and output recovery

Run on the unprivileged host user and inside the exact packaged container's default security profile. Do not add CAP_SYS_TIME, use privileged mode, or alter the clock of the development or production host. Use a separate disposable VM for the unsynchronized case, with no lamp AP and only the simulator.

~~~sh
id
date -u
timedatectl status
timedatectl show -p NTPSynchronized
adjtimex --print
go -C docker-controller test -count=1 -v -run '^TestReadKernelClockStatusIsAvailableWithoutClockWriteAccess$' ./cmd/k7-controller
cid="$(docker compose --env-file "$DEPLOY/controller.env" -f docker-controller/docker-compose.yml -f "$DEPLOY/image.yml" ps -q k7-controller)"
docker inspect --format '{{.Image}} {{.Config.User}} {{.HostConfig.CapDrop}} {{.HostConfig.SecurityOpt}}' "$cid"
pid="$(docker inspect --format '{{.State.Pid}}' "$cid")"
sudo grep -E '^(Uid|Gid|CapEff|NoNewPrivs|Seccomp):' "/proc/$pid/status"
~~~

Compare host adjtimex flags and UTC with authenticated /api/controller/status fields clock.validity, clock.fault, and clock.last_validated_at. Also inspect /api/output/status and the simulator's timestamped frame capture. Test these conditions in separate runs:

1. Synchronized host: require valid status, normal schedule evaluation, and current output reconciliation.
2. Internet disconnected while a trusted LAN time source remains reachable: require that the status stays valid and service remains local. This proves no Internet dependency, not that loss of Internet should invalidate the clock.
3. Separate disposable VM with no time source and a confirmed STA_UNSYNC or STA_CLOCKERR condition: require clock.validity=invalid with the reported kernel fault, local UI/API/health, unchanged schedule, no time-dependent write, and no POST /api/time frame. Do not infer unsynchronized state merely from stopping a time daemon or unplugging WAN.
4. Restore the trusted time source: require a newly valid timestamp followed by output calculated from current time. Inspect the simulator trace for no missed-tick replay and no stale command.
5. If the read-only query returns an errno or is unavailable, require clock.validity=unknown and no time-dependent write, and record the error. A query denied by the packaged container's default security profile is a deployment blocker; do not add capabilities to force a pass. Observe startup/UI time-sync requests as well as manual requests so an automatic request cannot hide an untrusted-time frame.

Repeat the synchronized/unsynchronized/recovery observation after a VM reboot. A Go cross-build, Darwin provider result, Docker Desktop status, or test run on the host alone does not close C-35.

### 6. Record evidence and decide gates

For every run record UTC start/end, candidate commit, image ID and platform, archive/manifest digests, host OS/kernel, Docker/Buildx/Trivy versions, adapter/driver/firmware, uid_map/gid_map, filesystem, firewall, exact command, raw expected/observed values, logs and packet-capture reference. Keep credentials, cookies, keys, Wi-Fi credentials, and raw auth.json out of the report.

Update the execution register, feature matrix, risk assessment, and this result report with the actual evidence. Keep C-22 open until a separately approved physical protocol is executed. Request an independent re-audit only after the native evidence is attached. Gates A–E remain NO-GO until each gate's own acceptance criteria in 06-acceptance-gates.md pass. This report grants no physical-hardware authorization.
