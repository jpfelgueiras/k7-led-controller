# Docker Controller Feature Parity Matrix

The coordinator branch contains only shared scaffolding and approved contracts. Implementation work exists in isolated workstream branches and is not yet integrated. Docker statuses below describe integrated evidence only; all feature rows remain **Planned** until implementation and its tests are reviewed on the coordinator branch. See `integration/workstream-assessment.md` for branch-level reports and verified checks. The ESP32 source is authoritative: `arduino/src/ApiServer.cpp`, `Effects.cpp`, `Moon.cpp`, `Presets.h`, `K7Lamp.cpp`.

Status vocabulary: **Not analysed**, **Planned**, **In progress**, **Implemented**, **Tested**, **Hardware verified**, **Not applicable**.

| Feature | ESP32 source / observed behavior | Docker status | Gap, parity note or evidence required |
| --- | --- | --- | --- |
| Lamp configuration read | `K7Lamp::readAll`, `/api/lamp/read` | Planned | Match data schema, validation and offline error behavior. |
| Lamp name/model and channel layout | `K7Lamp.cpp`, `/api/devices`, `gDevice` Mini/Pro | Planned | Both models use six protocol slots; UI visibility differs by model. Confirm model identification against hardware. |
| 24-hour schedule read/edit | `K7Lamp::readAll`, `/api/state`, `/api/push` | Planned | Preserve 24 rows × 8-byte layout and headers; reject malformed/out-of-range channel values. |
| Schedule push/application | `queuePush`, `lampWorkerTask`, `/api/push` | Planned | ESP32 operational path sends transient hand luminance, not repeated persistent all-set writes. Preserve write frequency. |
| Manual brightness | `sendHandLuminance`, `/api/hand` | Planned | Define distinction from preview and schedule mode. |
| Live preview | `queuePreview`, `previewBrightness`, `/api/preview` | Planned | Coalesce updates; transient/no ACK behavior requires hardware confirmation. |
| Master brightness (0–200%) | `applyMasterBrightness`, `/api/master` | Planned | Match rounding and clamp; note lunar overlay is applied after master scaling. |
| Per-channel ranges and visibility | `Config.h`, `/api/devices`, UI model controls | Planned | Validate channel values 0–100; Mini uses first three channels, Pro six. |
| Built-in presets | `Presets.h::buildSchedule`, `/api/presets` | Planned | Generator `tools/generate_pc_bridge_presets.py`; compare generated catalogs and interpolation/rounding. |
| Community presets | `community-presets/`, `/api/community-presets` | Planned | Offline requirement means bundle/cache catalog; UI currently has URL fallback. |
| Named user profiles | `ApiServer.cpp`, `/api/profiles` | Planned | Preserve schema, name validation, CRUD and backup inclusion. |
| Schedule shifting | `gScheduleShiftMinutes`, `rebuildEffectiveSchedule`, `/api/push` | Planned | ESP32 range currently ±720 min; ensure wrap and UI Effective Today match. |
| Smooth Ramp | `startRamp/stopRamp`, ramp task, `/api/ramp/*` | Planned | Always-on engine must own ticks; retain explicit-consent requirement and persisted state. Determine precise step/rate and takeover behavior. |
| Fixed lunar cycle | `Moon.cpp`, lunar overlay and API | Planned | Use exact reference epoch, synodic period and rounding; behavior requires valid system time. |
| Tracked lunar window | `lunarWindowNow`, `clampWindowToNight`, `applyLunarOverlay` | Planned | Preserve window shift/clamp and blue/cyan channel logic; validate date/time edge cases. |
| Lunar start/stop/restore | `startLunar`, `stopLunar`, `lunarTask`, `rampTask`, `restoreScheduledOutputNow`, `lunarApplyNow`, `lunarRestoreNow`; `/api/lunar/start|stop` | Planned | Coordinator contract now models `LunarActive` separately from `LunarStopped`; see `decisions/lunar-precedence.md`. Steady-state ordering is source-derived, but transient task races are unresolved and all physical output behavior remains unverified. |
| Feed mode | Feed profile in `Effects.cpp`, `/api/feed/*` | Planned | Firmware limits duration 1–60 min and intensity 1–100; mode precedence/exit must match. |
| Maintenance mode | `buildMaintenanceChannels`, `/api/maintenance/*` | Planned | Device-specific profile; default 30 min/70%; ensure conflicts are serialized. |
| Siesta | `siestaActiveNow`, `siestaTimeAllowed`, `applySiestaDimming`, `/api/siesta/*` | Planned | Uses allowed high-intensity interval found by 15-minute scan; ensure validation and schedule shift interactions match. |
| Acclimation | `acclimationPercentNow`, `/api/acclimation/*` | Planned | Epoch-day interpolation; startup when clock invalid returns 100% in current function—safety implication needs explicit decision. |
| Seasonal Shift | `seasonalShiftMinutesNow`, `/api/seasonal/*` | Planned | Cosine over local day-of-year; leap-year denominator is fixed 365.2422. |
| Effective Today visualization | `shared-ui/*` schedule projection | Planned | UI calculation is a display projection; backend should expose authoritative effective schedule/output. |
| Right Now output | `OutputStatus`, `/api/output/status` | Planned | Current firmware tracks target/sent and write success; not proven lamp ACK. Docker must distinguish desired, last confirmed, and unknown. |
| Schedule validation warnings | `ApiServer.cpp::buildWarningsDoc`, `/api/warnings/status` | Planned | Port exact current warnings and add clear invalid-data rejection. |
| Preset import/export | Shared UI and `/api/backup` | Planned | Preserve accepted input formats and validation; no Docker-specific backup exists yet. |
| Backup/restore | `/api/backup` | Planned | Compatible with ESP32 format and old PC Bridge `k7_pc_bridge_backup` if feasible; document migrations. |
| Persistent settings and active modes | LittleFS `state.json` plus effect config JSON | Planned | Durable atomic writes; restore timed modes by absolute expiry and current state after restart. |
| Time synchronization / timezone | `/api/time`, `K7Lamp::syncTime`; ESP32 local schedule + UTC lamp fields | Planned | Docker system time is host-managed; define IANA timezone and clock-step handling; verify lamp clock role. |
| Lamp connectivity/recovery | `withLamp`, one-second backoff, queued worker | Planned | Add bounded exponential backoff, connection status, command serialization and safe reconcile. |
| Setup portal / physical buttons | `SetupPortal.cpp`, GPIO0 in `main.cpp` | Not analysed | Software equivalents: environment/configuration UI and web controls; exact applicable subset requires review. Hardware-only interactions likely N/A. |
| Logs and diagnostics | Serial output, `/api/output/status`, warnings | Planned | Structured logs, last success/error, uptime, next scheduler update. |
| API/UI compatibility | `ApiServer.cpp`, shared UI endpoint inventory in architecture doc | Planned | Route plus field-level compatibility; preserve capability flags, desktop and mobile UI behavior. |
| Offline operation | local static assets; community catalog has network fallback | Planned | Core control/UI cannot rely on Internet; bundle community data or ensure cached data. |
| Container health/readiness | No production Docker runtime yet; Phase 0.6 contract defined | Planned | `GET /health/live`, `GET /health/ready`, and `/api/controller/status`; in-memory snapshots must remain responsive during blocked transport operations. Docker health checks liveness only and remain healthy when lamp is offline. |

## Parity verification gates

1. Convert ESP32 calculations into deterministic fixtures using fixed instants, configurations and expected channel outputs. Include combinations of modifiers and modes, not only isolated cases.
2. Compare Linux output and schedule transformations to the firmware fixtures for both Mini and Pro.
3. Verify protocol encode/decode and error behavior against the mock TCP server, then confirm hardware-specific response semantics on physical lamps.
4. Validate shared UI route and schema compatibility through desktop/mobile API exercise.
5. Reserve **Hardware verified** for a named lamp model and firmware version physically exercised with user approval.

Until these gates pass, statuses remain Planned or Tested only as supported by actual evidence. Feature parity is not currently established.
