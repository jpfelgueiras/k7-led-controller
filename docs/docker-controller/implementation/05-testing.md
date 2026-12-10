# Workstream 05 — Simulator, Parity Fixtures and Test Harness

## 1. Executive Summary

**Assigned workstream:** 05 — Simulator, Parity Fixtures and Test Harness.

**Objectives:** provide offline TCP lamp behavior for transport tests, reusable test fakes matching the approved contracts, ESP32-derived golden data with provenance, and test conventions without production or physical-device changes.

**Current implementation status: Partially Complete.** The approved remediation baseline is incorporated and the independent harness improvements are committed. The simulator, contract fakes, source-derived parity fixtures, fixture provenance checks, schedule-count response coverage, and a static health-provider fake are implemented. The required consumer tests for real transport, automation engine, HTTP API, and assembled app remain blocked because the corresponding production packages are not present in this branch; the remediation task explicitly forbids copying those implementations here.

**Delivered functionality:** a loopback-only scripted TCP simulator, a refusal-address helper, tests for normal and failure/recovery cases and 0/1/23/24 advertised rows, fake clock/store/transport/health-provider helpers, three source-derived output fixtures, fixture provenance/shape tests, and test-support documentation.

**Original scope versus delivery:** the assigned task's simulator cases and test helpers are delivered. The fixtures are source-derived rather than firmware-generated, as required. The initial task listed API compatibility contract data “when needed”; no route payload/response fixture was added because the route contract must be traced and tested by task 03. The current parity test validates fixture data and provenance, but does not execute calculations against the not-yet-landed automation engine.

**Remediation scope versus delivery:** the remediation added independent test support and regression coverage for simulator framing at 0, 1, 23, and 24 schedule rows, rejection above 24, and the shared in-memory `contracts.HealthProvider` fake. It could not add transport, automation, API-route, or app-consumer tests: `docker-controller/internal/transport`, `internal/automation`, `internal/api`, and `internal/app` are absent from this branch. Those tests are gated on workstreams 01–03 and task 06; no component implementation was copied into task 05 paths.

## 2. Implementation Details

### Architecture and design decisions

- The simulator is an ordinary Go test-support package in `docker-controller/tests/simulator`. It listens on an ephemeral `127.0.0.1` TCP address, reads one framed request, and only generates a read-all (`10 08`) response. It has no production-package dependency.
- `Options` selects a default mode and/or per-connection script. Configurable delays and response fragmentation let client tests control fault scenarios. `Close` closes the listener and waits for active handlers; delayed, silent, and fragmented handlers can stop when the server closes.
- `StartRefusal` obtains and releases an ephemeral loopback port to exercise a refused connection without external networking.
- The state response offsets and row-count limit follow the inspected ESP32 and PC Bridge decoders. The `AB AA K7Pro BB` echo is explicitly identified as historical/provisional based on `tools/mock_k7pro_lamp.py`; it has not been hardware verified. Control-command ACK bytes are not generated because the inspected implementations discard ACK content and do not establish its meaning.
- `tests/testsupport` contains helpers implementing the approved `contracts.Clock`, `contracts.Store`, and `contracts.Lamp` boundaries. Store operations can return injected load/save errors. The lamp fake records operations and payloads and supports per-operation injected errors.
- `tests/testsupport.StaticHealthProvider` implements the updated `contracts.HealthProvider` using caller-supplied in-memory liveness, readiness, and controller-status snapshots. Its mutex protects snapshots; it has no lamp or transport dependency. A unit test confirms it can return healthy local snapshots together with a disconnected lamp status. This tests the fake, not HTTP handler behavior.
- Simulator regression tests now synthesize valid read-state frames with exactly 0, 1, 23, and 24 advertised rows, verify count/row/frame boundaries, and reject simulator options above 24. They do not establish transport acceptance of partial schedules or `contracts.ErrIncompleteSchedule` handling.
- `testdata/parity/esp32-golden.json` records three calculations: half-hour schedule interpolation; shift plus acclimation; and Pro siesta/master/lunar ordering. Each fixture includes its model, inputs, expected output, provenance status, and a source-based rationale.
- Fixture tests parse the JSON and check unique IDs, model labels, channel output shape, and ESP32 source provenance. They do not compare a Go automation result to the fixture.

