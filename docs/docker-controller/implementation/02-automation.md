# Workstream 02 — Automation Implementation Report

## 1. Executive Summary

**Assigned workstream:** Task 02, Deterministic Automation Engine.

**Objective:** Provide a deterministic, platform independent Go evaluator that calculates the desired K7 Mini or K7 Pro lighting output from a controller configuration, runtime mode state, explicit instant, and timezone. The evaluator must reproduce the relevant ESP32 schedule/effect calculations without performing I/O or owning timers/goroutines.

**Implementation status: Complete for the assigned workstream and approved remediation.** The remediation preserves the evaluator and adds active timed-mode boundary validation, the approved independent Lunar state/precedence, deterministic one-shot Lunar start/stop calculations, regression coverage, and legacy runtime JSON compatibility. It does not claim complete controller feature parity or hardware verification.

Delivered functionality includes effective schedule construction, hourly interpolation including wraparound and seconds, acclimation, seasonal shift, Siesta application and allowed-window validation, master brightness, Lunar phase/overlay/tracked windows, Smooth Ramp scheduling semantics, Feed and Maintenance profiles, absolute timed-mode boundaries, validation, and next-evaluation selection. Remediation adds independent `LunarActive` and `LunarStopped` behavior, 1–100 runtime timed-mode intensity validation, and pure helpers that model the source-visible one-shot Lunar API start/restore outputs.

**Original scope versus delivered scope:** The original task described the platform-independent domain model and calculations; the remediation adds the coordinator-approved runtime Lunar state semantics without changing shared contracts. This branch delivers the automation package and its report only. The task 05 fixture file was later available in its separate worktree and all three cases were evaluated in a temporary comparison test; no permanent fixture consumer was added here because task 05 owns those tests.

## 2. Implementation Details

### Architecture and design

The package is a pure evaluator. `Engine` has no state; `Evaluate` receives all state and time as input and returns a desired result. It has no sockets, persistence, wall-clock reads, goroutines, environment reads, logging, or external dependencies. It uses only the Go standard library and approved `domain` and `contracts` packages.

The implementation ports observed behavior from `arduino/src/Effects.cpp` and `arduino/src/Moon.cpp`; it does not reuse or alter firmware C++ code. Float32 intermediate arithmetic is used at the points where firmware uses `float`/`roundf`, while Lunar phase uses the double-precision phase calculation and float phase result in `Moon.cpp`.

### Components and behavior

- `New()` returns a stateless `Engine`.
- `Engine.Evaluate(contracts.AutomationInput)` validates the snapshot, resolves the IANA timezone, builds the effective hourly schedule, selects the current output source, applies relevant modifiers in firmware order, and returns `AutomationResult`.
- `Engine.StartLunar` and `Engine.StopLunar` are pure supplemental helpers for explicit API transitions that the shared `AutomationInput` cannot distinguish from steady-state evaluation. Each returns the updated `RuntimeState`, a one-shot `AutomationResult`, and `Apply`, indicating whether the corresponding firmware helper would send at the supplied instant. `Apply` is not a lamp acknowledgement. Start sets `LunarActive=true` and clears `LunarStopped` without changing persisted `Lunar.Enabled`; stop clears active and sets stopped.
- `interpolate` and `interpolateAt` perform cyclic hourly interpolation. `interpolateAt` includes seconds, matching the firmware ramp interpolation path.
- `acclimationPercent` uses elapsed whole 86,400-second days, returns 100% for an invalid clock, and preserves the firmware's missing-start-epoch behavior.
- `seasonalShift` uses local one-based day-of-year and the firmware cosine period.
- `siestaActive` applies the configured Siesta window shifted by seasonal plus configured schedule shift. `SiestaTimeAllowed` scans the provided effective schedule in 15-minute increments and applies the firmware high-intensity threshold/window rule.
- `feedChannels` and `maintenanceChannels` implement the device-specific profiles and intensity scaling. Feed/maintenance are mutually exclusive in the contract's single optional `TimedMode`.
- `moonPhase`, `lunarWindowActive`, `clampWindow`, and `applyLunar` implement the reference epoch/period, phase-shifted window, clamp overlap, night eligibility, and blue/Pro cyan overlay.
- `nextEvaluation` selects the earliest relevant hourly, ramp, Lunar-minute, Siesta-transition, timed-mode start/expiry, local-midnight, or acclimation-day event.

