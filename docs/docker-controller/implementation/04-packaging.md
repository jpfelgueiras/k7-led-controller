# Workstream 04 — Docker and Deployment Packaging

## 1. Executive Summary

- **Assigned workstream:** 04, Docker and Deployment Packaging.
- **Objective:** package the separate Go Linux controller using the approved executable, environment, health, persistence and host-network contracts; document safe deployment.
- **Implementation status:** **Partially Complete.** Packaging artifacts and deployment instructions are committed. Compose syntax has been checked and the existing module tests pass. The controller executable is not yet present, so an image build and runtime acceptance checks have not been completed.
- **Delivered:** multi-stage Dockerfile, Linux Compose service, environment example, Docker build ignore rules and deployment guide. The service is configured to run as UID/GID 10001, mount persistent data at `/data`, bind HTTP to a required host LAN address under host networking, restart automatically, and use the specified liveness command and timings.
- **Original scope versus delivered scope:** all five assigned files were created. The task’s final image build and live checks were explicitly integration-dependent; they remain pending task 06. No application behavior was implemented and no runnable image is claimed.

## 2. Implementation Details

### Architecture and design

The Dockerfile builds the existing Go module as a static Linux executable in a Go 1.22.12 Bookworm stage, then places it in a Debian 12.9 slim runtime stage. BuildKit target arguments select Linux AMD64 or ARM64. The runtime declares `USER 10001:10001`, `/data`, and an exec-form entry point at `/usr/local/bin/k7-controller`; exec form makes the controller PID 1 and allows Docker signals to reach it directly. The image includes timezone data and CA certificates.

Compose uses Linux `network_mode: host` and does not declare port mappings. It requires `HTTP_HOST` at interpolation time so a missing value cannot silently expose the service on every interface. It passes only the approved application settings, fixes `DATA_DIR` at `/data`, bind-mounts a configurable host directory (`DATA_PATH`, default `./data`), and configures restart and graceful-stop periods. The health command and interval, timeout, start period and retry count match the runtime contract.

The host data directory is a bind mount rather than a newly-created named Docker volume. The README instructs the operator to set its ownership to UID/GID 10001, avoiding a root-owned empty named volume that the unprivileged process could not write. The operator retains the directory across container replacement.

### Runtime and deployment behavior represented by the package

`.env.example` contains contract variable names and defaults. `HTTP_HOST` is intentionally blank and required; operators must replace it with a specific unicast IP assigned to the host. Compose fails validation if it is blank. The application remains responsible for validating address syntax, binding the address and checking `/data` write access.

The README documents Linux-only host networking, Ethernet default-route expectations, host-managed lamp Wi-Fi, `K7_BIND_IP` as source selection rather than route selection, overlap between the home and lamp subnets, firewall restrictions for the unauthenticated control API, offline runtime, data backup and upgrade steps. It does not configure routes, forwarding, NAT or Wi-Fi.

### Reuse and dependencies

No upstream runtime source was copied or modified. Packaging follows the approved Go 1.22 separate-controller architecture and consumes the runtime contract in `interface-contracts.md`. No Go modules or application dependencies were added. Dockerfile base images use fixed version tags (`golang:1.22.12-bookworm`, `debian:12.9-slim`); image digests are not pinned.

## 3. Files Created and Modified

The implementation commit created these five assigned files; it modified or deleted no other files:

| File | Purpose |
| --- | --- |
| `docker-controller/Dockerfile` | Multi-stage Linux build, runtime files, UID/GID 10001, `/data`, port metadata and foreground entry point. |
| `docker-controller/docker-compose.yml` | Host networking, contract environment, persistent bind mount, restart policy, 20-second stop grace, liveness health timings. |
| `docker-controller/.env.example` | Documented application values and Compose-only `DATA_PATH`; required `HTTP_HOST` left for operator configuration. |
| `docker-controller/.dockerignore` | Excludes local environment files, data, build output, logs and Git metadata while retaining `.env.example`. |
| `docker-controller/README.md` | Linux setup, configuration, permissions, routing, firewall, offline operation, upgrade and validation limitations. |

There are no classes, Go functions or component interfaces in this workstream. Relevant implementation contracts and future integration code are in `docker-controller/internal/config/config.go`, `docker-controller/cmd/k7-controller/main.go` (not yet present), and `docs/docker-controller/interface-contracts.md`.

## 4. Requirements Traceability

