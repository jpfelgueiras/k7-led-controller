# Remediation 05 — Exercise Real Consumers with the Simulator and Parity Fixtures

## Original workstream

Workstream 05 — Lamp Simulator and Test Harness, branch `docker/tests`.

## Blocker and root cause

Current simulator tests validate simulator modes and source-derived fixture shape/provenance only. No test drives `internal/transport` against the simulator, runs `automation.Engine.Evaluate` against golden fixtures, or verifies API health/status routes. Consequently, the central cross-component claims are not tested even though the helper packages exist.

## Required baseline commit

Start from test report tip `2df7babb378b45217260aea4b1d9774532de96de` on `docker/tests`. Verify `git rev-parse feature/docker-controller` equals the baseline hash reported by the coordinator; cherry-pick `0f39ab107ac37b45c1dcce724c2302b6f32b46d2`, then `feature/docker-controller`, before coding. Preserve every prior commit. Consumer tests must wait until required component code is available in this branch or an approved integration base.

## File ownership

Own only `docker-controller/tests/**`, `docker-controller/testdata/**`, and this workstream's README/report under its existing assigned paths. Do not change production Go packages, API unit-test files, shared contracts, Docker files, canonical UI, or upstream source. Coordinate package imports and fixture schema with tasks 01–03.

## Dependencies and interfaces

Use `tests/simulator`, `tests/testsupport`, the exact current `contracts.Lamp`, `AutomationEngine`, `HealthProvider`, and API options. Read `tasks/05-testing.md`, the testing implementation report, `interface-contracts.md`, task remediation prompts 01–03, and source references listed in `testdata/parity/esp32-golden.json`. No hardware and no ACK semantics are available.

## Required changes

1. Add consumer integration tests that instantiate the real transport against the loopback simulator and verify state success, delayed/fragmented response, malformed response, timeout, refusal, mid-body close, and later recovery. Assert bounded completion, connection/error state, serialized commands, and cancellation; never assert that a write was acknowledged.
2. Run the real automation evaluator on each source-derived golden fixture and compare every expected channel. Keep fixture provenance/evidence in JSON. Add combined modifier cases only where the output can be derived from inspected ESP32 source.
3. Add controller/API integration tests for health and status routes with fake in-memory `HealthProvider` and a failing/offline lamp dependency. Prove lamp outage never changes liveness/readiness and status remains readable with `unknown`/`disconnected` state.
4. Add reusable cases for Feed/Maintenance exclusivity/expiry, current-state recomputation after reconnect (no stale command replay), and safe brightness bounds when the app/reconciler becomes available. If task 06 is not yet integrated, keep those tests at the narrowest available component boundary and state the limitation.
5. Retain tests for malformed/partial TCP frames and simulator shutdown. Do not mark model echo or ACK behavior hardware-verified.
6. Configure/synthesize state responses advertising 0, 1, 23, and 24 rows. Confirm fewer than 24 yields `errors.Is(err, contracts.ErrIncompleteSchedule)` and is never represented as a complete lamp snapshot. Persistence preservation is an app-boundary test owned by task 06; defer that assertion until its consumer exists and report the dependency if unavailable.
7. Block a simulator-backed transport operation and prove health/status HTTP requests still complete from in-memory snapshots; lamp outage must not alter liveness.

## Testing requirements

- Run tests in `tests/...` and relevant component packages from repository root.
- Run `make check`, `make test-race`, and `git diff --check`.
- Ensure test order and results are deterministic and the simulator never binds outside loopback.
- If required component code is not yet available, do not copy it into production paths; report the missing dependency and leave only independent test harness improvements complete.

## Acceptance criteria

- At least one real transport consumer test covers every simulator failure/recovery mode.
- Every current ESP32 golden fixture is executed against the Go engine, not merely shape-checked.
- API health/status is tested with lamp offline and does not consult the transport from handlers.
- No fabricated ACK response or hardware claim appears in fixtures.
- Incomplete schedule responses are identified by the shared sentinel and are never exposed as complete lamp snapshots; task 06 separately tests unchanged persisted state.
- Health/status remain responsive during blocked transport work and while the lamp is offline.
- All checks pass and every untested integration layer is named accurately.

## Deliverables and blocker reporting

Commit only test/helper/fixture changes on `docker/tests`. Report exact commands, fixture/source evidence, and which dependency prevented any test. Do not mark feature parity `Tested` for a feature based only on fixture parsing.
