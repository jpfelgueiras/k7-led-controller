# Workstream 05 — Post-Integration Consumer and Application Test Plan

> Execution update: Stage A, Stage B, and the available Stage C Docker Desktop checks have been executed. Final evidence and environment limits are recorded in `../../integration/final-integration-report.md`. The original phase descriptions below remain as the reproducible test plan.

## Purpose and execution point

This plan closes the consumer-testing gates left open by the independent harness remediation. Execute it after workstreams 01–05 have been integrated in the approved order and before task 06 begins; then execute the application section after task 06 is integrated. It is a test plan only. It does not authorize edits to production packages, copying another workstream's implementation, merging branches, pushing, or communicating with a physical lamp.

The current approved integration order is 01 transport, 02 automation, 03 web API, 04 packaging, 05 consumer tests, 06 application assembly, then final packaging validation. Task 05 may write integration tests only under `docker-controller/tests/**` and fixtures only under `docker-controller/testdata/**`. Tests located in `internal/transport`, `internal/automation`, or `internal/api` remain owned by those packages' workstreams. Task 06 owns its package-local application, persistence, reconciler, and command tests. Coordinate fixture/schema changes with the owning workstream; do not change shared contracts from this branch.

Use the approved contracts in `interface-contracts.md` as the oracle for Go interfaces, and trace user-visible HTTP behavior to both `shared-ui/index.html` and `shared-ui/mobile.html` plus the corresponding ESP32 handlers. ESP32 golden expectations must cite `arduino/src/Effects.cpp`, `arduino/src/Moon.cpp`, and relevant validation in `arduino/src/ApiServer.cpp`. Golden fixtures remain source-derived; they are not firmware-generated and do not establish hardware behavior.

## Production components required

| Component | Required production implementation | Test boundary |
| --- | --- | --- |
| Lamp transport | `internal/transport` implementing the approved `contracts.Lamp`, including count-driven parser, cancellation ownership, status snapshots, deadlines, and error state | Call the actual transport over loopback TCP to `tests/simulator`; do not replace the client with a fake in transport consumer tests. |
| Automation | `internal/automation` implementing `contracts.AutomationEngine` and consuming explicit input time/timezone and `LunarActive`/`LunarStopped` | Call the actual engine for each fixture and mode case. A fake engine cannot establish parity. |
| HTTP API | `internal/api` handlers and options using the approved `contracts.HealthProvider` and API services | Send HTTP requests to the actual handler/router. Use fakes only for injected service/provider collaborators where the test specifically checks API isolation. |
| Application assembly | task 06 `cmd`, `internal/app`, and `internal/persistence` (reconciliation lives in `internal/app`) | Start the actual app/runtime with a temporary data directory and the actual transport/API/engine. No fake application or store in end-to-end app assertions. |
| Test peer | `tests/simulator` and `testsupport` | The simulator is the remote lamp peer only. It must bind loopback, use explicit gates/events for blocked operations, and emit no invented ACK. |

Before testing, verify the integrated coordinator branch includes all approved component commits and frozen contracts. Confirm each working tree is clean before integration work, inspect the combined diff for ownership violations, and confirm the canonical shared UI and upstream platform files are unchanged.

## Execution stages

| Stage | When it can run | Scope | Gate |
| --- | --- | --- | --- |
| A — component consumer tests | After 01, 02, and 03 are integrated; before task 06 | Real transport, real automation evaluator, real API routes; API plus a separately blocked real transport operation | All Stage A tests and mandatory pre-06 commands pass. These tests make no claim about application persistence, startup, reconciliation, or shutdown. |
| B — assembled application tests | After task 06 is integrated | Persistence preservation, offline startup, combined health responsiveness, restart, recovery reconciliation, missed-command handling, graceful shutdown, timed-mode expiry recovery | All Stage A tests still pass, all Stage B tests pass, and the complete module/race gates pass. |
| C — packaging/runtime validation | After Stage B, on supported Linux/Docker environment | Image/Compose and documented runtime health checks | Follow task 04 and integration plan. A container build is not a substitute for application tests. |

Do not defer a Stage A check just because Stage B is not available. Conversely, do not claim a Stage B scenario is covered by a fake or by an API-only test.

## Transport consumer integration

Place task 05 consumer tests under `docker-controller/tests/transport/`. Each test constructs the real production transport with loopback host/port, deterministic timeouts, and the current `contracts.Lamp` API, then sends real TCP requests to the simulator. The simulator may model the remote peer; it must not stand in for the transport under test.

