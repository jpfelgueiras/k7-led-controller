# Independent Audit 01 — Architecture and ESP32 Feature Parity

**Audited commit:** `ee0e30a95f8031e2a7983aedbea152f9322695e7`
**Audit type:** Read-only implementation audit
**Recommendation:** **NO-GO for a test on a lamp serving a stocked aquarium at this commit.**

## Executive summary

The Docker controller has a sound foundation for an independent Linux service: responsibilities are separated into domain, automation, transport, persistence, API and process composition packages; transport operations are serialized; state writes are atomic; and the controller can start and serve local health/API endpoints while the lamp is offline. The implementation correctly avoids treating a TCP write as proof of lamp output and avoids using `ALL_SET` for routine schedule updates.

The audit did not establish full ESP32 feature parity. It found one material scheduler defect: automatic Lunar activation can be delayed by up to an hour in Manual mode, although the ESP32 checks that transition every minute. The shared UI does not consume the Docker output/connection status in its current capability configuration, and it would treat a successful unacknowledged TCP write as “output OK” if the capability gate were enabled. The warning endpoint currently has no warning producer. Other limitations include a seasonal status field hard-coded to zero, restart semantics for repeated Feed/Maintenance starts, and model identity not being checked against persisted configuration.

The protocol codec and error handling look substantially more defensive than the older PC Bridge client. That is not equivalent to physical compatibility: ordinary output writes do not establish an acknowledgement, actual lamp output is not observable, and no physical lamp was contacted. The checked-in parity fixtures are provenance/shape checked but are not executed against the automation engine. The passing Go suite therefore establishes local regression behavior, not full source parity or hardware behavior.

**Decision:** do not test this commit on a livestock-connected lamp. Fix the Manual-mode Lunar transition and UI/status issues, add behavioral source-derived parity tests, and then proceed to a separately approved, supervised bench validation. Hardware validation is still required for actual protocol response semantics, command effects and lamp behavior during controller/network outages.

## Scope and method

The review was performed at the exact commit above, with a clean checkout before report creation. It covered `AGENTS.md`, the approved architecture and shared interface contracts, workstream and integration reports, the parity matrix, the production Go implementation and tests, the shared desktop/mobile UI, and the original ESP32 implementation (`Effects.cpp`, `ApiServer.cpp`, `K7Lamp.cpp`, `main.cpp`, presets and storage). The PC Bridge Go transport was also compared with the Docker transport.

Implementation reports were treated as claims. I ran `go test ./...` in `docker-controller/`: **345 tests passed in 13 packages**. No production code, existing tests, architecture contracts or configuration were changed. No physical lamp was contacted; no hardware behavior is represented as verified.

## Detailed findings

### PAR-01 — High — Automatic Lunar transitions are not polled per minute in Manual mode

**Observed.** `Application.evaluate` temporarily probes the automatic schedule path when manual output is active, then sets `runtime.LunarActive` only if that probe is already in Lunar (`docker-controller/internal/app/app.go:340–356`). When the probe is not yet eligible, the final result is `manual`. `nextEvaluation` schedules minute checks for `source == "manual"` only when `Runtime.LunarActive` is already true; otherwise it schedules the next local hour (`docker-controller/internal/automation/engine.go:589–602`, especially `596–602`). Thus, if the configured automatic Lunar window opens after an evaluation during Manual mode, the next check can be nearly an hour late.

**Expected and upstream evidence.** The ESP32 Lunar scheduler checks every 60 seconds and calls `startLunar()` when the window and schedule gate become active, without requiring Auto mode (`arduino/src/Effects.cpp:865–905`, `1035–1044`). Its Lunar task can replace a manual output with schedule-derived Lunar output. The Docker evaluator already models that override, but its next-evaluation deadline does not cover the automatic transition while the manual runtime flag is false.

**Impact.** Automatic Lunar activation can be late in Manual mode. The same missed polling boundary can leave the Docker controller’s Lunar status/output inconsistent with the ESP32 transition timing. This affects the explicitly requested Manual/Lunar interaction and makes the current mode calculation incomplete.

