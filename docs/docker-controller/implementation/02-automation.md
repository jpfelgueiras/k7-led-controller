# Workstream 02 — Automation Implementation Report

## 1. Executive Summary

**Assigned workstream:** Task 02, Deterministic Automation Engine.

**Objective:** Provide a deterministic, platform independent Go evaluator that calculates the desired K7 Mini or K7 Pro lighting output from a controller configuration, runtime mode state, explicit instant, and timezone. The evaluator must reproduce the relevant ESP32 schedule/effect calculations without performing I/O or owning timers/goroutines.

**Implementation status: Complete for the assigned calculation workstream.** The committed implementation adds the evaluator and focused unit tests. It does not claim complete controller feature parity, hardware verification, or cross-platform golden-fixture parity.

Delivered functionality includes effective schedule construction, hourly interpolation including wraparound and seconds, acclimation, seasonal shift, Siesta application and allowed-window validation, master brightness, Lunar phase/overlay/tracked windows, Smooth Ramp scheduling semantics, Feed and Maintenance profiles, absolute timed-mode boundaries, validation, and next-evaluation selection.

**Original scope versus delivered scope:** The task described the platform-independent domain model and calculations. The approved bootstrap already supplied the shared domain models and contracts; those files were treated as read-only. This branch delivers the automation package only. There were no task 05 golden fixtures in the approved baseline, so parity is supported by source review and direct unit expectations rather than shared cross-platform fixtures.

## 2. Implementation Details

### Architecture and design

The package is a pure evaluator. `Engine` has no state; `Evaluate` receives all state and time as input and returns a desired result. It has no sockets, persistence, wall-clock reads, goroutines, environment reads, logging, or external dependencies. It uses only the Go standard library and approved `domain` and `contracts` packages.

The implementation ports observed behavior from `arduino/src/Effects.cpp` and `arduino/src/Moon.cpp`; it does not reuse or alter firmware C++ code. Float32 intermediate arithmetic is used at the points where firmware uses `float`/`roundf`, while Lunar phase uses the double-precision phase calculation and float phase result in `Moon.cpp`.

### Components and behavior

- `New()` returns a stateless `Engine`.
- `Engine.Evaluate(contracts.AutomationInput)` validates the snapshot, resolves the IANA timezone, builds the effective hourly schedule, selects the current output source, applies relevant modifiers in firmware order, and returns `AutomationResult`.
- `interpolate` and `interpolateAt` perform cyclic hourly interpolation. `interpolateAt` includes seconds, matching the firmware ramp interpolation path.
- `acclimationPercent` uses elapsed whole 86,400-second days, returns 100% for an invalid clock, and preserves the firmware's missing-start-epoch behavior.
- `seasonalShift` uses local one-based day-of-year and the firmware cosine period.
- `siestaActive` applies the configured Siesta window shifted by seasonal plus configured schedule shift. `SiestaTimeAllowed` scans the provided effective schedule in 15-minute increments and applies the firmware high-intensity threshold/window rule.
- `feedChannels` and `maintenanceChannels` implement the device-specific profiles and intensity scaling. Feed/maintenance are mutually exclusive in the contract's single optional `TimedMode`.
- `moonPhase`, `lunarWindowActive`, `clampWindow`, and `applyLunar` implement the reference epoch/period, phase-shifted window, clamp overlap, night eligibility, and blue/Pro cyan overlay.
- `nextEvaluation` selects the earliest relevant hourly, ramp, Lunar-minute, Siesta-transition, timed-mode start/expiry, local-midnight, or acclimation-day event.

For normal scheduled output, the evaluator applies schedule interpolation, Siesta dimming, master brightness, then Lunar overlay. Manual output receives master brightness. Smooth Ramp follows the schedule calculation and takes precedence over a stored manual value. An active Feed or Maintenance mode supersedes schedule/manual/ramp output; the mode profile is intensity-scaled as applicable and then receives master brightness. Timed modes are active on `[StartedAt, ExpiresAt)`; an expired mode is not replayed.

