# Independent Audit 03 — Testing, Docker and Release Readiness

**Audit target:** ee0e30a95f8031e2a7983aedbea152f9322695e7
**Audit date:** 2026-12-11
**Scope:** Automated test evidence, Docker packaging/runtime, deployment documentation, and release readiness.
**Exclusions:** No production code or existing tests were changed. No image was published. No physical aquarium hardware was contacted.

## Executive summary

**Release recommendation: NO-GO for production or unattended aquarium deployment.** The automated suite is healthy, and both target image architectures build and run offline in Docker Desktop. Those results do not establish firmware behavior, complete ESP32 parity, or Linux host networking and Wi-Fi routing. The feature parity matrix still contains Planned items, the ESP32 comparison set has only three source-derived fixtures, and there is no physical lamp evidence.

**Controlled hardware test recommendation: NO-GO at present.** A supervised, isolated bench test may receive a conditional GO only after separate explicit approval of the test sequence and setup. Keep the lamp disconnected from livestock, start with read-only observation, use bounded transient output commands, and avoid persistent schedule writes until their effects and write frequency are understood. This recommendation is not authorization to contact hardware. It does not support a livestock-connected or unattended trial.

Independent runs passed: 345 Go test-pass events across 13 packages, the race suite, 1,035 pass events over three full-suite repetitions, 100 focused transport race executions, and all five packaging tests. Aggregate Go statement coverage was 67.9%. Coverage is only a locator for unexecuted code; the gaps below are more consequential than the aggregate percentage.

Docker Desktop built AMD64 and ARM64 images and exercised offline startup, health, persistence, and shutdown. AMD64 execution was emulated on an ARM64 Docker Desktop Linux VM; ARM64 ran on that VM. This is not a native Linux host-network or Wi-Fi routing test. A vulnerability scan did not complete because Docker Scout required account login.

## Independent automated test results

Commands below were run independently at the target commit. Go commands ran from `docker-controller/`, unless noted. A Go pass event includes reported subtests.

| Command | Exit | Result |
| --- | ---: | --- |
| `go test -count=1 ./...` | 0 | 345 pass events across 13 packages; no failures. |
| `go test -race -coverprofile=/tmp/k7-audit03-coverage.out -count=1 ./...` | 0 | 345 pass events; no race reports. Generated coverage profile. |
| `go tool cover -func=/tmp/k7-audit03-coverage.out | tail -n 1` | 0 | 67.9% total statement coverage. |
| `go test -json -count=3 ./...` | 0 | 1,035 pass events; zero failures across three full-suite repetitions. |
| `go test -race -count=20 ./internal/transport -run 'TestReadStateCancellationReleasesCommandOwner|TestReadStateDeadlineCancellationIsNotOverwritten|TestReadStateHandlesFragmentedTCPResponse|TestConcurrentCommandsAreSerializedAndReportNoAckConfidence|TestCanceledQueuedCommandDoesNotReachLamp'` | 0 | 100 focused executions passed. |
| `make check` | 0 | Repository check target passed formatting, vet, tests, and executable build. |
| `make test-race` | 0 | Repository race target passed. |
| `python3 -m unittest -v packaging_test` | 0 | 5 packaging regression tests passed. |

`go test ./...` run from the repository root exited 1 because the Go module is nested under `docker-controller/`. This is a working-directory error, not a failing package; the command passed from the module directory as listed above. The root `make` targets use the module directory.

### Test design assessment