| Scenario | Production components | Stage | Required assertions / acceptance criteria |
| --- | --- | --- | --- |
| Complete 24-row read | Production transport + simulator | A | `ReadState` succeeds; all 24 rows and all six channel positions match the encoded values; no row is padded, reordered, or dropped. Status reports transport-operation success only and ACK confidence remains false. |
| 0, 1, and 23-row reads | Production transport + simulator | A | The bounded frame is fully consumed and validated. `ReadState` returns an error satisfying `errors.Is(err, contracts.ErrIncompleteSchedule)` and does not return a usable complete `LampSnapshot`. No zero-filled or synthesized schedule is accepted. |
| Count/payload above 24 | Production transport + a test-only malformed raw frame from the loopback simulator | A | Construct a frame whose count advertises 25 rows and whose body includes 25 complete rows. The parser rejects it deterministically within its response bound, returns no complete snapshot, does not allocate/read according to an unchecked count, and does not mislabel it as a valid response. Assert the documented parse error class, not an invented lamp error code. Keep the simulator's normal `Options.Schedule` limit at 24; add an explicitly malformed raw-frame path only in test support. |
| Delay and fragmentation | Production transport + delayed/byte-fragmented simulator responses | A | A complete response succeeds when within the configured deadline. Fragmented reads are reassembled exactly. A response beyond the deadline returns within the configured bound and updates error/status fields consistently. |
| Malformed and partial response | Production transport + bad magic, bad command/length where supported by source, bad terminator, oversized count, and mid-body disconnect | A | Each invalid response returns an error and no complete snapshot. Parser behavior is bounded and deterministic. Keep existing malformed/partial TCP regression tests enabled. |
| Timeout, refusal, and recovery | Production transport + silent mode, refused loopback port, then successful simulator | A | Timeout/refusal are surfaced as errors without terminating the process. A later successful operation completes. Status reflects the actual last attempt/error and subsequent transport exchange; a socket write is never called an ACK. |
| Cancellation ownership | Production transport + gated simulator | A | Start one blocked operation, queue a second with a cancellable context, cancel it, and assert it returns promptly with context cancellation and never reaches the simulator. Release the first operation and prove a later command acquires ownership. No sleep-based ordering. |
| Cancellation race regression | Production transport package tests | A | The targeted command below passes five consecutive runs. Existing cancellation, fragmented response, and serialized-command tests remain intact and are not weakened. |
| Serialized commands | Production transport + request-observing simulator | A | Concurrent callers produce complete non-overlapping frames in the transport's documented order/ownership model. One command owner is active at a time; cancellation of a queued caller does not leak a command. No ACK assertion. |
| Status while network I/O is blocked | Production transport + a gated/silent simulator operation | A | While a transport read is held open, repeatedly read `Status()` and assert each call completes within 1 second, independently of the network deadline. Status does not wait on command ownership or hold a snapshot lock across I/O. Release/cancel the peer in test cleanup. |

The current simulator already supports 0–24 configured rows and a malformed advertised count, but does not provide a complete 25-row payload or a synchronization event for every accepted request. Add a test-only malformed raw-frame path and request/gate event if needed. Keep normal valid response configuration bounded at 24. Do not add fixed sleeps, change production contracts, or make a fake transport the object under test.

Transport package regressions owned by task 01 must pass alongside these consumer tests. The expected targeted regression command is:

```sh
(cd docker-controller && go test -race -count=5 ./internal/transport -run 'TestReadStateCancellationReleasesCommandOwner|TestReadStateHandlesFragmentedTCPResponse|TestConcurrentCommandsAreSerializedAndReportNoAckConfidence')
```

## Automation integration and ESP32 parity

Place cross-component fixture tests under `docker-controller/tests/parity/`. The fixture loader must construct actual domain inputs and call the production `automation.Engine.Evaluate` (or its current constructor) for every JSON fixture. If existing JSON rows lack a full engine input, coordinate an additive fixture-schema change within `testdata/parity/`; do not hardcode a parallel evaluator in the test. Compare every expected channel in the fixed six-channel order.