### Upstream behavior references

Relevant inspected reference behavior:

- `Effects.cpp::rebuildEffectiveSchedule`, `interpolateChannels`, and `interpolateChannelsAt`: schedule shift, effective rows, interpolation, and seconds-based ramp output.
- `Effects.cpp::acclimationPercentNow`, `seasonalShiftMinutesNow`: modifier calculations and invalid-clock handling.
- `Effects.cpp::applySiestaDimming`, `siestaTimeAllowed`, `siestaHighIntensityWindow`: Siesta output and placement validation.
- `Effects.cpp::applyMasterBrightness`, `feedTask`, `buildMaintenanceChannels`, and `maintenanceTask`: master scaling and timed profiles.
- `Effects.cpp::lunarScheduleAllowsNow`, `lunarWindowNow`, `clampWindowToNight`, and `applyLunarOverlay`: Lunar eligibility, tracking, clamping, and overlay.
- `Effects.cpp::rampTask`, `lunarTask`, `startFeed`, and `startMaintenance`: cadence and mode interactions.
- `Moon.cpp::phase` and `Moon.cpp::illumination`: phase reference and illumination.

The implementation was also checked against relevant route validation in `arduino/src/ApiServer.cpp`, including explicit Ramp consent and Feed/Maintenance input bounds.

### Dependencies

No Go modules or third-party dependencies were introduced. The implementation uses standard-library `time`, `math`, `strconv`, and `strings`, plus the approved shared Go packages.

## 3. Files Created and Modified

| File | Change | Purpose |
| --- | --- | --- |
| `docker-controller/internal/automation/engine.go` | Created | Stateless evaluator, validation, schedule/effect calculations, timed-mode selection, and next-evaluation calculation. |
| `docker-controller/internal/automation/engine_test.go` | Created | Deterministic unit tests for the evaluator and its calculations. |

No existing file was modified or deleted. In particular, the shared model and contracts, task 05 fixture paths, ESP32/PC Bridge/Android code, UI, module configuration, and other workstream paths were not changed.

## 4. Requirements Traceability