- Production transport code is exercised against a local TCP simulator. It covers successful and fragmented responses, invalid and incomplete responses, delays/timeouts, refusal, mid-body disconnect, reconnect, serialization, and cancellation. The simulator tests the controller’s assumed protocol behavior; it does not establish how real firmware acknowledges or applies output.
- The three automation fixtures are explicitly source-derived from ESP32 code and provenance is checked. They are useful examples, but they are not firmware captures and do not provide broad coverage of Mini/Pro, all modifier combinations, schedule edges, or time changes.
- API tests exercise the production HTTP handler but often use fake services. Some schema tests populate every required field with boolean `true` and assert only that the fields exist. They can miss wrong value types, units, state transitions, and production service-to-handler integration.
- App and transport tests provide meaningful offline, blocked-I/O, recovery, stale-output, timed-mode-expiry, persistence migration, and shutdown evidence. The test tree does not contain a focused scheduler test for a late/missed tick or a system wall-clock jump.
- Persistence covers atomic round-trip, private file permissions, legacy migration, future schema rejection, and invalid state. It does not inject a file save/load failure into an application update and assert HTTP status, readiness, and unchanged applied output.
- Race detection passed, including repeated cancellation/serialization tests. Three full-suite repeats found no flake; this is evidence of repeatability, not a guarantee under all timing and host conditions.
- No browser-level test exercises the canonical UI’s JavaScript flows against the assembled controller. Static asset and API smoke checks in the Docker report do not prove interactive desktop/mobile compatibility.

### Recommended regression tests

Prioritize these additions before release claims:

- **Protocol negatives:** inject partial headers and bodies, unexpected trailing bytes, invalid response fields, timeout at each read stage, and disconnect immediately before/after a command. Assert that an incomplete response cannot be mistaken for success or reused as the next response.
- **Automation boundaries:** cover every supported channel’s minimum/maximum, schedule minute and midnight edges, both Mini and Pro shapes, overlapping modifier precedence, DST gap/fold, forward/backward wall-clock steps, long pauses, and one current-state reconciliation without replaying missed ticks.
- **Persistence failures:** inject directory creation, write, sync, rename, load, and permission errors through application APIs. Assert a server error, readiness state, no output from unpersisted settings, and preservation of the prior durable state.
- **API and UI contract:** run the canonical UI against the assembled server and simulated lamp with persisted state. Assert typed response values, invalid-type rejection, schedule editing, backup/restore, offline status, and recovery on desktop and mobile layouts.
- **Recovery and lifecycle:** exercise connection refusal, repeated disconnect/reconnect, maximum backoff, command coalescing, SIGTERM while transport I/O is blocked, timed-mode restart/expiry, and restart after malformed or future-version data.
- **Container hardening:** verify missing/invalid environment variables, unwritable /data, and operation with a read-only root filesystem, all capabilities dropped, and no-new-privileges. Keep these separate from host-network validation.

## Docker validation evidence

| Command or check | Exit/result |
| --- | --- |
| `docker buildx build --check --platform linux/amd64,linux/arm64 -f docker-controller/Dockerfile .` | 0; no warnings. |
| `HTTP_HOST=127.0.0.1 docker compose -f docker-controller/docker-compose.yml config --quiet` | 0. |
| `docker buildx build --platform linux/amd64 --load -t k7-controller:stage7-final-amd64 -f docker-controller/Dockerfile .` | 0; Linux AMD64 image built. |
| `docker buildx build --platform linux/arm64 --load -t k7-controller:stage7-final-arm64 -f docker-controller/Dockerfile .` | 0; Linux ARM64 image built. |

The AMD64 image was executed under emulation on Docker Desktop’s ARM64 Linux VM. ARM64 execution was native to that VM. Both offline container runs stayed healthy while the lamp endpoint was unavailable, ran as UID/GID 10001, and exited cleanly on SIGTERM. The ARM64 Compose service became healthy with host networking, persistent `/data`, and `restart: unless-stopped`; the test read UI/API assets, saved state across recreation, and observed health after restart. A sidecar in the Docker Linux network namespace made the host-network requests. Mac-host requests would not establish equivalent Linux host networking.

Reported image sizes were 31,223,879 bytes (AMD64) and 30,855,790 bytes (ARM64). In an additional offline ARM64 container check, Docker reported `Privileged=false`, no added capabilities, and UID/GID 10001. The process had zero effective and permitted capabilities; the default capability bounding set remained, and the root filesystem was writable.

No native Linux host/interface/routing test was available. No test establishes Ethernet default-route preservation, association/reconnection to the lamp AP, source binding over a real Wi-Fi interface, overlap handling, or host firewall behavior. Docker Desktop is not evidence for those requirements. Docker Scout’s vulnerability scan exited 1 because account login was required, so this audit has no CVE scan result.