| Scenario | Production components | Stage | Required assertions / acceptance criteria |
| --- | --- | --- | --- |
| Every golden fixture | Production automation engine + `testdata/parity/esp32-golden.json` | A | Enumerate and execute every fixture by ID. Compare the full expected channel array and relevant effective schedule/source fields. A parse/provenance-only test does not count. A missing/unknown fixture is a test failure. |
| Independent source calculations | Production automation engine + ESP32 source evidence | A | Recalculate interpolation and schedule-shift/acclimation cases at fixture instants. Expected outputs agree with the cited formulas and `roundf` behavior. Keep the fixture evidence reference visible in failure messages. |
| Combined modifier precedence | Production automation engine | A | Verify schedule interpolation/shift and acclimation, then the source-derived output selection, Siesta, master brightness, and Lunar overlay order for applicable cases. Assert all channels, including Pro cyan overlay. Do not claim deterministic outcomes for documented FreeRTOS/API transient races. |
| `LunarActive` and `LunarStopped` | Production automation engine + current shared domain model | A | Cover explicit active state with persisted `Lunar.Enabled=false`, stop override, schedule window/gate, positive illumination, manual output, Ramp, Feed and Maintenance steady-state rules from `decisions/lunar-precedence.md`. Active and stopped flags are independently exercised. |
| Feed/Maintenance intensity bounds | Production automation engine; API validation remains covered by API owner | A | For each mode, active intensity 0 and 101 fail with deterministic validation errors; 1 and 100 pass. Future-start and expired modes do not incorrectly become active. Mutually exclusive mode behavior matches the approved state model. |
| Timezone and DST | Production automation engine | A | Use explicit instants and IANA zones. Cover a spring-forward gap, both occurrences of a fall-back local time, date/day-of-year transition, and a non-UTC zone. Outputs/next evaluation are deterministic and no test reads current wall-clock time. |
| Missed automation intervals | Production engine; app/reconciler for command behavior | A for pure current-time evaluation; B for command reconciliation | Evaluating after a clock jump yields the currently appropriate result, not a series of stale historical outputs. With task 06, assert only the latest current output is reconciled. |

Source-derived fixtures are behavioral evidence from inspected ESP32 source, not a run of ESP32 firmware. Do not mark hardware-verified or full feature parity based on these tests. Keep feature parity statuses accurate and do not translate source-derived coverage into a hardware claim.

## Web API integration

Place black-box route tests under `docker-controller/tests/consumers/` (or a focused `tests/api/` package) and run the actual production API handler/router. Use `httptest` only as an HTTP client/server transport. An in-memory `contracts.HealthProvider` is an allowed injected collaborator for handler tests; it is not a substitute for the API handler or for the application provider in Stage B.

| Scenario | Production components | Stage | Required assertions / acceptance criteria |
| --- | --- | --- | --- |
| `GET /health/live` | Production API + in-memory `HealthProvider` | A | Assert exact documented JSON keys/values and HTTP 200 for a live process. Wrong methods have the documented response. No app service or lamp method is called. |
| `GET /health/ready` | Production API + in-memory `HealthProvider` | A | Assert exact readiness JSON/check fields and documented 200/503 mapping. Lamp disconnected/refused does not alter readiness when configuration, persistence, and automation local checks are ready. Failed local checks produce not-ready status. |
| `GET /api/controller/status` | Production API + in-memory `HealthProvider` | A | Assert exact `contracts.ControllerStatus` JSON shape, including unknown/disconnected lamp and unknown output distinctions. Preserve `acknowledgements_verified=false` absent new protocol evidence. Status is readable during lamp failure. |
| Offline service behavior | Production API + configured offline/failing service fake | A | User-facing local config/state/capability/static routes follow their documented offline behavior; lamp-dependent routes return the documented error/status shape without panics or fabricated state. Health routes remain independent. |
| No health/status network I/O | Production API + counting service fake + real blocked transport in a parallel test goroutine | A | A health or status request causes zero service/lamp calls. While an actual transport request is blocked at the simulator, health/status HTTP completes within 1 second using a controlled in-memory provider. This validates handler isolation; Stage B separately validates the integrated application provider. |
| Shared UI route contract | Production API + `shared-ui/index.html`, `shared-ui/mobile.html`, and traced ESP32 route schemas | A | For every route called by either UI, assert method, path, required request fields, response fields/types, status/error mapping, and capability guard. Include platform-specific routes and document routes with no firmware equivalent. Check fixture/static paths where served. |
| Validation and capability errors | Production API | A | Malformed payloads, wrong methods, unsupported capabilities, and unavailable operations return their documented stable response and status. No silent success or generic false-ready response. |