### Components and interfaces

- `simulator.Start(Options) (*Server, error)`, `Server.Addr()`, and `Server.Close()` provide lifecycle and addressing.
- `simulator.StartRefusal() (string, error)` returns a recently released loopback address for a connection-refusal test.
- Simulator modes: `Success`, `Delayed`, `Fragmented`, `BadMagic`, `BadTerminator`, `BadLength`, `Silent`, and `DisconnectMidBody`.
- `testsupport.Clock` implements `contracts.Clock` (`Now() time.Time`).
- `testsupport.Store` implements `contracts.Store` (`Load` and `Save`), retaining an in-memory snapshot and injectable errors.
- `testsupport.RecordingLamp` implements every method on `contracts.Lamp`: `ReadState`, `SetManual`, `Preview`, `SetMode`, `SyncClock`, `PushSchedule`, and `Status`. `Recorded()` returns a copied call list.

### Upstream behavior reused or adapted

No upstream production implementation was copied or modified. The simulator's state layout and maximum row count were checked against `arduino/src/K7Lamp.cpp::readAll` and `pc-bridge/internal/k7tcp/client.go::decodeState`. Fixture formulas and order were checked against `arduino/src/Effects.cpp` (`interpolateChannels`, `rebuildEffectiveSchedule`, and the siesta/master/lunar output path) and `arduino/src/Moon.cpp::illumination`. The historical mock is used only as provisional evidence for the model echo, not as an authoritative ACK or complete protocol specification.

### Dependencies

No external Go modules were introduced. The simulator and tests use the Go standard library; test fakes import only the approved in-module `domain` and `contracts` packages.

## 3. Files Created and Modified

The original implementation commit created six files. The remediation commit modified three owned files and created one owned fake test. No production code, shared contract, or other agent-owned file was modified.

| File | Purpose |
| --- | --- |
| `docker-controller/tests/simulator/server.go` | Loopback TCP simulator, response modes, lifecycle, response encoding, refusal helper. |
| `docker-controller/tests/simulator/server_test.go` | Simulator self-tests for framed responses, delay/fragmentation, malformed fields, silence/deadline, refusal, recovery, partial disconnect, and no fabricated ACK. |
| `docker-controller/tests/testsupport/fakes.go` | Explicit-time clock, in-memory store with error injection, and recording contract lamp. |
| `docker-controller/testdata/parity/esp32-golden.json` | Three evidence-linked, source-derived input/output fixture cases. |
| `docker-controller/tests/parity/fixtures_test.go` | Parses and validates fixture provenance and required shape. |
| `docker-controller/tests/README.md` | Simulator modes, protocol evidence limits, fake usage, fixture provenance, and deferred API fixture note. |

Remediation changes:

| File | Remediation change |
| --- | --- |
| `docker-controller/tests/simulator/server_test.go` | Covers advertised schedule counts 0, 1, 23, and 24, checks row boundaries and terminator, and confirms the simulator rejects 25 rows. |
| `docker-controller/tests/testsupport/fakes.go` | Adds a synchronized `contracts.HealthProvider` fake with caller-supplied snapshots. |
| `docker-controller/tests/testsupport/fakes_test.go` | Verifies the fake returns healthy liveness/readiness snapshots while controller status reports a disconnected lamp. |
| `docker-controller/tests/README.md` | Documents row-count behavior and the health-provider fake boundary. |
| `docs/docker-controller/implementation/05-testing.md` | This remediation update, test evidence, blockers, and handover. |

Production source, shared contracts, module/build files, existing platform source, and other workstream paths were not changed.

## 4. Requirements Traceability

