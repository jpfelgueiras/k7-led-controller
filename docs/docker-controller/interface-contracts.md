# Linux Controller Shared Interface Contracts

## Purpose and approval status

Phase 0, Phase 0.5 and Phase 0.6 are approved. The Go definitions in `docker-controller/internal/domain/model.go`, `docker-controller/internal/contracts/contracts.go`, and `docker-controller/internal/config/config.go` are the compile-time source of truth for shared data, component and process configuration contracts. Runtime contract resolution is committed after baseline `3ea41f0`; implementation worktrees must synchronize to this contract commit before relying on the additions. Contract changes require coordinator review before implementation proceeds.

## Package dependency direction

`domain` has no platform dependencies. `automation` depends on `domain`. `transport` depends on domain value types only where needed. `api` depends on application-facing interfaces and DTOs, not concrete transport or persistence. `app` composes persistence, automation, transport, reconciler and API. Avoid cycles; define interfaces where the consumer lives.

```text
cmd -> app -> {api, automation, domain, persistence, reconcile, transport}
api -> application-facing interfaces + domain DTOs
automation -> domain
reconcile -> automation output + transport output interface
transport -> protocol + net
persistence -> domain/config snapshots
```

## Shared value model

Channel brightness values are integers 0–100 inclusive; the independent master brightness setting is 0–200 to match firmware validation. Validate at boundaries; do not clamp malformed user requests silently. Internal arrays are fixed-size and indexed by the firmware's six wire channels: `White`, `RoyalBlue`, `Green`, `UV`, `Cyan`, `Red`. Mini exposes the first three physical channels; its unused wire slots are zero. Pro exposes all six. Preserve wire ordering in every serialization and test fixture.

Proposed Go-level data shapes (illustrative schema, not source code):

```go
type DeviceModel string // "k7mini" | "k7pro"
type Channels [6]uint8
type ScheduleRow struct {
    MinuteOfDay uint16 // 0..1439, strictly increasing in a day
    Channels Channels
}
type Schedule [24]ScheduleRow
type TimedMode struct {
    Kind string // feed | maintenance
    StartedAt time.Time
    ExpiresAt time.Time
    Intensity uint8
}
type LampSnapshot struct {
    Model DeviceModel
    AutoMode bool
    Manual Channels
    Schedule Schedule
    Name string
    ObservedAt time.Time
}
type OutputSnapshot struct {
    Desired Channels
    DesiredAt time.Time
    LastAcknowledged *Channels // nil until protocol semantics establish this
    LastAcknowledgedAt *time.Time
    LastAttempted *Channels
    LastAttemptAt *time.Time
    Unknown bool
    LastError string
}
```

The Go definitions include feed and maintenance duration/intensity settings, matching persisted ESP32 configuration. Master brightness supports the firmware's 0–200 range; channel output values remain 0–100. The master limit and modifier bounds are derived from `arduino/src/ApiServer.cpp` and `arduino/src/Effects.cpp`.

The schedule on the wire is 24 hourly rows; UI may represent each row as hour/minute plus six values. The chosen persisted schema must preserve all accepted UI/backup fields, profile names, preset key and modifier configuration. No external API or persistent JSON schema should serialize Go arrays by relying on implicit field order; use explicit JSON names and schema version.

### Configuration and automation input

`ControllerConfig` contains device model, base schedule, schedule shift, master brightness, channel visibility/limits, active preset/profile identifiers, modifier settings (siesta, lunar, acclimation, seasonal), persisted Feed/Maintenance session settings, and timezone name. `RuntimeState` carries optional manual output, smooth-ramp consent/active state, active timed modes with absolute expiry, and lunar stop override. The engine is pure: no filesystem, sockets, timers, environment reads or goroutines.

`AutomationInput` is a validated immutable config/runtime snapshot, an explicit `time.Time` instant, and IANA location. `AutomationResult` contains effective schedule, desired channels, selected mode/source, warnings, and next evaluation instant. Do not encode unavailable lamp observations as zeros.

## Component contracts

### Transport

Consumer-facing behavior is defined by `contracts.Lamp`: `ReadState(ctx) (LampSnapshot, error)`, `SetManual(ctx, Channels) error`, `Preview(ctx, Channels) error`, `SetMode(ctx, mode) error`, `SyncClock(ctx, time.Time) error`, and `PushSchedule(ctx, Schedule, manual Channels, mode) error`. Calls retain context cancellation and distinguish transient brightness/preview commands from persistent schedule writes.

