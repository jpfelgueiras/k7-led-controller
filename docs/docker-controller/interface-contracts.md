# Linux Controller Interface Contracts

The implementation in docker-controller/internal is authoritative. This document summarizes stable boundaries and operator-facing behavior. Feature support and evidence are tracked in feature-parity.md and known-limitations.md.

## Component boundaries

- domain contains validated schedules, channels, configuration and persisted runtime state.
- automation evaluates a supplied configuration, runtime snapshot, trusted instant and timezone. It does not access files, sockets, environment variables or wall-clock time directly.
- transport implements the framed K7 TCP protocol and bounded request/response behavior.
- app owns persisted state, automation, reconnect reconciliation and serialized lamp commands.
- api exposes authenticated application services and health probes.
- persistence validates the data directory and atomically stores schema-versioned controller state.
- cmd/k7-controller validates configuration, initializes dependencies, supervises the application and handles shutdown.

The PC Bridge and ESP32 retain their own integrations. Shared UI behavior and protocol encoding are subject to their existing platform tests.

## Values and schedules

Brightness channels are integers from 0 through 100. Master brightness follows the firmware range from 0 through 200. K7 Mini uses three physical channels; unused wire slots must remain zero. K7 Pro uses six. A persisted schedule contains 24 ordered points for the day. Invalid or incomplete schedules are rejected; the last valid persisted schedule remains in use.

Validate user and protocol input at boundaries. Do not silently clamp invalid values or synthesize missing schedule rows. Preserve the six-channel wire order and the model-specific constraints defined by internal/domain/model.go and internal/transport/protocol.go.

## Time and automation

The engine receives an explicit instant and IANA timezone. Time-dependent output is blocked when the Linux clock is invalid or its kernel status cannot be trusted. The controller does not adjust the host clock. Host RTC/NTP/PTP configuration is an operator responsibility.

After clock validation, configuration change or lamp reconnection, recalculate the current appropriate state. Do not replay missed ticks or stale queued output. During invalid time, report the clock fault and unknown output; do not invent an off command.

The Linux adapter queries local kernel time-discipline state without requiring Internet access. This does not independently prove absolute time accuracy. Native Linux, host clock transitions and specific firmware behavior have the limits recorded in known-limitations.md.

## Lamp transport and command ownership

contracts.Lamp separates state reads, transient manual/preview output, mode changes, clock synchronization and persistent schedule writes. The application serializes commands and validates current state again before dispatch. Transient output may be coalesced before sending; persistent writes are bounded and are not blindly retried.

A TCP connection, write, drain or READ_ALL response is not proof that the firmware acknowledged or applied a command. The API reports desired, attempted, acknowledged-if-proven and actual-known/unknown output separately. Current evidence does not establish lamp ACK semantics; unproven output remains unknown.

Automatic reconnection uses bounded backoff. On recovery, the application reconciles to the current desired state rather than replaying missed commands. Lamp availability does not control web service liveness or local readiness.

## HTTP surface

Unauthenticated probes:

- GET /health/live reports process liveness.
- GET /health/ready reports local application readiness. Lamp disconnection does not make the controller unready.

Authentication routes:

- POST /auth/login
- GET /auth/csrf
- POST /auth/logout
- POST /auth/password requires a valid session, same-origin request, `X-CSRF-Token` and an `application/json` body with string fields `current_password` and `new_password`. Success returns `{"ok":true}` and revokes all sessions. An incorrect current password returns 403. A session invalidated during verification returns 409. Rate-limited requests return 429 with `Retry-After`.

