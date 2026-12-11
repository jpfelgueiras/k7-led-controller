# Docker Controller Feature Parity Matrix

Workstreams 01–05 and Task 06 are integrated on `feature/docker-controller`. Stage 8 audits at `ee0e30a95f8031e2a7983aedbea152f9322695e7` found defects that supersede earlier **Tested** labels. The project owner approved the Stage 9 remediation decisions and nine-task strategy; the shared contract baseline is committed, but individual remediation has not started. Rows remain conservative; no feature is Hardware verified, full ESP32 parity is not established, and Gates A–E remain **NO-GO** pending remediation and independent review. See `reports/audit/04-consolidated-findings.md` and `reports/audit/06-acceptance-gates.md`. ESP32 source remains authoritative: `arduino/src/ApiServer.cpp`, `Effects.cpp`, `Moon.cpp`, `Presets.h`, `K7Lamp.cpp`.

Status vocabulary: **Not analysed**, **Planned**, **In progress**, **Implemented**, **Tested**, **Hardware verified**, **Not applicable**.

| Feature | ESP32 source / observed behavior | Docker status | Gap, parity note or evidence required |
| --- | --- | --- | --- |
| Lamp configuration read | `K7Lamp::readAll`, `/api/lamp/read` | Planned | Match data schema, validation and offline error behavior. |
| Lamp name/model and channel layout | `K7Lamp.cpp`, `/api/devices`, `gDevice` Mini/Pro | Planned | Both models use six protocol slots; UI visibility differs by model. Confirm model identification against hardware. |
| 24-hour schedule read/edit | `K7Lamp::readAll`, `/api/state`, `/api/push` | Tested | Simulator covers 0/1/23/24 rows and app/API covers complete schedule persistence; no physical lamp response verified. |
| Schedule push/application | `queuePush`, `lampWorkerTask`, `/api/push` | Planned | Valid push/persistence is tested, but C-07 can accept invalid Mini data and C-08 can suppress output while actual output remains unknown. Physical effect remains unverified. |
| Manual brightness | `sendHandLuminance`, `/api/hand` | Tested | Evaluator and app/runtime tests cover model channels/master; no hardware output verification. |
| Live preview | `queuePreview`, `previewBrightness`, `/api/preview` | Planned | Route/transport behavior exists; preview timing and effect on lamp mode require broader parity and hardware confirmation. |
| Master brightness (0–200%) | `applyMasterBrightness`, `/api/master` | Tested | Source-derived evaluator order and input bounds are tested; lunar overlay is applied after master scaling. |
| Per-channel ranges and visibility | `Config.h`, `/api/devices`, UI model controls | Planned | Both UIs have caps; desktop visibility is local and zeros hidden channels on push, while mobile lacks the same visibility control. Backend preferences are not consistently persisted/applied; resolve C-32 without double-applying caps. |
| Built-in presets | `Presets.h::buildSchedule`, `/api/presets` | Tested | Packaged catalog and device selection are exercised; complete catalog-by-catalog ESP32 comparison remains open. |
| Community presets | `community-presets/`, `/api/community-presets` | Tested | Local catalog is packaged and served offline; full catalog equivalence remains open. |
| Named user profiles | `ApiServer.cpp`, `/api/profiles` | Planned | Preserve schema, name validation, CRUD and backup inclusion. |
| Schedule shifting | `gScheduleShiftMinutes`, `rebuildEffectiveSchedule`, `/api/push` | Tested | Source-derived fixtures cover shift and wrap; complete Effective Today UI comparison remains open. |
| Smooth Ramp | `startRamp/stopRamp`, ramp task, `/api/ramp/*` | Tested | Two-minute schedule-following semantics and boundaries have evaluator tests; takeover/output behavior remains hardware-unverified. |
| Fixed lunar cycle | `Moon.cpp`, lunar overlay and API | Tested | Source-derived fixtures and phase/status tests cover calculation; physical channel output remains unverified. |
| Tracked lunar window | `lunarWindowNow`, `clampWindowToNight`, `applyLunarOverlay` | Tested | Source-derived window/shift/clamp cases are covered; physical behavior remains unverified. |
| Lunar start/stop/restore | `startLunar`, `stopLunar`, `lunarTask`, `rampTask`, `restoreScheduledOutputNow`, `lunarApplyNow`, `lunarRestoreNow`; `/api/lunar/start|stop` | Planned | One-shot calculation is tested, but C-09 transition writes can race and C-14 Manual automatic entry may be late. See `decisions/lunar-precedence.md`; physical output is unverified. |
| Feed mode | Feed profile in `Effects.cpp`, `/api/feed/*` | Planned | Calculation/expiry is tested, but C-17 same-mode requests reset expiry and C-08 output remains unknown. Physical output is unverified. |
| Maintenance mode | `buildMaintenanceChannels`, `/api/maintenance/*` | Planned | Calculation/expiry is tested, but C-17 same-mode requests reset expiry and C-08 output remains unknown. Physical output is unverified. |
| Siesta | `siestaActiveNow`, `siestaTimeAllowed`, `applySiestaDimming`, `/api/siesta/*` | Tested | Source-derived 15-minute window scan, calculation and ordering are covered; lamp behavior is unverified. |
| Acclimation | `acclimationPercentNow`, `/api/acclimation/*` | Planned | Epoch-day calculation is tested, but C-06 invalid host time can yield full acclimation output. D-2 approves withholding new time-dependent output while invalid time is reported; implementation and regression evidence remain pending. |
| Seasonal Shift | `seasonalShiftMinutesNow`, `/api/seasonal/*` | Planned | Calculation is covered, but C-19 API status currently hard-codes zero. Hardware output is unverified. |
| Effective Today visualization | `shared-ui/*` schedule projection | Planned | UI calculation is a display projection; backend should expose authoritative effective schedule/output. |
| Right Now output | `OutputStatus`, `/api/output/status` | Planned | Backend distinguishes desired/attempted/unknown, but C-15 UI may overstate unknown output and C-08 suppression is not based on known state. |
| Schedule validation warnings | `ApiServer.cpp::buildWarningsDoc`, `/api/warnings/status` | Planned | Port exact current warnings and add clear invalid-data rejection. |
| Preset import/export | Shared UI and `/api/backup` | Planned | ESP32 and PC Bridge schema-1 backup import/export are implemented and covered under Backup/restore; broader per-preset UI import/export equivalence has not been fully audited. |
| Backup/restore | `/api/backup` | Tested | ESP32 and PC Bridge schema-1 import, ESP32 field export, schedule validation and Lunar one-shot restore are tested; device-level round-trip remains unverified. |
| Persistent settings and active modes | LittleFS `state.json` plus effect config JSON | Planned | Snapshot round trips are tested, but C-12 ignores directory-sync errors and C-13 save failures do not consistently affect readiness/API responses. |
| Time synchronization / timezone | `/api/time`, `K7Lamp::syncTime`; ESP32 local schedule + UTC lamp fields | Planned | IANA scheduling and UTC wire serialization are tested; lamp clock role and end-to-end synchronization require hardware evidence. |
| Lamp connectivity/recovery | `withLamp`, one-second backoff, queued worker | Tested | Loopback simulator exercises disconnect, recovery, offline startup and current-state reconciliation; physical Wi-Fi recovery is unverified. |
| Setup portal / physical buttons | `SetupPortal.cpp`, GPIO0 in `main.cpp` | Not analysed | Software equivalents: environment/configuration UI and web controls; exact applicable subset requires review. Hardware-only interactions likely N/A. |
| Logs and diagnostics | Serial output, `/api/output/status`, warnings | Planned | Structured logs, last success/error, uptime, next scheduler update. |
| API/UI compatibility | `ApiServer.cpp`, shared UI endpoint inventory in architecture doc | Planned | Route and static tests pass, but C-15 status rendering and C-24 browser-driven assembled UI acceptance are open. |
| Offline operation | local static assets; community catalog has network fallback | Tested | Offline startup and local UI/community/built-in presets were exercised; remote profile link remains optional. |
| Container health/readiness | Runtime contract and Docker health check | Tested | Liveness-only health, readiness/status, non-root runtime and lamp-offline behavior were tested in Docker Desktop; native Linux host networking remains open. |

## Parity verification gates

1. Convert ESP32 calculations into deterministic fixtures using fixed instants, configurations and expected channel outputs. Include combinations of modifiers and modes, not only isolated cases.
2. Compare Linux output and schedule transformations to the firmware fixtures for both Mini and Pro.
3. Verify protocol encode/decode and error behavior against the mock TCP server, then confirm hardware-specific response semantics on physical lamps.
4. Validate shared UI route and schema compatibility through desktop/mobile API exercise.
5. Reserve **Hardware verified** for a named lamp model and firmware version physically exercised with user approval.

Until these gates pass, statuses remain Planned or Tested only as supported by actual evidence. Feature parity is not currently established.