**Correction.** When Manual mode is active and Lunar is enabled without a stop override, schedule the next Lunar eligibility check at the next minute even if Lunar is not active yet. Keep the existing source-derived guards and do not infer a deterministic winner for the ESP32’s concurrent task/API races.

**Acceptance criteria.** Add deterministic tests with Manual output, automatic Lunar enabled and not stopped: evaluate before a window opens and require a next evaluation within one minute; evaluate at entry and require the expected Lunar-derived schedule output; evaluate at exit and require the source-defined restore behavior. Add a stopped-override case proving it does not activate. The scheduler timing defect itself does not require hardware; physical output remains hardware-unverified.

### UI-01 — Medium — Shared UI hides or overstates Docker output and lamp status

**Observed.** Docker advertises `"logs": false` (`docker-controller/internal/app/services.go:417–425`). The canonical desktop and mobile UIs gate both `/api/warnings/status` and `/api/output/status` on this `logs` capability, so neither status endpoint is requested for this platform (`shared-ui/index.html:948–959`; `shared-ui/mobile.html:1683–1695`). The UI also does not consume `/api/controller/status` (the route is registered at `docker-controller/internal/api/server.go:58–60`). If output status is fetched, the UI’s `outputStatusClass` ignores the `unknown` field and marks a last write as `out-ok` solely from `last_write_ok` (`shared-ui/index.html:1218–1222`; `shared-ui/mobile.html:1527–1531`). Docker’s response explicitly sets `unknown: true` and defines `last_write_ok` from attempted output, error absence and transport-connected state (`docker-controller/internal/app/services.go:71–89`). The transport drains and discards a response; it does not validate an ACK (`docker-controller/internal/transport/transport.go:202–218`).

**Expected.** The approved runtime contract requires the UI to distinguish desired output, last acknowledged output and unknown/unavailable output, and to expose lamp connection status. Since no valid ACK semantics are established, output must remain visibly unknown rather than being presented as confirmed.

**Impact.** In the current configuration the UI falls back to a browser-side estimate and does not show the controller’s actual desired/attempted/status snapshot or lamp connectivity. Simply changing the capability to true would instead risk a green “OK” indicator for an unacknowledged write. The UI therefore does not meet the status contract even though the backend status endpoint exists.

**Correction.** Separate output-status capability from logs, or fetch the status endpoint directly. Wire the UI to `/api/controller/status` and `/api/output/status`; render desired, attempted, acknowledged and unknown as distinct states. Never map a successful socket write to confirmed lamp output.

**Acceptance criteria.** Add desktop and mobile tests/acceptance evidence for connected-but-unacknowledged, disconnected, no-known-schedule and failed-write states. The unknown state must remain explicit and no state may show “confirmed/OK” without validated acknowledgement evidence. This UI behavior can be verified without hardware; proving an ACK would require hardware/protocol evidence.

### API-01 — Medium — Schedule warning endpoint is effectively empty

**Observed.** `Get("warnings")` serializes `a.lastWarnings` (`docker-controller/internal/app/services.go:22–30, 65–70`), which is populated from `AutomationResult.Warnings` (`docker-controller/internal/app/app.go:359–369`). The production evaluator never populates `Warnings` (`docker-controller/internal/automation/engine.go:65–182`), so the route returns an empty list in normal operation. By contrast, the ESP32 computes true-dark duration, photoperiod, long peak and reduced-output warnings (`arduino/src/ApiServer.cpp:223–310`) and exposes them at `/api/warnings/status` (`arduino/src/ApiServer.cpp:751–755`).

**Expected.** Preserve the upstream warning behavior and API fields, or explicitly document and surface a missing capability. An empty list must not imply “no obvious schedule issues” when no analysis was performed.

**Impact.** Users lose schedule safety/advisory checks, including short/no-dark-period and long-peak warnings. The current capability gate also hides the route in the shared UI, as noted in UI-01.