| Task 02 requirement | Status | Source and supporting tests | Limitations |
| --- | --- | --- | --- |
| Pure deterministic evaluation with explicit input time | Satisfied | `engine.go::Evaluate`; `TestEvaluateRejectsInvalidRuntimeAndIsDeterministic` | No concurrency behavior is in scope for the pure engine. |
| Validate model, channel ranges, Mini unused slots, and config | Satisfied | `Evaluate`; shared `ControllerConfig.Validate`; `TestEvaluateRejectsInvalidRuntimeAndIsDeterministic` | The engine relies on shared config validation for general schedule ordering/ranges; it does not impose a new exact `MinuteOfDay == row*60` check. The calculation indexes the fixed 24 rows by hour, as firmware does. |
| Hourly interpolation, seconds interpolation, and midnight wrap | Satisfied | `interpolate`, `interpolateAt`; `TestInterpolationHourlyWrapAndRounding`, `TestInterpolationIncludesSeconds` | Shared golden comparisons are pending task 05. |
| Schedule shift and effective schedule | Satisfied | `Evaluate`; `TestEvaluateScheduleShiftAcclimationSiestaMasterAndLunarOrder` | No external hardware schedule read/write is performed. |
| Acclimation and invalid-clock behavior | Satisfied | `acclimationPercent`; `TestSeasonalAcclimationTimezoneAndDST`, `TestEvaluateRejectsInvalidRuntimeAndIsDeterministic` | Actual host clock correction/restart behavior belongs to integration/runtime. |
| Seasonal shift and local date/time behavior | Satisfied | `seasonalShift`; `TestSeasonalAcclimationTimezoneAndDST` | Timezone data availability in a minimal deployment image must be ensured by packaging/runtime. |
| Siesta dimming and allowed high-output window | Satisfied | `siestaActive`, `SiestaTimeAllowed`; `TestEvaluateScheduleShiftAcclimationSiestaMasterAndLunarOrder`, `TestSiestaAllowedWindowUsesFirmware15MinuteScan`, `TestFutureTimedModeAndSiestaBoundaryScheduleEvaluation` | `SiestaTimeAllowed` expects the caller to supply the schedule whose bounds should be checked (normally the effective schedule). |
| Master brightness and operation order | Satisfied | `Evaluate`; `TestEvaluateScheduleShiftAcclimationSiestaMasterAndLunarOrder`, `TestFeedAndMaintenanceProfilesAndMaster`, `TestManualOutputUsesMasterBrightness` | Per-channel `ChannelLimits` and channel visibility are not applied as output modifiers; no such modifier was found in the inspected ESP32 effect path. Confirm intended UI/config semantics during integration. |
| Lunar phase, overlay, tracking, clamp, and night wrap | Satisfied | `moonPhase`, `applyLunar`, `lunarWindowActive`, `clampWindow`; `TestLunarPhaseAndOverlay`, `TestTrackedLunarWindowClampsToNightAndWraps`, combined modifier test | No physical lamp or moonlight hardware behavior was verified. |
| Smooth Ramp and consent | Satisfied | `Evaluate`, `nextEvaluation`; `TestSmoothRampAndLunarNextEvaluation`, `TestEvaluateRejectsInvalidRuntimeAndIsDeterministic` | Output uses the schedule formula; the runtime owns the recurring 120-second wakeup and actual command reconciliation. |
| Feed/Maintenance device profiles and precedence | Satisfied for the single-mode contract | `feedChannels`, `maintenanceChannels`, `Evaluate`; `TestFeedAndMaintenanceProfilesAndMaster` | The contract stores one active `TimedMode`; application code must serialize transitions. Runtime validation rejects intensity above 100 but accepts zero, while upstream API validation normally requires 1–100. Firmware task-exit races are not modeled by the pure calculation. |
| Absolute timed-mode start and expiry; no replay | Satisfied | `Evaluate`, `nextEvaluation`; `TestTimedModeExpiryRestoresScheduleAndSetsNextEvaluation`, `TestFutureTimedModeAndSiestaBoundaryScheduleEvaluation` | Monotonic timer mechanics and persistence of absolute expiry belong to runtime/persistence integration. |
| Explicit timezone and DST | Satisfied against the approved string timezone contract | `Evaluate`, `nextLocalHour`, `nextLocalMinute`; `TestSeasonalAcclimationTimezoneAndDST`, `TestNextEvaluationUsesLocalHourForFractionalTimezone` | Task prose mentions `*time.Location`; approved `AutomationInput` carries an IANA timezone string, which the engine loads. |
| Useful errors for invalid input | Satisfied | `Evaluate`; invalid Mini, manual, consent, timezone/config, and timed mode checks in unit tests | Warning generation is not implemented; `Warnings` remains empty/nil because no warning contract was specified for the evaluator. |
| Golden parity fixtures from task 05 | Not yet available | No `docker-controller/testdata/` fixture was present in the approved scaffold | Add task 05 fixtures and compare these outputs during integration. |
| Hardware validation | Not performed, as required | No physical lamp access or commands | Hardware validation requires separate explicit approval. |

## 5. Interface Contracts

### Implemented interface

`Engine` implements the approved `contracts.AutomationEngine` method:

```go
Evaluate(contracts.AutomationInput) (contracts.AutomationResult, error)
```

Input fields consumed:

- `Config`: model, base schedule, schedule shift, master brightness, timezone, and Siesta/Lunar/Acclimation/Seasonal settings.
- `Runtime`: optional manual output, Ramp active/consent state, Lunar stop override, and optional timed mode with absolute instants and intensity.
- `At`: explicit evaluation instant.
- `Zone`: IANA timezone name. An empty `Zone` falls back to `Config.Timezone`; `Config.Validate` still requires a valid configured timezone.

