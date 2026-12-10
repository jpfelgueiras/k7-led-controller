# Workstream 04 — Docker and Deployment Packaging

## 1. Executive Summary

- **Assigned workstream:** 04, Docker and Deployment Packaging, branch `docker/packaging`.
- **Objectives:** package the Go controller for Linux; preserve the approved host-network, configuration, persistence and liveness contracts; include the canonical UI and local community preset data so the service can run offline.
- **Implementation status:** **Partially Complete.** Packaging configuration and regression checks are implemented. Compose validation and package-level checks pass. The final executable is absent and the Docker daemon is unavailable, so no image or runtime behavior is claimed.
- **Delivered:** root build context and reviewed root ignore file; a multi-stage image containing the canonical UI and local preset index at stable paths; Compose configuration retaining the required LAN bind, UID/GID, persistent `/data`, restart, shutdown and health settings; updated 5-second response timeout; offline wiring guidance; packaging regression tests.
- **Original scope versus actual scope:** the original five packaging artifacts were implemented. Approved remediation added the repository-root `.dockerignore` and required correction of asset context and timeout. A standard-library Python regression suite was added at the user's request. The module-local `.dockerignore` was removed because it is not used for a repository-root build context. No Go, API, shared UI or community preset implementation was changed.

## 2. Implementation Details

### Architecture and design

The Dockerfile builds the existing Go module from a repository-root context in a Go 1.22.12 Bookworm stage, then copies the executable into a Debian 12.9 slim runtime. BuildKit platform arguments select Linux AMD64 or ARM64. The runtime has UID/GID 10001, declares `/data`, uses an exec-form foreground entry point at `/usr/local/bin/k7-controller`, and includes zoneinfo and CA certificates.

An assets stage copies canonical `shared-ui/` into `/usr/share/k7-controller/shared-ui/` and `community-presets/index.json` into `/usr/share/k7-controller/community-presets/index.json`. Runtime build assertions require the desktop and mobile HTML entry points, vendor Bootstrap CSS and preset index to be nonempty. The root `.dockerignore` admits the controller module, canonical UI and local preset index while excluding Git metadata, environment files other than `.env.example`, runtime data, generated output, logs, Node modules and unrelated repository trees. It also excludes the packaging test script from the build context.

Compose builds using repository root as context and `docker-controller/Dockerfile` as its Dockerfile. It uses Linux host networking without port mappings, requires `HTTP_HOST` interpolation, sets `K7_RESPONSE_TIMEOUT=5s`, and retains the `/data` host bind mount, `unless-stopped` restart policy, 20-second stop grace, and liveness-only health command and timing. `DATA_PATH` is Compose-only and defaults to `./data` beside the Compose file.

The README gives task 06 the stable paths needed to inject a filesystem rooted at `/usr/share/k7-controller/shared-ui/` into the API and load the local preset index at `/usr/share/k7-controller/community-presets/index.json`. It documents offline operation, host-managed Wi-Fi, Ethernet default-route expectations, source binding, subnet collisions, firewall rules, data directory ownership and upgrades. It does not configure routes, forwarding, NAT, Wi-Fi or credentials.

### Reuse and dependencies

No upstream runtime source was copied or modified. Packaging consumes the Go module and approved runtime contract. No production dependency was introduced. `packaging_test.py` uses only Python's standard library and Docker Compose CLI. Base images use fixed version tags, not digest pins.

## 3. Files Created and Modified

| File | Change and purpose |
| --- | --- |
| `.dockerignore` | Created. Restricts the root build context to required module/UI/preset inputs and excludes secrets, state, generated output and unrelated trees. |
| `docker-controller/Dockerfile` | Modified. Uses root-context Go module paths; packages UI and local preset index; asserts required assets; retains non-root runtime and signal-friendly entry point. |
| `docker-controller/docker-compose.yml` | Modified. Uses root context and Dockerfile path; sets full response timeout to 5s; retains host network, data bind, restart, stop and health configuration. |
| `docker-controller/.env.example` | Modified. Updates `K7_RESPONSE_TIMEOUT` to `5s`; other values follow the approved contract. |
| `docker-controller/README.md` | Modified. Documents root context, stable local asset paths/offline wiring, timeout, host networking, data and firewall requirements. |
| `docker-controller/.dockerignore` | Deleted. Docker selects the ignore file at the build-context root; README documents this reason. |
| `docker-controller/packaging_test.py` | Created. Standard-library regression checks for asset context/copies, environment contract, fail-closed bind, persistence, host network and health settings. |
| `docs/docker-controller/implementation/04-packaging.md` | Updated. Records original packaging and approved remediation evidence, limitations and handoff. |