## Findings

### AUD-TEST-01 — Parity evidence is too narrow for a parity or production claim

**Severity:** High — release blocker.

**Evidence:** `docker-controller/testdata/parity/esp32-golden.json` contains three fixtures. `tests/consumers/consumers_test.go:178-258` requires exactly three and checks selected outputs, not the full result for every feature combination. Provenance tests check a `source-derived` label and ESP32 source path; they do not establish firmware-generated expectations. `docs/docker-controller/feature-parity.md` still marks multiple items Planned, including lamp configuration read, channel limits/visibility, named profiles, Effective Today, warnings, and diagnostics. The final integration report also says full parity is not established.

**Impact:** Regressions or misunderstandings in modifier precedence, boundary behavior, model-specific channels, UI-visible state, and upstream behavior can pass while the implementation is described as ESP32-equivalent.

**Recommended remediation:** Expand fixtures for each applicable feature and interactions, both supported models, schedule boundaries, modifier precedence, and time-zone transitions. Record the upstream source commit, source locations, derivation steps, and expected values. Keep source-derived tests distinct from physical-firmware verification.

**Acceptance criteria:** Every applicable parity row has a reproducible test or is explicitly Not applicable with rationale; full-result assertions cover the required combinations; fixture provenance is reviewable; no full-parity claim is made until the matrix’s evidence supports it.

### AUD-TEST-02 — HTTP and canonical UI lack an assembled browser contract test

**Severity:** Medium.

**Evidence:** `docker-controller/internal/api/server_test.go:647-686` tests field presence using fake service results whose field values are all boolean `true`; `:690-783` checks payload forwarding to fakes. The final integration report records HTTP/static asset smoke checks, but no browser-driven test of the canonical UI against production application services and the simulated lamp.

**Impact:** The tests can pass when response values have the wrong type or meaning, when service state is not reflected in the UI, or when a desktop/mobile interaction is broken despite each route returning JSON.

**Recommended remediation:** Add an end-to-end browser test using the canonical `shared-ui/`, the assembled production server, persisted state, and a simulated lamp. Exercise representative schedule editing, preview/manual output, profiles or backup, offline indication, and recovery.

**Acceptance criteria:** The test drives actual UI controls and asserts rendered values and state transitions for online and offline cases on desktop and mobile layouts; it fails on wrong types, stale state, or an incompatible request/response.

### AUD-TEST-03 — Persistence failures are not tested through the application and are misclassified on some updates

**Severity:** Medium.

**Evidence:** `docker-controller/internal/app/app_test.go:36-44` has a store that can return a save error, but no test exercises that error. In `docker-controller/internal/app/services.go:142-164`, Lunar, Siesta, and Acclimation update failures are wrapped as invalid requests; the Seasonal branch follows the same pattern at `:168-170`. `Application.setPersistenceFailure` updates readiness at `docker-controller/internal/app/app.go:467-475`, but the ordinary settings update paths do not call it. Persistence tests cover successful atomic save and load/migration, not injected filesystem failures.

**Impact:** A valid user update that fails to persist can be reported as a client 400 instead of a storage 5xx/503, while readiness may remain healthy. Operators can mistake a storage outage for invalid input, and error handling is not proven to preserve the last valid state.

**Recommended remediation:** Separate validation errors from storage errors, centralize persistence failure reporting, and inject Save/Load/rename/disk-permission failures through application-level tests.

**Acceptance criteria:** A valid update with a failed save returns a server-side error, marks persistence/readiness unhealthy, does not publish the unpersisted output, and leaves the previous on-disk and in-memory state intact; recovery after storage returns is tested.

### AUD-TEST-04 — Missed ticks and system clock steps lack direct regression tests

**Severity:** Medium.

**Evidence:** Tests cover DST calculation (`docker-controller/internal/automation/engine_test.go:248`), expired timed-mode startup (`docker-controller/internal/app/runtime_test.go:118`), and stale queued-output rejection (`docker-controller/internal/app/app_test.go:304`). No focused test advances or reverses the injected wall clock across scheduler intervals and asserts that old commands are not replayed.

