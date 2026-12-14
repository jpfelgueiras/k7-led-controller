# Docker Controller Architecture Analysis

## Phase 0 finding

**Recommendation: build a Linux native controller as a Go application by extending the PC Bridge platform layer and extract the ESP32 schedule/effect calculations into a small, platform independent core only where behavioral parity can be demonstrated.** Do not port the ESP32 application wholesale and do not move the Linux controller into the Android app. Go is already the PC Bridge's maintained Linux capable stack (`pc-bridge/go.mod`, Go 1.22); it provides native TCP, HTTP, JSON, embedded static assets, tests and a deployable single executable. The ESP32 behavior is a reference to reproduce, not a Linux runtime to emulate.

Phase 0 architecture was approved and implemented through workstreams 01–05 and Task 06 on `feature/docker-controller`. This analysis remains the rationale for the design; tested status and current limitations are recorded in `feature-parity.md` and `integration/final-integration-report.md`. It does not claim hardware verification or complete ESP32 parity.

## Current repository shape

| Area | Source of behavior | Platform and dependencies | Analysis |
| --- | --- | --- | --- |
| ESP32 firmware | `arduino/src/main.cpp`, `Effects.cpp`, `ApiServer.cpp`, `K7Lamp.cpp` | C++17-ish Arduino ESP32; PlatformIO, pioarduino ESP32 platform, ArduinoJson 7, FreeRTOS, WiFi, WebServer, LittleFS | Full-time controller. Lamp commands and schedule/effect state are managed by background tasks. |
| PC Bridge | `pc-bridge/cmd/k7-bridge/main.go`, `internal/bridge/server.go`, `internal/k7tcp/client.go` | Go 1.22, standard library (`net/http`, `net`, JSON, embed) | Existing native Linux transport and shared UI host. Explicitly lacks most continuous features. No external Go modules are declared. |
| Android | `android/app/src/main/java/.../K7BridgeService.java`, `K7TcpClient.java`, `LocalBridgeServer.java` | Java, Android SDK 35, AndroidX Core 1.13.1 | Foreground sticky service hosts local HTTP and direct transport; app implements partial effects/modes, but Android lifecycle, battery/network policy and separate algorithm implementation make it unsuitable as Linux engine. |
| Shared UI | `shared-ui/index.html`, `shared-ui/mobile.html` | Static HTML/CSS/JavaScript | Calls `/api/*`; adapts controls from `/api/capabilities`. Android and firmware have bundled copies. `tools/sync_shared_ui.py` and `tools/build_pc_bridge.py` support distribution. |
| Presets | `arduino/src/Presets.h`, `community-presets/`, generated `pc-bridge/internal/bridge/presets.json`, Android assets | C++ definitions plus JSON copies | Built-in catalog has a generator/check path. Preset imports, profiles, and community catalog are UI/API concerns, not part of the numeric automation core. |
| Tests and tools | `pc-bridge/internal/bridge/server_test.go`, `tools/mock_k7pro_lamp.py`, `tools/lamp_timing_test.py`, other `tools/*` | Go tests, Python scripts | Existing Go tests cover a few bridge transformations. No ESP32 effect unit test target or unified parity fixtures were found. There is a mock K7 Pro lamp script; its behavior needs review before reuse. |

The checked-in tree also includes Android project metadata, website material and prebuilt firmware releases. These are distribution artifacts, not sources for a new runtime. The root `AGENTS.md` records repository-specific development policy and the approved phase status.

## ESP32 behavior and responsibilities

### Runtime and state

`arduino/src/main.cpp::setup()` mounts LittleFS and a separate `/userdata` filesystem, loads lamp configuration, connects to the lamp AP using fixed station settings (`192.168.4.200/24`, gateway/DNS `192.168.4.1`), seeds cached state from the lamp if available, starts the HTTP server and starts effect schedulers plus a lamp worker. It continues serving when Wi-Fi cannot connect. The firmware uses `WebServer` from the main loop, not an HTTP worker pool. With no saved configuration, `SetupPortal.cpp::runSetupPortal()` creates a `K7-Setup-*` soft AP, scans SSIDs matching `K7mini` or `K7_Pro`, saves SSID/model and reboots. Linux should replace this hardware setup flow with documented host setup/configuration, not reproduce captive Wi-Fi management.