The route inventory and expected schemas must be based on the integrated task-03 route analysis and the actual shared UI calls; do not infer a contract from a route name. If a route remains ambiguous against ESP32 behavior, record it as unresolved rather than encoding an assumed fixture.

## Application integration (requires task 06)

Cross-component assembled tests currently live with their owners under `docker-controller/internal/app/**` and `docker-controller/cmd/**`; Task 05 owns `docker-controller/tests/**`. Use the real executable/app assembly, persistence implementation, reconciler, automation engine, API, and transport. The simulator is only the lamp peer. Seed a temporary data directory using the production schema/API; do not substitute an in-memory store for persistence assertions.

| Scenario | Production components | Stage | Required assertions / acceptance criteria |
| --- | --- | --- | --- |
| Preserve persistence after incomplete read | App + persistence + real transport + simulator | B | Seed a known valid 24-row persisted schedule. Return a valid bounded 0/1/23-row response. The operation reports `errors.Is(err, contracts.ErrIncompleteSchedule)`; persisted state remains byte/value-equivalent to the prior snapshot; no partial schedule becomes current/desired output. Repeat at least for 23 rows and cover 0/1 at transport boundary. |
| Startup while lamp offline | Executable + app + API + persistence + reconciler + transport | B | Start against refused/unavailable loopback lamp with valid local config and temp data. Process remains alive; local HTTP and liveness work; readiness reflects only local startup checks; status shows disconnected/unknown as appropriate. No fatal startup loop or unbounded retry. |
| App/API responsiveness while transport is blocked | App + API + real transport + gated simulator | B | Hold a transport exchange open using an explicit simulator gate. Liveness, readiness, controller status, and supported local state/config endpoints complete within 1 second from in-memory/cached snapshots. Release the gate during cleanup. No health/status call acquires the transport command lock. |
| Graceful shutdown | Executable/app lifecycle + HTTP server + worker supervision | B | Cancel the run context and separately exercise SIGTERM/SIGINT in a subprocess. Readiness becomes unready, new app work stops, workers join, HTTP shuts down within the documented 15-second bound, and no assumed-safe lamp command is sent. Process exits successfully; no goroutine leaks. |
| Recovery after connectivity restoration | App + reconciler + transport + simulator | B | Begin disconnected, change the current schedule/time/mode while offline, then restore simulator connectivity. The app recalculates current output and sends only the current appropriate state; stale queued outputs are discarded. No missed historical command burst. |
| Timed mode across app restart | App + persistence + automation + reconciler + clock | B | Persist Feed and Maintenance sessions with absolute expiries, stop/restart before and after expiry using an injected clock. Before expiry, restore only the active current mode; after expiry, compute current scheduled output. Do not replay an expired mode or stale start/restore command. |
| Missed commands are not replayed | App + reconciler + transport + request-observing simulator | B | Hold/disconnect the lamp across multiple scheduled evaluation instants and modify inputs. After recovery, record outbound frames/events and assert the app reconciles one current desired output (subject to documented coalescing), not a chronological replay. Persistent `ALL_SET` is not blindly retried. The simulator records requests but returns no fabricated ACK. |
| Health snapshot ownership | App + HealthProvider + blocked real transport | B | App-generated liveness/readiness/status snapshots remain readable while transport is blocked. Lamp connectivity appears only in status; it does not gate local liveness/readiness. Snapshot locks are not held during socket I/O. |

Use deterministic clocks and explicit synchronization channels. Avoid `time.Sleep` as proof that an operation is blocked, that a mode expired, or that a request was sent. For subprocess HTTP tests reserve a loopback port deterministically, wait for an explicit readiness response, and use bounded contexts. Configure temp `DATA_DIR`; never use production user data.

## Exact execution commands

Run all commands from repository root unless a command explicitly changes to `docker-controller/`. The module is nested under `docker-controller/`; package commands run from that module directory. Use the supported Go toolchain declared by the integrated module and the supported Linux CI environment for the final gate.

### Stage A — required before task 06