There are no Go classes, functions or interfaces in this workstream. Relevant consumed contracts are in `docs/docker-controller/interface-contracts.md`. The Go entry point `docker-controller/cmd/k7-controller/main.go` remains task 06 work and is absent on this branch.

## 4. Requirements Traceability

| Requirement | Status | Relevant files | Supporting tests/evidence | Outstanding limitations |
| --- | --- | --- | --- | --- |
| Build from a context containing the module, canonical shared UI and local preset index | **Implemented; context configuration tested** | `.dockerignore`, `Dockerfile`, `docker-compose.yml`, `packaging_test.py` | Test asserts rendered context is repository root, Dockerfile path, source files, include rules and Dockerfile copy/assertion paths. | Docker daemon unavailable; actual daemon context transfer/image build not observed. |
| Keep canonical assets at stable paths for application injection; support local offline preset service | **Packaged; app wiring pending** | `Dockerfile`, `README.md`, `packaging_test.py` | Static source/copy/assert checks; README specifies both exact image paths. | Task 06 must inject `shared-ui` as `fs.FS` and connect local JSON to the preset API. No HTTP/offline runtime check yet. |
| Root ignore file excludes secrets, data, build products and unrelated trees without omitting required assets | **Implemented; rule regression checked** | `.dockerignore`, `packaging_test.py` | Test asserts allow/deny patterns and required sources exist. | Docker's actual context filtering was not observed because daemon is unavailable. |
| `.env.example` matches approved values including 5-second full-state response timeout | **Implemented and tested** | `.env.example`, `docker-compose.yml`, `packaging_test.py` | Test compares all example values with the approved table; rendered Compose shows `K7_RESPONSE_TIMEOUT: 5s`. | None for configuration artifact. |
| Required `HTTP_HOST` remains fail-closed; no wildcard bind or published port | **Implemented and tested** | `docker-compose.yml`, `README.md`, `packaging_test.py` | Compose config with no `HTTP_HOST` fails; configured render has host mode and no `ports`. | Actual OS bind and Linux host networking await app and Linux runtime integration. |
| Non-root UID/GID 10001, persistent `/data`, restart and >=20s signal grace | **Configured; runtime unverified** | `Dockerfile`, `docker-compose.yml`, `README.md`, `packaging_test.py` | Regression checks and rendered config verify UID declaration, bind target, restart and grace. | No image/container exists to test effective identity, write access, data retention or SIGTERM. |
| Exact liveness-only health command and timing | **Configured; runtime unverified** | `Dockerfile`, `docker-compose.yml`, `README.md`, `packaging_test.py` | Test/render checks `healthcheck`, 30s interval, 3s timeout, 20s start, 3 retries. | Executable health subcommand, response schema and lamp-offline behavior await task 06/API integration. |
| Network/security/offline deployment guidance | **Documented** | `README.md` | Manual review against approved networking/architecture docs. | Network route/firewall behavior must be checked on target Linux host. |

## 5. Interface Contracts

### Interfaces consumed

The image installs the executable as `/usr/local/bin/k7-controller`. Normal invocation must run the foreground service; `k7-controller healthcheck` must GET `/health/live` at the configured HTTP address and succeed only for HTTP 200 with JSON `status: "live"`, with a 2-second request timeout. Docker health runs the subcommand every 30 seconds with a 3-second timeout, 20-second start period and 3 retries. The health contract excludes readiness and lamp communication.

Compose passes `TZ`, `K7_HOST`, `K7_PORT`, `K7_BIND_IP`, `K7_CONNECT_TIMEOUT`, `K7_RESPONSE_TIMEOUT`, `HTTP_HOST`, `HTTP_PORT`, `DATA_DIR=/data`, and `LOG_LEVEL`. Defaults match the approved config contract, including `K7_CONNECT_TIMEOUT=500ms` and `K7_RESPONSE_TIMEOUT=5s`. `HTTP_HOST` has no default and must be a specific host LAN IP. `DATA_PATH` is Compose-only and selects the host side of the `/data` bind mount.

Task 06 must inject a local filesystem rooted at `/usr/share/k7-controller/shared-ui/` into the API's `Options.Assets fs.FS` and serve the JSON at `/usr/share/k7-controller/community-presets/index.json` through the local community-preset service. These are filesystem paths in the image; no app endpoint/schema was changed by packaging.