**Correction.** Port the deterministic warning calculations and return upstream-compatible level/code/message fields. If the evaluator is not responsible for warnings, implement a separate schedule-analysis service and keep it independent of lamp connectivity.

**Acceptance criteria.** Add fixtures for each warning and the no-warning case, compare classifications/messages with `buildWarningsDoc`, and verify desktop/mobile rendering. No hardware is required.

### PAR-02 — Medium — Repeated Feed/Maintenance start changes the active expiry

**Observed.** Every `feed.start` or `maintenance.start` request constructs a new `StartedAt` and `ExpiresAt` and replaces `Runtime.TimedMode` (`docker-controller/internal/app/services.go:326–360`). The ESP32’s `startFeed` and `startMaintenance` return immediately when that same mode is already active with a task handle (`arduino/src/Effects.cpp:992–997`, `1022–1028`); a repeated request does not extend/restart the timer.

**Expected.** Preserve the upstream same-mode idempotence, or record and approve an explicit behavior change. For different-mode starts, retain the chosen Docker policy as an explicit deterministic behavior; the ESP32 uses independent asynchronous tasks, so a single replacement winner cannot be asserted from source alone.

**Impact.** A double click, retry or repeated API request can extend Feed/Maintenance duration in Docker, changing light exposure relative to the firmware. This is a deterministic transition difference, separate from the firmware’s race behavior when switching between modes.

**Correction.** Make a same-kind start a no-op while that mode is active; continue to persist configured duration/intensity settings separately from active expiry.

**Acceptance criteria.** Test repeated starts at fixed times and assert `StartedAt` and `ExpiresAt` remain unchanged; test and document Docker’s different-mode policy; test stop and expiry recovery. No hardware is required.

### ARC-01 — Medium — Persisted device model is not checked against the detected lamp

**Observed.** The protocol decoder derives `state.Model` from the lamp name (`docker-controller/internal/transport/protocol.go:120–129`). `onLampRead` adopts that model only while `ScheduleKnown` is false; with a persisted schedule it records the name/read time and ignores a different detected model (`docker-controller/internal/app/app.go:477–516`). The evaluator then uses persisted `Config.Model` to validate channels and choose Feed/Maintenance profiles (`docker-controller/internal/automation/engine.go:74–80, 132–140`).

**Expected.** When the configured and detected models differ, stop output reconciliation and surface a clear mismatch, or require an explicit model-change workflow that validates/reinitializes the saved schedule. This is an added safety check for the Docker deployment; the ESP32 itself also relies on its configured `gDevice` value (`arduino/src/main.cpp:143–175`), so this is not presented as a proven firmware-vs-Docker behavior difference.

**Impact.** Replacing a Mini with a Pro, or retaining a stale device setting, can select the wrong mode profile and permit an output schedule validated for a different channel layout. The controller already has the detected identity needed to avoid silently driving under the wrong model assumption.

**Correction.** Compare detected model with persisted model on every complete read; expose mismatch diagnostics and suppress scheduled/manual commands until resolved. Do not silently overwrite a user’s saved model or schedule.

**Acceptance criteria.** With a persisted Mini snapshot and a simulated Pro response (and vice versa), status must report mismatch and no output command may be sent until configuration is reconciled. The guard can be verified with a simulator; physical channel mapping requires hardware validation.

### API-02 — Low — Seasonal status reports zero for every configuration

**Observed.** Docker’s seasonal API response hard-codes `current_shift_minutes: 0` (`docker-controller/internal/app/services.go:57–58`). The automation engine applies `seasonalShift` to the effective schedule (`docker-controller/internal/automation/engine.go:110–120`). The ESP32’s status API reports `seasonalShiftMinutesNow()` (`arduino/src/ApiServer.cpp:196–200`), calculated from enabled settings and local day-of-year (`arduino/src/Effects.cpp:206–213`).