For normal scheduled output, the evaluator applies schedule interpolation, Siesta dimming, master brightness, then Lunar overlay. Manual output receives master brightness; when Lunar is explicitly active and eligible, the source-established Lunar task can replace it with scheduled-base output. Smooth Ramp follows the schedule calculation and takes precedence over a stored manual value. An active Feed or Maintenance mode supersedes schedule/manual/ramp output and suppresses steady-state Lunar; the mode profile is intensity-scaled as applicable and then receives master brightness. Timed modes are active on `[StartedAt, ExpiresAt)`; an expired mode is not replayed. Lunar eligibility checks clock sanity, the Lunar window, the schedule threshold, and positive rounded illumination. Automatic Lunar requires `Lunar.Enabled && !LunarStopped`; manual activation uses `LunarActive` even when automatic enablement is false.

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
| `docker-controller/internal/automation/engine.go` | Created in the implementation commit; modified during remediation | Stateless evaluator, validation, schedule/effect calculations, timed-mode selection, and next-evaluation calculation; remediation rejects intensity outside 1–100, implements independent Lunar active/stop gates and precedence, and adds pure one-shot transition helpers. |
| `docker-controller/internal/automation/engine_test.go` | Created in the implementation commit; modified during remediation | Deterministic tests for the evaluator plus timed intensity boundaries, Lunar gates/precedence/transitions, and legacy runtime JSON. |
| `docs/docker-controller/implementation/02-automation.md` | Updated during remediation | Records the remediation, validation evidence, updated contracts, and integration handover. |

No files were deleted. The approved synchronization commits also brought shared contract/configuration and coordinator documentation into this branch; those baseline changes were not edited by this remediation. No shared model/contracts, task 05 fixture/test, ESP32/PC Bridge/Android, UI, or other workstream files were modified by the automation remediation.

## 4. Requirements Traceability

