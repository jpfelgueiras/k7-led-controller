# Task 03 — Shared UI Web API

## Objective and scope

Implement Go HTTP handlers and static UI serving for the new controller, compatible with the canonical shared UI route and payload contracts. Handlers use injected interfaces and remain responsive with the lamp offline. Do not assemble the application or implement transport/automation.

## Required context

Read `AGENTS.md`, `docs/docker-controller/{architecture,feature-parity,implementation-plan,interface-contracts,parallel-development}.md`, `shared-ui/index.html`, `shared-ui/mobile.html`, `arduino/src/ApiServer.cpp`, and `pc-bridge/internal/bridge/server.go`. Inspect Git status and branch. Trace actual request methods, payload keys, response schemas and capability guards in source before coding.

## Assigned files and directories

Own only `docker-controller/internal/api/**`. Do not add shared fixtures; coordinate needs with task 05.

## Must not modify

Do not modify `shared-ui/` or generated copies, existing platform source, other `docker-controller/internal/**`, tests/testdata outside your owned path, module files, packaging or docs. No ad hoc API contract edits.

## Dependencies and contracts

Requires approved contracts/scaffold. Define handler-facing interfaces in the API package where consumer-owned, or use approved shared domain types. Do not import concrete transport, persistence or app packages. Match existing shared UI methods, payload fields, response structure and error expectations; API route list in architecture is an inventory, not a complete schema.

## Implementation requirements

- Implement all applicable UI routes: version/capabilities/devices/config/state; lamp read, preview, manual/hand, push, master and time; presets/community presets/profiles; backup; ramp/feed/maintenance/siesta/lunar/acclimation/seasonal; warning and output status.
- Build an endpoint matrix from source and cover methods, payloads, response fields and capability-dependent behavior. Explicitly document any route that cannot be implemented without a decision.
- Keep liveness/static UI/state routes operational if lamp transport is unavailable; map dependency errors to 503 while retaining diagnostics.
- Implement and test `GET /health/live` and `GET /health/ready` with the exact response schemas/status rules in `interface-contracts.md`. Liveness reports only process/runtime health; readiness checks configuration, persistence and automation startup, and excludes lamp connectivity.
- Implement `GET /api/controller/status` from the injected application status, returning HTTP 200 while the lamp is unknown/disconnected and preserving transport/output unknown semantics.
- Accept a `contracts.HealthProvider` through `Options`; health/status handlers must read its in-memory snapshots and must not initiate lamp transport operations.
- Validate payloads and return stable JSON errors. Do not expose secrets, paths or stack traces.
- Serve the canonical `shared-ui` assets through a mechanism compatible with the approved module layout; do not fork or edit UI.
- Advertise truthful capabilities. Unknown ACK state remains unknown; do not label write attempt as acknowledged.
- Keep handlers thin; use injected service interfaces. No global mutable state or background workers.

## Testing requirements

Test each handler's method, status, JSON shape, validation errors, missing resource and unavailable-dependency mapping using fakes. Add table-driven route contract tests based on actual source. Verify desktop/mobile static assets load and UI paths resolve. Do not require browser internet or physical hardware.

## Acceptance criteria

- Endpoint matrix and handler behavior align with canonical UI and firmware schemas.
- API remains available and serves cached state while fake lamp reports offline.
- Liveness remains HTTP 200 during lamp offline; readiness reflects only local prerequisites; controller status explicitly reports `unknown` or `disconnected` lamp state.
- Capabilities accurately represent implemented service support.
- `gofmt` and API tests pass; report exact commands/results and routes deferred.

## Expected deliverables

API package, endpoint contract tests in owned path, and a concise report of route coverage and discrepancies. Do not commit or push.

## Blocker reporting

Stop if a route depends on undocumented semantics, API compatibility requires a `shared-ui` change, contract DTOs conflict with source, or ownership must expand. Report route/source references, expected and observed schemas, impact and options. Do not break other platform UI.
