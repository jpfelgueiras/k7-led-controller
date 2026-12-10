# Remediation 02 — Align Runtime Validation and Feature Inputs

## Original workstream

Workstream 02 — Deterministic Automation Engine, branch `docker/automation`.

## Blocker and root cause

The pure evaluator is implemented, but an active Feed/Maintenance `TimedMode` accepts intensity zero even though ESP32 API input validation requires 1–100. The task 05 source-derived golden fixtures were created after the branch and are not evaluated by tests. Runtime-state mapping also needs an explicit decision for manually started Lunar, because firmware distinguishes `gLunarActive` from `gLunarStopped` while current `RuntimeState` carries only the latter.

## Required baseline commit

Start from automation report tip `0150e73dc860bdc9e862ae6113e29d9b05595974` on `docker/automation`. Verify `git rev-parse feature/docker-controller` equals the baseline hash reported by the coordinator; cherry-pick `0f39ab107ac37b45c1dcce724c2302b6f32b46d2`, then `feature/docker-controller`, before editing. Do not modify or cherry-pick task 05 fixture files into this branch; fixture-consumer tests belong to task 05.

## File ownership

Own only `docker-controller/internal/automation/**` and, with coordinator review, `docker-controller/internal/domain/**`. Do not modify bootstrap `domain/model.go` or `model_test.go` without explicit coordinator approval. Do not edit API, app, persistence, transport, simulator, packaging, upstream implementations, or shared UI.

## Dependencies and interfaces

Use the approved pure `contracts.AutomationEngine` boundary and explicit `AutomationInput.At`/timezone. Read `tasks/02-automation.md`, the automation implementation report, `interface-contracts.md`, `feature-parity.md`, task 05 fixture documentation, `arduino/src/Effects.cpp`, `arduino/src/Moon.cpp`, and relevant `arduino/src/ApiServer.cpp` validation.

The coordinator baseline now adds `RuntimeState.LunarActive` separately from `LunarStopped`. Treat `internal/domain/model.go` as read-only. Implement the approved behavior in `decisions/lunar-precedence.md`: explicit start sets active and clears stopped; stop clears active and sets stopped; do not mutate persisted `Lunar.Enabled` for manual start. Preserve source-established steady-state precedence. Do not claim deterministic parity for the documented ESP32 task/API transition races; report them as unresolved and keep output reconciliation serialized.

## Required changes

1. Reject active timed-mode intensity outside 1–100, including zero, with a clear validation error. Do not change zero-as-unset behavior for persisted settings without coordinator review.
2. Preserve existing source-derived calculations and modifier order. Do not reapply channel caps or hidden-channel preferences: shared UI applies those when it constructs the submitted schedule.
3. Add focused boundary tests for active Feed and Maintenance intensities 0, 1, 100, and 101, plus expired/future modes and the unchanged combined modifier order.
4. Implement the approved Lunar state semantics from `decisions/lunar-precedence.md`; add tests for config-disabled manual start, stop state, automatic stop override, schedule window, schedule-allowed gate, positive-illumination gate, manual output override, Ramp overlay, and Feed/Maintenance steady-state suppression. Include explicit tests documenting API-start and stop/restore paths as single evaluations, without claiming their asynchronous ESP32 race outcome.
5. Coordinate with task 05 for fixture execution; do not edit `testdata/parity/esp32-golden.json` or task 05 tests from this branch.

## Testing requirements

- Run `gofmt` on owned files.
- Run automation/domain unit tests, `go vet ./...`, `make check`, and `make test-race` from repository root.
- When the Lunar contract is approved, test the exact force-on/stop state transitions with an injected instant/timezone.
- Do not use current wall-clock time in tests, perform I/O in the evaluator, or contact hardware.

## Acceptance criteria

- Active Feed/Maintenance intensity values 0 and 101 fail; 1 and 100 pass for both modes, with deterministic errors.
- Existing source-based automation tests pass unchanged except for tests directly exercising the corrected boundary.
- Channel visibility/limits remain UI submission behavior and are not applied twice.
- The evaluator consumes `LunarActive` and `LunarStopped` independently and passes all approved Lunar state/gate/mode tests.
- Combined schedule/Siesta/master/Lunar order and Feed/Maintenance precedence are covered by deterministic output assertions; unresolved task scheduling races are explicitly excluded from deterministic parity claims.
- A JSON compatibility test proves older RuntimeState snapshots without `lunar_active` load with `LunarActive=false`.
- Work stays within assigned paths and all required checks pass.

## Deliverables and blocker reporting

Commit the focused validation fix on `docker/automation`, preserve earlier commits, and add an updated report with exact commands/results. If approved Lunar-state semantics are not yet available, complete the independent timed-mode correction and report Lunar as blocked rather than inventing behavior.