`arduino/src/Effects.cpp` owns global controller state, output calculations, active mode flags, persistence, asynchronous push queues and FreeRTOS schedulers. `gBaseSchedule` is kept separately from `gLastSchedule`; `rebuildEffectiveSchedule()` shifts/interpolates the base schedule and applies acclimation. `interpolateChannels()` linearly interpolates hourly schedule channel values. `OutputStatus` distinguishes target and sent channel arrays and timestamps, but its `lastWriteOk` is transport-operation success rather than verified lamp acknowledgement.

### Effect calculations and apparent ordering

Observed schedule path in `Effects.cpp` is:

1. `rebuildEffectiveSchedule()`: applies whole schedule timing shift (`seasonalShiftMinutesNow() + gScheduleShiftMinutes`) by sampling the base schedule at shifted time; channel levels are scaled by acclimation.
2. At current local wall time, interpolate `gLastSchedule`.
3. Apply siesta dimming (`applySiestaDimming`).
4. Apply master brightness (`applyMasterBrightness`).
5. If lunar is allowed, apply lunar overlay after the master multiplier; the overlay raises blue (and Pro cyan) to moon-derived values.

This order is safety relevant: lunar overlay is not scaled by master brightness in the current ESP32 call path. The source-derived steady-state interaction between schedule, manual, Ramp, Feed, Maintenance and explicit Lunar activation is recorded in the decision table at `decisions/lunar-precedence.md`. The ESP32 API/tasks can race while issuing transient restores; those transient winners are not deterministic from source alone and are not represented as a proven Linux behavior. `siestaTimeAllowed()` restricts configured siesta to a high-output interval derived by scanning the effective schedule in 15-minute steps; warnings and UI status also rely on these calculations.

Other behavior in `Effects.cpp` and `Moon.cpp` includes:

- Smooth Ramp uses explicit consent, an active persisted flag and timed ticks; the shared UI may request `/api/ramp/tick`, while firmware schedulers also run independently. It sends transient output updates.
- Feed and Maintenance are mutually exclusive timed modes. Defaults in firmware are Feed 15 minutes/80% and Maintenance 30 minutes/70%, with device-specific channel profiles. Docker uses monotonic expiry during runtime and persisted wall expiry for restart; same-mode activation is idempotent. Invalid-time restart suspends the mode until time validation, then expires or resumes for remaining duration.
- Lunar cycle uses a fixed synodic period and reference new moon (`Moon::phase()`, `illumination()`) and may shift its configured time window by phase when `track_moonrise` is enabled. Its window is clamped to night; behavior depends on valid wall-clock time. Under D-2, invalid wall time withholds new time-dependent output, preserves configuration and reports a clock fault; recovery recomputes current output without replaying missed ticks. This is an intentional safety deviation from the ESP32 invalid-time fallback.
- Acclimation linearly increases from configured start percent across duration, using elapsed epoch days. Seasonal Shift is a cosine over local day-of-year.
- Manual output, schedule, master brightness, shift and preset identity persist in state. Lunar, siesta, acclimation and seasonal configs persist separately. Files are written directly through LittleFS, not atomically.

`arduino/src/ApiServer.cpp` defines the UI contract, schedule validation warnings, API response schemas, import/export, and capability flags. `arduino/src/Presets.h` is source of truth for built-in preset keyframes. Mini and Pro both fit the protocol's six channel slots; Mini uses the first three and remaining channels are zero.

### Protocol and transport

`arduino/src/K7Lamp.cpp` frames commands as `AA A5 cmdHi cmdLo [data] BB`; response magic is `AB AA`. Commands `10 03` sync time, `10 04` change mode, `10 05` hand luminance, `10 06` preview, `10 07` all set, `10 08` all read. `readAll()` discards a short model-ID echo, then drains a second response, validates magic/end marker, decodes six manual bytes, up to 24 eight-byte rows, mode and an 11-byte name. Control command methods wait up to 150 ms for an ACK but do not validate its content; methods generally return true after writing. Preview is intentionally fire-and-forget. Despite comments referring to `CMD_ALL_SET` and storage, scheduled controller updates use `handLuminance`; ESP32 persists its schedule locally and avoids repeated lamp schedule writes.

`pc-bridge/internal/k7tcp/client.go` independently implements the same framing and commands using TCP deadlines. It does check `net.Conn.Write` error and validates read-all frame shape; `drainAck` discards and ignores timeout/error, so command success means bytes were written, not acknowledged. Its state decoder accepts any response magic + final `BB` with length consistency but doesn't validate response command/length fields beyond offsets. Both Go and ESP32 read-all code first consume an echo then read the state response. The repository mock `tools/mock_k7pro_lamp.py` emits an echo resembling `AB AA K7Pro BB` followed by a response with zero schedule rows; it is useful as a narrow historical fixture, not a complete simulator. Go sends local time in `SyncTimeLocal()` and `PushSchedule()`, while ESP32 sends UTC clock fields. Android `K7TcpClient` is a third implementation with its own header scanning/reconnect behavior. These duplications have already diverged.