Provide transport status separately: connection state, last successful exchange, last attempted command/error, and ACK confidence. Current source code discards ACK content, so until hardware/protocol evidence proves an acknowledgment, output must remain attempted/unknown rather than “acknowledged.” Do not add protocol commands. Retry only bounded, idempotent operations; do not blindly retry schedule writes.

Config contract: lamp host/port, optional source IP, connect/read/write timeouts and retry bounds. Source bind selection is separate from route selection; a bind failure must be visible. One command owner serializes operations; coalesce only unsent transient outputs, never reorder mode or persistent writes across output commands.

### Automation

Pure operation: `Evaluate(input AutomationInput) (AutomationResult, error)`. All ESP32 behavior and precedence must be transcribed from `Effects.cpp` / `Moon.cpp`; source references and fixture evidence accompany each behavior. `NextEvaluation` must account for hourly interpolation, mode expiry, lunar minute/window changes and daily schedule modifier updates. Wall clock jumps trigger recomputation from current instant, not replay of missed ticks.

### API

The API workstream defines handler-facing interfaces in its package after tracing route methods, payload keys, response fields and capability checks in `arduino/src/ApiServer.cpp` and the canonical shared UI. The smaller `contracts.Application` is the current shared baseline for config/state, lamp, preview/manual/schedule and status use cases; it is not a substitute for endpoint-by-endpoint route review. Handlers must not depend on concrete transport or open files.

The backend returns explicit desired, last-attempted, acknowledged-if-proven, unknown, connection and automation status. Lamp unavailability does not make `/api/state`, `/api/capabilities`, or static UI unavailable. Keep existing API compatibility while adding controller diagnostics. Validation errors are stable JSON `{ "error": "..." }` with appropriate 4xx status; unexpected failures return generic message and log detail.

### Persistence

Integration-owned `Store` boundary loads a versioned state and atomically saves a complete snapshot. A failed save must be surfaced and must not report the state as durably committed. Migrations are explicit and tested; preserve upstream backup import/export fields. Store should be mockable in API/app tests. Never persist monotonic clock readings; timed modes persist absolute expiry and are recalculated after restart.

### Reconciler

Single serialized worker consumes latest desired output and transport status. It sends at most one operation at a time. On startup, lamp reconnect, config mutation, clock step or mode transition, evaluate current desired output and reconcile; discard stale queued outputs. Suppress redundant transmissions only when last state is known. Unknown state after process restart/disconnect requires a safe read/reconcile decision; no success or ACK is inferred from a TCP write.

## HTTP contract reference

Canonical source is `shared-ui/index.html` and `mobile.html`; firmware route definitions are in `arduino/src/ApiServer.cpp`. Phase 0 inventory includes `/api/version`, `/api/capabilities`, `/api/devices`, `/api/config`, `/api/state`, lamp read/preview/hand/push/master/time routes, presets/community presets/profiles, `/api/backup`, all ramp/feed/maintenance/siesta/lunar/acclimation/seasonal routes, warning status and output status. Task 03 must produce endpoint-by-endpoint contract tests from the actual route handlers before claiming compatibility. Route name alone is not sufficient; method, payload and response schemas must match.

## Runtime configuration contract

`docker-controller/internal/config.Config` and `config.Parse` are the source of truth for environment names, types, defaults and syntax/range validation. `HTTP_HOST` is intentionally required: set it to a specific LAN IP assigned to the host. This avoids silently binding the UI to every interface. Parsing rejects non-IP, unspecified and multicast addresses; the operating system bind confirms that the IP is locally available. The server binds exactly `net.JoinHostPort(HTTP_HOST, HTTP_PORT)`; a bind error is fatal and reported at startup. The container uses Linux host networking in the initial deployment, so no Docker port mapping is used. Do not configure routes or Wi-Fi credentials through the application.

| Variable | Type and validation | Default |
| --- | --- | --- |
| `TZ` | IANA timezone name accepted by `time.LoadLocation` | `Europe/Lisbon` |
| `K7_HOST` | Specific unicast IP literal for the lamp; unspecified, multicast and IPv4 limited-broadcast addresses rejected | `192.168.4.1` |
| `K7_PORT` | Base-10 integer, 1–65535 | `8266` |
| `K7_BIND_IP` | Optional unicast IP literal; unspecified, multicast and IPv4 limited-broadcast addresses rejected; it need not be present at startup, and a later bind/connect failure is a recoverable lamp-offline state | unset |
| `K7_CONNECT_TIMEOUT` | Go duration, greater than 0 and at most 1 minute | `500ms` |
| `K7_RESPONSE_TIMEOUT` | Go duration, greater than 0 and at most 1 minute | `500ms` |
| `HTTP_HOST` | Required specific unicast IP literal for the intended LAN interface; unspecified, multicast and IPv4 limited-broadcast addresses rejected; OS bind verifies local availability | no default |
| `HTTP_PORT` | Base-10 integer, 1–65535 | `8080` |
| `DATA_DIR` | Absolute filesystem path | `/data` |
| `LOG_LEVEL` | `debug`, `info`, `warn`, or `error` (case-insensitive) | `info` |