**Impact:** A system time correction, suspend/resume, or long scheduler stall could produce stale output or unexpected mode expiry without being caught by the current suite.

**Recommended remediation:** Use the deterministic clock to jump forward and backward across schedule changes, DST gaps/folds, timed-mode expiry, and delayed reconciliation. Assert the controller computes the current output once and never replays every missed tick.

**Acceptance criteria:** Reproducible tests prove the selected current output, mode expiration policy, next evaluation time, and non-replay behavior after each clock jump and delayed tick.

### AUD-HW-01 — Real lamp response and output semantics remain unverified

**Severity:** High — release blocker for hardware compatibility and unattended use.

**Evidence:** The final integration report states no K7 Mini/Pro or firmware was physically tested; actual output application, model framing, ACK meaning, and recovery after power loss remain unknown. Controller status correctly leaves acknowledgements unverified. The TCP simulator cannot establish these hardware behaviors.

**Impact:** A valid TCP exchange may not mean the lamp applied the intended output. Restart or outage behavior could leave brightness unknown or unexpected.

**Recommended remediation:** After separate approval, run the hardware acceptance plan below on an isolated bench with exact lamp model and firmware recorded. Begin with observation/read operations and validate bounded transient output before considering any storage-writing command.

**Acceptance criteria:** Both Mini and Pro are tested on recorded firmware; read framing and state are verified; each low-level transient output is independently observed and reconciled; outage, restart, and timed-mode recovery are measured; persistent writes are either avoided or explicitly approved and read back; unresolved behavior remains documented as unverified.

### AUD-NET-01 — Native Linux host networking and Wi-Fi route behavior are unvalidated

**Severity:** High — deployment release blocker.

**Evidence:** The final integration report explicitly states Docker Desktop did not validate native Linux host networking, Ethernet default route, Wi-Fi source binding, AP subnet conflicts, or firewall behavior. The deployment uses `network_mode: host`.

**Impact:** The controller may bind correctly in Docker Desktop and still fail to reach the lamp or expose the UI only on Ethernet on a real Linux host. A Wi-Fi route could also interfere with the host’s default route.

**Recommended remediation:** Execute the native Linux validation below on a Debian/Ubuntu host or VM with separate Ethernet and lamp-facing Wi-Fi interfaces, first using an isolated mock endpoint. Record interface addresses, routes, source selection, bind behavior, and recovery. Do not substitute Docker Desktop results.

**Acceptance criteria:** HTTP is reachable from the intended LAN address and not unintentionally from the Wi-Fi address; Ethernet remains the default route; route lookup to the lamp subnet selects Wi-Fi and the configured source; overlap cases fail clearly or use an explicit host route; network restart/reassociation recovers without container restart; a mock endpoint confirms traffic source/interface.

### AUD-SEC-01 — Unauthenticated control API needs an enforceable access boundary

**Severity:** High.

**Evidence:** `docker-controller/README.md:113-120` correctly identifies the API as unauthenticated and recommends host firewall restriction. Compose uses host networking and binds the HTTP listener to `HTTP_HOST`; no authentication or firewall configuration is supplied or tested.

**Impact:** Any client that can reach the bound port can use lighting controls and configuration APIs. A mistaken LAN bind or permissive firewall exposes control to untrusted clients.

**Recommended remediation:** Provide a concrete firewall policy for the supported host platforms or a tested network-segmentation procedure. Limit TCP access to explicitly trusted LAN clients and keep the listener off the lamp-facing interface where possible.

**Acceptance criteria:** A documented Debian/Ubuntu rule set permits an authorized LAN client, denies an untrusted LAN client and the lamp-facing interface, and does not expose the port through a router; the rule set is verified on native Linux.

### AUD-REL-01 — Builder and runtime base refresh/security evidence are not release-ready

**Severity:** High — release blocker.