Output fields populated:

- `EffectiveSchedule`: 24 calculated hourly rows.
- `Desired`: six wire-channel values, with unused Mini channels required to remain zero in the base/manual values.
- `Source`: `auto`, `manual`, `ramp`, `feed`, `maintenance`, or `lunar`.
- `NextEvaluationAt`: earliest calculated event for the selected state.
- `Warnings`: left nil/empty.

Errors are contextual and returned for invalid shared config, zero evaluation instant, invalid/unsupported timezone, invalid channel values, nonzero Mini unused channels, active Ramp without recorded consent, invalid timed-mode instants, timed-mode intensity above 100, and unsupported timed-mode kind. **Known validation gap:** the evaluator accepts timed-mode intensity zero, although the ESP32 API requires 1–100. Callers must enforce the upstream lower bound until this is addressed in a reviewed implementation change. The engine does not silently clamp user-provided schedule/channel configuration; it applies the clamp/rounding behavior that is part of the firmware formulas to calculated outputs.

### Contract deviations and dependencies

No approved interface or shared model was changed. No additional interfaces were added. There is no injected clock interface because time is already explicit in `AutomationInput`.

Integration must map manual mode to `Runtime.ManualOutput != nil` and scheduled/auto mode to a nil pointer. Ramp takes priority over that pointer; active Feed/Maintenance takes priority over both. The approved runtime model does not separately carry a manual value and an auto/manual mode flag, so any need to retain the last manual value while in auto requires a coordinated contract decision.

The single optional `TimedMode` represents the mutually exclusive active Feed/Maintenance state. Integration must replace the active mode atomically and derive `StartedAt`/`ExpiresAt`; no timer goroutine or elapsed-tick replay is included here.

## 6. Testing and Validation

### Tests implemented

The 14 named tests in `engine_test.go` cover interpolation/rounding, seconds, midnight wrap, combined modifier order, Mini/Pro timed profiles, manual master scaling, timed-mode expiry and future start, Siesta allowed window and transition, Lunar phase/overlay/tracking/clamping/wrap, seasonal/acclimation calculations, DST and fractional-offset timezone scheduling, invalid inputs, deterministic repeated evaluation, Ramp consent, and Ramp/Lunar next-evaluation behavior.

### Exact final verification commands and results

Toolchain: `go version go1.22.12 darwin/arm64` (installed under `/tmp/k7-go`; no repository dependency added).

From `docker-controller/`, the following chained command completed with exit code 0:

```sh
/tmp/k7-go/go/bin/go test -count=1 ./...
/tmp/k7-go/go/bin/go vet ./...
/tmp/k7-go/go/bin/go build ./...
GOOS=linux GOARCH=amd64 /tmp/k7-go/go/bin/go build ./...
GOOS=linux GOARCH=arm64 /tmp/k7-go/go/bin/go build ./...
```

Actual test output reported no tests for `internal/contracts`, passing tests for `internal/automation`, and passing tests for `internal/domain`. Vet and all three builds completed without reported errors. `gofmt` was run on both created Go files. `git diff --cached --check` passed before commit.

Earlier intermediate development runs had compile/assertion failures while test code and expected profile values were being corrected. The final clean, uncached test/vet/build command above passed. No test was skipped in that final command. Tests were executed on macOS ARM64; Linux AMD64/ARM64 were compile-only cross-builds, not runtime executions.

### Untested scenarios and hardware

There is no shared golden fixture suite yet, no full-controller integration test, no Docker image or container test in this workstream, and no physical lamp validation. Real lamp command acknowledgements, device firmware behavior, and aquarium lighting effects remain outside this pure calculation package and have not been verified.

## 7. Architectural Decisions

