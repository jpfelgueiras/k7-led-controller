# Task 05 — Simulator, Parity Fixtures and Test Harness

## Objective and scope

Create reusable test fixtures and a simulated K7 TCP lamp for offline unit/integration testing. Establish evidence-linked golden parity fixtures and shared test conventions. Do not implement production components or use real hardware.

## Required context

Read `AGENTS.md`, `docs/docker-controller/{architecture,feature-parity,risk-assessment,interface-contracts,parallel-development,integration-plan}.md`, `arduino/src/K7Lamp.cpp`, `arduino/src/Effects.cpp`, `arduino/src/Moon.cpp`, `pc-bridge/internal/k7tcp/client.go`, and `tools/mock_k7pro_lamp.py`. Check current branch/status. Understand the historical mock is minimal and its ACK behavior is not authoritative.

## Assigned files and directories

Own only `docker-controller/tests/**` and `docker-controller/testdata/**`. Coordinate shared fixture shapes with tasks 01–03; do not write their source paths.

## Must not modify

Do not edit production Go code, existing `tools/mock_k7pro_lamp.py`, ESP32/PC/Android/shared UI source, module/build files, docs, packaging or other task paths. Do not assert unknown ACK bytes as fact.

## Dependencies and contracts

Requires approved interface contracts/scaffold. Use the documented model/wire order and API/use-case contracts. Fixture artifacts must distinguish source-observed values, derived expected calculations and unknown hardware semantics. Any fixture without reproducible source basis is labeled provisional and cannot gate a parity claim.

## Implementation requirements

- Provide local TCP simulator modes: successful state/read; delayed response; fragmented/partial response; malformed magic/end/length; silent timeout; connection refusal; mid-response disconnect; reconnection after recovery.
- Keep deterministic control over mode per test and avoid external network dependencies.
- Add ESP32 golden input/output fixtures for independent effect combinations and precedence, sourced from direct source formulas or a deterministic reference harness where available. Do not claim firmware-generated oracle if none exists.
- Provide reusable test helpers for fake clock inputs, fake persistence load/save failures and recording transport only if those helpers stay under owned paths and match interfaces.
- Preserve evidence metadata in fixtures or adjacent README: source file/function, rationale, unresolved assumptions.
- Include API compatibility contract test data when needed; API handlers' own tests remain task 03-owned.
- Add offline integration assertions that `/health/live` stays healthy through lamp refusal/disconnection, readiness depends only on local startup prerequisites, and `/api/controller/status` reports lamp state independently.
- Avoid flaky sleeps: coordinate channels and use deadlines/timeouts.

## Testing requirements

Run simulator self-tests and tests that consume fixture formats where implementations exist. Verify each failure scenario triggers deterministically. Integration checks may be marked pending until tasks 01–03 land. No physical lamp.

## Acceptance criteria

- Simulator covers every listed transport failure and reconnect scenario.
- Fixtures have explicit provenance and do not encode unknown ACK semantics.
- Tests can start/stop simulator reliably and do not leak ports/goroutines.
- Health/status contract tests prove lamp outages do not fail application liveness or local readiness.
- Test tooling remains independent of production code except through public package contracts.
- Report executed/pending tests distinctly and include exact commands/results.

## Expected deliverables

Simulator/test harness, parity fixtures and provenance documentation under owned paths; unresolved fixture gaps and task dependencies. Do not commit or push.

## Blocker reporting

Stop if a fixture would require an undocumented protocol claim, expected output cannot be derived from source, or another task requests edits to your owned paths. Report exact missing evidence and affected tests; mark unknown rather than invent expected behavior.
