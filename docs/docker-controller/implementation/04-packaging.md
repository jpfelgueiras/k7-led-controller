# Workstream 04 — Docker and Deployment Packaging

## 1. Executive Summary

- **Assigned workstream:** 04, Docker and deployment packaging, on `docker/packaging`.
- **Objectives:** provide Linux container packaging, deployment configuration and documentation while following the approved runtime, networking, health, persistence and asset contracts.
- **Implementation status:** **Partially Complete.** Packaging files, Compose configuration, root-context asset inclusion, a Docker BuildKit context regression test and deployment documentation are implemented. The asset stage builds and required assets are verified. The full image is blocked at the missing Task 06 executable.
- **Delivered:** multi-stage Dockerfile; Compose configuration and `.env.example`; repository-root `.dockerignore`; local shared UI and community preset index at stable image paths; liveness health configuration; persistent host data mount; deployment and offline wiring guidance; packaging regression checks.
- **Original scope versus delivered scope:** the original five packaging artifacts were delivered, plus the remediation-approved root `.dockerignore` and regression checks. The module-local `.dockerignore` was removed because it is not used with the approved repository-root context. No Go application, API, shared UI or preset source was modified.

## 2. Implementation Details

### Architecture and design

The Dockerfile builds the existing Go module from a repository-root context using `golang:1.22.12-bookworm`, then defines a Debian 12.9 slim runtime. Build arguments target Linux AMD64 or ARM64. The runtime contract remains UID/GID 10001, `/data`, an exec-form foreground entry point at `/usr/local/bin/k7-controller`, zoneinfo and CA certificates.

An independent `assets` stage copies the canonical UI to `/usr/share/k7-controller/shared-ui/` and `community-presets/index.json` to `/usr/share/k7-controller/community-presets/index.json`. The runtime stage asserts the desktop/mobile HTML, vendored Bootstrap CSS and preset index are nonempty. The actual asset stage has been built and exported with BuildKit; all required files were confirmed present.

The root `.dockerignore` admits the controller module, canonical `shared-ui/` and the local preset index. It excludes environment secrets, runtime data, generated output, logs, packaging test source and unrelated repository trees. A regression test runs BuildKit against a fixture context using this exact ignore file and verifies included and excluded files.

Compose builds with repository root as its context and `docker-controller/Dockerfile` as its Dockerfile. It uses Linux host networking with no port mappings, requires a specific `HTTP_HOST`, sets `K7_RESPONSE_TIMEOUT=5s`, and keeps the `/data` host bind, `unless-stopped` restart policy, 20-second stop grace, and contracted liveness health command/timings. `DATA_PATH` is Compose-only and defaults to `./data` beside the Compose file.

The README documents host-managed Wi-Fi, Ethernet default-route expectations, source binding, subnet collisions, firewall requirements, host directory ownership, upgrades and offline operation. It gives Task 06 stable filesystem paths for injecting the UI into `Options.Assets fs.FS` and serving the local preset index. It does not configure routes, forwarding, NAT, Wi-Fi or credentials.

### Reuse and dependencies

Packaging consumes the existing Go module and approved contracts; no production dependency was introduced. `packaging_test.py` uses Python's standard library and Docker CLI/Compose/Buildx for validation. Base images use fixed version tags rather than digest pins.

## 3. Files Created and Modified

| File | Change and purpose |
| --- | --- |
| `.dockerignore` | Created. Restricts the repository-root context to module and canonical offline assets; excludes secrets, state, generated output, tests and unrelated trees. |
| `docker-controller/Dockerfile` | Modified. Uses root-context paths, builds Linux binaries, packages canonical UI and local presets, asserts required asset presence and defines the non-root runtime. |
| `docker-controller/docker-compose.yml` | Modified. Uses root context and Dockerfile path; sets 5-second state response timeout; configures host networking, persistent bind, restart, shutdown grace and liveness health. |
| `docker-controller/.env.example` | Modified. Sets `K7_RESPONSE_TIMEOUT=5s` and lists the approved runtime configuration, plus Compose-only `DATA_PATH`. |
| `docker-controller/README.md` | Modified. Documents deployment, root context, asset wiring/offline behavior, network and storage requirements. |
| `docker-controller/.dockerignore` | Deleted. The repository-root ignore file is the one Docker uses for this context. |
| `docker-controller/packaging_test.py` | Created/extended. Standard-library regression checks cover context/asset contracts, actual BuildKit ignore behavior, required bind, Compose settings and environment values. |
| `docs/docker-controller/implementation/04-packaging.md` | Updated. Records implementation and current Docker validation evidence. |

