# Task 04 — Docker and Deployment Packaging

## Objective and scope

Prepare production-oriented Dockerfile, Compose configuration, environment example and deployment README for the approved Go controller. Do not implement application code or claim a runnable image until task 06 supplies the real executable/config/health behavior.

## Required context

Read `AGENTS.md`, `docs/docker-controller/{architecture,networking,implementation-plan,risk-assessment,parallel-development,interface-contracts}.md`, existing `pc-bridge/go.mod`/build scripts, and any approved scaffold. Inspect Git status and branch. Confirm actual Linux host-network behavior and config contract from docs; do not assume macOS Docker has equivalent semantics.

## Assigned files and directories

Own only `docker-controller/Dockerfile`, `docker-controller/docker-compose.yml`, `docker-controller/.env.example`, `docker-controller/README.md`, and `docker-controller/.dockerignore`.

## Must not modify

Do not edit Go source, tests, shared UI, existing platform files, root project docs/config or other task files. Do not add privileged mode, Docker socket, host Wi-Fi management, routing, forwarding or NAT.

## Dependencies and contracts

Requires approved Go module/executable path, env names/defaults, data path, health endpoint and HTTP bind semantics. Proposed names are in `networking.md`: `TZ`, `K7_HOST`, `K7_PORT`, `K7_BIND_IP`, `HTTP_HOST`, `HTTP_PORT`, `DATA_DIR`, `LOG_LEVEL`; use only after confirmation against task 06 config. Linux host networking is a candidate with reduced port isolation; explain firewall and LAN bind requirements.

## Implementation requirements

- Multi-stage, reproducible build; pinned base image versions/digests where repository practice permits; non-root runtime; foreground process and signal propagation.
- Target Linux AMD64 first and ARM64 if dependencies/build permit. State unsupported targets accurately.
- Compose persists `/data`, uses restart policy and meaningful liveness health check that does not fail merely because lamp is disconnected.
- Do not require privileged container, Docker socket or unnecessary capabilities. Document host-network trade-offs and optional deployment constraints.
- Include offline operation, host-managed Wi-Fi, Ethernet default route, source-IP binding, subnet collision and firewall guidance from `networking.md`.
- No credentials, image publishing, releases or automatic privileged networking.
- Keep deployment instructions clear that host networking is Linux-specific; provide only validated alternatives.

## Testing requirements

After task 06 integrates executable: run Dockerfile build and `docker compose config`; validate non-root identity, signal shutdown, volume persistence and health behavior with simulator/offline lamp. During independent drafting, static review is acceptable; clearly mark integration-dependent checks pending. Do not publish image.

## Acceptance criteria

- Container builds reproducibly for declared targets, runs non-root/foreground and receives SIGTERM.
- Persistent mount is explicit; replacement does not erase `/data`.
- Health reports application state, not lamp reachability alone.
- Compose config is valid and defaults expose web server only as documented.
- Deployment doc covers network risks and has no unverified interface-name assumptions.

## Expected deliverables

Owned packaging files and a report of build/config results, unsupported targets, network assumptions and checks awaiting task 06. Do not commit or push.

## Blocker reporting

Stop if executable, config or health contracts are unsettled, host-network assumptions cannot satisfy safe binding, or a privileged capability appears necessary. State exact required contract and practical options; do not silently add network privileges.