| Task 02 requirement | Status | Source and supporting tests | Limitations |
| --- | --- | --- | --- |
| Pure deterministic evaluation with explicit input time | Satisfied | `engine.go::Evaluate`; `TestEvaluateRejectsInvalidRuntimeAndIsDeterministic` | No concurrency behavior is in scope for the pure engine. |
| Validate model, channel ranges, Mini unused slots, and config | Satisfied | `Evaluate`; shared `ControllerConfig.Validate`; `TestEvaluateRejectsInvalidRuntimeAndIsDeterministic` | The engine relies on shared config validation for general schedule ordering/ranges; it does not impose a new exact `MinuteOfDay == row*60` check. The calculation indexes the fixed 24 rows by hour, as firmware does. |
| Hourly interpolation, seconds interpolation, and midnight wrap | Satisfied | `interpolate`, `interpolateAt`; `TestInterpolationHourlyWrapAndRounding`, `TestInterpolationIncludesSeconds` | Three current task 05 fixtures were compared in a temporary test; the permanent fixture consumer remains task 05's responsibility. |
| Schedule shift and effective schedule | Satisfied | `Evaluate`; `TestEvaluateScheduleShiftAcclimationSiestaMasterAndLunarOrder` | No external hardware schedule read/write is performed. |
| Acclimation and invalid-clock behavior | Satisfied | `acclimationPercent`; `TestSeasonalAcclimationTimezoneAndDST`, `TestEvaluateRejectsInvalidRuntimeAndIsDeterministic` | Actual host clock correction/restart behavior belongs to integration/runtime. |
| Seasonal shift and local date/time behavior | Satisfied | `seasonalShift`; `TestSeasonalAcclimationTimezoneAndDST` | Timezone data availability in a minimal deployment image must be ensured by packaging/runtime. |
| Siesta dimming and allowed high-output window | Satisfied | `siestaActive`, `SiestaTimeAllowed`; `TestEvaluateScheduleShiftAcclimationSiestaMasterAndLunarOrder`, `TestSiestaAllowedWindowUsesFirmware15MinuteScan`, `TestFutureTimedModeAndSiestaBoundaryScheduleEvaluation` | `SiestaTimeAllowed` expects the caller to supply the schedule whose bounds should be checked (normally the effective schedule). |
| Master brightness and operation order | Satisfied | `Evaluate`; `TestEvaluateScheduleShiftAcclimationSiestaMasterAndLunarOrder`, `TestFeedAndMaintenanceProfilesAndMaster`, `TestManualOutputUsesMasterBrightness` | Channel caps/visibility are UI submission behavior; the engine does not apply them a second time. No physical lamp output was verified. |
| Lunar phase, overlay, tracking, clamp, and night wrap | Satisfied for source-derived calculations | `moonPhase`, `applyLunar`, `lunarWindowActive`, `clampWindow`; `TestLunarPhaseAndOverlay`, `TestTrackedLunarWindowClampsToNightAndWraps`, combined modifier test | Hardware moonlight behavior is unverified. |
| Automatic Lunar enable/stop override and explicit Lunar activation | Satisfied | `Evaluate`, `lunarEligible`; `TestLunarActivationGatesAndModePrecedence` covers automatic enable/stop, disabled-config manual activation, window, schedule threshold, zero illumination, manual override, and Ramp overlay | Concurrent task/API races remain unresolved; the evaluator models snapshots and individual actions, not ESP32 interleavings. |
| Explicit Lunar start and stop/restore API output paths | Satisfied as single pure calculations | `StartLunar`, `StopLunar`; `TestLunarAPIActionsAreSingleEvaluations` | `Apply` indicates source-helper send eligibility, not lamp acknowledgement. Application command serialization and subsequent steady-state reconciliation remain integration responsibilities. |
| Smooth Ramp and consent | Satisfied | `Evaluate`, `nextEvaluation`; `TestSmoothRampAndLunarNextEvaluation`, `TestEvaluateRejectsInvalidRuntimeAndIsDeterministic` | Output uses the schedule formula; the runtime owns the recurring 120-second wakeup and actual command reconciliation. |
| Feed/Maintenance device profiles and precedence | Satisfied for the single-mode contract | `feedChannels`, `maintenanceChannels`, `Evaluate`; `TestFeedAndMaintenanceProfilesAndMaster`, `TestLunarActivationGatesAndModePrecedence` | The contract stores one active `TimedMode`; application code must serialize transitions. Firmware task-exit races are not modeled by the pure calculation. |
| Absolute timed-mode start and expiry; no replay | Satisfied | `Evaluate`, `nextEvaluation`; `TestTimedModeExpiryRestoresScheduleAndSetsNextEvaluation`, `TestFutureTimedModeAndSiestaBoundaryScheduleEvaluation` | Monotonic timer mechanics and persistence of absolute expiry belong to runtime/persistence integration. |
| Active timed-mode intensity is 1–100 | Satisfied | `Evaluate`; `TestActiveTimedModeIntensityBoundaries` tests Feed and Maintenance at 0, 1, 100, and 101, including deterministic error text | Zero-as-unset behavior in persisted settings was not changed; validation applies to the runtime timed mode. |
| Expired/future timed-mode handling remains absolute-time driven | Satisfied | `Evaluate`, `nextEvaluation`; `TestExpiredAndFutureTimedModesRemainBoundaryDriven` | Application persistence/restart behavior remains outside this evaluator. |
| Explicit timezone and DST | Satisfied against the approved string timezone contract | `Evaluate`, `nextLocalHour`, `nextLocalMinute`; `TestSeasonalAcclimationTimezoneAndDST`, `TestNextEvaluationUsesLocalHourForFractionalTimezone` | Task prose mentions `*time.Location`; approved `AutomationInput` carries an IANA timezone string, which the engine loads. |
| Useful errors for invalid input | Satisfied | `Evaluate`; invalid Mini, manual, consent, timezone/config, and timed mode checks in unit tests | Warning generation is not implemented; `Warnings` remains empty/nil because no warning contract was specified for the evaluator. |
| Legacy `RuntimeState` JSON without `lunar_active` | Satisfied | `TestLegacyRuntimeJSONDefaultsLunarActiveToFalse` unmarshals a pre-field JSON snapshot | Compatibility is established by Go's zero-value decoding; no persisted data migration is needed for this additive bool. |
| Task 05 golden fixture parity | Verified in a one-off comparison; permanent consumer remains task 05 scope | The three task 05 source-derived cases were loaded from its worktree and compared against this engine with a temporary test, which was removed after passing | No fixture or fixture-consumer test was copied or modified here. Task 05 should retain permanent fixture execution in its own owned paths. |
| Hardware validation | Not performed, as required | No physical lamp access or commands | Hardware validation requires separate explicit approval. |