| Assigned requirement | Status | Implementation and supporting tests | Outstanding limitations |
| --- | --- | --- | --- |
| Local TCP simulator for successful state/read | Satisfied | `tests/simulator/server.go`; `TestReadAllModes` successful state case. | No transport implementation is connected to it yet. |
| Delayed response | Satisfied | `Options.Delay`, `Delayed`; `TestReadAllModes/delayed state`. | Delay behavior is simulator self-tested; client timeout/retry behavior awaits task 01 integration. |
| Fragmented/partial response | Satisfied | Bytewise `Fragmented` writes; `DisconnectMidBody`; `TestReadAllModes`. | No actual transport decoder is under test here. |
| Malformed magic, end marker, and length | Satisfied | `BadMagic`, `BadTerminator`, `BadLength`; cases in `TestReadAllModes`. | Error classification by transport awaits task 01. |
| Silent timeout | Satisfied | `Silent`; `TestSilentTimeoutAndClose` applies a client read deadline and checks prompt server shutdown. | Client timeout policy and recovery await task 01. |
| Connection refusal | Satisfied | `StartRefusal`; exercised in `TestRefusalAndRecovery`. | The helper releases an ephemeral port; as with any released-port technique, another local process could theoretically claim it before dial. |
| Reconnection after recovery | Satisfied for simulator script | `Script` can return a malformed response followed by success; tested by `TestRefusalAndRecovery`. | No production reconnect/backoff logic is tested until task 01 integration. |
| Deterministic per-test controls and no external network | Satisfied | Ephemeral loopback listener, `Options.Script`, configured delay/pause; simulator tests use local TCP only. | Refusal uses an OS-released ephemeral port. |
| ESP32 input/output golden fixtures for effects and precedence | Partially satisfied | Three cases in `testdata/parity/esp32-golden.json`; source references and calculation rationale included. | Source-derived, not firmware-generated; actual engine parity comparison awaits task 02. This is a representative set, not coverage of every feature. |
| Fake clock, persistence failures, recording transport matching contracts | Satisfied | `tests/testsupport/fakes.go`; package compiles in `go test ./...`. | Helpers have no dedicated behavior unit tests; API/app consumers must add assertions as their packages land. |
| Preserve fixture evidence and distinguish unknown protocol semantics | Satisfied | Fixture `status`/`evidence`; `tests/README.md` labels echo provisional and documents unknown ACK meaning. | Echo and complete read response semantics have not been verified on physical hardware. |
| API compatibility test data when needed | Pending task 03 | README records the deferral. Shared UI routes are inventoried in Phase 0 docs; task 03 owns actual endpoint schemas and route tests. | Add fixture data only after method, request, response, and capability schemas are traced. |
| Run simulator self-tests and fixture-consuming tests | Satisfied for available implementation | `go test ./...` and `go test -race ./...` pass; `tests/parity/fixtures_test.go` consumes the fixture JSON. | There is no automation engine or transport integration under test on this branch. |
| Simulator can synthesize and self-validate 0, 1, 23, and 24 schedule rows | **Satisfied at simulator boundary** | `TestReadResponseSupportsAdvertisedScheduleCounts` verifies count, encoded row data, response length, and terminator; `TestStartRejectsMoreThanTwentyFourScheduleRows` checks the bound. | No transport consumer exists here to check that 0/1/23 rows return `contracts.ErrIncompleteSchedule`; that requires task 01. |
| Real transport consumer tests for all simulator modes, cancellation, command serialization, and recovery | **Blocked** | Simulator modes remain covered by `tests/simulator/server_test.go`. | `internal/transport` is absent; wait for workstream 01 integration. |
| Execute each ESP32 golden fixture against the real Go automation engine | **Blocked** | Fixture format/provenance test remains in `tests/parity/fixtures_test.go`. | `internal/automation` is absent; wait for workstream 02 integration. |
| Exercise API health/status routes with an offline lamp and prove prompt snapshots | **Blocked** | `testsupport.StaticHealthProvider` fake and its test are ready for consumers. | `internal/api` and application assembly are absent; wait for workstream 03 and task 06. Fake-only tests do not prove route behavior or responsiveness under blocked I/O. |
| Verify partial schedules are not represented as complete snapshots and persisted state is preserved | **Blocked / split ownership** | Simulator can generate the requested row counts. | Transport sentinel handling requires task 01; persistence-preservation assertion belongs to task 06. |
| Report executed and pending checks; no physical lamp | Satisfied | Verification section below; no hardware calls were made. | Hardware verification remains separately authorized and out of scope. |

## 5. Interface Contracts

### Interfaces implemented and consumed

