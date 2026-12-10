# Task 02 — Deterministic Automation Engine

## Objective and scope

Implement the platform-independent Go domain model and deterministic calculations for the ESP32 schedule/effects behavior. This task calculates desired outputs only; it performs no I/O, persistence or scheduling goroutine work.

## Required context

Read `AGENTS.md`; `docs/docker-controller/{architecture,feature-parity,implementation-plan,risk-assessment,interface-contracts,parallel-development}.md`; `arduino/src/Effects.cpp`, `Effects.h`, `Moon.cpp/.h`, `Config.h`, `Presets.h`, and relevant `ApiServer.cpp` validation. Read shared fixtures under `docker-controller/testdata/` if present. Check Git status and branch.

## Assigned files and directories

Own only `docker-controller/internal/domain/**` and `docker-controller/internal/automation/**`. The bootstrap files `internal/domain/model.go` and `model_test.go` define shared types and are read-only for this task; add calculation code in new files and request coordinator review before any shared model or validation signature change.

## Must not modify

Do not edit other `docker-controller` paths, existing ESP32/Android/PC Bridge sources, `shared-ui/`, fixtures/tests owned by task 05, docs, module/build files or packaging. Do not alter approved contracts unilaterally.

## Dependencies and contracts

Requires approved interface contracts and scaffold. Use the `DeviceModel`, six-channel, fixed 24-row schedule, config/runtime, `AutomationInput` and `AutomationResult` semantics in `interface-contracts.md`. `RuntimeState.LunarActive` and `LunarStopped` are independent; implement their approved source-derived behavior from `decisions/lunar-precedence.md`. Treat bootstrap `internal/domain/model.go` and `model_test.go` as read-only unless the coordinator explicitly reviews a change. Coordinate fixture shape with task 05 without editing its files. The engine is invoked with explicit instant and timezone and returns effective schedule, desired output, active source/mode, warnings and next evaluation instant.

## Implementation requirements

- Keep calculation deterministic: no global mutable state, wall-clock reads, goroutines, network, filesystem, environment access or logging side effects.
- Match firmware channel ordering, Mini unused zero channels, value ranges, schedule validation and operation order. Cite the firmware source for each implemented rule in comments/docs only where needed.
- Implement schedule shift, interpolation, acclimation, siesta, master brightness, lunar overlay/phase/tracking, seasonal shift, Smooth Ramp and Feed/Maintenance profile/precedence to the extent source behavior is fully understood.
- Model timed modes using absolute start/expiry instants for evaluation; monotonic timer mechanics belong to the runtime. Never replay elapsed intervals.
- Handle timezone/DST through explicit IANA `*time.Location`; document any firmware-dependent ambiguity. Avoid implicit system local timezone.
- Preserve source quirks when evidenced; do not silently “correct” behavior. Where race/precedence is ambiguous, return a blocker rather than invent a rule.
- Validate inputs and return useful errors; do not silently clamp invalid schedules or brightness values.

## Testing requirements

Unit tests with explicit instants and timezone. Cover channel/model ranges, schedule interpolation and wraparound, modifier order/combinations, DST/timezone, lunar calculations and windows, seasonal/acclimation dates, siesta allowed window, timed mode expiration and next evaluation. Use task 05 golden fixtures as they become available. No hardware testing.

## Acceptance criteria

- Engine output is deterministic for same input and instant, and changes only for inputs/time-dependent rules.
- Behavior matches documented ESP32 formulas and precedence; each unexplained ambiguity is reported.
- Combined modifier fixtures verify the full output pipeline, not just isolated functions.
- No platform or I/O dependencies enter domain/automation.
- `gofmt` and package tests pass; report exact commands/results.

## Expected deliverables

Go domain and automation packages with focused tests under owned paths; report implemented feature matrix rows, source references, parity evidence, known deviations/unknowns and test results. Do not claim hardware verification. Do not commit or push.

## Blocker reporting

Stop for contract changes, ambiguous firmware races, unclear schedule interpolation near midnight, unknown mode precedence, or missing fixtures. Report evidence/file/line, consequence, viable choices and dependencies blocked. Do not make a speculative production rule.