**Expected.** Return the current shift calculated from the configured timezone and current instant, matching the value used by the evaluator.

**Impact.** With Seasonal Shift enabled, the UI/API claims no shift while the controller is changing the schedule. That makes the effective schedule harder to explain and undermines parity diagnostics.

**Correction.** Reuse the engine’s calculation in the status response; avoid a second independent formula.

**Acceptance criteria.** Test enabled/disabled cases and fixed dates around positive, negative and zero seasonal shifts, including the configured timezone. No hardware is required.

### TEST-01 — Medium — ESP32 golden fixtures are not compared with engine output

**Observed.** The source-derived fixture file contains three cases (`docker-controller/testdata/parity/esp32-golden.json:1–38`). Its test checks that fixture IDs, models, channel counts and provenance are well-formed, but does not construct an automation input or compare expected channels with `Engine.Evaluate` (`docker-controller/tests/parity/fixtures_test.go:19–50`). The passing suite’s other unit tests establish implementation behavior but do not consume these source-derived cases.

**Expected.** The named ESP32 golden fixtures should be executable behavior tests, with configurations/instants passed through the production evaluator and exact output/effective-schedule assertions. Combined mode and transition coverage should extend beyond the three current examples.

**Impact.** The parity matrix’s “Tested” labels for source-derived calculations are not supported by a direct fixture comparison. The suite can pass if the fixture values and production evaluator diverge.

**Correction.** Turn each fixture into typed input plus expected output and invoke the engine; add cases for Manual/Lunar transitions, Feed/Maintenance precedence, Ramp, DST/time changes and both models. Keep transient ESP32 task/API races labeled nondeterministic rather than inventing a single expected winner.

**Acceptance criteria.** A deliberately changed expected channel in a fixture must fail the test. The complete fixture set must pass for both supported models where applicable. No hardware is required for deterministic software parity tests.

### ARC-02 — Low — Protocol logic is duplicated from the PC Bridge without shared conformance tests

**Observed.** The PC Bridge already contains a Go K7 TCP client with the same frame markers, command IDs, six channels, 24 schedule slots and response magic (`pc-bridge/internal/k7tcp/client.go:12–30, 178–185, 225–250`). Docker independently implements those constants, framing, command encoding and response parsing (`docker-controller/internal/transport/protocol.go:14–23, 153–169`, plus `transport.go`). The Docker implementation has useful stronger validation/timeouts and should not be replaced wholesale with the older client, but pure codec rules can drift independently.

**Expected.** Preserve platform isolation while sharing a pure protocol codec or maintaining common golden wire fixtures that both implementations must satisfy.

**Impact.** A future protocol fix may land in one client only. The duplicated implementation increases review burden for command layout, UTC fields, row validation and response framing.

**Correction.** Either extract a narrowly scoped shared codec with explicit module boundaries, or add shared byte-level conformance fixtures consumed by both clients. Keep retry, lifecycle and status policies platform-specific.

**Acceptance criteria.** For every command and representative full state response, both implementations must encode/decode the same documented bytes and reject the same malformed envelope cases (where their stricter policies are intended to match). No hardware is required for codec conformance.

## Independently verified parity matrix

“Verified parity” is reserved for behavior directly compared with the source and exercised by a test. “Hardware validation required” means local evidence cannot establish the real lamp response/effect. No feature is classified as fully hardware verified. The broad status in this audit is not inferred from the implementation matrix’s prior labels.