**Evidence:** `docker-controller/Dockerfile:3` uses `golang:1.22.12-bookworm`; Go 1.22 is outside its supported release window at this audit date. Line 25 uses the historical point tag `debian:12.9-slim`; neither base reference is digest-pinned. The Go module declares no third-party module requirements, so the primary dependency refresh/pinning gap is the base images. No repeat-build comparison or build provenance artifact was produced. Docker Scout could not complete its CVE scan because login was required.

**Impact:** Builds can inherit an outdated toolchain or frozen base packages, and there is no independent vulnerability result or documented refresh cadence. A successful build is not evidence that the image is free of known vulnerabilities.

**Recommended remediation:** Move to a currently supported Go toolchain and a maintained runtime base; pin immutable digests for reproducibility and define scheduled digest refreshes. Run a vulnerability scan in an available authenticated or offline-capable release pipeline.

**Acceptance criteria:** The selected toolchain is within official support; runtime package versions and image digests are recorded; a clean build and vulnerability report are attached to the release candidate; a second clean build from the same pinned inputs reproduces the recorded binary/image digests or documents any nondeterministic metadata; a recurring update process is documented.

### AUD-REL-02 — Built artifacts do not identify their source revision

**Severity:** Medium.

**Evidence:** `cmd/k7-controller/main.go:26` defaults the executable version to `dev`; the Dockerfile builds with `-buildvcs=false` and defines no version/commit build arguments or OCI labels. API tests expect the Git field to be `unknown`.

**Impact:** An operator cannot reliably map a running image to the audited commit or distinguish a rollback from a newer build, weakening incident response and reproducibility.

**Recommended remediation:** Inject semantic version, full source commit, and build date at build time; publish OCI source/revision/version labels and expose the same immutable identity through the version endpoint and startup logs.

**Acceptance criteria:** A built image and running endpoint report the exact commit and release version; image labels agree; rebuilding the same source records its toolchain and base digests.

### AUD-DEPLOY-01 — Host setup and troubleshooting guidance is incomplete

**Severity:** Medium.

**Evidence:** `docker-controller/README.md:91-120` describes desired routes and firewall policy in prose but gives no NetworkManager/netplan/systemd-networkd configuration or firewall commands. There is no dedicated troubleshooting guide in the audited docs tree. Proxmox USB Wi-Fi passthrough and VM route setup are not documented.

**Impact:** Operators must invent network-manager and firewall configuration for a safety-relevant host-network deployment. Differences in default-route metrics, DHCP, interface names, and USB passthrough can cause loss of lamp connectivity or home-network exposure.

**Recommended remediation:** Add tested examples for at least one supported Debian/Ubuntu host setup and one Proxmox VM arrangement, with interface names discovered at runtime, route metrics, reconnect behavior, firewall rules, and diagnostic commands. Add troubleshooting for bind errors, subnet conflict, missing route, permissions, and offline lamp.

**Acceptance criteria:** A new operator can configure Ethernet plus dedicated Wi-Fi without guessing, verify default and lamp routes, apply firewall controls, and diagnose each listed failure using the documented commands on a clean target host.

### AUD-DEPLOY-02 — Backup, restore, upgrade, and rollback procedures are underspecified

**Severity:** Medium.

**Evidence:** `docker-controller/README.md:58-62` says to preserve and back up the data directory but gives no restore or consistency procedure. Lines 141-144 only say to obtain new source/image and run `docker compose up -d --build`; Compose pins the local tag `k7-controller:local` and does not identify a source revision to return to. The application has backup and restore APIs, but these are not an operational runbook.

**Impact:** An upgrade can replace the locally built image without a proven path back to a known version; an operator may have a data copy that is inconsistent or cannot be restored after schema change.

**Recommended remediation:** Document application-consistent backup/export, stopped-service `/data` backup, restore to a fresh data directory, versioned image/source selection, migration checks, and rollback of both image and data.

**Acceptance criteria:** A clean-host exercise backs up a configured controller, upgrades, restores to an isolated instance, and rolls back to the prior image and compatible data without losing schedule, profiles, timed state, or controller settings.

### AUD-DOC-01 — README validation section is stale