### Error behavior, deviations and dependencies

Compose fails when `HTTP_HOST` is empty. Runtime config validation, exact socket binding, data write errors, health JSON and graceful shutdown remain application responsibilities. There is no approved-contract deviation. The module-local ignore file was removed only because the repository root is now the Docker build context and root `.dockerignore` is selected by Docker.

Required dependency: task 06 must supply the executable, API asset injection, local preset service and lifecycle before the image can build or be validated end to end. Final image validation also requires a Docker daemon; Linux host networking requires a Linux Docker Engine host.

## 6. Testing and Validation

| Exact command | Actual result |
| --- | --- |
| `python3 -m unittest -v packaging_test.py` (from `docker-controller/`) | Passed: 4 regression tests. Covers root context and asset inclusion/copy paths, missing `HTTP_HOST`, full Compose security/storage/health settings, and complete `.env.example` values. |
| `HTTP_HOST=192.0.2.10 docker compose --env-file /dev/null config` (from `docker-controller/`) | Passed. Rendered context is repository root; Dockerfile path is `docker-controller/Dockerfile`; host networking, no ports, 5s response timeout, `/data` bind, `unless-stopped`, 20s grace and liveness timings are present. The test address is a placeholder for config rendering, not a local bind test. |
| Compose config with no `HTTP_HOST` (also exercised by regression test) | Failed as expected with required-variable error. |
| `go test ./...` (from `docker-controller/`) | Passed: 24 tests in 3 packages available in this worktree. |
| `go test -race ./...` (from `docker-controller/`) | Passed: 24 tests in 3 packages. |
| `go vet ./...` (from `docker-controller/`) | Passed. |
| `git diff --check` | Passed before commit. |
| `docker version` | Failed to connect to Docker daemon at `unix:///Users/josepedrofelgueiras/.docker/run/docker.sock`; client is Docker Desktop for macOS. |
| `docker buildx build --check --file docker-controller/Dockerfile .` | Could not run: Buildx also requires the unavailable Docker daemon. |
| `go build -trimpath -buildvcs=false -o /tmp/k7-controller ./cmd/k7-controller` (from `docker-controller/`) | Blocked: `cmd/k7-controller` does not exist on this branch; task 06 has not integrated the executable. |

Not tested: actual Docker context transfer, image build, AMD64/ARM64 images, effective container UID, `/data` writes/retention, SIGTERM, health endpoint or offline preset HTTP serving, and target Linux host networking/firewall behavior. No physical lamp was contacted or used. The module's Go test results do not validate the separate implementation branches' components.

## 7. Architectural Decisions

| Decision | Rationale and trade-off |
| --- | --- |
| Use repository-root context and root `.dockerignore` | Required sibling assets are outside the Go module. This sends selected module/UI/index inputs to Docker; it needs carefully maintained ignore rules. |
| Package canonical UI and local preset index at stable `/usr/share/k7-controller/...` paths | Gives task 06 fixed filesystem roots for API and preset injection and supports offline serving. The application must wire those paths; packaging alone does not make routes serve them. |
| Use a Dockerfile assets stage plus nonempty-file build assertions | Separates static assets from Go build and fails a future image build if expected UI/preset inputs disappear. Image execution of the assertions remains unverified. |
| Use a standard-library Python regression script | Adds reproducible packaging/config checks without production dependencies or changes to task 05's tests directory. It requires Docker Compose CLI for Compose assertions. |
| Keep Linux host networking and require exact `HTTP_HOST` | Matches approved routing/source-bind model without privileges, routes or port mapping; the host firewall and app's exact bind remain important. |
| Keep fixed image version tags, not digests | Version pins reduce floating dependency changes. Digests were not available/approved here; tags can still be republished. |

No change was made to the approved architecture or runtime variable/health contract.

## 8. Known Limitations and Technical Debt

- `cmd/k7-controller` is absent, so the image cannot be built. No placeholder binary was introduced.
- API assets and local community preset index are packaged at stable paths, but task 06 must inject and serve them. Offline UI/preset behavior is not yet demonstrated.
- Docker daemon is unavailable, so Docker's real ignore filtering, asset copies, image assertions, image architecture, effective UID, data persistence, health and signals are unverified.
- Compose and regression checks ran with Docker Desktop on macOS; they do not prove Linux host network behavior.
- Base images are fixed version tags but not digest-pinned; reproducibility has not been demonstrated by repeated builds.
- `packaging_test.py` uses static Dockerfile/root-ignore assertions and Compose rendering. It does not replace a real image or container test.
- No hardware behavior was tested or claimed.