| Feature | Audit status | Independent result |
| --- | --- | --- |
| Binary frame envelope and command framing | Verified parity | Header/terminator and command encoding match source defaults; local tests pass. Does not verify lamp application or ACK meaning. |
| State response framing/model echo | Hardware validation required | Bounded Go parser handles echo plus response and validates the response marker; actual lamp stream behavior and response timing are unverified. |
| Response parsing and row validation | Partial parity | Go validates channel range, time range/order, row count and model name more strictly than the observed ESP32 reader. Compatibility with every firmware response variation needs hardware evidence. |
| Incomplete schedule handling | Intentional documented deviation | Go rejects fewer than 24 rows and retains the last valid persisted schedule; safer than accepting incomplete input. |
| Schedule read/edit | Partial parity | Complete 24-hour schedule is represented and API-tested; no physical read behavior or full shared UI acceptance. |
| Schedule push / lamp storage | Intentional documented deviation | UI schedule changes persist in controller `/data` and reconcile through transient manual output. `ALL_SET` may persist lamp storage and is not used by application schedule updates; this matches the ESP32 worker’s local LittleFS schedule design. |
| Manual lighting / master brightness | Partial parity | Range checks and source-order calculations exist; mode/output transitions and physical effect are not verified. |
| Live preview | Partial parity | Route/transport exists, but shared UI, transient override behavior and restoration on the actual lamp are not established. |
| Mini/Pro channel configuration | Partial parity | Both models are represented; persisted-vs-detected model mismatch is not guarded (ARC-01). |
| Per-channel brightness limits and channel visibility | Missing | Go stores default `ChannelLimits`/`ChannelVisibility` fields (`domain/model.go:89–104`) but the evaluator does not apply the limits and the API/UI does not expose these settings. No equivalent configurable per-channel limit/visibility feature was found in the inspected ESP32 source; this remains an explicit target requirement, not established upstream parity. |
| Built-in presets | Partial parity | Catalog is served locally, but complete catalog-by-catalog comparison with `Presets.h` is open. |
| Community presets | Partial parity | Local packaged catalog supports offline use; complete catalog equivalence and community install acceptance are open. |
| Named profiles | Partial parity | CRUD and backup paths exist; full profile schema/UX equivalence has not been demonstrated by source-derived fixtures. |
| Schedule shift | Partial parity | Formula/order is implemented and unit-tested; source fixture is not consumed by production parity test. |
| Smooth Ramp | Partial parity | Two-minute evaluation behavior is represented; concurrent transitions and physical take-over are unverified. |
| Fixed Lunar cycle | Partial parity | Phase/illumination logic exists; source-derived full behavior and physical channel output are unverified. |
| Explicit Lunar start/stop/restore | Partial parity | Separate `LunarActive`/`LunarStopped` state models source paths; one-shot actions can race with Feed/Ramp like firmware helpers, but task/API outcomes remain asynchronous and not deterministic. |
| Automatic Lunar activation | Partial parity | Auto path is minute-evaluated, but Manual-mode automatic window entry may wait until the next hour (PAR-01). |
| Feed mode | Partial parity | Model profiles and expiry exist; repeating the same start resets Docker expiry unlike ESP32 (PAR-02). |
| Maintenance mode | Partial parity | Model profile and expiry exist; repeating the same start resets Docker expiry unlike ESP32 (PAR-02). |
| Siesta | Partial parity | Output calculation exists; the full source warning/validation/status and combined transition behavior remain open. |
| Acclimation | Partial parity | Epoch-day calculation and persistence exist; complete combined-mode fixture comparison is open. |
| Seasonal Shift | Partial parity | Output calculation exists; current status endpoint is always zero (API-02). |
| Modifier precedence | Partial parity | Steady-state ordering is represented; source has independent tasks/API handlers with documented races, so no deterministic race winner is asserted. |
| Schedule interpolation | Partial parity | Linear hourly interpolation formula is present; only limited source fixtures exist and are not run against the evaluator (TEST-01). |
| Timezone, DST and UTC serialization | Partial parity | Engine uses configured IANA timezone and wire serialization uses UTC; cross-platform transition and browser/controller timezone UI behavior are not fully verified. |
| Active timed-mode persistence | Intentional documented deviation | Docker persists absolute expiry and clears expired modes at restart; ESP32 Feed/Maintenance timers use `millis()` and are not durable across reset. This is an approved Linux recovery choice, not literal parity. |
| Backup/restore | Partial parity | Schema-1 import/export paths exist; full round-trip with both upstream platforms and user profiles has not been physically or end-to-end verified. |
| Preset import/export | Partial parity | Shared UI supports community preset files and full backup; complete preset-specific behavior equivalence remains open. |
| Configuration migration | Partial parity | File store supports unversioned legacy snapshots and current schema 1, and rejects future schemas (`persistence/file_store.go:17, 46–64`). A future-version migration path is not yet implemented. |
| Startup/restart behavior | Partial parity | Offline startup, expired timed-mode cleanup, persistence and reconnect paths are tested. Lamp behavior during Docker/host loss remains unknown. |
| Reconnection and current-state reconciliation | Partial parity | Bounded probe backoff and current-state reconciliation are implemented; Wi-Fi routing/recovery and actual lamp acceptance require hardware/native-Linux validation. |
| Schedule warnings | Missing | Response is empty because automation warnings are never produced (API-01), unlike ESP32 warning analysis. |
| Effective Today visualization | Partial parity | UI projection exists, but a full comparison against effective schedule modifiers and controller timezone has not been demonstrated. |
| Right Now output and lamp connection display | Partial parity | Backend reports desired/attempted/unknown; the shared UI suppresses or mislabels that data (UI-01). No acknowledged/actual output evidence exists. |
| Setup portal and physical buttons | Not applicable | GPIO reset/Feed button and ESP32 setup portal are hardware-specific. Docker uses host/environment configuration and software controls; no hardware equivalent is claimed. |
| Logs and diagnostics | Partial parity | Structured process logs and controller status exist; web UI status integration is incomplete and API logs are not advertised. |