**Severity:** Low.

**Evidence:** `docker-controller/README.md:148-154` says the executable and HTTP handlers are not present and that the image cannot be built. They are present at this audited commit, and both images were built.

**Impact:** Operators and future reviewers receive contradictory project status and can mistake an old phase note for current instructions.

**Recommended remediation:** Replace the phase-era note with current automated validation evidence and the explicit remaining native Linux/hardware limitations.

**Acceptance criteria:** The README accurately describes the integrated executable, how to run safe offline checks, and which deployment/hardware validations remain open; no statement says current components are absent.

### AUD-PKG-01 — Build context includes Go tests and test fixtures

**Severity:** Low.

**Evidence:** Root `.dockerignore:3-5` re-includes all of `docker-controller/**`, and `Dockerfile:13` copies the whole module into the build stage. The ignore file excludes `packaging_test.py` and generated build/data paths but not Go `_test.go` files or `testdata/`. The packaging regression test checks that `packaging_test.py` is excluded but does not assert exclusion of Go tests.

**Impact:** Test sources and fixtures are sent to the build daemon and included in build cache even though they are not needed to compile the runtime binary. This increases context and cache contents and makes the stated minimal-context intent inaccurate; they do not appear in the final runtime image.

**Recommended remediation:** Exclude Go test files and test fixtures from the Docker context or narrow the build-stage copies to production inputs, while retaining test execution outside the image build.

**Acceptance criteria:** A BuildKit context inspection proves required module/UI/preset inputs are present, secrets and generated files remain absent, and `_test.go` plus testdata are absent; both architecture builds still pass.

### AUD-REL-03 — Runtime image does not carry the project license notice

**Severity:** Low — required before image distribution.

**Evidence:** Root `LICENSE` exists, but `Dockerfile:27-33` copies the executable, time zone/certificate files, UI, and preset catalogs without copying the repository license or adding OCI source/license labels.

**Impact:** A distributed image can omit the upstream MIT license and copyright notice from the artifact that contains the controller and reused assets.

**Recommended remediation:** Include the appropriate license/notice files in the image and identify source/revision with OCI metadata; confirm any separately licensed bundled assets are attributed as required.

**Acceptance criteria:** Image inspection finds the applicable license and attribution notices at a documented path, and the image metadata identifies the repository and audited source revision.

### AUD-SEC-02 — Runtime can use a tighter filesystem and capability policy

**Severity:** Low.

**Evidence:** The process runs as UID/GID 10001, is not privileged, and had zero effective/permitted capabilities in the audit container. Compose does not set `cap_drop`, `read_only`, or `no-new-privileges`; Docker inspection showed a default capability bounding set and writable root filesystem.

**Impact:** A compromised process has more container filesystem and capability surface than the application appears to need, although the non-root effective capability set reduces this risk.

**Recommended remediation:** Test `cap_drop: [ALL]`, `security_opt: [no-new-privileges:true]`, and a read-only root filesystem with only required writable paths mounted or tmpfs-backed.

**Acceptance criteria:** Offline startup, health, UI access, persistence, upgrade, and graceful shutdown all pass with no added capabilities, no-new-privileges, and a read-only root filesystem.

## Release blockers

Before calling the image production-ready or claiming full feature parity, close or explicitly accept:

- AUD-TEST-01 — parity evidence and remaining Planned features.
- AUD-HW-01 — real lamp output, acknowledgement, and recovery semantics.
- AUD-NET-01 — native Linux host networking and Wi-Fi validation.
- AUD-SEC-01 — enforceable LAN access restriction for the unauthenticated API.
- AUD-REL-01 — supported/pinned bases and vulnerability scan.
- AUD-REL-02 — source-identifiable build artifacts.
- AUD-REL-03 — license and attribution notice in the distributable image.
- AUD-DEPLOY-02 — proven backup, upgrade, and rollback procedure.

The remaining Medium and Low findings should be completed before broad distribution or assigned owners and due dates.

## Reproducible native Linux validation commands