1. **Keep the evaluator pure and stateless.** This makes output reproducible from a config/runtime/time snapshot and leaves scheduling, persistence, transport, and serialization to their contract owners.
2. **Port behavior into Go rather than extract C++.** Approved architecture selected a separate Go controller; the firmware effect code is coupled to Arduino globals, FreeRTOS, and runtime state. No shared-core extraction was approved for this workstream.
3. **Use explicit timezone input.** All wall-clock schedule decisions use the configured IANA zone; no implicit process-local timezone is read.
4. **Use one active timed mode.** This follows `RuntimeState.TimedMode` and the firmware's Feed/Maintenance mutual-exclusion calls. Integration must serialize transitions because firmware task exit/restore behavior is asynchronous.
5. **Preserve firmware arithmetic and task cadence where observable.** Float32 intermediates mirror firmware `float`/`roundf`; Ramp returns a next evaluation two minutes after the supplied instant, and non-Ramp Lunar evaluation is minute based.
6. **Keep source-specific output paths.** Siesta applies to scheduled/Ramp output; master brightness applies to scheduled, Ramp, manual, Feed, and Maintenance output; Lunar is overlaid only on eligible scheduled/Ramp output. Feed and Maintenance master scaling is supported by `feedTask` and `maintenanceTask` in `Effects.cpp`.
7. **Do not invent per-channel cap/visibility calculations.** The configuration model includes those settings, but no corresponding output modifier was found in the inspected ESP32 effect path. Their application semantics need source/API confirmation before adding calculations.

No deviation from approved architecture or shared contracts was made.

## 8. Known Limitations and Technical Debt