No files were deleted outside the module-local ignore file. No production Go, API, UI, preset or platform implementation files were changed.

## 4. Requirements Traceability

| Requirement | Status | Relevant files | Supporting validation | Limitations |
| --- | --- | --- | --- | --- |
| Root build context includes module, canonical shared UI and local preset index | **Implemented and BuildKit checked** | `docker-compose.yml`, root `.dockerignore`, `Dockerfile`, `packaging_test.py` | Compose config; `docker buildx build --check`; isolated BuildKit context regression; asset-stage build/export | Full application image still blocked by Task 06. |
| Package UI and local preset index at stable paths for offline app wiring | **Assets built; application wiring pending** | `Dockerfile`, `README.md`, `packaging_test.py` | Asset stage exported all expected paths and files | Task 06 must inject `fs.FS` and serve the local preset index; no offline HTTP behavior yet. |
| `.env.example` and Compose use approved runtime values, including 5-second response timeout | **Implemented and checked** | `.env.example`, `docker-compose.yml`, `packaging_test.py` | Regression test exact values; Compose render shows `5s` | None for configuration artifacts. |
| Required `HTTP_HOST`, host networking and no published ports | **Implemented and Compose checked** | `docker-compose.yml`, `README.md`, `packaging_test.py` | Config with no host fails; rendered config has host mode and no `ports` | Actual socket bind and Linux host networking await app integration/host validation. |
| UID/GID 10001, persistent `/data`, restart and at least 20-second stop grace | **Configured; runtime unverified** | `Dockerfile`, `docker-compose.yml`, `README.md`, `packaging_test.py` | Static and rendered Compose assertions | Effective user, writes, data retention and SIGTERM require a complete image/container. |
| Contracted liveness-only health command and timing | **Configured; runtime unverified** | `docker-compose.yml`, `README.md`, `packaging_test.py` | Static and rendered config asserts command, 30s/3s/20s/3 settings | Health subcommand and endpoint depend on Task 06. |
| Network security, deployment, offline and upgrade guidance | **Documented** | `README.md` | Reviewed against approved architecture and networking contracts | Actual routing/firewall behavior must be checked on the target Linux host. |

## 5. Interface Contracts

### Interfaces consumed

Compose passes `TZ`, `K7_HOST`, `K7_PORT`, `K7_BIND_IP`, `K7_CONNECT_TIMEOUT`, `K7_RESPONSE_TIMEOUT`, `HTTP_HOST`, `HTTP_PORT`, `DATA_DIR=/data`, and `LOG_LEVEL`. Defaults match the approved contract: `K7_CONNECT_TIMEOUT=500ms`, `K7_RESPONSE_TIMEOUT=5s`; `HTTP_HOST` is required and has no wildcard/default bind. `DATA_PATH` selects the host side of the `/data` bind mount and is Compose-only.

The image executable contract is `/usr/local/bin/k7-controller`. Normal invocation must run the foreground service. `k7-controller healthcheck` must probe `/health/live` and succeed only for HTTP 200 with JSON `status: "live"`, using a 2-second request timeout. Compose invokes that command at 30-second intervals with a 3-second timeout, 20-second start period and three retries. Lamp connectivity does not affect liveness.

Task 06 must inject a local filesystem rooted at `/usr/share/k7-controller/shared-ui/` into API `Options.Assets fs.FS`, and serve the packaged local index at `/usr/share/k7-controller/community-presets/index.json`. Packaging did not change API routes or schemas.

### Error behavior, deviations and dependencies

Compose fails closed when `HTTP_HOST` is unset. Runtime config validation, exact socket binding, filesystem errors, health response and graceful shutdown remain application responsibilities. There is no approved-contract deviation. The module-local ignore file was removed because Docker selects the ignore file at the root of the configured build context.

Task 06 remains a hard dependency for the executable, API asset injection, local preset service and full-image validation. Linux host networking must ultimately be exercised on a Linux Docker Engine host.

## 6. Testing and Validation

### Passed