```sh
(cd docker-controller && go test ./tests/... ./internal/transport ./internal/automation ./internal/api)
(cd docker-controller && go test -race ./tests/... ./internal/transport ./internal/automation ./internal/api)
(cd docker-controller && go test -race -count=5 ./internal/transport -run 'TestReadStateCancellationReleasesCommandOwner|TestReadStateDeadlineCancellationIsNotOverwritten|TestReadStateHandlesFragmentedTCPResponse|TestConcurrentCommandsAreSerializedAndReportNoAckConfidence|TestCanceledQueuedCommandDoesNotReachLamp')
(cd docker-controller && go test ./tests/consumers ./internal/transport)
(cd docker-controller && go test ./tests/consumers ./internal/automation)
(cd docker-controller && go test ./tests/consumers ./internal/api)
make check
make test-race
git diff --check
```

The target-specific command names above are mandated by the transport remediation regression tests. If an integrated branch uses different test names, keep or add the named coverage before changing the command; do not remove a scenario or reduce the five-run race repetition. `make check` must include formatting, vet, all module tests, and build. Review the output to confirm the `tests/...`, transport, automation, and API packages actually ran.

### Stage B — required after task 06

```sh
(cd docker-controller && go test ./cmd/... ./internal/app/... ./internal/persistence/...)
(cd docker-controller && go test -race ./cmd/... ./internal/app/... ./internal/persistence/...)
(cd docker-controller && go test ./tests/... ./internal/transport ./internal/automation ./internal/api ./internal/app ./internal/persistence ./cmd/...)
make check
make test-race
git diff --check
```

Build and exercise the exact executable as an additional process-level check:

```sh
(cd docker-controller && go build -o /tmp/k7-controller ./cmd/k7-controller)
```

The command package test starts the built binary as a subprocess with an isolated temporary `DATA_DIR`, loopback-specific `HTTP_HOST`, non-conflicting `HTTP_PORT`, and a loopback lamp address in `K7_HOST`/`K7_PORT`. It waits for HTTP readiness with a bounded client, drives SIGTERM, and asserts exit within 15 seconds. Do not place credentials or persistent user data in command output. Exact environment variable names and ports match the merged config contract and test fixture reservation.

### Final integration gate

After Stage A and B pass, execute the project-defined Linux/Docker validation from the integrated branch, including its exact Compose/image build and healthcheck commands. Confirm local UI and preset assets work without Internet, the image runs non-root, and lamp disconnection does not mark the process dead. Record Docker daemon/host limitations if the environment cannot run those checks. This plan does not authorize publishing an image or contacting real hardware.

## Mandatory gates and result recording

1. **Regression gate:** every existing task 01–04 and task 06 test remains enabled and passes. New tests are additive; do not delete, skip, loosen deadlines/assertions, or make expected values less specific to obtain a green run.
2. **Targeted transport race gate:** the specified `-race -count=5` command passes all five executions.
3. **Full race gate:** `make test-race` passes after each integrated stage and after final assembly.
4. **Build/static gate:** `make check` passes including gofmt, vet, all tests, and build; package-specific commands show the required consumers were actually executed.
5. **Diff/ownership gate:** `git diff --check` passes; review changes and confirm task 05 edits only `tests/**`, `testdata/**`, and its assigned README/report/task document. API/package tests remain with their owners; no shared contract or production implementation is copied.
6. **Protocol evidence gate:** no ACK semantics, hardware model echo guarantee, or physical lamp behavior is asserted without evidence. Transport write success is not ACK. The simulator binds only to loopback.
7. **Parity gate:** each fixture's source reference and inputs are present, actual engine results match every expected channel, and source-derived coverage is not labeled firmware- or hardware-verified.
8. **Availability gate:** health/status route latency stays within 1 second while a transport operation is deliberately blocked, with synchronization proving overlap; the app-level version must use the actual integrated `HealthProvider`.
9. **Persistence/recovery gate:** only Stage B can pass incomplete-read preservation, restart expiry, recovery recomputation, stale-output discard, and missed-command non-replay.

For every command, capture its exact invocation, Go version/OS/architecture, exit status, package list, and concise output in the implementation report and integration test log. Distinguish a test not run because its production dependency is absent from a failed test or a passed test. Hardware verification remains out of scope.

## Completion criteria

Stage A is complete only when real transport, real evaluator, and real API route consumers pass their scenario matrices and all mandatory Stage A gates. Overall post-integration testing is complete only after Stage B persistence, offline startup, blocked-I/O responsiveness, graceful shutdown, connectivity recovery, timed-mode restart, and missed-command non-replay tests pass with the assembled production application and all mandatory gates pass. Any untested or ambiguous behavior is recorded as a blocker; it is not replaced by a mock result or a parity claim.