| Task requirement | Status | Relevant files | Supporting tests/evidence | Outstanding limitations |
| --- | --- | --- | --- | --- |
| Multi-stage, reproducible build with pinned bases where practical | **Partially satisfied** | `Dockerfile` | Static review; build command cannot find the missing `cmd/k7-controller` package. | Version tags are fixed but not digest-pinned; successful reproducible image build has not been demonstrated. |
| Non-root foreground runtime; target AMD64 and ARM64 where supported | **Partially satisfied** | `Dockerfile` | Static `USER 10001:10001`, static cross-build args, exec-form `ENTRYPOINT`. | No image exists yet to inspect effective UID, architecture binaries, or signal behavior. Other targets are undeclared. |
| Persist `/data` across replacement for UID/GID 10001 | **Partially satisfied** | `Dockerfile`, `docker-compose.yml`, `.env.example`, `README.md` | Compose config confirms bind mount to `/data`; README gives ownership command. | Persistence and write access were not exercised in a container. Host path must be prepared with correct ownership. |
| Restart policy and at least 20-second stop grace | **Satisfied in configuration** | `docker-compose.yml` | `docker compose config` output shows `unless-stopped` and `20s`. | Actual graceful SIGTERM completion awaits executable integration. |
| Liveness-only health command and exact Docker timings | **Satisfied in configuration** | `docker-compose.yml`, `README.md` | Compose output shows `CMD ... healthcheck`, 30s interval, 3s timeout, 20s start period, 3 retries. | Endpoint/JSON behavior and lamp-offline health were not run because executable/handlers are absent. |
| Compose config valid; web server exposed only as documented | **Partially satisfied** | `docker-compose.yml`, `README.md` | `docker compose config` passed with a test `HTTP_HOST`; no published port is configured. Missing `HTTP_HOST` correctly makes config fail. | Validation was against Docker Compose Desktop on macOS, which does not establish Linux host-network runtime semantics. Actual host address binding awaits app integration. |
| Offline, host-managed Wi-Fi, Ethernet default route, source IP, subnet collision and firewall guidance | **Satisfied as documentation** | `README.md` | Manual review against approved `networking.md` and `risk-assessment.md`. | Host-specific network configuration still needs operator validation; route commands were documented, not executed. |
| No privileged mode, Docker socket, unnecessary capabilities, Wi-Fi/routing/NAT management | **Satisfied in package** | `docker-compose.yml`, `Dockerfile`, `README.md` | Static review: no privileged setting, capabilities, Docker socket, route setup, forwarding or NAT. | None identified for this packaging scope. |
| No credentials, image publishing or release | **Satisfied** | All assigned files | Static review; no publishing command was run. | None. |
| Physical lamp validation | **Not applicable to this workstream** | — | No lamp connection or command was made. | Hardware checks remain separately authorized and are not packaging acceptance evidence. |

## 5. Interface Contracts

### Interfaces consumed

Packaging consumes the process and environment contract from `interface-contracts.md`; it does not implement a Go interface. The application executable must be `/usr/local/bin/k7-controller`, accept normal foreground invocation, and accept the `healthcheck` subcommand. The latter must probe the configured `/health/live` endpoint with a two-second request timeout and return success only for HTTP 200 with JSON `status: "live"`.

Compose passes these application variables: `TZ`, `K7_HOST`, `K7_PORT`, `K7_BIND_IP`, `K7_CONNECT_TIMEOUT`, `K7_RESPONSE_TIMEOUT`, `HTTP_HOST`, `HTTP_PORT`, `DATA_DIR=/data`, and `LOG_LEVEL`. Defaults match the approved config contract except `HTTP_HOST`, which has no default and is required. `DATA_PATH` is Compose-only and selects the host side of the persistent bind mount.

### Expected runtime properties

- The process binds only the configured `HTTP_HOST:HTTP_PORT`; host networking supplies the host network namespace. The operating system confirms that the IP is locally assigned.
- `/data` must be writable by UID/GID 10001. The config contract creates a missing directory with mode `0750` but does not repair ownership of an existing host mount.
- Docker health tests liveness only. Lamp reachability and readiness do not determine Docker health.
- Compose allows 20 seconds for signal shutdown; the process contract requires worker shutdown and HTTP shutdown within its own 15-second bound.
- Network routes, Wi-Fi credentials and physical interface configuration remain host responsibilities.

### Error behavior, deviations and dependencies