- Implemented the approved `contracts.Clock`, `contracts.Store`, and `contracts.Lamp` interfaces as test doubles only. The fakes do not change the contract signatures.
- Implemented the updated `contracts.HealthProvider` interface as `testsupport.StaticHealthProvider`. It returns local in-memory `LivenessResponse`, `ReadinessResponse`, and `ControllerStatus` values and does not consult the lamp. The fake has unit coverage, but no API handler consumes it on this branch.
- The simulator exposes its own test-only `Options`/`Server` API and communicates over loopback TCP. Its response is not a production interface and is not imported by production code.
- `contracts.Lamp` input/output values and `domain` types are reused directly. Channel arrays follow the shared six-channel order: White, RoyalBlue, Green, UV, Cyan, Red.

### Configuration and error behavior

- Simulator address is assigned by the OS on `127.0.0.1:0`; delays, fragment pause, six manual bytes, up to 24 schedule rows, auto-mode bit, response name, default mode, and per-connection script are configured through `Options`.
- `Start` errors if binding fails or more than 24 schedule rows are configured. `StartRefusal` returns listener/address errors. `Close` is idempotent and reports non-`net.ErrClosed` listener errors.
- A connection that sends an unrecognized command receives no response; this avoids fabricating undocumented ACK behavior. Silent mode waits for a bounded timeout or server close. Tests set client deadlines.
- Fake store/transport errors are supplied by test configuration and returned to their caller. The recording fake does not infer a lamp acknowledgement from a successful method return.

### Deviations and dependencies

- No shared contract deviations were made. No config/environment variables are required; this is test tooling, not a runtime service.
- Task 01 should exercise transport parsing, deadline, and reconnect behavior against this simulator. Task 02 should load the fixture set into deterministic engine comparisons. Task 03 can consume `RecordingLamp` and `Store` for handler tests and should add endpoint fixtures after schema tracing. Task 06/integration should run the package checks after components are assembled.
- Per the approved integration plan, recommended integration order is transport and automation first, then workstream 05, then API, then app integration; packaging validation follows the assembled executable.

## 6. Testing and Validation

All final Go checks below ran from `docker-controller/` on Darwin arm64 using a temporary Go 1.27.5 toolchain. The module declares Go 1.22. No external service or hardware was used.

| Exact command | Result |
| --- | --- |
| `/tmp/k7-go127/go/bin/gofmt -w tests` | Passed; formatted test support. |
| `/tmp/k7-go127/go/bin/go test ./...` | Passed. Domain tests, fixture-format test, and simulator tests passed; contracts/testsupport reported no standalone test files. |
| `/tmp/k7-go127/go/bin/go test -race ./...` | Passed. |
| `/tmp/k7-go127/go/bin/go vet ./...` | Passed (no diagnostics; command chain continued successfully). |
| `/tmp/k7-go127/go/bin/go build ./...` | Passed (no diagnostics; command chain continued successfully). |
| `git diff --cached --check` | Passed before the implementation commit. |

### Remediation validation (after approved baseline synchronization)

The current test remediation was formatted and validated on Darwin arm64 with the available Go 1.27.5 toolchain (`/opt/homebrew/bin/go version` reported `go1.27.5 darwin/arm64`). The module remains declared for Go 1.22. No external service or hardware was used.

| Exact command | Result |
| --- | --- |
| `gofmt -w docker-controller/tests/simulator/server_test.go docker-controller/tests/testsupport/fakes.go docker-controller/tests/testsupport/fakes_test.go` | Passed. |
| `make check` | Passed: format check, `go vet ./...`, `go test ./...`, and `go build ./...`. Tests passed in config, domain, parity, simulator, and testsupport packages; contracts compiled with no standalone test files. |
| `make test-race` | Passed: `go test -race ./...` passed for all packages. |
| `(cd docker-controller && go test ./tests/...)` | Passed: simulator, parity, and testsupport test packages. |
| `git diff --check` | Passed before staging/commit. |

The real consumer checks listed in remediation task 05 were not run because the required packages are not in the branch. This is a dependency blocker, not a passing or skipped consumer test.

### Failed or superseded attempts

