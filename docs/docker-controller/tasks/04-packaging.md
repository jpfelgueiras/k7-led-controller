# Task 04 — Docker and Deployment Packaging

## Objective and scope

Prepare production-oriented Dockerfile, Compose configuration, environment example and deployment README for the approved Go controller. Do not implement application code or claim a runnable image until task 06 supplies the real executable/config/health behavior.

## Required context

Read `AGENTS.md`, `docs/docker-controller/{architecture,networking,implementation-plan,risk-assessment,parallel-development,interface-contracts}.md`, existing `pc-bridge/go.mod`/build scripts, and any approved scaffold. Inspect Git status and branch. Confirm actual Linux host-network behavior and config contract from docs; do not assume macOS Docker has equivalent semantics.

## Assigned files and directories

Own only `docker-controller/Dockerfile`, `docker-controller/docker-compose.yml`, `docker-controller/.env.example`, `docker-controller/README.md`, and `docker-controller/.dockerignore`. Coordinator-approved remediation may additionally assign the repository-root `.dockerignore` to this workstream.

## Must not modify

Do not edit Go source, tests, shared UI, existing platform files, root project docs/config or other task files. Do not add privileged mode, Docker socket, host Wi-Fi management, routing, forwarding or NAT.

## Dependencies and contracts

Runtime contracts are resolved in `interface-contracts.md`. Build with `go -C docker-controller build -trimpath -buildvcs=false -o build/k7-controller ./cmd/k7-controller`; source entry point is `docker-controller/cmd/k7-controller/main.go`, host artifact `docker-controller/build/k7-controller`, image executable `/usr/local/bin/k7-controller`. Use the exact environment names, types and defaults in the contract. `HTTP_HOST` is required and must be configured to the host LAN IP. The Docker build must include canonical assets from repository-root `shared-ui/` and the local community preset index; use a repository-root build context and limit it with a root `.dockerignore`. Docker health check must run `/usr/local/bin/k7-controller healthcheck`, which probes `/health/live`; it must not probe readiness or lamp state. Linux host networking remains the initial candidate; explain firewall and LAN bind requirements.

## Implementation requirements

- Multi-stage, reproducible build; pinned base image versions/digests where repository practice permits; non-root runtime; foreground process and signal propagation.
- Target Linux AMD64 first and ARM64 if dependencies/build permit. State unsupported targets accurately.
- Compose persists `/data` for runtime UID/GID 10001, uses restart policy, a 20-second stop grace period and the specified liveness-only health check. Lamp disconnection must not fail the health check.
- Do not require privileged container, Docker socket or unnecessary capabilities. Document host-network trade-offs and optional deployment constraints.
- Include offline operation, host-managed Wi-Fi, Ethernet default route, source-IP binding, subnet collision and firewall guidance from `networking.md`.
- No credentials, image publishing, releases or automatic privileged networking.
- Keep deployment instructions clear that host networking is Linux-specific; provide only validated alternatives.

## Testing requirements

After task 06 integrates executable: run Dockerfile build and `docker compose config`; validate non-root identity, signal shutdown, volume persistence and health behavior with simulator/offline lamp. During independent drafting, static review is acceptable; clearly mark integration-dependent checks pending. Do not publish image.

## Acceptance criteria

- Container builds reproducibly for declared targets, runs non-root (UID/GID 10001) in the foreground and receives SIGTERM.
- Persistent mount is explicit; replacement does not erase `/data`.
- Health invokes `k7-controller healthcheck` with a 30-second interval, 3-second timeout, 20-second start period and 3 retries; it tests only `/health/live`, never lamp reachability or readiness.
- Compose config is valid and defaults expose web server only as documented.
- Deployment doc covers network risks and has no unverified interface-name assumptions.

## Expected deliverables

Owned packaging files and a report of build/config results, unsupported targets, network assumptions and checks awaiting task 06. Do not commit or push.

## Blocker reporting

Stop if executable, config or health contracts are unsettled, host-network assumptions cannot satisfy safe binding, or a privileged capability appears necessary. State exact required contract and practical options; do not silently add network privileges.