## Protocol compatibility review

- **Frame encoding:** Docker encodes `AA A5 [command high] [command low] [data] BB`; the original ESP32 uses the same markers and command IDs (`docker-controller/internal/transport/protocol.go:14–23, 153–169`; `arduino/src/K7Lamp.cpp:4–14, 47–54`). Source inspection and local codec tests support code-level parity for the frame envelope.
- **State response parsing:** Docker scans a bounded echo-plus-response stream for `AB AA`, validates the terminator, channel ranges, row times/order, model name and exactly 24 rows (`docker-controller/internal/transport/transport.go:110–148, 344–412`; `protocol.go:65–137`). ESP32 consumes up to 32 echo bytes, then reads a response, checks basic framing/count bounds and copies rows without equivalent row-time/channel validation (`arduino/src/K7Lamp.cpp:74–121`). Docker’s stricter checks are intentional, but acceptance of every real lamp response variation remains unverified.
- **Incomplete schedules:** Docker rejects any count other than 24 with `ErrIncompleteSchedule` (`protocol.go:130–134`) and the app preserves its last valid persisted schedule. The ESP32 reader accepts a bounded count and sets `valid` without requiring 24 rows (`arduino/src/K7Lamp.cpp:101–120`). This is a conservative safety deviation, not an ACK or compatibility guarantee.
- **Serialization and timeouts:** The transport has a single exchange owner (`transport.go:72–90, 225–276`), 500 ms default connect, 5 s read, 2 s write deadlines, and bounded retries (two attempts by default; maximum five) (`transport.go:29–61, 304–342`). Full state parsing is bounded by the response deadline. Control writes may drain for 150 ms, but the bytes and read result are discarded (`transport.go:202–218, 415–422`).
- **ACK semantics:** A complete TCP write/drain sets transport connectivity; it does not establish that the lamp accepted a command. The source comments explicitly say control response semantics are unknown (`transport.go:254–260, 415–422`). The ESP32 likewise drains a possible ACK and returns success after writing (`arduino/src/K7Lamp.cpp:124–153`). Docker reports acknowledgements false and output unknown; no actual lamp output is observable. Treat `desired`, `last attempted`, `acknowledged` and `actual` as separate states, with acknowledged/actual unavailable until evidence exists.
- **`ALL_SET`:** The encoder exists and sends the 203-byte-style payload including six manual channels, row count, 24 rows, mode and UTC time (`protocol.go:153–163`; `transport.go:182–199`). The app’s routine schedule push does not invoke it; it persists the schedule locally and reconciles transient output. `ALL_SET` is not retried because it may persist lamp storage. Its exact flash/write semantics and response meaning are not established by source alone; do not experimentally send it to a physical lamp as part of this audit.

