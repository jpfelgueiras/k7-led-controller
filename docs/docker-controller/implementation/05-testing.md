# Workstream 05 — Simulator, Parity Fixtures and Test Harness

## 1. Executive Summary

**Assigned workstream:** 05 — Simulator, Parity Fixtures and Test Harness.

**Objectives:** provide offline TCP lamp behavior for transport tests, reusable test fakes matching the approved contracts, ESP32-derived golden data with provenance, and test conventions without production or physical-device changes.

**Implementation status: Partially Complete.** The owned simulator, fake helpers, parity fixture set, provenance checks, and documentation are implemented and committed. Local self-tests pass. Integration-level transport and automation assertions, plus endpoint-specific API fixture data, remain dependent on workstreams 01–03 and their stabilized interfaces and schemas.

**Delivered functionality:** a loopback-only scripted TCP simulator, a refusal-address helper, tests for normal and failure/recovery cases, fake clock/store/transport helpers, three source-derived output fixtures, fixture provenance/shape tests, and test-support documentation.

**Original scope versus delivery:** the assigned task's simulator cases and test helpers are delivered. The fixtures are source-derived rather than firmware-generated, as required. The initial task listed API compatibility contract data “when needed”; no route payload/response fixture was added because the route contract must be traced and tested by task 03. The current parity test validates fixture data and provenance, but does not execute calculations against the not-yet-landed automation engine.

## 2. Implementation Details

### Architecture and design decisions

- The simulator is an ordinary Go test-support package in `docker-controller/tests/simulator`. It listens on an ephemeral `127.0.0.1` TCP address, reads one framed request, and only generates a read-all (`10 08`) response. It has no production-package dependency.
- `Options` selects a default mode and/or per-connection script. Configurable delays and response fragmentation let client tests control fault scenarios. `Close` closes the listener and waits for active handlers; delayed, silent, and fragmented handlers can stop when the server closes.
- `StartRefusal` obtains and releases an ephemeral loopback port to exercise a refused connection without external networking.
- The state response offsets and row-count limit follow the inspected ESP32 and PC Bridge decoders. The `AB AA K7Pro BB` echo is explicitly identified as historical/provisional based on `tools/mock_k7pro_lamp.py`; it has not been hardware verified. Control-command ACK bytes are not generated because the inspected implementations discard ACK content and do not establish its meaning.
- `tests/testsupport` contains helpers implementing the approved `contracts.Clock`, `contracts.Store`, and `contracts.Lamp` boundaries. Store operations can return injected load/save errors. The lamp fake records operations and payloads and supports per-operation injected errors.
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

This workstream commit created six files. It modified or deleted no files. The requested implementation report is a separate documentation-only commit.

| File | Purpose |
| --- | --- |
| `docker-controller/tests/simulator/server.go` | Loopback TCP simulator, response modes, lifecycle, response encoding, refusal helper. |
| `docker-controller/tests/simulator/server_test.go` | Simulator self-tests for framed responses, delay/fragmentation, malformed fields, silence/deadline, refusal, recovery, partial disconnect, and no fabricated ACK. |
| `docker-controller/tests/testsupport/fakes.go` | Explicit-time clock, in-memory store with error injection, and recording contract lamp. |
| `docker-controller/testdata/parity/esp32-golden.json` | Three evidence-linked, source-derived input/output fixture cases. |
| `docker-controller/tests/parity/fixtures_test.go` | Parses and validates fixture provenance and required shape. |
| `docker-controller/tests/README.md` | Simulator modes, protocol evidence limits, fake usage, fixture provenance, and deferred API fixture note. |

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
| Report executed and pending checks; no physical lamp | Satisfied | Verification section below; no hardware calls were made. | Hardware verification remains separately authorized and out of scope. |

## 5. Interface Contracts

### Interfaces implemented and consumed