## 5. Interface Contracts

### Implemented interface

`Engine` implements the approved `contracts.AutomationEngine` method:

```go
Evaluate(contracts.AutomationInput) (contracts.AutomationResult, error)
```

Input fields consumed:

- `Config`: model, base schedule, schedule shift, master brightness, timezone, and Siesta/Lunar/Acclimation/Seasonal settings.
- `Runtime`: optional manual output, Ramp active/consent state, independent `LunarActive` and `LunarStopped` flags, and optional timed mode with absolute instants and intensity.
- `At`: explicit evaluation instant.
- `Zone`: IANA timezone name. An empty `Zone` falls back to `Config.Timezone`; `Config.Validate` still requires a valid configured timezone.

Output fields populated:

- `EffectiveSchedule`: 24 calculated hourly rows.
- `Desired`: six wire-channel values, with unused Mini channels required to remain zero in the base/manual values.
- `Source`: `auto`, `manual`, `ramp`, `feed`, `maintenance`, or `lunar`.
- `NextEvaluationAt`: earliest calculated event for the selected state.
- `Warnings`: left nil/empty.

Errors are contextual and returned for invalid shared config, zero evaluation instant, invalid/unsupported timezone, invalid channel values, nonzero Mini unused channels, active Ramp without recorded consent, invalid timed-mode instants, timed-mode intensity outside 1–100, and unsupported timed-mode kind. Persisted settings retain their existing zero-as-unset behavior; this validation applies to the runtime `TimedMode`. The engine does not silently clamp user-provided schedule/channel configuration; it applies the clamp/rounding behavior that is part of the firmware formulas to calculated outputs.

### Contract deviations and dependencies

No approved interface or shared model was changed. `Engine` retains the approved `AutomationEngine.Evaluate` interface. Its concrete `StartLunar` and `StopLunar` helpers are an additive package API for one-shot route behavior; they do not alter the shared contract. There is no injected clock interface because time is already explicit in `AutomationInput`.

Integration must map manual mode to `Runtime.ManualOutput != nil` and scheduled/auto mode to a nil pointer. Ramp takes priority over that pointer; active Feed/Maintenance takes priority over both. The approved runtime model does not separately carry a manual value and an auto/manual mode flag, so any need to retain the last manual value while in auto requires a coordinated contract decision.

The single optional `TimedMode` represents the mutually exclusive active Feed/Maintenance state. Integration must replace the active mode atomically and derive `StartedAt`/`ExpiresAt`; no timer goroutine or elapsed-tick replay is included here. For explicit Lunar routes, integration should persist the helper's returned `Runtime` and, when `Apply` is true, treat `Output` as a one-shot desired command candidate. The normal evaluator must then resume steady-state reconciliation. The output is not evidence that a command was sent or acknowledged.

## 6. Testing and Validation

### Tests implemented

The 19 named tests in `engine_test.go` cover interpolation/rounding, seconds, midnight wrap, combined modifier order, Mini/Pro timed profiles, manual master scaling, active timed-mode intensity boundaries, timed-mode expiry and future start, Siesta allowed window and transition, Lunar phase/overlay/tracking/clamping/wrap, automatic and manual Lunar gates, mode precedence, one-shot Lunar start/stop transitions, legacy runtime JSON, seasonal/acclimation calculations, DST and fractional-offset timezone scheduling, invalid inputs, deterministic repeated evaluation, Ramp consent, and Ramp/Lunar next-evaluation behavior.

### Exact final verification commands and results

Toolchain: `go version go1.27.5 darwin/arm64`.

The following commands completed successfully:

