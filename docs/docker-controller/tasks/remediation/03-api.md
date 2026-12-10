# Remediation 03 — Implement Runtime Health and Verify UI Route Schemas

## Original workstream

Workstream 03 — Shared UI Web API, branch `docker/web-api`.

## Blocker and root cause

The API registers the shared UI routes and generic service dispatch but omits required `/health/live`, `/health/ready`, and `/api/controller/status` handlers. Its `Options` has no typed runtime-health dependency, so handlers cannot implement lamp-independent liveness/readiness or return controller snapshots without encoding health in generic services. Current tests primarily assert methods and generic JSON presence rather than exact UI request/response contracts and capability/error behavior.

## Required baseline commit

Start from API report tip `dfe1f2916e644ce28caafd8fef43856c04c73c73` on `docker/web-api`. Verify `git rev-parse feature/docker-controller` equals the baseline hash reported by the coordinator; cherry-pick `0f39ab107ac37b45c1dcce724c2302b6f32b46d2`, then `feature/docker-controller`, before changing `Options`. Preserve all existing API implementation/report commits.

## File ownership

Own only `docker-controller/internal/api/**`. Do not edit shared `contracts`, domain, app, transport, UI assets, task 05 testdata/tests, packaging, or upstream platform files. API handler unit tests remain inside this owned package.

## Dependencies and interfaces

`api.Options` must accept `contracts.HealthProvider`, whose methods return in-memory `LivenessResponse`, `ReadinessResponse`, and `ControllerStatus` snapshots. Health/status handlers must never call `contracts.Lamp` or generic operations that perform lamp I/O. The provider methods and handlers must not wait on transport locks; status snapshots are independently synchronized. Read `tasks/03-web-api.md`, `interface-contracts.md`, the API implementation report, both canonical `shared-ui/index.html` and `mobile.html`, and the matching `arduino/src/ApiServer.cpp` handlers and validation. The app supplies cached local state and health snapshots; this task must not implement app behavior.

## Required changes

1. Implement `GET /health/live` and `GET /health/ready` with the exact JSON shapes and 200/503 status rules in `interface-contracts.md`. Lamp state must not affect either endpoint.
2. Implement `GET /api/controller/status` from the typed in-memory provider, returning the `contracts.ControllerStatus` shape while live even when the lamp is unknown/disconnected. Keep acknowledgement confidence false unless evidence changes.
3. Handle missing health provider safely and deterministically; do not panic or silently claim readiness.
4. Trace all UI-consumed routes at method, request schema, response fields, status/error mapping and capability-guard level against both UI files and ESP32 route handlers. Correct mismatches only within API ownership and document routes with no firmware equivalent.
5. Expand package tests to assert exact health/status JSON and status codes, unknown/disconnected lamp responses, offline generic service errors, malformed payloads, wrong methods, capability gating, and static `/static/` asset paths using a fixture `fs.FS`.
6. `/api/wifi/signal` is optional Linux-specific telemetry: the mobile UI catches failure and renders “no signal.” Do not invent Wi-Fi RSSI; return a clear unavailable response or retain the UI-tolerated error behavior.
7. Prove an HTTP health/status request completes promptly while a fake or real test transport operation is deliberately blocked; the handler must use only a previously captured in-memory snapshot.

## Testing requirements

- Run `gofmt` on owned files.
- Run `go test ./internal/api`, `go test -race ./internal/api`, `make check`, and `make test-race` from repository root.
- Use a fake `HealthProvider` with controlled snapshots. Prove no service/lamp command is called by health/status handlers.
- Add no external-network dependencies; do not contact the lamp.

## Acceptance criteria

- All three runtime endpoints exist with exact documented JSON and HTTP status behavior.
- Liveness/readiness remain healthy/ready with a disconnected lamp when local checks are ready.
- Health/status handlers complete within a bounded local response time while a lamp operation is blocked, without waiting on the transport or calling services that perform lamp I/O.
- Status includes lamp connection and unknown output state without asserting ACK.
- UI route method/payload/response/capability behavior is traceable and tested for the routes the UI calls.
- Static handlers serve canonical asset paths from the injected filesystem.
- Implementation remains within `internal/api/**` and all required checks pass.

## Deliverables and blocker reporting

Commit API-only fixes on `docker/web-api` and add a supplemental report or amend only the report on that branch; do not rewrite earlier history. Report each route checked, exact commands/results, and any route whose UI or ESP32 contract remains ambiguous. Escalate shared-contract changes rather than making them in this worktree.