- Implemented the approved `contracts.Clock`, `contracts.Store`, and `contracts.Lamp` interfaces as test doubles only. The fakes do not change the contract signatures.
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
- Fake helpers compile against current interfaces but do not yet have dedicated unit tests for each error-injection/recording behavior.
- The refusal helper relies on a released ephemeral port staying unused until the immediately following dial.
- Go 1.22 tests could not be completed on the available macOS runtime due to the observed missing-LC_UUID test-binary launch failure. Go 1.27.5 checks passed; the Linux Go 1.22 target remains to be verified in integration/CI.

## 9. Integration Handover

1. Review `tests/README.md` before treating the simulator's echo or response as authoritative.
2. In workstream 01 integration tests, dial `simulator.Server.Addr()`, set client deadlines, and select modes explicitly. Verify each failure against transport errors/status and confirm recovery without treating an attempted write as an ACK.
3. In workstream 02, consume `testdata/parity/esp32-golden.json` after agreeing on a stable fixture schema. Add tests that execute `AutomationEngine.Evaluate` and compare the calculated output to the fixtures; keep source provenance attached.
4. In workstream 03, add route-level tests using the recording fakes and actual method/payload/response/capability schemas. Add API fixture data only once those schemas are confirmed.
5. In workstream 06, run the integrated module checks and exercise the app with the simulator. Keep integration tests offline and separate hardware verification.

**Dependencies:** task 01 transport, task 02 automation, task 03 API handlers/schemas, and task 06 assembly. Workstream 04 should validate packaging against the assembled executable; this branch introduces no packaging dependency.

**Recommended merge order:** follow `docs/docker-controller/integration-plan.md`: 01 and 02, then 05, then 03, then 06, with 04's final validation after app/config/health contracts settle. No merge was performed by this workstream.

**Potential conflicts:** none with production paths. Task 02 may need to agree on fixture schema and can add consumer tests outside task 05's owned paths. Any shared contract change requires updating the fakes with coordinator approval. API tests that duplicate task 03-owned files should be kept within task 03's paths.

**Runtime/configuration:** no controller runtime settings are required. Tests need a Go toolchain compatible with the module and permission to bind a local loopback ephemeral TCP port. No host routing, Wi-Fi, container privileges, or internet access is required by the simulator itself.

**Current integration blockers:** task 01/02/03 implementation contracts have not been consumed by this branch; therefore transport behavior, automation parity execution, and route schemas remain unverified. Resume by merging/reviewing those components and adding consumer tests, without changing production code from this workstream.

## 10. Git Information

- **Assigned branch:** `docker/tests`.
- **Baseline commit:** `3ea41f0d7b98657ce9ebcae2c6ec4499a31629a8` (approved shared bootstrap).
- **Implementation commit:** `85310e8` — `test(docker): add lamp simulator and parity harness`.
- **Report commit:** added separately after the implementation commit; recorded in the Git log when this report is committed.
- **Implementation working tree:** clean after `85310e8`; this report is the only file in the documentation commit.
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

## 12. Final Assessment

**Overall status: Partially Complete.** Workstream 05's isolated simulator, reusable fakes, source-derived fixtures, provenance tests, and supporting documentation are implemented and committed. The final Go test, race, vet, and build checks pass with Go 1.27.5 on Darwin arm64.

**Readiness for integration:** ready for tasks 01–03 to consume the simulator, fake helpers, and fixture data. The simulator can validate real transport behavior only after task 01 adds consumer tests; task 02 must compare engine calculations to fixtures; task 03 must establish and test route schemas. None of those claims are made by this branch.

**Outstanding blockers and next steps:** integrate task 01/02 before or alongside this workstream per the approved plan, add automation fixture comparisons, add transport failure/recovery tests against the simulator, and add route-level contract tests/fixtures after task 03 confirms schemas. Run the full suite on the supported Linux Go 1.22 target. Keep the model echo and all ACK semantics marked unverified until evidence is obtained; physical lamp validation remains a separately approved activity.
