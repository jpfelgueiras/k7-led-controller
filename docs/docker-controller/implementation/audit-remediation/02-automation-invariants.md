# Audit Remediation 02: Domain and Automation Invariants

## Status

The assigned domain and automation changes are implemented and covered by
package tests. Integration findings that require the application, API or
persistence packages remain open for their owners. No physical lamp was used.

## Findings and changes

### C-06: invalid host time

`automation.Engine.Evaluate` now permits time-dependent evaluation only when
`AutomationInput.Clock.Validity` is `ClockValid` and the supplied instant is
after the accepted clock threshold. Unknown or invalid clock status, a zero
instant, or an instant at/before Unix `1700000000` returns an empty result and
typed `*automation.ClockValidityError` (`errors.Is(err,
automation.ErrClockUntrusted)` also works). The error retains the clock
validity and fault string. It does not replace persisted configuration or
invent an off or full-intensity output. A later valid evaluation computes the
current state from its explicit instant.

This intentionally differs from the ESP32's `acclimationPercentNow` fallback
of 100% for an invalid clock (`arduino/src/Effects.cpp:180-203`), as required by
D-2. The typed error is available to the application status layer; the
application must continue serving local status and configuration while
withholding a new output.

### C-07: model-specific channel validation

Domain validation now rejects nonzero K7 Mini channels 4-6 in schedule rows,
runtime manual output, and snapshot manual channels. It never truncates or
remaps values. `ModelPro` accepts all six supported channels. The model-aware
entry points are `Channels.ValidateForModel`, `Schedule.ValidateForModel`,
`RuntimeState.ValidateForModel`, `ControllerConfig.Validate`, and
`Snapshot.Validate`. Legacy `ChannelLimits` values remain range-validated and
can retain all six UI-local entries for backward-compatible snapshots.
A regression test keeps that legacy Mini snapshot valid while separate tests
reject unused schedule and manual channels and accept all Pro channels.

The persistence/API closure remains an integration requirement: callers must
invoke `Snapshot.Validate` before saving or reporting success, and schedule
ingress must invoke `Schedule.ValidateForModel` using the selected model.
Opaque user profiles and backup payloads also need model-aware validation at
their application boundaries before they become active or are persisted.

### C-14: Manual-mode automatic Lunar cadence

`nextEvaluation` now schedules the next local minute boundary in Manual mode
while Lunar is configured as automatic and has not been stopped. This lets the
application reevaluate eligibility at the Lunar entry and exit minute. A
stopped override disables this cadence and preserves Manual output. The Lunar
gate remains based on the configured window, positive calculated intensity,
and the configured schedule day threshold; existing mode and stop precedence
is retained.

Task 03 must keep `Runtime.LunarActive` synchronized with the automatic
eligibility result, including clearing it at the first ineligible minute. The
current application probe only sets that flag and does not clear it, which can
make an automatically activated Manual-mode Lunar output stick. In the ESP32,
`lunarSchedulerTask` polls every 60 seconds and starts/clears the effective
flag (`arduino/src/Effects.cpp:1035-1044`); `lunarTask` checks time and gates,
uses the scheduled channels even in Manual mode, applies Siesta, master and
Lunar, then reevaluates at minute boundaries (`Effects.cpp:870-899`). An
explicit API start clears the stop flag and activates Lunar
(`Effects.cpp:909-920`; `arduino/src/ApiServer.cpp:1051-1061`). The Go
evaluator preserves the supplied effective `LunarActive` state. Explicit
`StartLunar` evaluates its one-shot output immediately through the same
time/window/schedule/intensity gates. Automatic eligibility and exit remain
bounded by the next minute evaluation (the ESP32 scheduler polls every 60
seconds); the Go action does not itself run a background task.

### C-16: deterministic schedule warnings

`AutomationResult.Warnings` now contains the source-derived warning messages.
The analyzer samples the effective schedule in 15-minute increments after
master brightness, uses the ESP32 dark/daylight thresholds, counts circular
true-dark runs and photoperiod, and applies the 90%-for-four-hours peak rule.
The reduced-output warning uses rounded acclimation times master percentage.
The source implementation and exact messages are in
`arduino/src/ApiServer.cpp:216-311`. The analyzer returns the same message text
and no-warning message for the corresponding conditions.

The approved shared contract is `[]string`, so code and severity fields from
the ESP32 response (`caution`, `check`, `info`, `ok`) are not carried by the
compile-time result. The application adapter can surface each message in its
existing `{items:[{level:'warning', message:...}]}` shape; preserving source
severity/code requires a future contract change.

### C-19: Seasonal Shift status calculation

Exported `automation.SeasonalShift(settings, at, timezone)` returns the same
calculation used to build the evaluator's effective output schedule. The
application status endpoint should call this helper with its validated
instant and configured timezone rather than returning a hardcoded zero.
The source formula is the local day of year, a 365.2422-day cosine cycle
centered on day 172, the configured maximum clamped to 180 minutes, and
rounding (`arduino/src/Effects.cpp:184-212`). Status and output therefore share
the evaluator's calculation and do not drift at day boundaries.

The shared contract does not add a clock-validity parameter to this helper;
status callers must first require `ClockValid`, as they do before output
evaluation. The helper itself rejects zero or below-threshold instants with
the same typed clock error.

## Purity and evidence limits

Evaluation uses the supplied instant and IANA timezone and makes no `time.Now`,
network, persistence, or controller-configuration environment calls. Go's
standard `time.LoadLocation` resolves timezone rules; the executable includes
the standard library's embedded tzdb fallback through `internal/config`'s
`time/tzdata` import. Resolution may still prefer the host tzdb or documented
`ZONEINFO` override, so results can vary with tzdb versions. Tests pin
locations and explicit instants. The source and tests establish the formula
and listed branches only; they do not establish full ESP32 feature parity or
physical lamp behavior.

## Verification

- `gofmt -w` on the four owned Go files: completed.
- `go test -count=1 ./internal/domain ./internal/automation`: passed (77 tests
  across two packages).
- `go test -count=5 ./internal/automation`: passed (310 test executions).
- `go test -race -count=1 ./internal/domain ./internal/automation`: passed (77
  tests across two packages).
- `go test -count=1 ./...`: 363 passed, 13 failed. The remaining failures are
  in app and consumer integration paths that construct automation inputs
  without `ClockValid`; several fail to reconcile output or reject restoration
  for the same typed clock fault. This fail-closed behavior is intentional
  until Task 03 supplies the validated clock status.
- `go test -race -count=1 ./...`: same 363 passed / 13 failed integration
  failures; the owned domain and automation packages pass under the race
  detector.
- `go vet ./...`: passed.
- `go build ./...`: passed.
- `git diff --check`: passed; rerun before commit.

## Required integration follow-up

- Task 03 must set the validated clock status on every automation input.
- Task 03/04 must clear derived `LunarActive` as soon as automatic Lunar
  eligibility ends, while preserving explicit activation and `LunarStopped`.
- Task 04 must call `Snapshot.Validate` before persistence/API success, apply
  model-aware validation at schedule/profile/backup ingress, call
  `automation.SeasonalShift` for seasonal status, and surface the exact warning
  strings from the evaluation result.