## Shared UI and API inventory

`shared-ui/index.html` and `mobile.html` detect platform/capabilities at startup and use compatible JSON endpoints. Key routes are:

| API group | Routes / capability | Purpose |
| --- | --- | --- |
| Core | `/api/version`, `/api/capabilities`, `/api/devices`, `/api/config`, `/api/state` | Platform identification, device/model, configuration and saved/current state |
| Lamp | `/api/lamp/read`, `/api/preview`, `/api/hand`, `/api/push`, `/api/master`, `/api/time` | Read lamp, live preview, manual setting, apply schedule, brightness scaling, clock |
| Catalog | `/api/presets`, `/api/community-presets`, `/api/profiles`, `/api/profiles/{name}` | Built-in and community schedules, saved named profiles |
| Data transfer | `/api/backup` GET/POST | Configuration backup and restore |
| Continuous features | `/api/ramp/*`, `/api/feed/*`, `/api/maintenance/*`, `/api/siesta/*`, `/api/lunar/*`, `/api/acclimation/*`, `/api/seasonal/*` | Timed modes and schedule modifiers |
| Diagnostics | `/api/warnings/status`, `/api/output/status` | Validation warnings and desired/sent output status |

ESP32 advertises `smooth_ramp`, `tracked_lunar`, `acclimation`, `seasonal_daylength`, `feed_mode`, `maintenance_mode`, `setup_portal`, `logs` and persistent controller clock. PC Bridge marks all but fixed lunar and baked siesta unavailable. Shared UI contains fallback visualization logic, including Effective Today curve derivation, but calculations must be treated as display only; backend output remains authoritative. It uses direct community preset URL fallback when the API fails, which is an Internet-dependent UI behavior to preserve or document for an offline deployment (provide the cached/API response).

PC Bridge route inventory is in `Server.Routes()` in `pc-bridge/internal/bridge/server.go`; Android route dispatch is in `LocalBridgeServer.java`; ESP32 routes are registered in `setupApiServer()` in `ApiServer.cpp`. API compatibility should be verified at the request/response field level, not just by preserving route names.

## Architecture alternatives

Scores are relative for this repository (High / Medium / Low); “effort” describes implementation effort, where High is more effort.

| Approach | Reuse | Effort | Maintainability | Reliability | Upstream compatibility | Testability |
| --- | --- | --- | --- | --- | --- | --- |
| 1. Extend PC Bridge with automation | High for Go transport/server/UI hosting and preset generation; low for ESP32 effect logic unless ported | Medium | High if packages split into domain, transport, API and runtime; low if more logic is piled into current `server.go` | High potential: Go server/process fits unattended Linux; still must engineer supervision, persistence and reconnect | High: new module/platform can remain isolated; PC Bridge capabilities/UI remain compatible | High: standard Go unit/integration tests and mock TCP server |
| 2. Port ESP32 implementation wholesale to Linux | Medium for protocol/effect C++; low for FreeRTOS/WiFi/WebServer/LittleFS | High | Low to medium: requires replacing Arduino/ESP-IDF dependencies and risks platform conditionals | Medium: close behavior reference, but complex platform adaptation and embedded assumptions | Medium: may reduce algorithm drift but touches firmware/build structure | Medium: native C++ testability possible after substantial decoupling; currently no unit harness |
| 3. Extract shared platform-independent core | High over time for schedule/effect logic, but current firmware source is coupled to Arduino globals, FreeRTOS and storage | High initially | High if extraction boundary stays narrow and APIs are stable; can become over-abstraction if all platforms are forced into it | High potential: one tested behavioral core, independent OS runtime | High when staged without changing firmware behavior; needs shared build and release discipline | High: deterministic clock/effect tests and cross-platform fixtures |
| 4. New Python/Linux controller | Low direct reuse; Python mock/tools are not production controller | High | Medium; introduces another primary language and another protocol/effect implementation | Medium/high potential but no existing runtime foundation | Low/medium; more duplication and future port burden | High for Python, but no repository precedent for deployed app |

### Selection