```sh
gofmt -w docker-controller/internal/automation/engine.go docker-controller/internal/automation/engine_test.go
cd docker-controller && go test -count=1 ./internal/automation ./internal/domain
cd docker-controller && go vet ./...
make check
make test-race
cd docker-controller && GOOS=linux GOARCH=amd64 go build ./...
cd docker-controller && GOOS=linux GOARCH=arm64 go build ./...
```

The targeted uncached package test reported 45 passing tests across automation and domain. `make check` exited 0 and ran `go vet ./...`, `go test ./...`, and `go build ./...`; automation, config, and domain tests passed, with no tests defined for contracts. `make test-race` exited 0 and all packages passed under `go test -race ./...`. Both Linux cross-builds exited 0. `gofmt` and `git diff --check` passed.

The task 05 worktree's three golden cases were also read and evaluated against this engine with a temporary comparison test: Mini half-hour interpolation, Pro shifted/acclimated schedule, and Pro Siesta→master→Lunar order all matched. The temporary test file was removed after the successful run; no task 05 fixture or test file was copied or modified. These tests ran on macOS ARM64; Linux AMD64/ARM64 were compile-only cross-builds, not runtime executions.

### Untested scenarios and hardware

No permanent task 05 fixture-consumer test is in this branch; task 05 owns that test and fixture path. There is no full-controller integration test, Docker image/container test, or physical lamp validation in this workstream. Real lamp command acknowledgements, device firmware behavior, and aquarium lighting effects remain outside this pure calculation package and have not been verified.

## 7. Architectural Decisions

1. **Keep the evaluator pure and stateless.** This makes output reproducible from a config/runtime/time snapshot and leaves scheduling, persistence, transport, and serialization to their contract owners.
2. **Port behavior into Go rather than extract C++.** Approved architecture selected a separate Go controller; the firmware effect code is coupled to Arduino globals, FreeRTOS, and runtime state. No shared-core extraction was approved for this workstream.
3. **Use explicit timezone input.** All wall-clock schedule decisions use the configured IANA zone; no implicit process-local timezone is read.
4. **Use one active timed mode.** This follows `RuntimeState.TimedMode` and the firmware's Feed/Maintenance mutual-exclusion calls. Integration must serialize transitions because firmware task exit/restore behavior is asynchronous.
5. **Preserve firmware arithmetic and task cadence where observable.** Float32 intermediates mirror firmware `float`/`roundf`; Ramp returns a next evaluation two minutes after the supplied instant, and non-Ramp Lunar evaluation is minute based.
6. **Keep source-specific output paths.** Siesta applies to scheduled/Ramp output; master brightness applies to scheduled, Ramp, manual, Feed, and Maintenance output; steady-state Lunar overlays eligible scheduled/Ramp output and can replace manual output while explicitly active. Feed and Maintenance suppress ongoing Lunar/Ramp sends. Feed and Maintenance master scaling is supported by `feedTask` and `maintenanceTask` in `Effects.cpp`.
7. **Represent explicit Lunar calls separately from steady-state evaluation.** The shared input has no action/event discriminator, but firmware start and stop handlers each make a one-shot output call. Concrete pure `StartLunar`/`StopLunar` helpers model these outputs without changing shared contracts; asynchronous ESP32 task/API race winners remain unspecified.
8. **Do not reapply per-channel caps/visibility.** The approved contract identifies these as shared UI submission behavior. The automation engine consumes the resulting schedule values without applying the transformation a second time.

No deviation from the approved shared contracts was made. The supplemental concrete helpers are additive to the package and preserve the `AutomationEngine` interface.

## 8. Known Limitations and Technical Debt