Compose rejects an unset or empty `HTTP_HOST`. Runtime validation, bind errors, persistent-storage failures, health response semantics and shutdown errors are application responsibilities and cannot be verified from this package alone. There are no intentional contract deviations. Required cross-workstream dependency: task 06 must provide the executable, config loading, HTTP health handlers and shutdown lifecycle before image build and runtime validation. Transport integration is needed for lamp diagnostics, but not for application liveness.

## 6. Testing and Validation

Commands run during implementation:

| Command | Result |
| --- | --- |
| `docker compose version` | Docker Compose `v2.39.4-desktop.1` available. |
| `HTTP_HOST=192.168.1.25 docker compose -f docker-compose.yml config` (from `docker-controller/`) | Passed. Rendered config showed host network mode, required variable interpolation, `/data` bind mount, restart/stop settings and health timings. This validates Compose syntax only, not whether that address exists. |
| `docker compose -f docker-compose.yml config` with no `HTTP_HOST` | Failed as expected with “required variable HTTP_HOST is missing a value”. This verifies fail-closed interpolation. |
| `git diff --check` | Passed before implementation commit. |
| `go test ./...` (from `docker-controller/`) | Passed: 23 tests in 3 packages (the shared scaffold/config packages available at the time). This is not a packaging test suite. |
| `go build -trimpath -buildvcs=false -o /tmp/k7-controller ./cmd/k7-controller` (from `docker-controller/`) | Failed as expected: `cmd/k7-controller` directory does not exist. The executable is task 06 integration work. |

Not run: `docker build`, AMD64/ARM64 image builds, container UID inspection, SIGTERM test, health endpoint test, offline-lamp test, persistence across replacement, or Linux host networking check. The missing executable blocks a meaningful image build and runtime tests. The available Compose binary is Docker Desktop on macOS, so it cannot validate Linux host-network behavior. No physical hardware validation was performed or authorized.

## 7. Architectural Decisions

| Decision | Rationale and alternatives | Trade-off/assumption |
| --- | --- | --- |
| Build a static Go binary in a separate Go stage; use Debian slim runtime | Aligns with approved Go 1.22 service and avoids shipping compiler/toolchain. A `scratch` image would require explicit timezone and certificate assets and complicate diagnostics. | Debian slim is larger than `scratch`; static linkage and cross-architecture build have not yet been tested. |
| Use fixed base-image version tags, not mutable floating tags | Improves repeatability and makes Go/runtime versions reviewable. Digest pinning was not applied. | Tags can still be republished; digest pinning and automated security refresh policy remain follow-up options. |
| Use host networking without port mapping | Matches approved Linux deployment and lets the process use host-managed Wi-Fi routes and source binding. Bridge/macvlan options were not validated and would introduce different routing assumptions. | Removes network namespace and published-port isolation. The API must bind a specific LAN address and host firewall must restrict access. |
| Require `HTTP_HOST` and avoid wildcard bind | Keeps the application’s unauthenticated UI/API from silently listening on every host address. | Operator must know and maintain a host LAN address; address changes require `.env` update/restart. |
| Bind-mount a configurable host data directory | Makes ownership explicit and data easy to back up/preserve; avoids a root-owned named-volume initialization problem. | Operator prepares ownership and protects the host directory. Persistence has not yet been runtime-tested. |
| Keep packaging configuration-only | Task ownership and interface contracts keep runtime behavior in task 06. | Image is not runnable until integration supplies the executable and health command. |

No deviation from the approved architecture or contracts was made.

## 8. Known Limitations and Technical Debt

- The image cannot build until `docker-controller/cmd/k7-controller/main.go` and the runtime assembly exist.
- Container health, exact HTTP bind, non-root write access, signal handling, recovery while the lamp is offline, and data persistence remain unverified at runtime.
- Base images are version-tagged but not digest-pinned; reproducibility has not been evidenced by repeated builds.
- The architecture declarations target Linux AMD64 and ARM64 by Go cross-build arguments, but neither image target has been built yet. No other target is supported or claimed.
- Compose configuration was evaluated with Docker Desktop on macOS. Linux host networking and host firewall behavior need validation on the intended Linux host.
- `README.md` advises firewall restriction of an unauthenticated control API. The actual API authentication/CORS behavior remains an API/integration responsibility.
- The community preset/UI internet fallback risk recorded in `risk-assessment.md` is outside packaging implementation; the README only documents local runtime/offline assumptions, not a change to UI behavior.
- Hardware behavior when the controller stops or loses connectivity remains unknown and is not established by packaging tests.

No temporary mock or placeholder implementation was added.