| Exact command | Result |
| --- | --- |
| `docker version` | Passed. Daemon reachable: Docker Desktop 4.47.0, Engine 28.4.0, server `linux/arm64`. |
| `docker buildx version` | Passed: Buildx `v0.28.0-desktop.1`. |
| `docker buildx inspect --bootstrap` | Passed. Builder `desktop-linux` running BuildKit `v0.24.0`; supports `linux/arm64` and `linux/amd64` among other platforms. |
| `docker compose version` | Passed: Compose `v2.39.4-desktop.1`. |
| `docker buildx build --check --file docker-controller/Dockerfile .` | Passed. BuildKit reports no warnings. |
| `docker buildx build --progress plain --no-cache --target assets --output type=local,dest=/tmp/k7-package-assets -f docker-controller/Dockerfile .` | Passed. BuildKit copied both canonical source trees to the configured image paths. Exported desktop/mobile HTML, Bootstrap CSS, favicon, chart assets and preset index; required files are nonempty. |
| `python3 -m unittest -v packaging_test.py` (from `docker-controller/`) | Passed: 5 tests, including a real BuildKit fixture-context build that checks root `.dockerignore` inclusion/exclusion behavior. |
| `HTTP_HOST=192.0.2.10 docker compose --env-file /dev/null -f docker-controller/docker-compose.yml config` | Passed. Output shows repository-root context, correct Dockerfile, host network/no published ports, 5s timeout, `/data`, restart and health settings. |
| `docker compose --env-file /dev/null -f docker-controller/docker-compose.yml config` | Failed as expected: Compose rejects the missing required `HTTP_HOST`. |
| `go test ./...` (from `docker-controller/`) | Passed: 24 tests across 3 packages available in this worktree. |
| `go test -race ./...` (from `docker-controller/`) | Passed: 24 tests across 3 packages. |
| `go vet ./...` (from `docker-controller/`) | Passed. |
| `git diff --check` | Passed before commit. |

### Blocked or not exercised

| Exact command/check | Result and reason |
| --- | --- |
| `docker buildx build --progress plain --no-cache --platform linux/arm64 --file docker-controller/Dockerfile .` | Reached Go compilation after pulling both base images and copying module/assets; failed because `/src/docker-controller/cmd/k7-controller` does not exist. This is the pending Task 06 executable, not a packaging-context failure. No placeholder was created. |
| `go build -trimpath -buildvcs=false -o /tmp/k7-controller ./cmd/k7-controller` (from `docker-controller/`) | Blocked for the same missing source directory. |
| Complete image/container checks (effective UID, `/data` writes/retention, SIGTERM, health endpoint, UI/preset HTTP behavior) | Blocked until Task 06 supplies the executable and service wiring. |
| Linux host routing/firewall/network-mode behavior | Not tested on the Docker Desktop macOS host; requires target Linux host. |
| Physical lamp behavior | Not tested; no hardware communication was performed. |

The Dockerfile `assets` stage and Dockerfile static checks are verified. Runtime stage commands after the missing binary copy are not verified.

## 7. Architectural Decisions

| Decision | Rationale and trade-off |
| --- | --- |
| Use repository-root context and root `.dockerignore` | UI and presets are siblings of the Go module; explicit include/exclude rules keep the sent context narrow. The ignore policy must be updated when new packaged assets are introduced. |
| Package canonical UI and local preset index at stable `/usr/share/k7-controller/...` paths | Gives Task 06 fixed filesystem roots and supports offline serving; app assembly still must inject these sources. |
| Keep an independent asset stage with nonempty-file assertions in runtime stage | Assets can be built and checked independently of the executable. Final runtime assertions await full-image build. |
| Use a standard-library Python regression script | Adds packaging checks without production dependencies or overlap with task 05's tests directory. The BuildKit context test skips when Docker/Buildx/daemon are unavailable. |
| Keep Linux host networking and require exact `HTTP_HOST` | Matches the approved routing/source-bind model without capabilities, routes or port mappings; host firewall and correct host IP remain operator requirements. |
| Keep fixed image version tags, not digest pins | Avoids floating tags while keeping the agreed base references. Tags may still be republished, so bit-for-bit reproducibility is not claimed. |

No alternate runtime contract or architectural change was introduced.

## 8. Known Limitations and Technical Debt

- `cmd/k7-controller` has not been integrated; the complete image cannot build.
- Task 06 must wire packaged UI and preset assets into handlers; offline HTTP serving is not yet demonstrated.
- The exported asset stage and Dockerfile checks pass, but runtime-stage file assertions, process identity, storage, shutdown and health are not exercised because they depend on the missing executable.
- Docker Desktop reports a Linux ARM64 engine, but Compose host networking and deployment security still need validation on the target Linux host.
- Base images use fixed tags, not digests. Repeatable identical image output is not claimed.
- No physical lamp behavior was tested or claimed.