The protocol implementation is internally consistent and locally testable, but its hardware compatibility remains unverified. In particular, a successful API result for `SetManual` means the transport operation completed; it does not mean the requested brightness is the lamp’s actual output.

## Architecture assessment and risks

### Strengths independently confirmed

- The runtime has sensible dependency direction: `domain` and `contracts` are low-level; `automation` is a deterministic evaluator; `transport` implements a lamp port; `app` composes persistence, automation and transport; `api` depends on service/health interfaces. This limits changes to the ESP32, Android and PC Bridge code.
- `Transport` serializes complete socket operations, uses configurable source binding and deadlines, bounds retries, validates command inputs, and does not retry `ALL_SET` (`docker-controller/internal/transport/transport.go:72–92, 151–199, 225–276`).
- The application has one continuous run loop, coalesces queued output by generation, recalculates current state on recovery, and does not send an invented schedule on a fresh offline install (`docker-controller/internal/app/app.go:257–337`).
- Persistence uses temporary-file write, file sync, rename and directory sync; future schemas fail clearly rather than being silently reinterpreted (`docker-controller/internal/persistence/file_store.go:67–116`).
- Liveness/readiness are distinct from lamp connectivity; output is deliberately marked unknown and ACK confidence false. This is the correct representation until protocol evidence supports more.
- Host-managed networking, specific HTTP binding, persistent `/data`, non-root packaging and lamp-independent health align with the approved deployment architecture. Native Linux host-network validation remains an open deployment gate.

### Material risks and limits

- The production application currently suppresses duplicate outputs using the last attempted channels plus a connected transport (`docker-controller/internal/app/app.go:372–377`) even though `OutputSnapshot.Unknown` remains true (`app.go:359–365, 410–435`). Periodic full reads force a reconciliation, but the lamp read does not prove or update actual output. This is an optimization based on a successful write attempt, not a confirmed output state; keep the API semantics explicit and do not describe the value as acknowledged.
- The pure protocol/automation behavior is duplicated from upstream rather than shared. A narrow shared codec or executable cross-client fixtures would reduce drift without sharing FreeRTOS, HTTP, persistence or lifecycle code.
- Snapshot migration currently covers unversioned legacy data to schema 1. Future schema versions are rejected, so a migration must be added before any incompatible format upgrade.
- The app’s `Services` implementation uses resource strings and `map[string]any`/JSON messages, which preserves the broad shared API but weakens compile-time guarantees. Keep the route/resource contract tests comprehensive as routes evolve.
- The ESP32’s independently scheduled tasks and immediate API helpers can race for output ownership. The Go engine’s deterministic ordering is useful, but it cannot be claimed as an exact winner for timing-sensitive races that are nondeterministic on the firmware.
- A TCP write followed by an ignored short drain is not an ACK. Lamp output after controller termination, Wi-Fi loss, host power loss, lamp reboot and timed-mode expiry while offline remains unverified. Do not call any attempted output “actual” or “acknowledged.”

## Hardware recommendation

**NO-GO at this commit for testing on a lamp that is serving a stocked aquarium.** The Manual-mode automatic Lunar deadline defect is code-evident, the UI does not faithfully expose unknown output/connectivity, and the controller cannot confirm actual lamp output. These issues should be corrected and covered with deterministic/simulator tests first.

After those corrections, proceed only with separately authorized, supervised bench validation using a non-livestock test lamp. Hardware checks must establish the real response stream/ACK semantics, Mini and Pro identity/channel behavior, command application, reconnect behavior, and lamp state after controller/network interruption. No such testing was performed for this audit.