- The shell initially had no `go` or `gofmt` on `PATH`; an attempted unqualified command stopped with `gofmt: command not found`. No tests ran in that attempt.
- A temporary Go 1.22.12 toolchain was obtained to match the module baseline. Its test-binary launch on this host aborted with `dyld: missing LC_UUID load command`; the Go 1.22 validation therefore did not complete. This was an environment/toolchain runtime failure, not a passing test result.
- The first Go 1.27.5 test run exposed assertions that treated the historical model echo as the state response. The tests were corrected to split the echo from the state body; the final standard and race test runs pass.

### Untested scenarios and hardware requirements

- The current tests self-test simulator output and fixture parsing; they do not prove that the simulator matches real lamp firmware, that the production transport handles each mode, or that Go automation outputs equal fixtures.
- There are no task 03 HTTP route/schema tests or assembled-container/simulator tests on this branch.
- No physical lamp was contacted. Confirming the echo, response layout, ACK semantics, model/firmware compatibility, and aquarium failure behavior requires separately approved hardware validation; no ACK is claimed here.

## 7. Architectural Decisions

| Decision | Rationale and alternatives | Trade-off / assumption |
| --- | --- | --- |
| Use a Go loopback TCP simulator under `tests/` | It exercises the real socket boundary without a physical lamp or third-party test framework. An in-memory mock alone would not exercise framing, fragmentation, or disconnects. | It currently responds only to read-all; other command response semantics remain unknown. |
| Keep all simulator modes local and scripted | Provides deterministic scenario selection and avoids external network dependencies. | `StartRefusal` tests an OS refusal after releasing an ephemeral port, which has a very small port-reuse race. |
| Model only the source-supported read response and omit control ACK bytes | Both upstream implementations discard ACK payload contents; inventing them could teach invalid protocol expectations. | Production command-response integration cannot be tested until evidence-supported fixtures exist. |
| Use source-derived rather than firmware-generated parity fixtures | No deterministic executable ESP32 reference harness exists in this workstream, and hardware use was prohibited. | Fixtures document expected calculations but are not independent oracle evidence or full parity proof. |
| Implement test fakes against the frozen contracts | Lets later workstreams write tests without changing production contracts. | Changes to the shared contract would require updating these fakes in a coordinated integration change. |

There are no deviations from the approved Go architecture. The only task/plan discrepancy is branch naming: the user assigned `docker/tests`, while the integration plan's example name is `feature/docker-tests`; implementation was committed to the explicitly assigned branch.

## 8. Known Limitations and Technical Debt

- Golden fixtures cover three representative cases, not the full feature matrix or every modifier combination. Their provenance is code inspection, not a firmware run.
- The model echo is historical and provisional. It is simulated to support the decoder shape but is not hardware verified.
- The simulator deliberately gives no control-command ACK. Extending it requires evidence-backed response bytes and semantics; do not make up a response to satisfy a test.
- The fixture test validates parseability, IDs, model labels, output shape, and source references; it does not recompute the expected outputs.
- API contract fixture data and route compatibility are pending task 03's endpoint-by-endpoint analysis.
- Fake helpers compile against current interfaces. The health-provider fake has a unit test; the clock/store/recording-lamp behavior does not yet have exhaustive dedicated tests.
- The updated remediation consumer gates are unresolved: real transport tests (including `ErrIncompleteSchedule`, serialization, cancellation and reconnection), engine fixture execution and modifier cases, HTTP health/status routes, responsiveness during blocked lamp I/O, and task 06 persistence preservation cannot be tested until those production packages are integrated.
- The refusal helper relies on a released ephemeral port staying unused until the immediately following dial.
- Go 1.22 tests could not be completed on the available macOS runtime due to the observed missing-LC_UUID test-binary launch failure. Go 1.27.5 checks passed; the Linux Go 1.22 target remains to be verified in integration/CI.

## 9. Integration Handover

