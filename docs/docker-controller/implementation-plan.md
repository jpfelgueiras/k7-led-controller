# Docker Controller Implementation Plan

> Stage 9 decisions D-1 through D-7 are approved. Stage 10 implementation has integrated Tasks 01/01B/02/03/04/05/06-Go/07/09. Playwright browser acceptance and Task 08 operator evidence are in progress. A read-only Linux `adjtimex` clock-trust adapter is wired into the executable; native Linux and packaged-runtime behavior remain unverified. The project is not approved for physical testing, unattended deployment, public release, or full parity claims until all applicable gates pass.

> Execution update: The approved plan has been implemented through workstreams 01–05 and sequential Task 06. The final tree uses a consolidated `internal/app` package for application assembly and reconciliation; the originally proposed standalone `internal/reconcile` package was not necessary. Evidence and remaining gates are recorded in `integration/final-integration-report.md`.

## Approval boundary

The Phase 0 architecture and implementation plan are approved. Phase 0.6 resolved the runtime contract; workstreams 01–05 and sequential Task 06 are now integrated on `feature/docker-controller`. No hardware tests, protocol probing, upstream platform changes, image publication or release were performed. Existing platform code remains unchanged.

## Recommended approach

Use Go 1.22+ as the Linux service/runtime, reusing the PC Bridge's proven native HTTP/TCP patterns and embedded shared UI. Build a separate always-on controller package/command so the existing PC Bridge remains a limited, backward-compatible product. Port the ESP32 behavior into a deterministic Go automation engine initially, with golden fixtures transcribed from the firmware. Extract a shared pure core later only if the extraction can be performed without importing Arduino/FreeRTOS/storage dependencies into the core or destabilizing firmware builds.

This recommendation uses the existing Go module and standard library (`pc-bridge/go.mod`), rather than introducing a new runtime. `Effects.cpp` is not currently portable: it depends on Arduino types, FreeRTOS, global state, local time, LittleFS and ArduinoJson. The protocol is duplicated already and has small but material differences.

## Proposed layout

```text
docker-controller/
  cmd/k7-controller/main.go
  internal/automation/
  internal/config/
  internal/persistence/
  internal/transport/          # reuse/refactor k7tcp only after package-boundary review
  internal/api/
  internal/reconcile/
  tests/                       # mock lamp and fixtures if Go package tests are insufficient
  Dockerfile
  docker-compose.yml
  README.md
  .env.example
docs/docker-controller/
  architecture.md
  feature-parity.md
  implementation-plan.md
  networking.md
  risk-assessment.md
```

Avoid moving current PC Bridge code just to satisfy this layout. A shared Go module layout/refactor should be a separately reviewed, backwards-compatible change. Embed one canonical `shared-ui` source and keep generated copies in sync through existing tooling.

## Phases and acceptance criteria

### Phase 1 — Linux transport and service skeleton

- Implement configurable TCP transport with address/source binding, connect/read/write timeouts, framing, decoding and response validation.
- Ensure one serialized command stream, bounded retry/backoff and queue coalescing for transient brightness requests.
- Classify command types: preview and hand luminance are transient; `ALL_SET` may persist schedule and must not be used for routine reconciliation without evidence.
- Add mock TCP lamp scenarios: successful read, delayed/partial/invalid response, refused connection, timeout, disconnect and reconnect.
- Serve shared UI/API while lamp is disconnected.
- Acceptance: protocol tests pass against evidence-derived fixtures; bad reads do not mutate saved desired state; transport error does not terminate service; no physical lamp is required.

### Phase 2 — Continuous automation and persistence

