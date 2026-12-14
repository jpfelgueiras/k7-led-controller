# Linux Controller Shared Interface Contracts

## Purpose and approval status

Phases 0–9 architecture decisions are approved, and Tasks 01–09 plus supplemental 01B are integrated on runtime candidate 71bffdc4400a2fd7060f97be1631d573218cc884. Go definitions in docker-controller/internal/domain/model.go, internal/contracts/contracts.go, and internal/config/config.go are the compile-time source for the implemented types. This document records approved interface behavior; it is not itself an implementation. Stage 11 native Linux results and remaining validation limits are recorded in reports/audit/10-stage11-native-linux.md.

## Package dependency direction

`domain` has no platform dependencies. `automation` depends on `domain`. `transport` depends on domain value types only where needed. `api` depends on application-facing interfaces and DTOs, not concrete transport or persistence. `app` composes persistence, automation, transport, reconciler and API. Avoid cycles; define interfaces where the consumer lives.

```text
cmd -> app -> {api, automation, domain, persistence, transport}
api -> application-facing interfaces + domain DTOs
automation -> domain
app -> serialized command owner + state reconciliation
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

`ControllerConfig` contains device model, base schedule, shift, master, active preset/profile identifiers, modifiers, Feed/Maintenance settings and timezone. `ChannelLimits` and `ChannelVisibility` remain legacy snapshot/profile compatibility fields only; active channel preferences are UI-local and are neither persisted as controller preferences nor applied by the engine/service. UI applies caps/visibility exactly once when constructing a pushed schedule. `RuntimeState` carries optional manual output, ramp state, wall-clock timed-mode expiry, `LunarActive` and independent `LunarStopped`. The application keeps a separate monotonic runtime deadline outside persisted snapshots. Legacy snapshots without `lunar_active` decode as false. The engine is pure: no filesystem, sockets, timers, environment reads or goroutines.

`AutomationInput` is a validated immutable config/runtime snapshot, explicit `time.Time`, IANA location and `ClockStatus`; the evaluator may produce time-dependent output only when `Clock.Validity == ClockValid`. A timestamp alone cannot establish trust. The production Linux adapter performs a read-only `adjtimex` query (`modes=0`) and returns ClockValid only when the wall clock passes the established sanity threshold and the kernel reports neither `STA_UNSYNC` nor `STA_CLOCKERR`. Query errors and non-Linux hosts remain ClockUnknown; they never fall back to unauthenticated time. This uses the host kernel's local time discipline and requires no Internet access from the controller, but it does not independently prove absolute time accuracy. Stage 11 verified that the exact non-root image can query a synchronized Debian host under default seccomp without CAP_SYS_TIME. A native host with a trusted RTC/NTP/PTP discipline is still required to exercise the packaged invalid, query-error and recovery transitions before C-35 is closed. Under D-2, invalid time blocks a new time-dependent result and surfaces the fault; it never creates an off command or synthetic brightness. On validation, recompute current state without replaying missed ticks.

## Component contracts

### Transport

Consumer-facing behavior is defined by `contracts.Lamp`: `ReadState(ctx) (LampSnapshot, error)`, `SetManual(ctx, Channels) error`, `Preview(ctx, Channels) error`, `SetMode(ctx, mode) error`, `SyncClock(ctx, time.Time) error`, and `PushSchedule(ctx, Schedule, manual Channels, mode) error`. Calls retain context cancellation and distinguish transient brightness/preview commands from persistent schedule writes.

Provide transport status separately: connection state, last successful exchange, last attempted command/error, and ACK confidence. Current source code discards ACK content, so until hardware/protocol evidence proves an acknowledgment, output must remain attempted/unknown rather than “acknowledged.” Do not add protocol commands. Retry only bounded, idempotent operations; do not blindly retry schedule writes. Clock synchronization is a lamp write: require explicitly valid host-clock trust and dispatch through the serialized application command owner, rechecking trust at dispatch. Health/status snapshots must use independent in-memory synchronization and remain responsive while a transport operation is blocked; do not hold a status lock across network I/O.

Read-all frame contract: parse a bounded, count-driven response with 0–24 rows and the validated terminator. The shared `domain.Schedule` requires 24 rows. Return an error satisfying `contracts.ErrIncompleteSchedule` for fewer than 24 rows after consuming and validating the response; never synthesize, pad, or silently discard schedule rows. The caller must retain its prior persisted schedule and report the incomplete read. This preserves current domain compatibility without widening persisted schedule semantics.

Config contract: lamp host/port, optional source IP, connect/read/write timeouts and retry bounds. Source bind selection is separate from route selection; a bind failure must be visible. One command owner serializes operations; coalesce only unsent transient outputs, never reorder mode or persistent writes across output commands.

### Automation

Pure operation: `Evaluate(input AutomationInput) (AutomationResult, error)`. All ESP32 behavior and precedence must be transcribed from `Effects.cpp` / `Moon.cpp`; source references and fixture evidence accompany each behavior. `NextEvaluation` must account for hourly interpolation, mode expiry, lunar minute/window changes and daily schedule modifier updates. Wall clock jumps trigger recomputation from current instant, not replay of missed ticks.

### API

The API workstream defines handler-facing interfaces in its package after tracing route methods, payload keys, response fields and capability checks in `arduino/src/ApiServer.cpp` and the canonical shared UI. The smaller `contracts.Application` is the current shared baseline for config/state, lamp, preview/manual/schedule and status use cases; it is not a substitute for endpoint-by-endpoint route review. Handlers must not depend on concrete transport or open files.

The backend returns explicit desired, attempted, acknowledged-if-proven, actual-known/unknown, connection, clock, model-mismatch, security and automation status. Lamp unavailability does not make state, capabilities, health or static UI unavailable. Only minimal `/health/live` and `/health/ready` probes may be unauthenticated; every `/api/*` route, including controller status, requires app authentication and authorization. Standalone uses built-in HTTPS, secure authenticated sessions and CSRF/Origin validation. Trusted-proxy still authenticates in the app and trusts forwarding only from configured peer CIDRs; never trust client identity headers. Insecure development requires explicit loopback-only configuration, is visibly reported and never a fallback. Mutation JSON validates content type and origin. Limit request bodies to 1 MiB, API concurrency to 32 active requests, body-read time to 15 seconds, header timeout to 5 seconds and idle time to 60 seconds. Limit profile names to 128 UTF-8 bytes, count to 100, each profile to 64 KiB and serialized snapshot to 16 MiB. Authentication is limited to 10 attempts per minute per source with burst 5 and no permanent lockout. Persist only password hashes/session secrets, never credentials; use constant-time secret checks, protected secret files and bounded login attempts. Validation errors are stable JSON with appropriate 4xx status; unexpected failures return generic text and safe logs.

### Persistence

Integration-owned `Store` boundary loads a versioned state and atomically saves a complete snapshot. A failed save must be surfaced, retain the previous in-memory/persisted state, and affect readiness/diagnostics according to the agreed failure contract. Migrations are explicit and tested; preserve upstream backup import/export fields. Validate DATA_DIR owner, permissions, path type, writability and required filesystem durability. Default expected owner is the effective process UID; reject group/other-writable paths. `DATA_DIR_ALLOW_FOREIGN_OWNER=true` may override expected-owner mismatch only, never symlink/path/mode/writability/atomicity/durability requirements; report its use. Never silently chmod/chown. New directories request 0750 and data files use 0600. Never persist monotonic readings; persist wall expiry for timed-mode restart recovery.

### Reconciler

One generation-aware application command owner serializes all lamp writes, previews and state transitions. On reconnect, configuration mutation, validated clock recovery or mode transition, compute the latest valid state and discard stale work; never replay missed ticks. Track desired, attempted, ACKed-if-proven and actual-known separately. A TCP write/drain never proves ACK or actual output. Retries/reassertion are bounded and event-driven; never routine persistent ALL_SET. Preview is a cancellable, non-persistent bounded lease (default 10 seconds, no request above 30 seconds). It is eligible only with a known schedule, valid/reconciled model, valid clock, connected transport, and no active Feed/Maintenance override; it rejects Mini unused-channel values. A newer schedule/manual/master/model/clock/Lunar/timed-mode generation invalidates it. It is never queued for reconnect; cancellation/expiry recomputes only the latest valid desired state. Shutdown cancels Preview without sending an assumed-safe command.

## HTTP contract reference

Canonical source is `shared-ui/index.html` and `mobile.html`; firmware route definitions are in `arduino/src/ApiServer.cpp`. Phase 0 inventory includes `/api/version`, `/api/capabilities`, `/api/devices`, `/api/config`, `/api/state`, lamp read/preview/hand/push/master/time routes, presets/community presets/profiles, `/api/backup`, all ramp/feed/maintenance/siesta/lunar/acclimation/seasonal routes, warning status and output status. Task 03 must produce endpoint-by-endpoint contract tests from the actual route handlers before claiming compatibility. Route name alone is not sufficient; method, payload and response schemas must match.

Preview preserves the existing `channels` request and accepts optional integer `duration_ms`; omitted duration defaults to 10000 ms, valid range is 1–30000 ms. Success returns the existing `ok` plus a `preview` object containing generation and RFC3339 expiry. `POST /api/preview/cancel` accepts that generation and returns whether the active lease was canceled. Existing clients that ignore added response fields remain compatible. A newer control/mode transition cancels the lease before applying; disconnect, clock fault, model mismatch and shutdown cancel without queueing or restoration over a dead connection. When connected again, only current persisted state is reconciled. Preview is rejected if its end cannot restore a known current state. This is the D-5 contract.

## Runtime configuration contract

`docker-controller/internal/config.Config` and `config.Parse` are the source of truth for environment names, types, defaults and syntax/range validation. `HTTP_HOST` is required and must be a specific locally assigned address. In standalone mode it serves built-in HTTPS. In trusted-proxy mode, bind to a backend address reachable only from explicitly configured proxy CIDRs; firewall/documentation must prevent direct untrusted access. In insecure-development mode, require loopback only and emit an explicit warning. Never trust arbitrary forwarded or identity headers. Bind/config/security failures are fatal; no automatic insecure fallback is allowed. The container uses Linux host networking in the initial deployment, so no Docker port mapping is used. Do not configure routes or Wi-Fi credentials through the application.

| Variable | Type and validation | Default |
| --- | --- | --- |
| `TZ` | IANA timezone name accepted by `time.LoadLocation` | `Europe/Lisbon` |
| `K7_HOST` | Specific unicast IP literal for the lamp; unspecified, multicast and IPv4 limited-broadcast addresses rejected | `192.168.4.1` |
| `K7_PORT` | Base-10 integer, 1–65535 | `8266` |
| `K7_BIND_IP` | Optional unicast IP literal; unspecified, multicast and IPv4 limited-broadcast addresses rejected; it need not be present at startup, and a later bind/connect failure is a recoverable lamp-offline state | unset |
| `K7_CONNECT_TIMEOUT` | Go duration, greater than 0 and at most 1 minute | `500ms` |
| `K7_RESPONSE_TIMEOUT` | Go duration, greater than 0 and at most 1 minute; bounds the full read-state response | `5s` |
| `HTTP_HOST` | Required specific unicast IP literal for the intended LAN interface; unspecified, multicast and IPv4 limited-broadcast addresses rejected; OS bind verifies local availability | no default |
| `HTTP_PORT` | Base-10 integer, 1–65535 | `8080` |
| `DATA_DIR` | Absolute filesystem path | `/data` |
| `LOG_LEVEL` | `debug`, `info`, `warn`, or `error` (case-insensitive) | `info` |
| `SECURITY_MODE` | `standalone`, `trusted-proxy`, or explicit `insecure-development` | `standalone` |
| `TLS_CERT_FILE` / `TLS_KEY_FILE` | Required readable certificate/key in standalone mode; key remains private | unset |
| `ADMIN_PASSWORD_FILE` | Required only until an administrator credential is provisioned; password is hashed and never persisted in plaintext; auth stays enabled in all modes | unset |
| `TRUSTED_PROXY_CIDRS` | Required nonempty peer CIDR list in trusted-proxy mode; only immediate-peer matches may trust forwarding metadata; ignored otherwise | unset |
| `DATA_DIR_ALLOW_FOREIGN_OWNER` | Explicit boolean ownership-only override; never bypasses mode, path, write or durability checks | `false` |

Transport maps `K7_CONNECT_TIMEOUT` to TCP dial and `K7_RESPONSE_TIMEOUT` to the complete state-read response (up to 5s). The current transport's bounded write deadline remains 2s and its best-effort control-response drain remains 150ms. These short control drains discard bytes and are not acknowledgement validation.

Unknown variables are ignored. Invalid or incomplete security settings fail startup with safe diagnostics. Standalone is the default and requires readable TLS certificate/key and initial administrator credential material. Trusted-proxy requires explicit proxy CIDRs and still requires app authentication; only forwarding metadata from a configured peer may be considered, and direct backend exposure must be firewalled and documented. Insecure development requires explicit loopback HTTP; it is visibly reported and cannot be selected as fallback. Credentials/passwords are not logged or stored in plaintext. Password hashes and session secrets are protected in the validated data directory. DATA_DIR policy follows ADR D-6: new directories request mode 0750; expected owner is the effective runtime UID; existing ownership/mode are checked; foreign-owner override does not bypass integrity conditions. Container UID/GID is 10001. Persistent files use mode 0600 and atomic replacement plus required directory durability checks.

## Process, health and lifecycle contract

- Module: `docker-controller/`; source entry point: `docker-controller/cmd/k7-controller/main.go`; executable name: `k7-controller`.
- From repository root, build with `go -C docker-controller build -trimpath -buildvcs=false -o build/k7-controller ./cmd/k7-controller`. The host artifact is `docker-controller/build/k7-controller`; the image installs it as `/usr/local/bin/k7-controller`.
- Normal invocation starts the foreground service. `k7-controller healthcheck` performs an HTTP GET to the configured `HTTP_HOST:HTTP_PORT` liveness endpoint, with a 2-second request timeout; it exits zero only for HTTP 200 and JSON `status: "live"`, otherwise nonzero. It does not open a lamp connection.
- `GET /health/live` returns HTTP 200 while the process can serve and its runtime supervisor has no fatal condition, with `{"status":"live","version":"<version-or-dev>","uptime_seconds":<integer>}`. It may return HTTP 503 with `status: "not_live"` for a fatal local runtime condition or while shutting down. Lamp connectivity is never a liveness condition.
- `GET /health/ready` returns HTTP 200 and `{"status":"ready","checks":{"configuration":"ready","persistence":"ready","automation":"ready"}}` after configuration/state load and automation startup. It returns HTTP 503 and `status: "not_ready"` when one or more local prerequisites have not completed or failed; each check value is `"starting"`, `"ready"`, or `"failed"`. During shutdown, readiness is immediately `not_ready`. Lamp status is excluded from readiness checks; a disconnected lamp does not make the application unready. Clock/model faults are exposed in controller status and do not trigger process/container restart loops; readiness indicates local config, storage and automation-supervisor availability.
- Authenticated `GET /api/controller/status` returns HTTP 200 while the application is live, including when the lamp is offline. The response is the `contracts.ControllerStatus` shape and reports `lamp.connection` as `unknown` before the first attempt, `connected` after a successful transport operation, or `disconnected` after a failed/lost operation. A successful TCP connect/write is transport reachability only, not a lamp acknowledgement. It includes last operation/attempt, last error, automation status and desired/attempted/acknowledged-if-proven output. Current protocol evidence does not prove ACK semantics; `acknowledgements_verified` remains false and output remains unknown unless later evidence changes this contract.
- Startup fails for invalid configuration, inaccessible persistent storage, migration/state corruption that cannot be recovered, or failure to bind the configured HTTP address. It does not fail because the lamp cannot connect. The HTTP/API/UI starts while transport retries with bounded backoff.
- On SIGTERM/SIGINT, mark readiness false first, stop accepting new application work, cancel and join automation/reconciliation/transport workers, then gracefully shut down HTTP within 15 seconds. Do not send an assumed-safe lamp command on shutdown. Compose `stop_grace_period` is at least 20 seconds.
- Docker health checks call `k7-controller healthcheck` every 30 seconds, with a 3-second timeout, 20-second start period and 3 retries. They check liveness only; a lamp outage must not mark the container unhealthy. Readiness remains available for external/operator diagnostics and is not the Docker health test.

The API receives a typed snapshot provider:

```go
type HealthProvider interface {
    Liveness() LivenessResponse
    Readiness() ReadinessResponse
    ControllerStatus() ControllerStatus
}

type AuthStateStore interface {
    LoadAuthState(context.Context) (SecuritySnapshot, error)
    SaveAuthState(context.Context, SecuritySnapshot) error
}

type ClockStatusProvider interface {
    Clock
    Status() ClockStatus // unavailable or uncertain validation is invalid
}

type AutomationInput struct {
    Config ControllerConfig
    Runtime RuntimeState
    At time.Time
    Zone string
    Clock ClockStatus
}
```

These methods are fast, in-memory snapshot reads. Health handlers do not call lamp transport or persistence/network I/O and do not wait on locks held during transport. Only the minimal live/ready health endpoints are unauthenticated; `/api/controller/status` requires an authenticated session. Liveness/readiness status mappings remain 200 for live/ready and 503 otherwise; lamp connectivity does not affect either.

internal/config and cmd/k7-controller implement the approved runtime contract, including the security modes, data-directory owner policy, expanded status fields and health provider. Stage 11 confirmed the exact non-root image can query synchronized host clock state with the default seccomp profile. Live invalid/error/recovery clock transitions and simulator Wi-Fi routing remain open.

### Stage 9 approved runtime status and behavior contract

`contracts.ControllerStatus` may carry optional `ClockStatus`, `ModelStatus`, `SecurityStatus`, and `TimedModeStatus` snapshots. Clock invalidity blocks time-dependent output and is visible independently of lamp connectivity. A configured/detected model mismatch blocks model-dependent writes until explicit reconciliation. A timed mode can report inactive, active or suspended; invalid startup time preserves the persisted expiry and suspends the override until clock validation, then expires or resumes for remaining time. Security status explicitly reports the configured mode and any insecure-development warning.

The `contracts.Application` preview call accepts `PreviewRequest` and returns a `PreviewLease`; `CancelPreview` identifies the lease. The app command owner is authoritative. Preview does not alter persisted schedule, is rejected when disconnected, is never queued for reconnect, is canceled on shutdown, and expiry/cancellation recomputes current desired state.

### Approved ESP32 Lunar state and precedence

`RuntimeState.LunarActive` and `RuntimeState.LunarStopped` model separate upstream state. `/api/lunar/start` sets active and clears stopped; `/api/lunar/stop` clears active and sets stopped. Automatic eligibility remains `Lunar.Enabled && !LunarStopped`; manual activation can run even when the automatic setting is disabled. Both paths remain gated by the effective Lunar window, `lunarScheduleAllowsNow()`, and positive moon illumination before an overlay changes output. `applyLunarOverlay()` runs after master brightness and raises Pro/Mini channel 1, plus Pro channel 4, to the moon-derived minimum.

The source establishes the steady-state behaviors below. “Immediate call” refers to the explicit API start/stop path, which directly calls `lunarApplyNow()`/`lunarRestoreNow()` in addition to starting/stopping tasks. Do not silently normalize this behavior into a different precedence:

| Runtime mode | Normal/task output path | Lunar interaction established in ESP32 source | Parity implementation rule / evidence limit |
| --- | --- | --- | --- |
| Scheduled auto | Schedule interpolation → Siesta → master brightness | `lampWorkerTask`, `scheduleFollowerTask`, and restore path apply Lunar after master when active or enabled/not stopped and inside its allowed window. | Preserve this order and gates. Hardware output level still requires physical verification. |
| Manual output | Ordinary manual push sends submitted manual channels. | With the Lunar task active and no Ramp/Feed/Maintenance flag, `lunarTask` instead computes from scheduled channels, applies Siesta/master/Lunar, and sends them; it does not check `gLampAutoMode`. Thus it can replace manual output. | Match the source-visible scheduled-base behavior when implementing `LunarActive`. Do not describe manual mode as protected from an active Lunar task. Physical effect remains unverified. |
| Smooth Ramp | Ramp task computes the current schedule-derived channels on its 120s cadence, then Siesta and master. | Ramp task applies the Lunar overlay after master. A Lunar task does not send while Ramp is active; `startLunar()` sets active but avoids creating its task if Ramp is already active. The explicit `lunarApplyNow()` call on start can still send once. | Steady-state Lunar overlays Ramp output. The immediate start command can interrupt that output once; preserve this call path and cover it in deterministic tests. Lamp-side timing is hardware-unverified. |
| Feed | Model-specific Feed profile, Feed intensity, then master. | Ongoing Lunar and Ramp task sends are suppressed while Feed is active. Feed and Maintenance start functions stop each other, but stop is a flag change, not a joined task transition. Explicit Lunar start calls `lunarApplyNow()` without a Feed guard. | Timed mode should own steady-state output; model source-derived mutual exclusion. Report the immediate start/Feed race rather than inventing a deterministic outcome. Test serialized application transitions and flag this overlap as unresolved source concurrency. |
| Maintenance | Model-specific Maintenance profile, then master; queued lamp-worker pushes prioritize Maintenance. | Ongoing Lunar and Ramp task sends are suppressed while Maintenance is active. Explicit Lunar start calls `lunarApplyNow()` without a Maintenance guard. Feed/Maintenance starts stop each other without joining their tasks. | Maintenance owns steady-state output. Preserve documented start/stop transitions; expose the immediate Lunar-start and old-task restore race as unresolved source concurrency, not claimed parity. |
| Lunar stop/restore | `stopLunar()` sets stopped and clears active; handler calls `lunarRestoreNow()`. | `lunarRestoreNow()` sends schedule + Siesta + master without checking auto/manual mode or Feed/Maintenance/Ramp and without Lunar overlay. | Preserve this source-visible restore call in the behavior model, but test/report the possible transient override of other modes; see unresolved ambiguity below. |

**Unresolved source ambiguity:** FreeRTOS tasks, the lamp worker, and API handlers issue transient commands through different paths. In particular `/api/lunar/start` can send once while Feed/Maintenance/Ramp is active; `/api/lunar/stop` can restore schedule output while those modes are active; Feed/Maintenance stop does not join the old task before its restore path runs. No single race outcome can be derived from source ordering alone. The Linux app must serialize its own command state transitions and reproduce established steady-state precedence, but must not claim exact transient parity for these races. Preserve them as known limitations requiring source-level design review and physical verification before declaring equivalent lamp behavior.

## Mock boundaries

- **Mock lamp:** task 05 supplies TCP server with injectable behavior: valid model echo/read response, valid command response fixtures only where observed, delayed response, fragmented response, invalid magic/end marker/length, silent timeout, connection close, refusal and recovery. Unknown ACK semantics remain explicitly marked and the mock must not teach production code an invented ACK rule.
- **Mock clock:** tests pass explicit instants/location or use a deterministic fake clock. No global fake time.
- **Mock persistence:** in-memory implementation with injectable load/save failures; production atomic file implementation belongs to integration.
- **Mock transport:** API/automation tests use a recording fake that records command type, sequence and payload; returns configurable errors and status.
- **Mock application services:** API tests inject fake use-case interfaces; tests assert route shape, offline behavior and mapping of validation/unavailable/internal errors.

### Explicit physical schedule access

`GET /api/lamp/schedule` requires authentication and returns a fresh complete
physical schedule and the saved controller schedule, their revision digests,
and whether model, all 24 rows, manual values, and mode match. It does not
replace local state. While a native restoration is pending, it also returns
the persisted `restore_target` and `restore_target_digest`.
`POST /api/lamp/schedule` additionally requires CSRF and
the reviewed `saved_digest`, `physical_digest`, and
`confirm_utc_clock_write: true`. The app command owner checks both revisions
and model, rejects an active timed mode or Preview, and rechecks the host clock
before sending the single-attempt ALL_SET. The supplied time is the live UTC
time. A send response leaves acknowledgement false. Read the schedule
separately to verify the result and investigate any uncertain write.

`POST /api/lamp/restore-native` requires authentication, CSRF, a fresh
`restore_target_digest`, a fresh `physical_digest`, and
`confirm_utc_clock_write: true`. It is only valid when native policy has a
persisted physical restoration pending and no managed effect is active. The
app rechecks the model, saved target, current physical digest, and valid host
clock. If READ_ALL already shows exact Auto, schedule, and manual values, it
clears pending without writing. Otherwise it sends one ALL_SET with the
persisted target, Auto mode, and fresh UTC, then performs READ_ALL. The response
reports `verified: true` only after exact physical model, Auto, 24-row schedule,
and six manual-register verification. If the send/readback is uncertain or
differs, `restoration_pending` stays persisted and visible in operation status;
there is no automatic ALL_SET retry. A later attempt requires a fresh read and
explicit confirmation.