1. Review `tests/README.md` before treating the simulator's echo or response as authoritative.
2. In workstream 01 integration tests, dial `simulator.Server.Addr()`, set client deadlines, and select modes explicitly. Verify each failure against transport errors/status and confirm recovery without treating an attempted write as an ACK.
3. In workstream 02, consume `testdata/parity/esp32-golden.json` after agreeing on a stable fixture schema. Add tests that execute `AutomationEngine.Evaluate` and compare the calculated output to the fixtures; keep source provenance attached.
4. In workstream 03, add route-level tests using the recording fakes and actual method/payload/response/capability schemas. Add API fixture data only once those schemas are confirmed.
5. In workstream 06, run the integrated module checks and exercise the app with the simulator. Keep integration tests offline and separate hardware verification.
6. Execute [the post-integration testing plan](../tasks/remediation/05-testing-post-integration.md): Stage A after workstreams 01–03 are integrated and before task 06; Stage B only after task 06 assembles the real application. Use production components at each consumer boundary and record each test command/result.

**Dependencies:** task 01 transport, task 02 automation, task 03 API handlers/schemas, and task 06 assembly. Workstream 04 should validate packaging against the assembled executable; this branch introduces no packaging dependency.

**Required integration order:** follow the updated `docs/docker-controller/integration-plan.md` and `integration/merge-plan.md`: 01 transport, 02 automation, 03 API, 04 packaging, 05 consumer tests, then sequential 06 app assembly and final packaging validation. Workstream 05 may provide independent simulator improvements beforehand, but consumer test completion is gated on 01–03; persistence preservation and blocked-I/O application tests need task 06. No merge was performed by this workstream.

**Potential conflicts:** none with production paths. Task 02 may need to agree on fixture schema and can add consumer tests outside task 05's owned paths. Any shared contract change requires updating the fakes with coordinator approval. API tests that duplicate task 03-owned files should be kept within task 03's paths.

**Runtime/configuration:** no controller runtime settings are required. Tests need a Go toolchain compatible with the module and permission to bind a local loopback ephemeral TCP port. No host routing, Wi-Fi, container privileges, or internet access is required by the simulator itself.

**Current integration blockers:** the approved baseline is synchronized, but the branch does not contain `docker-controller/internal/transport`, `internal/automation`, `internal/api`, or `internal/app`. Thus transport behavior, automation parity execution, health/status route behavior, health responsiveness during blocked transport work, and app persistence behavior remain unverified. Resume after workstreams 01–03 and task 06 are integrated, adding only tests within task 05 ownership.

## 10. Git Information

- **Assigned branch:** `docker/tests`.
- **Original implementation baseline:** `3ea41f0d7b98657ce9ebcae2c6ec4499a31629a8` (approved shared bootstrap).
- **Approved remediation baseline:** coordinator ref `feature/docker-controller` at `8ddce9968ec732cfeaff92065b4a719b525a7bc3`, incorporated by prescribed cherry-picks `03321e2` (Phase 0.6 contract commit) and `845f144` (remediation baseline).
- **Original implementation commit:** `85310e4` — `test(docker): add lamp simulator and parity harness`.
- **Original report commit:** `2df7bab`.
- **Remediation implementation commit:** `bbb1c548ed34139817e5cc0f8ed239e2e10ed6cd` — `test(docker): extend consumer harness remediation`.
- **Remediation report commit:** `b7981ed2c112e39be5f1e3ae89f5e2175e4e9e69`.
- **Post-integration plan commit:** `174fd603e8475ce579df7540a288081ea4e22552` — `docs(docker): plan post-integration testing`.
- **Current report update:** records the future execution plan only. No production-consumer tests were run by this documentation change; the prior test evidence remains in section 6.
- No merge or push was performed.

## 11. Acceptance Criteria

| Original acceptance criterion | Assessment | Evidence |
| --- | --- | --- |
| Simulator covers every listed transport failure and reconnect scenario. | **Satisfied** for simulator behavior. | Mode enum plus `TestReadAllModes`, `TestSilentTimeoutAndClose`, and `TestRefusalAndRecovery`; production transport reaction remains integration work. |
| Fixtures have explicit provenance and do not encode unknown ACK semantics. | **Satisfied**. | Each fixture has `status` and `evidence`; README labels the echo provisional and documents that ACK bytes are omitted. |
| Tests can start/stop simulator reliably and do not leak ports/goroutines. | **Partially satisfied**. | Tests defer `Close`; `Close` stops accept/active handlers and waits; refusal releases its port. There is no dedicated goroutine/port leak detector, and the ephemeral refusal address has a theoretical reuse race. |
| Test tooling remains independent of production code except through public package contracts. | **Satisfied**. | Simulator imports only standard library. Fakes use the approved `domain`/`contracts` packages; no production implementation is imported. |
| Report executed/pending tests distinctly and include exact commands/results. | **Satisfied**. | Section 6 records exact final commands, results, failed attempts, and integration checks still pending. |
| Provide simulator/test harness, parity fixtures and provenance documentation under owned paths. | **Satisfied**. | Six implementation files are all under `docker-controller/tests/**` or `docker-controller/testdata/**`; commit `85310e8`. |
| No real lamp or unsupported protocol claim. | **Satisfied**. | No hardware access; ACK responses are omitted and echo uncertainty is recorded. |
| API compatibility fixture data when needed. | **Not applicable yet / pending**. | Task 03 owns endpoint schemas and route tests; no confirmed payload/response fixture schema was available at this baseline. |