These commands validate Linux host networking and offline application binding without opening a TCP connection to the physical lamp. Use an actual assigned Ethernet address for `HTTP_HOST`. `ROUTE_PROBE_IP` is only used for route lookup; `ip route get` does not transmit a packet. Keep the application endpoint at loopback port 1 for the offline run. Do not set `K7_HOST` to the lamp during this procedure.

Run on the native Debian/Ubuntu host from the repository checkout:

```sh
cd /path/to/k7-led-controller/docker-controller
export HTTP_HOST="<assigned Ethernet LAN address>"
export HTTP_PORT=8080
export DATA_PATH="$(pwd)/data"
export K7_HOST=127.0.0.1
export K7_PORT=1
export K7_BIND_IP=
export WIFI_SOURCE_IP="<assigned lamp-facing Wi-Fi address>"
export ROUTE_PROBE_IP="<lamp AP address>"

ip -br link
ip -br addr
ip route show default
ip -4 route get "$ROUTE_PROBE_IP"
ip -4 route get "$ROUTE_PROBE_IP" from "$WIFI_SOURCE_IP"

sudo install -d -o 10001 -g 10001 "$DATA_PATH"
docker compose config --quiet
docker compose up -d --build
docker compose ps
docker compose exec -T k7-controller /usr/local/bin/k7-controller healthcheck
curl -fsS "http://$HTTP_HOST:$HTTP_PORT/health/live"
curl -fsS "http://$HTTP_HOST:$HTTP_PORT/health/ready"
curl -fsS "http://$HTTP_HOST:$HTTP_PORT/api/controller/status"
curl -fsS "http://$HTTP_HOST:$HTTP_PORT/"
docker compose logs --tail=100 k7-controller
docker compose down
```

Acceptance for this offline procedure: the default route remains on Ethernet; route lookup to the lamp subnet selects the dedicated Wi-Fi interface and the configured source; the application is healthy with the lamp endpoint intentionally unavailable; persistent storage is owned by UID/GID 10001; and an authorized second Ethernet client can reach the HTTP endpoints. Repeat the client check from the Wi-Fi side and verify it cannot reach the HTTP listener unless explicitly intended.

This procedure does not prove TCP communication over Wi-Fi. To validate that path without a lamp, use a controlled mock TCP server on an isolated lamp-facing test network and set `K7_HOST`/`K7_PORT` to that server. Capture the source address and destination at the mock server. Native Linux host route tests and mock tests must be reported separately from physical-lamp validation.

## Hardware acceptance criteria

Only perform these steps after separate explicit approval for hardware testing:

1. Use a supervised bench setup with no livestock exposed to test output. Record lamp model, hardware revision, firmware version, controller commit, host OS, interface addresses, and test configuration.
2. Save an application backup and record the lamp’s initial readable configuration/output. Do not begin with a schedule write or an undocumented command.
3. Validate read response framing and model-specific fields. Treat TCP delivery or drain completion as transport evidence only; record acknowledgement only when the protocol response and physical result support it.
4. Apply only an approved, bounded, low-intensity transient output. Observe each applicable channel independently and verify configured master/channel limits. Stop immediately on any mismatch or unexplained full-intensity output.
5. Test Wi-Fi/AP loss, lamp power cycle, controller restart, and host restart in a staged sequence. Verify the controller recomputes current desired output after recovery and does not replay stale ticks or commands.
6. Exercise timed mode expiry and representative overlapping modifiers using the deterministic schedule. Confirm actual lamp output and restoration behavior against recorded expectations.
7. Avoid persistent schedule writes unless separately approved. If approved, perform the minimum necessary write count, read back the schedule, compare it with the backup, and document the observed write semantics.
8. Repeat for K7 Mini and K7 Pro on each claimed firmware version. A result for one model or firmware does not establish compatibility for another.
9. Preserve logs, packet captures where permitted, observed output measurements, before/after backups, and every discrepancy. Any unexpected command result, output, or persistence change blocks progression to unattended use.

Passing this plan can support a documented hardware result for the exact tested model/firmware and setup. It does not establish full ESP32 feature parity or production readiness by itself.
