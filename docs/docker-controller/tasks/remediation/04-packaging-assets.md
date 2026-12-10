# Remediation 04 — Package Canonical UI and Local Presets

## Original workstream

Workstream 04 — Docker Packaging, branch `docker/packaging`.

## Blocker and root cause

The Compose build context is `docker-controller/`, but `shared-ui/` and `community-presets/index.json` are repository-root siblings. The API requires an injected `fs.FS` for canonical UI assets and the shared UI fetches `/api/community-presets`, falling back to an Internet URL on API failure. The current image cannot include or serve those local assets from its configured context, so it cannot satisfy offline UI operation.

## Required baseline commit

Start from packaging report tip `fc036c07602c29c1fe3c59c55158e24e76d18eb1` on `docker/packaging`, which already contains Phase 0.6 commit `0f39ab107ac37b45c1dcce724c2302b6f32b46d2`. Verify `git rev-parse feature/docker-controller` equals the baseline hash reported by the coordinator, then cherry-pick that ref before coding. Preserve every prior commit. The eventual Docker build still depends on task 06 creating the executable.

## File ownership

Own the existing five packaging files: `docker-controller/Dockerfile`, `docker-controller/docker-compose.yml`, `docker-controller/.env.example`, `docker-controller/README.md`, and `docker-controller/.dockerignore`. Coordinator-approved remediation additionally grants this task ownership of repository-root `.dockerignore` so the Docker context can be the repository root. Do not modify API/app/shared UI/community preset content or Go source.

## Dependencies and interfaces

Read `tasks/04-packaging.md`, the packaging implementation report, `interface-contracts.md`, `networking.md`, `architecture.md`, `shared-ui/index.html`, `shared-ui/mobile.html`, and the API's injected-asset requirements. The binary source is `docker-controller/cmd/k7-controller/main.go`; the exact repository-root build is `go -C docker-controller build -trimpath -buildvcs=false -o build/k7-controller ./cmd/k7-controller`, producing host artifact `docker-controller/build/k7-controller` and image path `/usr/local/bin/k7-controller`. Use required specific `HTTP_HOST`, UID/GID 10001, `/data`, host networking, and the `k7-controller healthcheck` liveness-only command. Set `.env.example` `K7_RESPONSE_TIMEOUT=5s`; `K7_CONNECT_TIMEOUT` remains `500ms`.

## Required changes

1. Use repository root as the build context so the build can copy `docker-controller/`, canonical `shared-ui/` (including `vendor/`/favicon assets), and repository `community-presets/index.json`.
2. Add a reviewed root `.dockerignore` that excludes Git metadata, local data, `.env`, build outputs and unrelated large trees without excluding `docker-controller/`, `shared-ui/`, or the preset index. Keep or remove the module-local `.dockerignore` only with a documented reason.
3. Copy canonical assets into stable image paths suitable for task 06's `fs.FS` injection. Copy local community preset JSON for the app's local API service.
4. Update Compose build `context`/`dockerfile` paths and ensure no wildcard host bind or extra published port is introduced.
5. Update `.env.example` and README for the approved 5s full-response timeout and offline local presets. Preserve `HTTP_HOST` required/fail-closed behavior.
6. Keep exact UID/GID, persistent bind mount, signal grace, `healthcheck` command and liveness-only health timing. Do not add capabilities, Docker socket access, routing/NAT, credentials, or Internet dependencies.

## Testing requirements

- Run `docker compose config` with required values and verify expected rendered build context, mount, UID-compatible path, host mode and health timings.
- Run `docker compose config` with `HTTP_HOST` absent and confirm it fails closed.
- Inspect Dockerfile `COPY` sources and use a temporary build-context listing or `docker build --no-cache` when a daemon/tool is available to prove both asset trees are included.
- After task 06 exists, build the image and verify `/static/` assets and `/api/community-presets` with Internet disconnected.
- Do not claim an image/runtime test if the Docker daemon or Linux host is unavailable. Do not contact hardware.

## Acceptance criteria

- Build context includes all local source/assets needed by the executable; no sibling asset is missing.
- Local community preset API can be served without network access.
- `.env.example` matches the approved environment table, including 5s response timeout.
- Compose still fails closed for missing `HTTP_HOST` and retains host-network security properties.
- Image build/runtime validation is explicitly marked blocked until the executable and Docker daemon exist.

## Deliverables and blocker reporting

Commit packaging-only changes on `docker/packaging` and provide an updated report with exact Compose/build outputs. If the root build context is unacceptable or asset injection requires app code changes outside this ownership, stop and report the required boundary change; do not edit API/app code.
