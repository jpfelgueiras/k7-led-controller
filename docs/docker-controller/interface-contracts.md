# Linux Controller Shared Interface Contracts

## Purpose and approval status

Phase 0 and Phase 0.5 are approved. The Go definitions in `docker-controller/internal/domain/model.go` and `docker-controller/internal/contracts/contracts.go` are the compile-time source of truth for shared component boundaries. Individual workstream functionality remains out of scope until the shared scaffold is committed and worktrees are based on that commit. Contract changes require coordinator review before implementation proceeds.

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

## Mock boundaries

- **Mock lamp:** task 05 supplies TCP server with injectable behavior: valid model echo/read response, valid command response fixtures only where observed, delayed response, fragmented response, invalid magic/end marker/length, silent timeout, connection close, refusal and recovery. Unknown ACK semantics remain explicitly marked and the mock must not teach production code an invented ACK rule.
- **Mock clock:** tests pass explicit instants/location or use a deterministic fake clock. No global fake time.
- **Mock persistence:** in-memory implementation with injectable load/save failures; production atomic file implementation belongs to integration.
- **Mock transport:** API/automation tests use a recording fake that records command type, sequence and payload; returns configurable errors and status.
- **Mock application services:** API tests inject fake use-case interfaces; tests assert route shape, offline behavior and mapping of validation/unavailable/internal errors.