- The implementation has no task 05 golden fixtures; analytic/unit expectations do not prove complete parity across all firmware inputs.
- Runtime timed-mode validation does not reject zero intensity. Upstream API validation enforces 1–100, but callers that construct `RuntimeState` directly can supply zero (Feed then produces zero on its intensity channel; Maintenance's profile scaler uses `max(1, intensity)`). Add a focused boundary test and align the evaluator with the approved API/contract validation after coordinator review.
- Channel limits and visibility are retained in shared config but are not applied by this engine. Confirm whether they are presentation/API constraints or require a separately evidenced output rule.
- The evaluator relies on shared `Schedule.Validate` ordering and uses the fixed 24-row-by-hour convention. It does not independently require row `i` to have `MinuteOfDay == i*60`; malformed but strictly ordered labels could be accepted by shared validation while calculations still use row indices.
- `Warnings` is not populated. Schedule warnings/validation reporting may belong to API/application behavior and needs explicit integration mapping.
- The approved runtime has no distinct stored-manual-value plus `AutoMode` flag; its interpretation must remain consistent across API, persistence, and reconciler.
- Firmware Feed/Maintenance task transition/exit races and output restoration are not modeled. A single serialized application state/reconciler should avoid stale restores, and this needs integration tests.
- Timezone loading depends on timezone database availability in the deployed runtime. Packaging should ensure IANA data is available or embed `time/tzdata` at the executable entry point.
- No hardware behavior, firmware version compatibility, lamp acknowledgements, or aquarium safety outcomes were verified.

## 9. Integration Handover

### Instructions and dependencies

- Integrate this branch after the approved scaffold and before workstream 05 parity fixtures and workstream 06 application/reconciler wiring, consistent with `integration-plan.md`.
- Keep `AutomationInput`/`AutomationResult` unchanged unless a coordinated contract review approves changes.
- Wire the engine as a pure dependency in the application/reconciler; call it for current state after config updates, mode transitions, startup/recovery, clock changes, and at `NextEvaluationAt`.
- Do not use the returned desired channels as acknowledged lamp output. Transport status/acknowledgement state remains the responsibility of transport/reconciler contracts.
- Provide timezone data in the runtime image and pass a valid IANA zone.
- Treat a disconnected lamp as an application/reconciliation concern; this package has no connectivity dependency.

### Cross-component requirements

- API/runtime must represent active manual mode with a nonnil `ManualOutput` and auto mode with nil, unless the contracts are revised in coordination.
- API/runtime must persist Ramp consent and prevent an active Ramp state without that recorded consent.
- Timed-mode commands must serialize Feed/Maintenance transitions into one `TimedMode`; use absolute expiry for restart recovery and do not replay missed ticks.
- Task 05 should provide golden inputs/expected outputs for combined effects and confirm the fixture timezone/time semantics. No fixture files were present in this baseline.
- Workstream 06 should test stale command suppression and timed-mode output restoration through the single reconciler, including expiry during downtime.

No source merge conflicts are expected: this commit owns only `docker-controller/internal/automation/**`; workstream 05 owns `tests/**` and `testdata/**`, and integration owns app/runtime wiring. Merge using the repository's coordinated worktree procedure; do not merge or push from this branch as part of this report.

**Integration blockers:** None for integrating the evaluator against the current contracts. Golden parity evidence and the manual-mode representation are follow-up integration requirements; if the API/persistence model needs a separate manual value while auto is active, pause and request a coordinated contract change.

## 10. Git Information

- **Assigned branch:** `docker/automation`
- **Approved baseline:** `3ea41f0d7b98657ce9ebcae2c6ec4499a31629a8`
- **Implementation commit:** `3b70d0e43546c925bae5b294a8d7d2a03ab5ce0c` — `feat(docker): implement deterministic automation engine`
- **Report commit:** created separately on this branch; see commit history after this report is committed.
- **Working tree before report creation:** clean.
- **Files in implementation commit:** `docker-controller/internal/automation/engine.go`, `docker-controller/internal/automation/engine_test.go`.
- **Push/merge:** none.

## 11. Acceptance Criteria

| Original acceptance criterion | Assessment | Evidence |
| --- | --- | --- |
| Deterministic output for the same input and instant | **Satisfied** | `TestEvaluateRejectsInvalidRuntimeAndIsDeterministic`; no wall-clock reads or mutable globals in engine. |
| Output changes only with input/time-dependent rules | **Satisfied** | All evaluation derives from `AutomationInput`; explicit schedule, timed-mode, timezone, and modifier tests. |
| Behavior matches documented ESP32 formulas and precedence | **Partially satisfied** | Source review plus combined and focused unit tests; task 05 shared fixtures and full integration behavior are still pending. Timed-mode zero intensity is not rejected by the evaluator. |
| Unexplained ambiguity is reported | **Satisfied** | Integration handover documents runtime mode representation, timer ownership, and firmware task-race limitations. |
| Combined modifier fixtures verify full pipeline | **Partially satisfied** | `TestEvaluateScheduleShiftAcclimationSiestaMasterAndLunarOrder` covers the combined pipeline; it is an asserted unit test, not a task 05 golden fixture. |
| No platform/I/O dependencies in domain/automation | **Satisfied** | Engine imports only Go standard library plus approved contracts/domain; package tests and builds pass. |
| `gofmt` and package tests pass | **Satisfied** | `gofmt` was run; final `go test -count=1 ./...` passed. |
| No hardware verification claim without evidence | **Satisfied** | No physical lamp access or commands; report explicitly records hardware validation as unperformed. |
| Domain and automation deliverables stay within assigned scope | **Satisfied** | Only the two automation files were created; bootstrap domain models and all other workstream paths remain unchanged. |

## 12. Final Assessment

**Overall status:** Complete for Task 02's pure automation calculation deliverable and ready for integration against the approved interfaces.

The evaluator and focused tests are committed on `docker/automation`; final Go tests, vet, native build, and Linux AMD64/ARM64 cross-builds passed. There are no blockers to integrating the current code. Remaining work is to add task 05 golden parity fixtures, confirm the manual-mode representation across API/persistence/reconciler, test timed transitions and recovery through the application layer, and complete any separately authorized hardware validation. No full feature-parity or hardware-verified claim is made.