Unknown variables are ignored. Invalid values fail startup with the variable name and safe validation detail. Startup creates `DATA_DIR` with mode `0750` when missing, never changes permissions on an existing directory, and fails clearly if the effective process user cannot write there. The container runs as UID/GID `10001`; its `/data` mount must be writable by that identity. Persistent files use atomic replacement within `DATA_DIR`.

## Process, health and lifecycle contract

- Module: `docker-controller/`; source entry point: `docker-controller/cmd/k7-controller/main.go`; executable name: `k7-controller`.
- From repository root, build with `go -C docker-controller build -trimpath -buildvcs=false -o build/k7-controller ./cmd/k7-controller`. The host artifact is `docker-controller/build/k7-controller`; the image installs it as `/usr/local/bin/k7-controller`.
- Normal invocation starts the foreground service. `k7-controller healthcheck` performs an HTTP GET to the configured `HTTP_HOST:HTTP_PORT` liveness endpoint, with a 2-second request timeout; it exits zero only for HTTP 200 and JSON `status: "live"`, otherwise nonzero. It does not open a lamp connection.
- `GET /health/live` returns HTTP 200 while the process can serve and its runtime supervisor has no fatal condition, with `{"status":"live","version":"<version-or-dev>","uptime_seconds":<integer>}`. It may return HTTP 503 with `status: "not_live"` for a fatal local runtime condition or while shutting down. Lamp connectivity is never a liveness condition.
- `GET /health/ready` returns HTTP 200 and `{"status":"ready","checks":{"configuration":"ready","persistence":"ready","automation":"ready"}}` after configuration/state load and automation startup. It returns HTTP 503 and `status: "not_ready"` when one or more local prerequisites have not completed or failed; each check value is `"starting"`, `"ready"`, or `"failed"`. During shutdown, readiness is immediately `not_ready`. Lamp status is excluded from readiness checks; a disconnected lamp does not make the application unready.
- `GET /api/controller/status` returns HTTP 200 while the application is live, including when the lamp is offline. The response is the `contracts.ControllerStatus` shape and reports `lamp.connection` as `unknown` before the first connection attempt, `connected` after a successful exchange, or `disconnected` after a failed/lost connection. It includes last exchange/attempt, last error, automation status and desired/attempted/acknowledged-if-proven output. Current protocol evidence does not prove ACK semantics; `acknowledgements_verified` remains false and output remains unknown unless later evidence changes this contract.
- Startup fails for invalid configuration, inaccessible persistent storage, migration/state corruption that cannot be recovered, or failure to bind the configured HTTP address. It does not fail because the lamp cannot connect. The HTTP/API/UI starts while transport retries with bounded backoff.
- On SIGTERM/SIGINT, mark readiness false first, stop accepting new application work, cancel and join automation/reconciliation/transport workers, then gracefully shut down HTTP within 15 seconds. Do not send an assumed-safe lamp command on shutdown. Compose `stop_grace_period` is at least 20 seconds.
- Docker health checks call `k7-controller healthcheck` every 30 seconds, with a 3-second timeout, 20-second start period and 3 retries. They check liveness only; a lamp outage must not mark the container unhealthy. Readiness remains available for external/operator diagnostics and is not the Docker health test.

`internal/config` implements parsing and validation of this environment contract and data-directory write access. The executable, HTTP handlers, application assembly, lamp status wiring and shutdown orchestration remain task 03/06 implementation work and must not be inferred complete from these definitions.

## Mock boundaries

- **Mock lamp:** task 05 supplies TCP server with injectable behavior: valid model echo/read response, valid command response fixtures only where observed, delayed response, fragmented response, invalid magic/end marker/length, silent timeout, connection close, refusal and recovery. Unknown ACK semantics remain explicitly marked and the mock must not teach production code an invented ACK rule.
- **Mock clock:** tests pass explicit instants/location or use a deterministic fake clock. No global fake time.
- **Mock persistence:** in-memory implementation with injectable load/save failures; production atomic file implementation belongs to integration.
- **Mock transport:** API/automation tests use a recording fake that records command type, sequence and payload; returns configurable errors and status.
- **Mock application services:** API tests inject fake use-case interfaces; tests assert route shape, offline behavior and mapping of validation/unavailable/internal errors.