- The permanent task 05 fixture-consumer test is outside this branch's ownership. A temporary comparison against its three existing cases passed, but that small sample does not prove complete parity across all firmware inputs.
- `StartLunar` and `StopLunar` model one source-visible API call each. They do not model task/API command interleavings; Linux integration must serialize transitions and reconcile the latest steady state. Firmware race winners remain unresolved.
- `LunarActionResult.Apply` reports whether the source helper would issue a one-shot output at the supplied instant. It does not report a TCP write, lamp acknowledgement, or physical output.
- Channel limits and visibility are UI submission behavior. They are intentionally not applied by this engine, avoiding double transformation.
- The evaluator relies on shared `Schedule.Validate` ordering and uses the fixed 24-row-by-hour convention. It does not independently require row `i` to have `MinuteOfDay == i*60`; malformed but strictly ordered labels could be accepted by shared validation while calculations still use row indices.
- `Warnings` is not populated. Schedule warnings/validation reporting may belong to API/application behavior and needs explicit integration mapping.
- The approved runtime has no distinct stored-manual-value plus `AutoMode` flag; integrations must continue to represent active manual output as nonnil `ManualOutput` and scheduled/auto as nil.
- Firmware Feed/Maintenance task transition/exit races and output restoration are not modeled. A single serialized application state/reconciler should avoid stale restores, and this needs integration tests.
- Timezone loading depends on timezone database availability in the deployed runtime. Packaging should ensure IANA data is available or embed `time/tzdata` at the executable entry point.
- No hardware behavior, firmware version compatibility, lamp acknowledgements, or aquarium safety outcomes were verified.

## 9. Integration Handover

### Instructions and dependencies

- Follow the updated merge order: transport, automation, web API, packaging, testing, then sequential task 06 application assembly and final Docker validation. Task 05 consumer tests depend on transport, automation, and API; they remain owned by task 05.
- Keep `AutomationInput`/`AutomationResult` unchanged unless a coordinated contract review approves changes.
- Wire the engine as a pure dependency in the application/reconciler; call it for current state after config updates, mode transitions, startup/recovery, clock changes, and at `NextEvaluationAt`.
- On explicit Lunar start/stop routes, call the concrete `Engine.StartLunar`/`StopLunar` helper for the source-visible one-shot output; persist the returned `Runtime`, send `Output` only when `Apply` is true, and do not treat it as acknowledged. Then reconcile the returned state using `Evaluate` so a timed/manual/Ramp mode regains its steady-state precedence.
- Do not use the returned desired channels as acknowledged lamp output. Transport status/acknowledgement state remains the responsibility of transport/reconciler contracts.
- Provide timezone data in the runtime image and pass a valid IANA zone.
- Treat a disconnected lamp as an application/reconciliation concern; this package has no connectivity dependency.

### Cross-component requirements

- API/runtime must represent active manual mode with a nonnil `ManualOutput` and auto mode with nil, unless the contracts are revised in coordination.
- API/runtime must persist Ramp consent and prevent an active Ramp state without that recorded consent.
- Timed-mode commands must serialize Feed/Maintenance transitions into one `TimedMode`; use absolute expiry for restart recovery and do not replay missed ticks.
- Task 05 owns the permanent golden fixture consumer. Its three current cases were compared successfully in a temporary local test; the integration gate should keep or extend that comparison in task 05's owned paths.
- Workstream 06 should test stale command suppression and timed-mode output restoration through the single reconciler, including expiry during downtime.

The remediation changes only `docker-controller/internal/automation/**` and this workstream's implementation report; task 05 owns `tests/**` and `testdata/**`, and task 06 owns app/runtime wiring. No production-path conflict is expected. Merge using the coordinator's worktree procedure; do not merge or push from this branch.

**Integration blockers:** None for integrating the evaluator against the current contracts. The remaining handover requirements are route/persistence wiring for Lunar state and helper calls, a permanent task 05 fixture consumer, and reconciler tests for command serialization and recovery. No shared contract change is required.

## 10. Git Information

- **Assigned branch:** `docker/automation`
- **Original implementation baseline:** `3ea41f0d7b98657ce9ebcae2c6ec4499a31629a8`
- **Approved remediation baseline ref:** `feature/docker-controller` at `8ddce9968ec732cfeaff92065b4a719b525a7bc3`
- **Synchronized baseline commits:** `b418ca9` (`feat(docker): resolve controller runtime contract`), then `e87624c` (`feat(docker): establish approved remediation baseline`)
- **Implementation commit:** `3b70d0e43546c925bae5b294a8d7d2a03ab5ce0c` — `feat(docker): implement deterministic automation engine`
- **Prior report commit:** `0150e73dc860bdc9e862ae6113e29d9b05595974` — `docs(docker): report automation implementation`
- **Backup ref:** `backup/docker-automation-pre-contract-sync` at `0150e73dc860bdc9e862ae6113e29d9b05595974`
- **Remediation commit:** `c2c601a4edf797bf2b20afa30d882ac012f5e1b9` — `fix(docker): remediate automation lunar and intensity behavior`
- **Report commit:** this remediation report update is committed separately after the source/test commit.
- **Working tree before report commit:** only this implementation report was modified; source/test changes are committed.
- **Remediation files:** modified `docker-controller/internal/automation/engine.go` and `engine_test.go`, and this report.
- **Push/merge:** none.