Every /api/* route, including /api/controller/status, requires application authentication. Mutations also require CSRF and same-origin validation. Standalone mode requires HTTPS. Trusted-proxy mode still requires application login and only accepts forwarding metadata from configured peers. Insecure-development mode is authenticated, loopback-only and visibly reported.

The shared UI uses these route groups:

- Controller: /api/version, /api/capabilities, /api/devices, /api/controller/status
- Configuration and state: /api/config, /api/state, /api/master
- Lamp operations: /api/lamp/read, /api/lamp/schedule, /api/lamp/schedule/import, /api/lamp/restore-native, /api/hand, /api/push, /api/time
- Preview: /api/preview, /api/preview/cancel
- Presets and profiles: /api/presets, /api/community-presets, /api/profiles, /api/profiles/{name}
- Backup: /api/backup
- Effects: /api/ramp/*, /api/feed/*, /api/maintenance/*, /api/siesta/*, /api/acclimation/*, /api/seasonal/*, /api/lunar/*
- Smooth Ramp: GET /api/ramp/status includes `interval_minutes` (default 2). POST /api/config with only `{"ramp_interval_minutes":5}` persists the cadence and returns ramp status. Allowed values: 2, 5, 10, 15. End Preview before changing it. This does not grant consent, change output policy or write a schedule.
- Experimental native ramp: while in native policy, review GET /api/lamp/schedule, then POST /api/ramp/start with `mode: "native_auto"`, `consent: true`, `confirm_utc_clock_write: true`, `saved_digest` and `physical_digest`. This authorizes repeated Auto schedule/UTC writes and guarded restoration. Omit mode for the existing managed ramp. GET /api/ramp/status reports the separate `native_auto` flag, optional UTC `temporary_hour` and `pending_hour` (0–23), `attempts`, `stopping`, `recovery_pending` and `conflict`. POST /api/ramp/stop requests original schedule verification/restoration. Re-read status on timeout. Settings, independent clock/schedule writes and imports are blocked until verification succeeds.
- Compatibility: /api/warnings/status, /api/output/status, /api/wifi/signal

/api/wifi/signal is not a Docker host Wi-Fi management interface. The Linux host manages Wi-Fi association and routing. Route method, request and response types are defined by internal/api/server.go, internal/contracts/contracts.go and the canonical UI.

Request bodies and handler concurrency are bounded. Invalid settings return client errors; unexpected errors return generic responses and safe logs. Credentials, password values and session secrets must not be logged.

## Persistence and backup behavior

The persistent data directory must be a non-symlink writable directory with the required owner, restrictive mode and atomic-write/durability support. Existing ownership or permissions are never silently changed. The foreign-owner option bypasses only the expected-owner check. New directories request mode 0750; persistent files use mode 0600.

The controller migrates supported older snapshots and rejects unsupported future schemas. Runtime deadlines use wall-clock instants so restart recovery can re-evaluate them after time validation; monotonic readings are not persisted.

UI backup files contain controller configuration, schedules, profiles and effect settings; they do not contain the authentication database, TLS keys or bootstrap credentials. A cold data-directory backup may contain auth.json and must be protected as a credential. Restore drills must use an isolated simulator or unreachable lamp endpoint.

Importing a UI backup requires native-first idle operation. It replaces saved controller settings and schedule but does not publish to the lamp or resume saved manual output, timed modes, Lunar, Smooth Ramp or ramp consent. Review the imported schedule and explicitly publish it if desired. Managed operation, an active operation or pending native restoration blocks import.

## Native Auto restoration and managed output

Changing back to native Auto requires a guarded restoration. The operator reviews a saved target and fresh physical read, confirms a trusted UTC clock write, and the application verifies the model and state before any write. It sends at most one schedule restoration command, then reads state again. Pending state clears only after exact readback. A readback is not proof of command acknowledgment.

Controller-managed effects require continuing connectivity to the lamp. If the controller or Wi-Fi link fails, the lamp may retain its last Manual output; a timed stop or return to Auto may not occur until recovery. This behavior is not manufacturer-verified. Do not describe managed effects as safe during controller outage.

## Process lifecycle

k7-controller healthcheck probes liveness only. Docker restarts on process failure; lamp disconnection does not fail liveness. The application continues serving the local UI and status while lamp transport retries.

On SIGTERM/SIGINT, the controller marks readiness false, stops accepting new work, cancels and joins its workers, then shuts down HTTP within its configured grace interval. It does not send an assumed-safe lamp command during shutdown. Compose allows at least 20 seconds for termination.

### Astronomical Lunar

Use Reef Location to choose a site and time alignment. The default site is the Great Barrier Reef. In Lunar settings, choose **Astronomical Lunar · 30 days**. Save timing, inspect the calendar, then use auto-schedule with controller-managed output. Saving timing changes an already running Lunar schedule. Turn Lunar off first to preview without changing active output. To return to fixed timing, clear astronomical timing and save. Approximate tracking can then be selected separately.

The existing lunar schedule and status endpoints include `astronomical`, `scale_elevation`, `dark_start` (HH:MM) and `dark_minutes` (0–1440). Astronomical timing requires approximate tracking off. Settings travel with controller backups. GET `/api/lunar/calendar` requires authentication, a trusted clock, a known schedule and astronomical timing selected. The 30 aquarium dates describe potential lunar contributions during automatic operation, excluding overrides. Rise and set are mapped to aquarium time. An absent event means no crossing on that date. Peak is the lunar channel contribution before merging with the base curve.

The controller computes a truncated Meeus lunar series locally. It uses the geometric, parallax-corrected lunar center with no atmospheric refraction. Jan 2026 PyEphem 4.2.1 comparisons at four sites use a three-minute event tolerance, 0.3° elevation and one percentage point illumination. These are sample checks. Minute sampling can miss brief grazing events. Time alignment is shared with reef daylight even if daylight adaptation is disabled.

The lunar contribution fades over 15 minutes near the allowed window and dark period boundaries and over the lowest 3° of elevation. Optional elevation scaling multiplies by the sine of the altitude. The existing daytime threshold, maximum and Pro channel ratio apply. The dark period uses elapsed minutes across clock changes and suppresses only lunar light. Keep the underlying curve dark too. Manual output, Feed, Maintenance and Preview take priority. Recovery recalculates the current target after the clock and connection recover. A disconnected lamp can retain its last brightness through the dark period. No lamp-side timeout is assumed. Supervise managed lighting.

### Effective Today

Authenticated `GET /api/schedule/forecast` predicts the saved automatic schedule for the current aquarium date. The calculation uses an in-memory snapshot and makes no lamp requests or persistent changes. An unknown schedule or untrusted clock returns HTTP 503. Unsaved editor changes are excluded.

The response contains the local midnight instant `start`, IANA `timezone`, `device`, elapsed minute `now` and six-channel `points` in wire order. Each point covers one elapsed minute starting at its array index. Lisbon clock changes produce 1,380 or 1,500 points. The `events` array maps each event name to a minute index. Reef daylight markers follow the adjusted day length. Moonrise and moonset mark geometric horizon crossings and can differ from lunar lighting windows. Missing events have no marker. The half-open intervals in `darkness` suppress only astronomical moonlight.

Check `managed`, `override` and `fallback` when interpreting predictions. Native operation, temporary Manual, Feed, Maintenance and Preview overrides, delivery cadence and connection loss can cause physical output to differ. The graph is a schedule prediction and does not confirm lamp brightness.

Authenticated `GET /api/reef/forecast` returns the saved reef daylight plan for today and the 21st of each month in aquarium time. It is a read-only calculation. An untrusted controller clock returns `status_available:false`; the endpoint does not substitute a sample date for today's forecast.