## 9. Integration Handover

1. Integrate and review transport, automation, test harness and API workstreams according to `integration-plan.md`, then complete task 06 app assembly, persistence, reconciler, command entry point, health endpoints and shutdown lifecycle.
2. Ensure `docker-controller/cmd/k7-controller/main.go` builds with the documented command and that the executable implements `healthcheck` exactly as specified. Keep config names and health JSON contract unchanged unless a coordinator-approved contract change is made.
3. Before starting Compose, copy `.env.example` to `.env`, set `HTTP_HOST` to a specific local LAN IP, select `DATA_PATH`, create that directory, and make it writable by UID/GID 10001. Do not set wildcard or unassigned addresses.
4. On a Linux host, verify Ethernet remains the default route, Wi-Fi contributes only the lamp route, and `ip route get <lamp-ip>` selects the intended egress device/source. Address overlapping home/lamp subnet ranges at the host. Restrict HTTP ingress with the host firewall.
5. Run `docker compose config`, build the image for each declared architecture, then test UID/GID, `/data` writes, SIGTERM shutdown, health with the lamp absent, and data retention after replacement. These tests are not complete in this report.

The recommended integration order is the one in `integration-plan.md`: workstreams 01 and 02; 05; 03; 06; then 04 final container validation and overall reliability review. The branch includes the runtime-contract resolution commit, so its base differs from `3ea41f0` by the approved contract commit. No packaging source path overlaps the Go implementation paths; `docker-compose.yml` is globally ignored by `*.yml` and was force-added in its implementation commit, so preserve it during integration.

**Current integration blocker:** executable/handlers/app lifecycle are missing from this branch by design. Resolve by integrating task 06; no packaging contract change is required based on current evidence.

## 10. Git Information

- **Assigned branch:** `docker/packaging`.
- **Approved baseline:** `3ea41f0` (short hash; common workstream baseline).
- **Contract synchronization:** `0f39ab107ac37b45c1dcce724c2302b6f32b46d2` (`feat(docker): resolve controller runtime contract`).
- **Packaging implementation commit:** `54ee6b2` (`feat(docker): add Linux controller packaging`).
- **Implementation paths:** exactly the five files listed in Section 3.
- **Working tree at report creation:** clean before this report was added. This report is the only file in the documentation commit requested for this task.

## 11. Acceptance Criteria

| Original acceptance criterion | Assessment | Evidence |
| --- | --- | --- |
| Container builds reproducibly for declared targets, runs non-root (UID/GID 10001) in foreground and receives SIGTERM. | **Partially satisfied** | Dockerfile declares version-tagged stages, cross-build arguments, `USER 10001:10001`, and exec-form entry point. Build failed because the executable source directory is absent; no image-level identity, architecture or signal test ran. |
| Persistent mount is explicit; replacement does not erase `/data`. | **Partially satisfied** | Compose binds `DATA_PATH` to `/data`, and README documents preserving it and setting ownership. Replacement persistence and write access were not tested. |
| Health invokes `k7-controller healthcheck` at 30s/3s/20s/3 retries and tests `/health/live`, never lamp reachability/readiness. | **Partially satisfied** | Compose command and timing configuration match contract; contract and README identify the probe as liveness-only. Actual healthcheck executable/endpoint and offline-lamp behavior are absent/unverified. |
| Compose config is valid and defaults expose web server only as documented. | **Partially satisfied** | Config passed with `HTTP_HOST=192.168.1.25`; unset `HTTP_HOST` fails; no published ports exist under host networking. Linux socket exposure and application bind remain untested. |
| Deployment doc covers network risks and has no unverified interface-name assumptions. | **Satisfied as documentation** | README covers host networking limits, host-managed Wi-Fi, Ethernet default route, source binding, route inspection, subnet collision, firewall and LAN-only binding. It uses no hardcoded interface names. |

## 12. Final Assessment

**Overall status: Partially Complete; ready for integration, not ready for deployment acceptance.** The assigned packaging artifacts are committed and match the approved runtime contracts. Static Compose validation and the available Go test suite passed. No implementation blocker remains in this workstream’s own scope.

The outstanding blocker is sequential task 06: provide the real executable, application assembly, health endpoint and shutdown behavior. After that, build the image for Linux AMD64 and ARM64 where supported and run container, persistence, signal, health/offline-lamp and target-Linux networking checks. No physical lamp validation was performed; hardware behavior remains outside this workstream and requires separate authorization.
