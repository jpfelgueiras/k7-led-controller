# Stages 4–7 Integration Report

**Branch:** `feature/docker-controller`

**Approved pre-integration baseline:** `8ddce9968ec732cfeaff92065b4a719b525a7bc3`

**Task 06 application assembly commit:** `729ead3aedfe0ad846bd0c2cc2baf177f1ffbab5`
**Independent-audit recommendation:** **GO for independent audit**. This is not a production-readiness or hardware-parity approval.

## Executive result

Stages 4.1–4.3, Stage A, Task 06, Stage B, and the available Stage C checks were completed on the coordinator branch. All five workstreams were independently checked at the user-approved tips before integration; their original branches and reports were preserved. The integration used cherry-picks of implementation, remediation, and report commits and skipped duplicate baseline commits.

The final Go application, production transport, deterministic automation, web API, persistence and packaging passed module checks, race tests, production consumer tests, Dockerfile checks, both architecture builds, and safe lamp-offline Docker Desktop runtime checks. Persistent schedule data survived container replacement. No physical aquarium lamp was contacted.

The result is suitable for independent code and evidence audit. It is not approved for unattended aquarium deployment: no physical lamp/model/firmware validation or native Linux host-network validation has occurred, unresolved ESP32 task/API Lunar transition races remain, and the LAN control API has no authentication.

## Approved workstream references and independent pre-merge verification

At pre-merge inspection each worktree was clean and its HEAD matched the approved reference:

| Workstream | Verified HEAD | Reported implementation scope |
| --- | --- | --- |
| `docker/transport` | `b834bb73f295883a84005d80a3b5c24da3669b84` | serialized TCP transport and cancellation/framing remediation |
| `docker/automation` | `d716342bc0e05802c0a8bc8afe214bb7d0945f22` | deterministic evaluator, Lunar state and validation remediation |
| `docker/web-api` | `92518b3bfd4457c062b4f9d84747ce34960c6ebe` | shared UI API and final snapshot-validation fix |
| `docker/packaging` | `cfe7662728fc88f3170037462a813d97f430ae30` | Dockerfile, Compose, BuildKit filtering and local asset packaging |
| `docker/tests` | `2ca5b770ee397199bcfefa8002205d74a0e6f64e` | simulator, fixtures and post-integration test plan |

Fresh vet, uncached test, race-test and build commands passed on all five worktrees before integration. Tests imported the expected local packages; the test workstream at that point still lacked production consumers, which were added in Stage A. Four worktrees had forked before the exact approved coordinator commit, and packaging had a different merge base; their approved shared files matched by content. Integration cherry-picked only workstream commits, avoiding duplicate baseline history.

## Commit history

### Workstream integration on the coordinator

The following coordinator commits preserve the workstream sequence and reports; short hashes are shown as Git identifies them in this repository:

- **Transport:** `6dd7bc0e54738f0047ff40277cdde3c6998a5334` implementation, `d864b0d2056fcf8c13300c4ce2b31062c8642395` report, `e5366bb10dacdc0c47ebec6fc59fa49800d82e9d` cancellation/framing remediation, `3bc454ecfa89024aa50a04e8bf78a880733456aa` remediation report.
- **Automation:** `a29deb2c07befa79be6b770cbf523248caab5600` implementation, `d91379bbd6310607e41b0cb41edae82601b3694a` report, `dc6366fdb8735dbbd2eb080b6f902c249990e419` Lunar/intensity remediation, `18d7f759fce2f01ad93fb33166851665c14e8d87` remediation report.
- **Web API:** `9d2cf18b36aacda2d89b4ec2924a6844d7adff8a` implementation, `ddac1792e48fef935ddbe65ae6df59d65f9535c3` report, `7b90b604e2950704d27859344e688ab6aeb73f02` health endpoints, `a015523cbe3c5bdd8f8d6da9c93275401ef777fd` report, `1adeb4aed7cf95a8586b368c0363cc93b5848d94` snapshot validation, `7b53a1b535dcedb5a82c9ef53f6d07bd412ca2b8` report, `b51d05493489a9a49039a26b533856cda4a19434` report correction.
- **Packaging:** `6007f34ac603557fdf2fdb7c619cea933f5e2aaf` implementation, `5a59eafea038cc2915ca2e074e031ddc51844009` report, `e46a32a4aeb8b0413cc7c5eba834ca9a0ba4fa30` offline assets, `2e0d46ffd4210893b9f635f76dd6205ac7b6e837` report, `1c4eb9158a427a51766ac3050ed9bb92bacf2b8d` BuildKit filtering tests, `7464164f667ac5c6e65900a681968ce701300e37` daemon validation report.
- **Test harness:** `b1ef5ff8bc88919ada45cd2780139fae5be87f8c` simulator/fixture harness, `1b2ec26d5b8a55f3976562a52a0b4b0733efb9e2` report, `fc165b16e2521598776239d4500e5c2a0f3e45d5` consumer-harness remediation, `888da4954b2807fd594a0e93850f958e02d7945b` report, `5478a2117969a4cdbcf9a5121d6dca0582748552` post-integration plan, `bc5fae24a23fc41f8ff4a0774ab6735de6e2cf1b` report link.
- **Stage A consumers:** `a6e97569f993ae4ff9d3d4d4485521cd7a5681f1` added production transport, automation-fixture, API and blocked-I/O consumers before Task 06.
- **Task 06 assembly:** `729ead3aedfe0ad846bd0c2cc2baf177f1ffbab5` adds the executable, application/services/reconciler, persistence and runtime regression tests.