## 9. Integration Handover

1. Task 06 should provide `cmd/k7-controller`, health/lifecycle wiring and persistence; its executable output must remain `/usr/local/bin/k7-controller` in the image.
2. Wire API `Options.Assets` to `/usr/share/k7-controller/shared-ui/` and local community presets to `/usr/share/k7-controller/community-presets/index.json`; retain offline service behavior.
3. Keep `K7_RESPONSE_TIMEOUT=5s` synchronized with config and transport; connect timeout remains 500ms.
4. After Task 06, run the full multi-stage image build on AMD64 and ARM64, then test container UID/GID, data mount and retention, SIGTERM, health while the lamp is offline, UI and preset serving without Internet.
5. On a Linux host, configure `.env` with a specific LAN `HTTP_HOST`; prepare `DATA_PATH` writable by UID/GID 10001; validate Ethernet default route, Wi-Fi source route and firewall.

No source-path conflicts with workstreams 01–03 are expected. The merge plan places packaging after component and consumer-test review; full image/runtime validation follows Task 06. Root `.dockerignore` belongs to this workstream.

## 10. Git Information

- **Assigned branch:** `docker/packaging`.
- **Original approved scaffold baseline:** `3ea41f0`.
- **Phase 0.6 contract commit:** `0f39ab107ac37b45c1dcce724c2302b6f32b46d2`.
- **Approved remediation baseline:** `8ddce9968ec732cfeaff92065b4a719b525a7bc3`, synchronized by local cherry-pick `a391ede`.
- **Packaging commits before this Docker availability update:** `54ee6b2` implementation; `fc036c0` initial report; `f944c4e` offline asset remediation; `f792e84` remediation report.
- **Docker validation update:** `ed5d061` (`test(docker): verify BuildKit context filtering`).
- **Report update:** committed separately after the validation update; see branch history.
- **Working tree:** verified clean after the report update commit.

## 11. Acceptance Criteria

| Criterion | Assessment | Evidence |
| --- | --- | --- |
| Root build context includes controller module and canonical offline assets | **Satisfied for context and asset stage** | BuildKit `--check`, actual asset-stage export, required-file verification and fixture-context regression all pass. Full image awaits Task 06. |
| Root ignore rules exclude secrets, data, build products and unrelated trees | **Satisfied** | A BuildKit fixture build with the repository `.dockerignore` confirms required files are included and `.env`, data, build output, tests, unrelated presets/platform files are absent. |
| Local community index and shared UI are packaged for offline use | **Partially satisfied** | Assets exist at the documented image paths; Task 06 handler injection and offline HTTP requests remain. |
| `.env.example` and Compose match the approved contract including `5s` timeout | **Satisfied** | Five packaging regression tests pass; Compose output renders the required values. |
| Missing `HTTP_HOST` fails closed; host networking exposes no mapped ports | **Satisfied in Compose config** | Configured render and missing-variable failure verified. Actual process bind/Linux network behavior awaits integration. |
| UID/GID 10001, persistent storage, restart and signal grace are configured | **Partially satisfied** | Dockerfile and Compose config are asserted/rendered; effective runtime identity, writes, persistence and SIGTERM await full image. |
| Liveness-only health command and timing match approved contract | **Partially satisfied** | Compose command and timings are rendered/asserted; executable health command and endpoint await Task 06. |
| Full multi-stage image builds for supported architectures | **Not satisfied** | ARM64 full build reaches Go compilation and fails at missing `cmd/k7-controller`; repeat after Task 06. |
| Deployment, network security and offline asset wiring are documented | **Satisfied** | README covers host networking, source IP, routes, firewall, persistence, offline assets and Task 06 injection paths. |

## 12. Final Assessment

**Overall status: Partially Complete; packaging configuration and the independently buildable asset stage are validated and ready for integration review.** Docker daemon, BuildKit, Compose and root context are now verified. The canonical UI, vendor assets and local preset index export successfully, and BuildKit confirms ignore behavior. The full ARM64 image progresses through context loading, base image resolution and asset copies, then stops at the expected Task 06 executable dependency.

The remaining blocker is Task 06 application assembly and asset-serving integration. Once that lands, build and run the complete container, validate health, shutdown, data persistence and offline HTTP behavior, then verify Linux host networking on a target Linux system. No merge, push, image publish or hardware communication was performed.