Choose option 1 as the product/runtime foundation, with a staged, narrow option 3 for proven pure calculations. Initially retain Go as the sole production implementation language. Do not select C++ core extraction until behavior is mapped to deterministic fixtures; if extraction proves practical, consider a small C++ library with ESP32 and Linux adapters only if it does not force changes to Arduino semantics or significantly complicate Go integration. A Go port of schedule/effect rules may be simpler to test and maintain alongside the Go service, provided divergence is controlled with fixtures from ESP32. Revisit language after a prototype demonstrates the actual cost of sharing C++ versus behavior-level parity.

“Extract shared core” should mean isolate pure operations and data contracts, not share FreeRTOS, network code, persistence, HTTP or UI code. No existing platform-independent library currently exists: `Effects.cpp` uses Arduino types, global state, `time()`, FreeRTOS synchronization/task functions and LittleFS/ArduinoJson. Literal extraction therefore is not a low-cost reuse exercise.

## Proposed logical components

1. **Domain model and validation** — device/channel metadata, 24 × 8 schedule, modes, presets, profile data, constraints.
2. **Automation engine** — deterministic function from persisted configuration + wall-clock instant + active timed modes to desired six-channel output; explicit precedence, timer persistence and next recalculation. Single owner of desired output.
3. **Lamp transport** — Go `internal/k7tcp` evolved or a new transport package: configurable host/port/source IP, deadlines, framing/decoding, serialized commands, bounded retry/backoff, coalescing and connection/output state. Separate ephemeral brightness/preview commands from schedule-write commands.
4. **Reconciler** — compares desired output to last acknowledged/known output, sends only necessary updates, marks output unknown on disconnect/restart, computes current output after reconnect rather than replaying missed ticks.
5. **Persistence** — versioned JSON or SQLite decision deferred to Phase 1; atomic replacement, validation and migrations. Maintain compatibility/import path for firmware and PC backup schemas.
6. **HTTP/API and static UI** — Go HTTP server compatible with ESP32 routes and schemas; embeds or serves the canonical `shared-ui` assets. Web server remains available when lamp connection is down.
7. **Process/container** — `docker-controller/cmd/k7-controller/main.go` builds the `k7-controller` executable; it runs foreground with structured stdout/stderr logs and graceful signal handling. `/health/live` is independent of lamp status, `/health/ready` reports local prerequisites, and `/api/controller/status` reports lamp state. The exact runtime contract is in `interface-contracts.md`. Docker networking should be a packaging choice, not application-owned Wi-Fi management.

Keep the PC Bridge as a supported limited product: add a distinct continuous-controller mode or, preferably, a separate `docker-controller` Go command/package sharing stable transport/API/domain packages. This prevents accidental change in PC Bridge behavior/capability claims while preserving code. The eventual code location is an implementation-phase decision; initial proposal favors `docker-controller/` as scoped in AGENTS, with selectively shared Go packages introduced only when there is a clear dependency direction and no import cycle.

## Key trade-offs and limits

- Go is a defensible fit because it is already used for the native Linux bridge and has no third-party module requirements in `go.mod`; this avoids adding a runtime stack. A one-process Go binary is compatible with containers and architectures supported by Go.
- A separate Linux runtime means the ESP32 calculation logic will still be duplicated unless it is extracted. Shared golden fixtures and source references are the minimum necessary control against drift.
- Host networking simplifies access to the host Wi-Fi route and source binding, but removes Docker port isolation and requires careful HTTP bind configuration/firewall rules. Network namespace/macvlan options are alternatives only if host source binding or security constraints fail in deployment trials.
- Lamp ACKs are not currently positive command confirmations in either C++ or Go. Before advertising “last acknowledged,” establish response semantics through captures/hardware evidence; until then the API must distinguish accepted/write-attempted from verified/unknown.
- Wall clock, DST, outage handling and timed-mode restart behavior are not fully specified by existing firmware code and require explicit parity decisions. Firmware primarily uses localtime for schedule logic and UTC fields for lamp sync/write.

## Sources inspected

Primary sources: `arduino/src/main.cpp`, `Effects.h/.cpp`, `K7Lamp.h/.cpp`, `Moon.h/.cpp`, `ApiServer.cpp`, `Config.h`, `Presets.h`, `Storage.cpp`, `platformio.ini`; `pc-bridge/cmd/k7-bridge/main.go`, `internal/bridge/server.go`, `server_test.go`, `internal/k7tcp/client.go`, `go.mod`; `android/app/build.gradle`, `K7BridgeService.java`, `K7TcpClient.java`, `LocalBridgeServer.java`; `shared-ui/index.html`, `mobile.html`; `tools/sync_shared_ui.py`, `tools/generate_pc_bridge_presets.py`, `tools/mock_k7pro_lamp.py`, `tools/lamp_timing_test.py`.