The earlier coordinator contract baseline remains `8ddce9968ec732cfeaff92065b4a719b525a7bc3`. The backup ref `backup/stage4-preintegration` preserves the pre-integration tree. Original workstream branches were not rewritten or deleted. No push, release, upstream merge, image publication, or hardware command occurred.

## Integrated implementation

- `cmd/k7-controller` loads and validates the approved runtime configuration, prepares `/data`, assembles the app and packaged assets, binds the required HTTP address, serves health/API/UI routes, supports the liveness `healthcheck` subcommand, and handles SIGINT/SIGTERM.
- `internal/app` adapts shared UI services, composes transport and automation, keeps health snapshots in memory, starts while the lamp is absent, serializes and coalesces current output work, discards stale queued generations, reconciles after reconnect, and does not infer a lamp ACK.
- `internal/persistence` writes snapshots atomically with mode `0600`, migrates the legacy unversioned snapshot, rejects future schema versions, and preserves the last valid schedule when a lamp response returns `ErrIncompleteSchedule`.
- New installations keep `ScheduleKnown=false`; no synthetic full-brightness or zero schedule is pushed. A valid persisted schedule remains eligible for reconciliation after an incomplete lamp read.
- Timed modes persist an absolute expiry and clear/save expired state on recovery. Lunar automatic/manual scheduler state and explicit Lunar one-shot start/stop use the approved runtime flags and decision table; unresolved firmware task races are not modeled as deterministic outcomes.
- API/status JSON preserves desired, attempted, acknowledged and unknown distinctions. A write/drain never establishes ACK evidence. Fixed channel arrays serialize as numeric JSON arrays, not base64.
- Docker packages canonical `shared-ui`, local community presets and the built-in preset catalog. Compose uses host networking, required `HTTP_HOST`, UID/GID 10001, `/data`, restart policy, 20-second stop grace, and liveness-only health checks.
- The application/reconciler implementation is consolidated in `internal/app`; the proposed standalone `internal/reconcile` package was unnecessary. No existing Arduino, Android, PC Bridge, or canonical `shared-ui` implementation source was changed.

## Stage A — production component consumers

`docker-controller/tests/consumers` exercises the production transport against the loopback simulator for 0/1/23/24 rows, malformed/oversized frames, disconnect recovery, and command/status behavior. It runs the production automation evaluator against all three permanent source-derived golden fixtures and covers deterministic evaluation, Lunar activation, one-shot start/stop and Manual scheduler-derived Lunar. It exercises production HTTP handlers and health/status during a real blocked transport read, including offline/unknown state and conservative ACK reporting.

The complete Stage A run passed **282 tests across seven packages**. The repeated focused transport race command passed **100 executions** (`-race -count=20`) across cancellation ownership, cancellation/deadline interaction, fragmented response, serialization/status and canceled queued-command cases. The post-integration plan now points to the actual test/package paths.

## Stage B — assembled application

The integrated tests cover:

- process startup with an unavailable loopback lamp, live/ready API and built-in healthcheck;
- schedule push, persisted restart, and ESP32/PC Bridge schema-1 backup import/export, including Lunar one-shot restore;
- incomplete lamp response preserving persisted schedule, with no schedule invention on a fresh install;
- health/status responsiveness while lamp read or output write is blocked;
- reconnect after a mid-body simulator disconnect, current-output reconciliation and no persistent `ALL_SET` schedule write;
- expired Feed/Maintenance state being cleared and persisted, followed by current schedule output rather than stale timed output;
- superseded queued output being dropped rather than replayed;
- SIGTERM readiness transition, bounded HTTP shutdown and process exit.

The actual executable process test builds and launches `k7-controller` with an isolated temporary data directory and closed loopback lamp port, pushes a schedule, stops the process, restarts it, and confirms persistence. `go test -race` passed for app, command and persistence packages and the full module race gate passed.

## Stage C — packaging and Docker Desktop validation

Verified commands and results:

- `python3 packaging_test.py` — **5 passed**.
- `docker buildx build --check --platform linux/amd64,linux/arm64 -f docker-controller/Dockerfile .` — **passed, no warnings**.
- `HTTP_HOST=127.0.0.1 docker compose -f docker-controller/docker-compose.yml config --quiet` — **passed**. Compose/runtime contract tests also reject missing `HTTP_HOST`.
- `docker buildx build --platform linux/amd64 --load -t k7-controller:stage7-final-amd64 -f docker-controller/Dockerfile .` — **built**, image inspected as `linux/amd64`, image ID `sha256:098babada8012f060e731bccb98aec7710c583b04feac5b9d6939b1fd9d68277`.
- `docker buildx build --platform linux/arm64 --load -t k7-controller:stage7-final-arm64 -f docker-controller/Dockerfile .` — **built**, image inspected as `linux/arm64`, image ID `sha256:ba551ade70141fe17e6d25fe03409c665be11bbdad86092507b82a93d54ab980`.
- Both images ran with HTTP bound to loopback and lamp set to `127.0.0.1:1`; healthcheck succeeded and lamp status was disconnected while live/readiness remained healthy. The AMD64 container reported `x86_64` under emulation on the ARM64 Docker Desktop Linux VM. ARM64 reported `aarch64` on that ARM64 VM. These distinguish emulated AMD64 execution from ARM64 execution; neither is a native Linux host validation.
- The ARM64 Compose service became healthy as UID/GID `10001:10001`; live, ready, status, static CSS, mobile UI, built-in presets and community presets returned HTTP 200 while the lamp was unavailable. The UI/API reported ACK unverified and output unknown.
- A valid 24-row schedule was posted. It and numeric manual channels survived removal/recreation of both a direct ARM64 container using the same volume and the Compose container using the same bind-mounted data directory. `controller.json` was owned by `10001:10001`, mode `0600`.

Docker Desktop’s host-network tests used a curl sidecar in the Docker Linux network namespace; direct Mac-host requests are not equivalent to Linux host networking. No native Linux host/interface/routing test was available. No image was pushed or published.

## Final code gates

Executed after Task 06 code changes on the coordinator tree:

- `make check` — passed gofmt validation, `go vet ./...`, all module tests and executable build.
- `make test-race` — passed across command, API, app, automation, config, domain, persistence, transport, consumers, parity, simulator and test-support packages.
- `go test -race -count=20 ./internal/transport -run 'TestReadStateCancellationReleasesCommandOwner|TestReadStateDeadlineCancellationIsNotOverwritten|TestReadStateHandlesFragmentedTCPResponse|TestConcurrentCommandsAreSerializedAndReportNoAckConfidence|TestCanceledQueuedCommandDoesNotReachLamp'` — **100 passed**.
- `git diff --check` — passed before integration commits and is rerun for the final documentation commit.
- Host Go was `go1.27.5 darwin/arm64`; Docker builder used the Dockerfile’s Go `1.22.12-bookworm` toolchain for Linux builds.

## Remaining defects, limitations and risks

1. **Hardware and protocol:** No K7 Mini/Pro or firmware was physically tested. Model echo framing, actual output application, lamp behavior after host/controller/lamp power loss, and ACK meaning remain unverified. `acknowledgements_verified` stays false and physical output stays unknown after a write.
2. **Native Linux networking:** Docker Desktop validated the container in its Linux VM. It did not validate host networking on a native Linux installation, Ethernet default-route preservation, real Wi-Fi source binding, AP subnet conflicts, or host firewall behavior.
3. **Lunar concurrency:** ESP32 task/API paths can race while starting/stopping Lunar, Feed, Maintenance and Ramp. The controller implements source-visible steady-state precedence; no deterministic winner is claimed for the firmware’s asynchronous transition races. Physical behavior remains unverified.
4. **API security:** The LAN API has no authentication. Bind only to a trusted LAN address and apply host firewall/access controls; do not expose it to the Internet.
5. **Feature parity:** Several rows remain Planned in `feature-parity.md` (including complete UI warning/Effective Today parity, full preset/profile semantics, and setup-portal applicability). Automated parity fixtures cover only the recorded cases. Full ESP32 feature parity is not established.
6. **Optional telemetry/integrations:** `/api/wifi/signal` is explicitly unavailable (503) because the controller does not own host Wi-Fi telemetry. No MQTT, multiple-lamp support or external monitoring was added.
7. **Release hardening:** Image tags use versioned base-image tags but the Dockerfile does not pin them to digest; no release metadata or published image exists.

## Recommendation

**GO for independent audit** of the integrated code, tests, and documented evidence. **NO-GO for production aquarium deployment or a full-parity claim** until the independent audit is accepted and a separately approved validation plan completes native Linux host networking and physical lamp/model/firmware testing. The application remains unauthenticated on the LAN and leaves actual lamp output unverified.