- Implement clock-injected schedule interpolation and modifier functions matching ESP32 behavior and order.
- Implement Smooth Ramp, tracked/fixed lunar, Feed, Maintenance, Siesta, Acclimation, Seasonal Shift, schedule shifting and timed expiries.
- Make mode conflict/precedence rules explicit. Persist absolute expiry for timed modes and recalculate current state after restart/outage.
- Persist settings/schedules/profile/active mode safely with schema version and atomic write/migration. Decide JSON vs SQLite after defining write patterns; JSON is adequate if writes remain low-volume and locked atomically.
- Add bounded reconciler: after reconnect compute current desired output; never replay stale per-tick outputs. Distinguish Desired / Last acknowledged / Unknown until ACK semantics established.
- Acceptance: deterministic tests cover time zones, DST, clock jumps, elapsed timers, modifiers in combination, restart recovery, no overlapping commands and no redundant commands.

### Phase 3 — API and shared UI

- Implement the API routes/fields inventory documented in `architecture.md`; serve the canonical desktop/mobile shared UI.
- Match `/api/capabilities`; expose lamp and automation diagnostics and errors without making the UI unavailable offline.
- Support presets, profiles, configuration, backup/restore and community presets without Internet dependency in core UI operation.
- Acceptance: API contract tests and browser-level smoke coverage demonstrate desktop/mobile controls, Effective Today and Right Now status against the backend; PC Bridge/ESP32 copies stay unchanged or generated from canonical UI as currently expected.

### Phase 4 — Container packaging

- Multi-stage build, non-root runtime, Linux AMD64 first and ARM64 where supported, persistent `/data`, env validation, stdout/stderr logs, SIGTERM graceful shutdown and restart policy.
- Use host networking first on Linux if source binding and web binding can be constrained; keep capabilities and privilege defaults minimal.
- Implement `GET /health/live`, `GET /health/ready`, `GET /api/controller/status`, and the `k7-controller healthcheck` probe exactly as defined in `interface-contracts.md`; liveness and readiness must not fail merely because the lamp is offline.
- Acceptance: container replacement preserves state; no Docker socket/privileged mode; documented Compose deployment; simulated lamp outage leaves web/API and scheduler process live.

### Phase 5 — Reliability, parity and hardware validation plan

- Run regression suite, cross-platform fixtures and failure injection.
- Review backup compatibility and migration rollback behavior.
- Validate supported physical K7 Mini/Pro and firmware versions only with explicit user approval; do not send experimental or destructive commands.
- Record hardware evidence and unknowns in `risk-assessment.md`; no “Hardware verified” status without test records.
- Acceptance: evidence supports each claimed behavior, documented limitations and safe recovery behavior.

### Phase 6 — Optional integrations

MQTT, Home Assistant discovery, metrics, multi-lamp support and image publishing are out of scope until the core is stable and separately approved.

## Approved architecture decisions

- Use Go for a separate always-on Linux controller command; retain the PC Bridge as-is at the product/API level.
- Reuse behavior through deterministic parity fixtures first; reconsider narrow C++ core extraction only after feasibility is established.
- Use host-managed networking and Linux host networking as the initial deployment, bind to required `HTTP_HOST`, and use optional `K7_BIND_IP` for lamp source selection. Apply D-1 standalone HTTPS/authentication, trusted-proxy authentication with configured trusted peers, or explicit loopback-only development mode; no unauthenticated fallback.
- Use `docker-controller/cmd/k7-controller/main.go`, build the `k7-controller` executable to `docker-controller/build/k7-controller`, and install it at `/usr/local/bin/k7-controller` in the image.
- Keep liveness independent of lamp connectivity; health endpoints and shutdown semantics are defined in `interface-contracts.md`.

## Initial implementation acceptance criteria

- No changes to Android, ESP32, PC Bridge UI semantics or existing routes are necessary for the new controller.
- No firmware persistent schedule writes are added to routine output updates.
- Lamp offline does not prevent web UI, API or automation engine startup.
- Restart and reconnect produce only the currently appropriate output after recomputation.
- Unit and mock-lamp tests cover the behaviors and failure cases identified in AGENTS.md.
- No physical lamp testing occurs without explicit approval.