## 9. Integration Handover

1. Integrate task 06 with the runtime executable, API health/status endpoints, lifecycle and storage. Confirm the Dockerfile build output path expected by the contract and healthcheck command.
2. Wire `Options.Assets` to a filesystem rooted at `/usr/share/k7-controller/shared-ui/`. Ensure the local community preset handler reads `/usr/share/k7-controller/community-presets/index.json` and does not rely on Internet fallback for packaged data.
3. Keep the 5s response timeout synchronized with config and transport; connect timeout remains 500ms. No interface contract change is needed for this workstream.
4. On a Docker-enabled host, run the image build and verify that the root context sends the required assets while excluding `.env`, `data`, build output and unrelated trees. Exercise static UI routes and `/api/community-presets` with Internet disconnected.
5. On Linux, configure `.env` with a specific host LAN `HTTP_HOST`; prepare `DATA_PATH` writable by UID/GID 10001; validate Ethernet default route, lamp-facing Wi-Fi route/source, firewall, SIGTERM, health during lamp loss and persistence after container replacement.

No source-path conflict with tasks 01–03 is expected. The integration merge plan places packaging as workstream 04 after transport, automation, API and consumer test review, with image/runtime validation after task 06. Root `.dockerignore` is explicitly assigned to this workstream. The packaging test is located outside `docker-controller/tests/**` to avoid task 05 ownership.

## 10. Git Information

- **Assigned branch:** `docker/packaging`.
- **Original approved scaffold baseline:** `3ea41f0`.
- **Phase 0.6 contract commit already present:** `0f39ab107ac37b45c1dcce724c2302b6f32b46d2`.
- **Approved remediation baseline:** coordinator ref `feature/docker-controller` at `8ddce9968ec732cfeaff92065b4a719b525a7bc3`; packaging synchronized by cherry-pick `a391ede` (`feat(docker): establish approved remediation baseline`).
- **Prior packaging implementation:** `54ee6b2`; prior report: `fc036c0`.
- **Remediation implementation commit:** `f944c4e` (`fix(docker): package canonical offline assets`).
- **Remediation report commit:** recorded in the branch history after this report update is committed.
- **Working tree:** verified clean after the report update commit with `git status --short --branch`.

## 11. Acceptance Criteria

| Criterion | Assessment | Evidence |
| --- | --- | --- |
| Build context has all module and canonical offline assets | **Partially satisfied** | Compose render points at repo root; regression checks verify canonical sources, ignore include rules and Dockerfile destinations. Real Docker context/image unavailable. |
| Local community preset data can be served without network | **Partially satisfied** | JSON is copied to documented stable path; app service injection and offline HTTP request wait on task 06. |
| `.env.example` matches approved table including `5s` | **Satisfied** | Regression test compares all assignments; Compose render shows `5s`; config contract specifies the same default. |
| Compose fails closed for missing `HTTP_HOST` and preserves host-network security properties | **Satisfied in config** | Regression test verifies missing host fails, host network enabled, no published ports, and exact health/data/restart values. Runtime socket binding still awaits app integration. |
| UID/GID 10001, persistent storage, restart and signal grace retained | **Partially satisfied** | Dockerfile/config declare user and volume; Compose output confirms bind, restart and grace. Container identity, writes, persistence and SIGTERM not exercised. |
| Liveness-only health settings match contract | **Partially satisfied** | Compose rendered command and timings match. Actual process command and endpoint unavailable. |
| Image/runtime checks blocked until executable and Docker daemon exist | **Satisfied as blocker reporting** | Go build reports missing `cmd/k7-controller`; Docker and Buildx report unavailable daemon. |

## 12. Final Assessment

**Overall status: Partially Complete; packaging configuration is ready for integration review, but image acceptance is blocked.** The remediation addresses the root-context asset omission and corrects the approved 5-second timeout without editing Go/API/UI/preset files. Four packaging regression checks and all currently available Go tests, race tests and vet checks pass. Compose renders the approved contract and rejects a missing LAN bind.

The remaining blockers are task 06 executable/API asset and local preset wiring, and access to a Docker daemon for image/context validation. After task 06, build on Docker Engine and validate offline static/preset serving, UID/GID, persistence, signal shutdown and health. Validate host networking on a Linux host. No merge, push, image publish or hardware communication was performed.
