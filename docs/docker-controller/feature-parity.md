# Docker Controller Feature Parity Matrix

Tasks 01/01B/02/03/04/05/06/07/08/09 are integrated on `feature/docker-controller`. Stage 8 audits at `ee0e30a95f8031e2a7983aedbea152f9322695e7` found defects that supersede earlier **Tested** labels. Stage 10 Go and packaging checks pass (16 packaging tests, one Docker-dependent skip); all 12 owner-approved Playwright desktop/mobile tests pass. Task 08's local simulator/operator drill passed, but native Linux and packaged-runtime behavior remain unverified. The read-only Linux clock provider is wired and clock sync is trust-gated/serialized; C-35 remains open pending native validation; C-36 is independently source-reviewed and corrected, while physical lamp clock effects remain unverified under C-22. No feature is Hardware verified, full ESP32 parity is not established, and Gates A–E remain **NO-GO**. See `reports/audit/04-consolidated-findings.md` and `reports/audit/06-acceptance-gates.md`. ESP32 source remains authoritative: `arduino/src/ApiServer.cpp`, `Effects.cpp`, `Moon.cpp`, `Presets.h`, `K7Lamp.cpp`.

Status vocabulary: **Not analysed**, **Planned**, **In progress**, **Implemented**, **Tested**, **Hardware verified**, **Not applicable**.

| Feature | ESP32 source / observed behavior | Docker status | Gap, parity note or evidence required |
| --- | --- | --- | --- |
| Lamp configuration read | `K7Lamp::readAll`, `/api/lamp/read` | Planned | Match data schema, validation and offline error behavior. |
| Lamp name/model and channel layout | `K7Lamp.cpp`, `/api/devices`, `gDevice` Mini/Pro | Planned | Both models use six protocol slots; UI visibility differs by model. Confirm model identification against hardware. |
| 24-hour schedule read/edit | `K7Lamp::readAll`, `/api/state`, `/api/push` | Tested | Simulator covers 0/1/23/24 rows and app/API covers complete schedule persistence; no physical lamp response verified. |
| Schedule push/application | `queuePush`, `lampWorkerTask`, `/api/push` | Tested | Model-specific validation runs before persistence, and reassertion no longer treats an unacknowledged attempt as known output. Simulator/application tests cover current-state recovery; physical effect remains unverified. |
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
| Lunar start/stop/restore | `startLunar`, `stopLunar`, `lunarTask`, `rampTask`, `restoreScheduledOutputNow`, `lunarApplyNow`, `lunarRestoreNow`; `/api/lunar/start|stop` | Tested | Generation-checked one-shot transitions and Manual-mode minute eligibility boundaries have automated tests. See `decisions/lunar-precedence.md`; physical output and firmware task-race outcomes remain unverified. |
| Feed mode | Feed profile in `Effects.cpp`, `/api/feed/*` | Tested | Calculation, expiry and idempotent same-mode activation have automated tests. Physical output and power-loss behavior are unverified. |
| Maintenance mode | `buildMaintenanceChannels`, `/api/maintenance/*` | Tested | Calculation, expiry and idempotent same-mode activation have automated tests. Physical output and power-loss behavior are unverified. |
| Siesta | `siestaActiveNow`, `siestaTimeAllowed`, `applySiestaDimming`, `/api/siesta/*` | Tested | Source-derived 15-minute window scan, calculation and ordering are covered; lamp behavior is unverified. |
| Acclimation | `acclimationPercentNow`, `/api/acclimation/*` | In progress | Evaluator and executable now withhold time-dependent output unless host clock status is explicitly valid. The Linux `adjtimex` provider still needs native unprivileged-container validation. |
| Seasonal Shift | `seasonalShiftMinutesNow`, `/api/seasonal/*` | Tested | Shared source-derived calculation now feeds evaluator and status responses; physical output remains unverified. |
| Effective Today visualization | `shared-ui/*` schedule projection | Planned | UI calculation is a display projection; backend should expose authoritative effective schedule/output. |
| Right Now output | `OutputStatus`, `/api/output/status` | In progress | Desktop/mobile distinguish desired from unknown actual output and require verified actual output plus ACK before green status; browser acceptance remains active. |
| Schedule validation warnings | `ApiServer.cpp::buildWarningsDoc`, `/api/warnings/status` | In progress | Source-derived evaluator warnings are exposed separately from log capability; desktop/mobile browser behavior remains under acceptance. |
| Preset import/export | Shared UI and `/api/backup` | Planned | ESP32 and PC Bridge schema-1 backup import/export are implemented and covered under Backup/restore; broader per-preset UI import/export equivalence has not been fully audited. |
| Backup/restore | `/api/backup` | Tested | ESP32 and PC Bridge schema-1 import, ESP32 field export, schedule validation and Lunar one-shot restore are tested; device-level round-trip remains unverified. |
| Persistent settings and active modes | LittleFS `state.json` plus effect config JSON | Tested | Atomic file and directory durability errors, recovery, migration and app error propagation have regression tests; filesystem guarantees still require target-Linux evidence. |
| Time trust / invalid clock | D-2, host clock provider, automation evaluator | In progress | Fail-closed evaluator and read-only Linux `adjtimex` provider are wired. Native Linux/container query and recovery validation is still required. |
| Time synchronization / timezone | `/api/time`, `K7Lamp::syncTime`; ESP32 local schedule + UTC lamp fields | In progress | Host-clock trust is rechecked and time-sync writes use the command owner; no untrusted-time frame is sent. Native clock validation and the lamp's clock role remain unverified. |
| Lamp connectivity/recovery | `withLamp`, one-second backoff, queued worker | Tested | Loopback simulator exercises disconnect, recovery, offline startup and current-state reconciliation; physical Wi-Fi recovery is unverified. |
| Setup portal / physical buttons | `SetupPortal.cpp`, GPIO0 in `main.cpp` | Not analysed | Software equivalents: environment/configuration UI and web controls; exact applicable subset requires review. Hardware-only interactions likely N/A. |
| Logs and diagnostics | Serial output, `/api/output/status`, warnings | Planned | Structured logs, last success/error, uptime, next scheduler update. |
| API/UI compatibility | `ApiServer.cpp`, shared UI endpoint inventory in architecture doc | Tested | Route/static/service tests and 12 owner-approved Playwright desktop/mobile login, CSRF, status, preference and Preview-flow cases pass. Successful Preview issuance and sent-but-unacknowledged status are partly mocked and do not establish lamp output. |
| Offline operation | local static assets; community catalog has network fallback | Tested | Offline startup and local UI/community/built-in presets were exercised; remote profile link remains optional. |
| Container health/readiness | Runtime contract and Docker health check | In progress | Process tests cover lamp-offline health and non-root persistence; current digest-pinned images and native Linux clock/network behavior remain unverified because Docker is unavailable. |

## Parity verification gates

1. Convert ESP32 calculations into deterministic fixtures using fixed instants, configurations and expected channel outputs. Include combinations of modifiers and modes, not only isolated cases.
2. Compare Linux output and schedule transformations to the firmware fixtures for both Mini and Pro.
3. Verify protocol encode/decode and error behavior against the mock TCP server, then confirm hardware-specific response semantics on physical lamps.
4. Validate shared UI route and schema compatibility through desktop/mobile API exercise.
5. Reserve **Hardware verified** for a named lamp model and firmware version physically exercised with user approval.

Until these gates pass, statuses remain Planned or Tested only as supported by actual evidence. Feature parity is not currently established.