### Remediation acceptance criteria

| Remediation criterion | Assessment | Evidence and remaining dependency |
| --- | --- | --- |
| Real transport consumer covers all simulator modes, cancellation, serialization, and recovery. | **Not satisfied** | `internal/transport` is absent. Simulator self-tests do not substitute for consumer tests. Integrate task 01. |
| Every golden fixture is executed against the Go engine. | **Not satisfied** | `internal/automation` is absent; existing tests only validate fixture shape/provenance. Integrate task 02. |
| API health/status routes remain available with lamp offline and use in-memory state. | **Not satisfied** | `internal/api` is absent. `StaticHealthProvider` is only a fake, not a handler test. Integrate task 03. |
| Incomplete 0/1/23-row responses produce `ErrIncompleteSchedule` and are never treated as complete. | **Partially satisfied** | Simulator synthesis and boundaries for 0/1/23/24 are regression-tested. The transport consumer and shared sentinel assertion require task 01. Persistence preservation requires task 06. |
| Health/status remains responsive during blocked transport work. | **Not satisfied** | Requires API plus application/transport wiring; neither is present here. |
| No fabricated ACK or hardware claim. | **Satisfied** | Simulator still emits no control ACK; model echo remains explicitly provisional; no physical lamp used. |
| Required checks pass and unavailable integration layers are named accurately. | **Satisfied for current branch** | `make check`, `make test-race`, tests under `tests/...`, and `git diff --check` passed; missing consumers are listed in this report. |
| Provide an executable post-integration test plan with component dependencies, stages, acceptance criteria, and exact commands. | **Satisfied as documentation** | `docs/docker-controller/tasks/remediation/05-testing-post-integration.md` defines pre-task-06 and post-task-06 gates. The planned integration tests have not yet run. |

## 12. Final Assessment

**Overall status: Partially Complete.** Independent simulator and helper remediation is committed, and the current `make check`, `make test-race`, and `go test ./tests/...` checks pass with Go 1.27.5 on Darwin arm64. The approved remediation baseline is incorporated.

**Readiness for integration:** independent test support is ready for consumers, but workstream 05 is not complete or ready to pass its integration gate. The production components required by the task are absent. After tasks 01–03 land, add real transport, automation fixture, and API route tests; after task 06, add persistence preservation and blocked-I/O integration checks.

**Outstanding blockers and next steps:** follow the approved merge order (01, 02, 03, 04, 05, 06), then implement each consumer test only after its production package is present. Add task 06 persistence-preservation checks and run supported Linux Go 1.22 CI after assembly. Keep the model echo and all ACK semantics unverified; physical lamp validation remains separately approved and was not performed.

## 13. Post-Integration Testing Plan

The independent harness remediation has been accepted subject to production consumer and application integration tests. The standalone plan at `docs/docker-controller/tasks/remediation/05-testing-post-integration.md` is the execution checklist for that follow-up. It identifies the real transport, automation engine, API handlers, and task 06 application/persistence/reconciliation packages required for each scenario; separates Stage A (after 01–03, before task 06) from Stage B (after task 06); and specifies exact package, full-suite, race, build, and diff checks.

The plan does not represent test results. No transport consumer, engine golden evaluation, API route, or assembled application test is claimed as run or passed until the integrated production components are present and the listed commands have been executed. Physical hardware remains outside the plan.
