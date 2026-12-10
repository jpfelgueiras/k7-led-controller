# Sequential Remediation 06 — Assemble the Always-On Controller Runtime

## Original workstream

Workstream 06 — Sequential application integration, coordinated on `feature/docker-controller` after workstreams 01–05 are reviewed and integrated.

## Blocker and root cause

The approved scaffold and component packages do not yet include `cmd/k7-controller`, application assembly, persistence, reconciliation, lifecycle supervision, or runtime health snapshots. Packaging cannot build an image until these exist. The controller must keep serving locally while the lamp is unavailable and reconcile only current output after recovery.

## Required baseline commit

Start only from the coordinator-published integration baseline after remediated workstreams 01–05 have passed their gates and been integrated. The coordinator will provide its exact hash; do not assemble from disconnected implementation branch tips.

## File ownership

Own only `docker-controller/cmd/**`, `docker-controller/internal/app/**`, `docker-controller/internal/config/**`, `docker-controller/internal/persistence/**`, and `docker-controller/internal/reconcile/**`. Tests colocated with owned `internal/app`, `internal/config`, `internal/persistence`, or `internal/reconcile` packages follow that package owner. Task 05 exclusively owns `docker-controller/tests/**` and `docker-controller/testdata/**`; coordinate consumer tests with that task, do not create competing files there. `internal/config/config.go` and its bootstrap tests are coordinator-owned contract files: preserve the approved names, defaults, and validation; request coordinator review before changing them. Do not edit transport, automation, API, shared UI, upstream platforms, or packaging files.

## Dependencies and interfaces

Compose the current `contracts.Lamp`, `AutomationEngine`, `Store`, `Clock`, application-facing API `Services`, and `HealthProvider`. Read original `tasks/06-integration.md`, `interface-contracts.md`, `integration-plan.md`, `architecture.md`, `networking.md`, all accepted remediation reports, and `AGENTS.md` before coding.

The agreed runtime uses `K7_CONNECT_TIMEOUT=500ms`, `K7_RESPONSE_TIMEOUT=5s` for the complete state-read response, a transport-owned bounded 2s write timeout and 150ms control-response drain, required specific-unicast `HTTP_HOST`, `/data`, UID/GID 10001, and health routes independent of lamp state. Manual mode is `RuntimeState.ManualOutput != nil`; scheduled mode uses nil. Channel caps/hidden choices arrive in the submitted schedule and are not applied again by the engine. Map Lunar API start/stop to the approved independent `RuntimeState.LunarActive` and `LunarStopped` fields and follow `decisions/lunar-precedence.md`; preserve unresolved ESP32 task race limitations.

## Required changes

1. Add `cmd/k7-controller/main.go` and executable `k7-controller`; implement normal foreground serving and `healthcheck` subcommand at the documented paths.
2. Load/validate config, call `PrepareDataDir`, initialize atomic persistent storage/migrations, and mark readiness checks as `starting`, `ready`, or `failed`. Corrupt/unrecoverable state and local storage/bind errors fail startup; lamp unavailability does not.
3. Build a single serialized app command/reconciliation owner. Coalesce only replaceable pending transient outputs, discard stale outputs, recompute current output after reconnect, and never blindly replay missed intervals or retry persistent `ALL_SET` writes.
4. Persist config, profiles, schedule, automation settings, relevant timed-mode expiry/state, and unknown/attempted output distinctions atomically. Preserve user data across container replacement and provide migration/backup compatibility where feasible.
5. Use injected clock/timezone for the pure engine; detect clock changes/DST and schedule the next current evaluation. Restore timed modes by absolute expiry and restore appropriate current output rather than replaying expired commands.
6. Supply thread-safe/in-memory `HealthProvider` snapshots. Liveness is process-local; readiness checks only configuration, persistence, and automation. Lamp state and last communication errors belong in controller status. No HTTP health/status handler performs I/O.
   Keep snapshot synchronization independent of transport command locks. Health and status endpoints must respond promptly while lamp I/O is blocked.
7. Treat `contracts.ErrIncompleteSchedule` as a failed read, not a replacement snapshot: preserve the previously persisted 24-row schedule and expose the diagnostic; do not synthesize or truncate rows.
8. Keep API services responsive with cached local state while the lamp is disconnected. Serve canonical `shared-ui` and local `community-presets/index.json` from packaged filesystem assets without mandatory Internet access.
9. On SIGTERM/SIGINT, mark unready immediately, stop accepting app work, cancel and join workers, then stop HTTP within 15 seconds. Do not send an assumed-safe lamp command during shutdown.
10. Wire structured logs to stdout/stderr without secrets. Do not add privileged operation, Docker socket access, routing/NAT, external monitoring or additional protocols.

## Testing requirements

- Unit test persistence atomicity, migrations/corruption, clock/timezone handling, mode expiry, reconciliation command coalescing/serialization, stale-output discard, current-state recovery, and readiness/liveness transitions.
- Test that an incomplete lamp read returns the sentinel, leaves persisted schedule bytes/values unchanged, and keeps health/status independent of transport blockage.
- Test `LunarActive`/`LunarStopped` API transitions and source-derived steady-state precedence from the decision table; do not assert an invented outcome for ESP32 asynchronous races.
- Integration test with loopback simulator for lamp absent at startup, later recovery, malformed/delayed responses, and offline API/health behavior.
- Run `make check`, `make test-race`, module builds, and `git diff --check`.
- Build exact documented command and run the binary, then Docker image/Compose checks where the Docker daemon/Linux host exists. Record environment blockers precisely.
- Do not send real lamp commands or run physical tests.

## Acceptance criteria

- Executable starts with valid config while lamp is absent; UI/API and liveness work and readiness reflects only local startup state.
- State persists atomically and survives restart/container replacement; expired modes are not replayed.
- Reconciler sends only current appropriate output after recovery, serializes lamp commands, and distinguishes desired/attempted/acknowledged/unknown.
- Incomplete lamp reads cannot overwrite the last valid persisted schedule or produce a synthetic output.
- Health/status snapshots remain responsive with transport blocked and lamp status remains separately reported.
- Lunar steady-state mode selection follows the approved source decision table; unresolved source races are documented as limitations.
- Health/status JSON and shutdown match the accepted contract.
- Docker build includes local UI and preset assets, runs non-root, persists `/data`, and uses liveness-only health.
- All applicable automated tests pass; unsupported hardware behavior remains explicitly unknown.

## Deliverables and blocker reporting

Commit focused assembly/persistence/reconciliation changes locally on `feature/docker-controller`; do not push. Record exact test/build/image commands and results. If a source-level behavior, Lunar precedence, partial schedule, or lamp shutdown behavior cannot be resolved without hardware, preserve a safe known state, do not invent commands, and present the decision/validation needed before claiming completion.