## 11. Acceptance Criteria

| Acceptance criterion | Assessment | Evidence |
| --- | --- | --- |
| Deterministic, pure evaluation from explicit time and timezone | **Satisfied** | `TestEvaluateRejectsInvalidRuntimeAndIsDeterministic`; no wall-clock reads, mutable globals, I/O, or platform dependency. |
| Existing schedule/effect calculations and combined order preserved | **Satisfied for tested source-derived behavior** | Existing combined-order test, Lunar/Siesta/Ramp/profile tests, and three task 05 fixture cases compared successfully. Full firmware parity is not claimed. |
| Reject timed-mode intensity 0 and 101; accept 1 and 100 for Feed and Maintenance | **Satisfied** | `TestActiveTimedModeIntensityBoundaries` verifies both mode kinds and exact deterministic error text. Persisted zero-as-unset settings are unchanged. |
| Preserve future/expired absolute timed-mode behavior | **Satisfied** | Existing future/expiry tests and `TestExpiredAndFutureTimedModesRemainBoundaryDriven`. |
| Implement separate `LunarActive` and `LunarStopped` semantics | **Satisfied** | `Evaluate`, `StartLunar`, and `StopLunar`; automatic enable/stop and config-disabled manual activation regression cases. |
| Enforce Lunar window, schedule threshold, and positive illumination gates | **Satisfied** | `TestLunarActivationGatesAndModePrecedence` covers each gate. |
| Preserve manual override, Ramp overlay, and Feed/Maintenance steady-state precedence | **Satisfied for single evaluations** | `TestLunarActivationGatesAndModePrecedence`; source-visible immediate route helpers have dedicated single-call tests. Task/API race outcomes remain unresolved. |
| Preserve explicit Lunar API start/stop output calculations without changing shared contracts | **Satisfied** | `TestLunarAPIActionsAreSingleEvaluations`; `AutomationEngine.Evaluate` and shared structs are unchanged. `Apply` is not an acknowledgement. |
| Legacy runtime JSON lacking `lunar_active` decodes false | **Satisfied** | `TestLegacyRuntimeJSONDefaultsLunarActiveToFalse`. |
| Channel caps/visibility are not applied twice | **Satisfied** | No engine transformation is added; approved contract places them in shared UI submission behavior. |
| Task 05 fixture cases are exercised without taking ownership of their files | **Satisfied for current cases; permanent test remains task 05 responsibility** | Temporary comparison test evaluated all three fixture outputs successfully and was removed; task 05 fixture/test paths were untouched. |
| `gofmt`, package tests, vet, `make check`, race tests, and builds pass | **Satisfied** | Commands and results are listed in Section 6; Linux AMD64/ARM64 checks were cross-builds. |
| Report distinguishes tested from physically verified behavior | **Satisfied** | No physical lamp access or command was made; hardware validation remains explicitly unperformed. |
| Stay within assigned automation ownership and do not alter shared contracts/other workstreams | **Satisfied** | Only `internal/automation/**` and this workstream's implementation report were modified after baseline synchronization. |

## 12. Final Assessment

**Overall status:** Complete for the assigned automation remediation and ready for integration against the approved interfaces.

The evaluator, remediation helpers, regression tests, and updated handover report are committed on `docker/automation`. `make check`, `make test-race`, vet, targeted tests, and Linux AMD64/ARM64 cross-builds passed. No implementation blocker remains against the approved contracts. Integration must wire and persist Lunar runtime transitions, use the one-shot helper results without treating them as acknowledgement, reconcile steady state through the serialized app layer, and keep permanent fixture execution in task 05. ESP32 task/API interleaving and physical lamp behavior remain unverified; no full feature-parity or hardware-verified claim is made.
