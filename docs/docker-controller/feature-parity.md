# Docker Controller Feature Parity Matrix

Workstreams 01–05 and the Task 06 application assembly are integrated on `feature/docker-controller`. Status **Tested** means the listed behavior has automated source-derived or application-level coverage; it does not mean hardware compatibility. Rows remain **Planned** where behavior is only partially covered or parity is not established. No feature is Hardware verified, and full ESP32 feature parity is not claimed. See `integration/stage-a-report.md` and `integration/final-integration-report.md` for exact evidence and limitations. The ESP32 source is authoritative: `arduino/src/ApiServer.cpp`, `Effects.cpp`, `Moon.cpp`, `Presets.h`, `K7Lamp.cpp`.

Status vocabulary: **Not analysed**, **Planned**, **In progress**, **Implemented**, **Tested**, **Hardware verified**, **Not applicable**.

| Feature | ESP32 source / observed behavior | Docker status | Gap, parity note or evidence required |
| --- | --- | --- | --- |
| Lamp configuration read | `K7Lamp::readAll`, `/api/lamp/read` | Planned | Match data schema, validation and offline error behavior. |
| Lamp name/model and channel layout | `K7Lamp.cpp`, `/api/devices`, `gDevice` Mini/Pro | Planned | Both models use six protocol slots; UI visibility differs by model. Confirm model identification against hardware. |
| 24-hour schedule read/edit | `K7Lamp::readAll`, `/api/state`, `/api/push` | Tested | Simulator covers 0/1/23/24 rows and app/API covers complete schedule persistence; no physical lamp response verified. |
| Schedule push/application | `queuePush`, `lampWorkerTask`, `/api/push` | Tested | Application reconciles through transient hand output and consumer/runtime tests verify stale outputs are discarded; physical effect remains unverified. |
| Manual brightness | `sendHandLuminance`, `/api/hand` | Tested | Evaluator and app/runtime tests cover model channels/master; no hardware output verification. |
| Live preview | `queuePreview`, `previewBrightness`, `/api/preview` | Planned | Route/transport behavior exists; preview timing and effect on lamp mode require broader parity and hardware confirmation. |
| Master brightness (0–200%) | `applyMasterBrightness`, `/api/master` | Tested | Source-derived evaluator order and input bounds are tested; lunar overlay is applied after master scaling. |
| Per-channel ranges and visibility | `Config.h`, `/api/devices`, UI model controls | Planned | Validate channel values 0–100; Mini uses first three channels, Pro six. |
| Built-in presets | `Presets.h::buildSchedule`, `/api/presets` | Tested | Packaged catalog and device selection are exercised; complete catalog-by-catalog ESP32 comparison remains open. |
| Community presets | `community-presets/`, `/api/community-presets` | Tested | Local catalog is packaged and served offline; full catalog equivalence remains open. |
| Named user profiles | `ApiServer.cpp`, `/api/profiles` | Planned | Preserve schema, name validation, CRUD and backup inclusion. |
| Schedule shifting | `gScheduleShiftMinutes`, `rebuildEffectiveSchedule`, `/api/push` | Tested | Source-derived fixtures cover shift and wrap; complete Effective Today UI comparison remains open. |
| Smooth Ramp | `startRamp/stopRamp`, ramp task, `/api/ramp/*` | Tested | Two-minute schedule-following semantics and boundaries have evaluator tests; takeover/output behavior remains hardware-unverified. |
| Fixed lunar cycle | `Moon.cpp`, lunar overlay and API | Tested | Source-derived fixtures and phase/status tests cover calculation; physical channel output remains unverified. |
| Tracked lunar window | `lunarWindowNow`, `clampWindowToNight`, `applyLunarOverlay` | Tested | Source-derived window/shift/clamp cases are covered; physical behavior remains unverified. |
| Lunar start/stop/restore | `startLunar`, `stopLunar`, `lunarTask`, `rampTask`, `restoreScheduledOutputNow`, `lunarApplyNow`, `lunarRestoreNow`; `/api/lunar/start|stop` | Tested | One-shot and steady-state tests use distinct `LunarActive`/`LunarStopped`; see `decisions/lunar-precedence.md`. ESP32 task/API transition races remain unresolved and physical output is unverified. |
| Feed mode | Feed profile in `Effects.cpp`, `/api/feed/*` | Tested | Duration/intensity validation, model profiles, precedence and expiry are covered; physical output remains unverified. |
| Maintenance mode | `buildMaintenanceChannels`, `/api/maintenance/*` | Tested | Device-specific profiles, validation, precedence and expiry are covered; physical output remains unverified. |
| Siesta | `siestaActiveNow`, `siestaTimeAllowed`, `applySiestaDimming`, `/api/siesta/*` | Tested | Source-derived 15-minute window scan, calculation and ordering are covered; lamp behavior is unverified. |
| Acclimation | `acclimationPercentNow`, `/api/acclimation/*` | Tested | Epoch-day interpolation and timezone behavior are covered; clock-invalid behavior still requires explicit field validation. |
| Seasonal Shift | `seasonalShiftMinutesNow`, `/api/seasonal/*` | Tested | Local day-of-year calculation is covered; hardware output is unverified. |
| Effective Today visualization | `shared-ui/*` schedule projection | Planned | UI calculation is a display projection; backend should expose authoritative effective schedule/output. |
| Right Now output | `OutputStatus`, `/api/output/status` | Tested | App/API expose desired, attempted, ACK-confidence false, and unknown output distinctly; no confirmed lamp-output telemetry exists. |
| Schedule validation warnings | `ApiServer.cpp::buildWarningsDoc`, `/api/warnings/status` | Planned | Port exact current warnings and add clear invalid-data rejection. |
| Preset import/export | Shared UI and `/api/backup` | Planned | ESP32 and PC Bridge schema-1 backup import/export are implemented and covered under Backup/restore; broader per-preset UI import/export equivalence has not been fully audited. |
| Backup/restore | `/api/backup` | Tested | ESP32 and PC Bridge schema-1 import, ESP32 field export, schedule validation and Lunar one-shot restore are tested; device-level round-trip remains unverified. |
| Persistent settings and active modes | LittleFS `state.json` plus effect config JSON | Tested | Atomic file-store, restart, expiry recovery, stale-output suppression, and incomplete-read preservation are covered; filesystem/power-loss hardware behavior is not. |
| Time synchronization / timezone | `/api/time`, `K7Lamp::syncTime`; ESP32 local schedule + UTC lamp fields | Planned | IANA scheduling and UTC wire serialization are tested; lamp clock role and end-to-end synchronization require hardware evidence. |
| Lamp connectivity/recovery | `withLamp`, one-second backoff, queued worker | Tested | Loopback simulator exercises disconnect, recovery, offline startup and current-state reconciliation; physical Wi-Fi recovery is unverified. |
| Setup portal / physical buttons | `SetupPortal.cpp`, GPIO0 in `main.cpp` | Not analysed | Software equivalents: environment/configuration UI and web controls; exact applicable subset requires review. Hardware-only interactions likely N/A. |
| Logs and diagnostics | Serial output, `/api/output/status`, warnings | Planned | Structured logs, last success/error, uptime, next scheduler update. |
| API/UI compatibility | `ApiServer.cpp`, shared UI endpoint inventory in architecture doc | Tested | App routes/status, static desktop/mobile assets, capabilities, profiles and backups have automated coverage; full user-driven desktop/mobile acceptance remains open. |
| Offline operation | local static assets; community catalog has network fallback | Tested | Offline startup and local UI/community/built-in presets were exercised; remote profile link remains optional. |
| Container health/readiness | Runtime contract and Docker health check | Tested | Liveness-only health, readiness/status, non-root runtime and lamp-offline behavior were tested in Docker Desktop; native Linux host networking remains open. |

## Parity verification gates

1. Convert ESP32 calculations into deterministic fixtures using fixed instants, configurations and expected channel outputs. Include combinations of modifiers and modes, not only isolated cases.
2. Compare Linux output and schedule transformations to the firmware fixtures for both Mini and Pro.
3. Verify protocol encode/decode and error behavior against the mock TCP server, then confirm hardware-specific response semantics on physical lamps.
4. Validate shared UI route and schema compatibility through desktop/mobile API exercise.
5. Reserve **Hardware verified** for a named lamp model and firmware version physically exercised with user approval.

Until these gates pass, statuses remain Planned or Tested only as supported by actual evidence. Feature parity is not currently established.
