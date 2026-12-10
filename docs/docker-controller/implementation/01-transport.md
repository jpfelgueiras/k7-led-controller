# Workstream 01 — Linux Lamp Transport Implementation Report

## 1. Executive Summary

**Assigned workstream:** 01 — Linux Lamp Transport. The task was to implement the Go TCP transport for one K7 Mini or Pro lamp: protocol encoding/decoding, serialized commands, deadlines, optional source-IP binding, bounded retries, and honest status reporting.

**Implementation status: Partially Complete.** The transport package implements the approved `contracts.Lamp` operations and is covered by local unit and TCP mock tests. It has not been tested with the shared task 05 simulator or physical hardware. The report identifies an unresolved protocol/domain question: firmware accepts up to 24 returned rows, while the approved domain model and transport require exactly 24. Upstream does not specify model-echo framing; implementation locates the state response by its `AB AA` marker.

Delivered functionality includes command packet encoding, strict state decoding, source-IP binding, per-operation connection setup, a single serialized command owner, operation deadlines, bounded retries for commands treated as idempotent, no retry for persistent `ALL_SET`, and transport status that never marks ACKs verified.

**Original versus delivered scope:** Core transport scope was implemented within the assigned path. The shared TCP simulator, fixture integration, transient-output coalescing, hardware validation, application-level recovery/reconciliation, and runtime logging were not delivered by this workstream. Coalescing and recovery orchestration belong at integration or require a defined queue boundary; no queue exists in the approved `contracts.Lamp` call interface.

## 2. Implementation Details

### Architecture and design

The implementation is a standard-library-only Go package, `docker-controller/internal/transport`, depending on the approved `domain` and `contracts` packages. It opens a TCP connection for each operation and closes it when that operation finishes. A mutex serializes complete operations, including retries, so concurrent calls cannot interleave command/response handling.

Each dial may bind to an optional configured local IP. Connect, read, and write deadlines are applied independently and are shortened by a caller context deadline. A cancellation callback forces a live connection deadline so a blocked socket operation can return and release the serialized command owner.

Safe operations use bounded exponential retry attempts. The implementation retries state reads and idempotent set-style operations. `PushSchedule` sends `ALL_SET` once because it may persist lamp storage. It does not queue or coalesce transient commands.

### Components and behaviors

- `Config` and `Config.normalized()` provide endpoint, source IP, timeout, retry count, and retry backoff settings. Defaults are `192.168.4.1:8266`, 2 s connect, 5 s read, 2 s write, 2 attempts, and 100 ms initial backoff. Retry attempts are limited to 1–5.
- `Transport` implements `contracts.Lamp`: `ReadState`, `SetManual`, `Preview`, `SetMode`, `SyncClock`, `PushSchedule`, and `Status`.
- `Transport.execute()` owns the serialized operation, retry loop, and status updates.
- `Transport.connect()` uses `net.Dialer` with optional `LocalAddr` source binding.
- `Transport.write()`, `readStateFrame()`, and `drainResponse()` apply write/read deadlines and handle complete writes, partial response reads, and bounded best-effort control-response draining.
- `encodeFrame()`, `decodeState()`, `identifyModel()`, `encodeSchedule()`, and `encodeTime()` implement packet serialization and state decoding.
- State decoding validates response magic, response command, terminator, exact frame size, 24 ordered schedule rows, hour/minute ranges, channel limits, and recognized K7 Mini/Pro names.
- `SetManual` uses command `0x1005`; `Preview` uses `0x1006`; `PushSchedule` uses `0x1007`. The routine brightness methods do not send a schedule persistence command.
- `TransportStatus.Acknowledgements` remains false. A successful return means the local TCP operation completed; it does not establish a verified lamp acknowledgement or output state.

### Upstream behavior reused and dependencies

No upstream source files or packages were imported or modified. The implementation follows the commands, channel order, framing, state layout, name size, and response behavior inspected in `arduino/src/K7Lamp.cpp` and `pc-bridge/internal/k7tcp/client.go`. The 150 ms best-effort control response drain follows firmware behavior. The Go standard library is the only new dependency; no module dependency was added.

## 3. Files Created and Modified

All three implementation files were created under the assigned exclusive path. No production source outside it was modified; no files were deleted.

| File | Change and purpose |
| --- | --- |
| `docker-controller/internal/transport/protocol.go` | Defines protocol command IDs and names, frame encoding, state response validation/decoding, model recognition, and schedule/time payload encoding. |
| `docker-controller/internal/transport/transport.go` | Implements `contracts.Lamp`, endpoint configuration, optional source bind, command serialization, deadlines/cancellation, retries, and status. |
| `docker-controller/internal/transport/transport_test.go` | Adds deterministic frame/decoder tests and local TCP tests for fragmented responses, cancellation, read/write deadlines, serialization, source bind failures, offline retry bounds, schedule command encoding, and status. |

The implementation commit is `9ef0b52e9537c59191f363edea8f819b04543cc0`. This report is the only file added by the documentation commit.

## 4. Requirements Traceability

| Task requirement | Status | Implementation and supporting tests | Limitation |
| --- | --- | --- | --- |
| Use Go standard library and `context.Context` for operations/deadlines | Satisfied | `transport.go`: `ReadState`, command methods, `connect`, `write`, `readStateFrame`; cancellation test | A transport call has a context, but no shared fake clock is introduced. |
| Serialize all operations through one command owner | Satisfied | `Transport.execute`; `TestConcurrentCommandsAreSerializedAndReportNoAckConfidence` | No queue/coalescing layer is implemented. |
| Distinguish hand/preview updates from persistent `ALL_SET` | Satisfied | `SetManual`, `Preview`, `PushSchedule`; `TestPushScheduleUsesSingleAttemptAndScheduleCommand` | The application reconciler is outside this workstream. |
| Validate frame, bounds, channels, lengths, model and schedule rows | Partially satisfied | `decodeState`; `TestDecodeStateAndRejectMalformedFrames` | Requires exactly 24 rows; firmware accepts counts up to 24. Requires a recognized model name in the state response. |
| Return contextual, classifiable errors | Partially satisfied | Methods wrap network/decode errors with command and operation context using `%w` | Errors are not exported typed errors; callers can classify wrapped standard network/context errors, but not domain-specific categories. |
| Bound connect/read/write timeouts and retry attempts | Satisfied | Config validation, deadlines, bounded attempt loop; offline, read deadline and write deadline tests | Retry test verifies bounded completion/status, not an instrumented exact attempt count. |
| Retry only safe operations; never automatically repeat persistent writes | Satisfied | `execute` retry flag; `PushSchedule` passes `false` | Failure-after-write semantics cannot establish whether a lamp received a command; ACK remains unknown. |
| Support optional local source IP; expose bind errors | Satisfied | `Config.SourceIP`, `connect`; `TestWriteDeadlineAndSourceBindError` | Route selection remains host-managed as specified. |
| Track attempt, exchange, error, connection and ACK confidence | Satisfied | `Transport.Status`, `execute`, `finish`; serialization/status tests | “Exchange” records successful transport operation, not verified lamp acknowledgement. |
| Coalesce only pending transient channel updates if a queue is specified | Not implemented | No queue is defined in `contracts.Lamp`; calls serialize synchronously | If integration introduces a pending-output queue, coalescing must be coordinated there without crossing mode/persistent operations. |
| Do not add commands or assume ACK semantics | Satisfied | Only six source commands are defined; ACK flag remains false | Control response bytes are drained and discarded as upstream does. |
| Deterministic framing, valid/malformed response, partial-read tests | Partially satisfied | `TestFrameEncodingPreservesWireOrder`, `TestDecodeStateAndRejectMalformedFrames`, `TestReadStateHandlesFragmentedTCPResponse` | Tests use a synthetic local frame, not task 05 evidence-derived fixtures. |
| Deadline, cancellation, serialization, write error, source-bind tests | Satisfied | `TestReadStateDeadlineReturnsOfflineError`, `TestReadStateCancellationReleasesCommandOwner`, `TestConcurrentCommandsAreSerializedAndReportNoAckConfidence`, `TestWriteDeadlineAndSourceBindError` | No test exercises reconnect success after a prior failure. Cancellation test checks prompt return, not a second queued operation acquiring the mutex. |
| Shared simulator/task 05 fixtures when available | Not applicable at implementation time | Local `net.Listener` mock tests are contained in this package | Shared simulator was not present/used; simulator integration remains for workstream 05/integration. |
| No physical hardware access | Satisfied | No physical lamp was contacted | Hardware behavior remains unverified. |

## 5. Interface Contracts

### Implemented contract

`Transport` implements the approved `contracts.Lamp` methods and `Status() contracts.TransportStatus` without changing the shared contract. Inputs are validated `domain.Channels`, a `domain.Schedule`, `contracts.LampMode`, `context.Context`, or an explicit `time.Time`. `ReadState` returns a `domain.LampSnapshot` and an error. Write operations return transport errors only.

### Configuration

`transport.Config` fields are `Host`, `Port`, `SourceIP`, `ConnectTimeout`, `ReadTimeout`, `WriteTimeout`, `RetryAttempts`, and `RetryBackoff`. Defaults are set by `New`; invalid ports, negative/nonpositive timeouts, retry counts outside 1–5, negative backoff, and malformed source IPs are rejected. The package does not read environment variables; configuration workstream 06 must map runtime configuration to this struct.

### Error and status behavior

Errors include command/operation context and wrap underlying I/O errors where applicable. Failed operations update `LastError` and disconnected state. Successful transport operations update `LastExchangeAt` and clear `LastError`. The ACK confidence field is never set true. A successful TCP write/drain is not reported as a lamp acknowledgement.

### Deviations and integration dependencies

- The approved domain `Schedule` is exactly 24 rows. Firmware response parsing allows a `timeNum` up to 24, so valid firmware responses with fewer rows cannot be represented and are rejected. Integration must confirm 24 rows are guaranteed or coordinate a contract decision before accepting shorter schedules.
- Upstream consumes a model echo as a read and then drains the response, but does not define the echo frame/length. The implementation scans for the documented response magic `AB AA`; this assumption needs review against task 05 fixtures and, if permitted later, hardware captures.
- No shared contract changes were made.
- Workstream 06 must compose this transport, map configuration, make recovery/reconciliation decisions, and expose status through the application/API. Workstream 05 should validate it with the shared lamp simulator. Workstream 04 must pass environment settings through to integration-owned configuration.

## 6. Testing and Validation

### Tests implemented

Tests cover frame encoding and six-channel order; state decoding; invalid magic, command, terminator, length, row count, row time, channel bounds and model; fragmented state responses; context cancellation; read/write deadlines; concurrent command serialization; schedule command selection and payload length; config validation; source-IP bind errors; bounded offline retries; and honest ACK status.

### Exact executed commands and results

The tests/build were executed from `docker-controller/` with Go 1.24.12 (`darwin/arm64`):

| Command | Result |
| --- | --- |
| `/tmp/k7-go124/go/bin/gofmt -w internal/transport` | Passed; formatted assigned Go files. |
| `/tmp/k7-go124/go/bin/go test ./...` | Passed: contracts had no tests; domain and transport packages passed. |
| `/tmp/k7-go124/go/bin/go vet ./...` | Passed; no diagnostics. |
| `/tmp/k7-go124/go/bin/go build ./...` | Passed. |
| `/tmp/k7-go124/go/bin/go test -race ./...` | Passed: domain and transport packages; contracts had no tests. |
| `git diff --check` / `git diff --cached --check` | Passed for implementation/report changes. |

An initial run using a downloaded Go 1.22.12 toolchain built a test executable that aborted under the local macOS loader with `missing LC_UUID`. Verification was rerun successfully with Go 1.24.12. Go 1.22 runtime execution therefore remains unverified in this environment, although the module declares Go 1.22 compatibility.

### Untested scenarios and hardware requirements

The shared task 05 simulator, golden/evidence-derived fixtures, exact retry attempt counts, recovery on a later successful connection, malformed command-response payloads, and full schedule row-count compatibility were not tested. No physical lamp validation was performed. Any hardware validation requires separate explicit approval and must confirm Mini/Pro identity strings, actual response row counts, model echo behavior, control response semantics, and command effects. ACK confidence must remain false until semantics are demonstrated.

## 7. Architectural Decisions

| Decision | Rationale and alternative | Trade-off / assumption |
| --- | --- | --- |
| Separate package and native Go TCP | Follows approved Go architecture and PC Bridge platform direction; no need to refactor existing `pc-bridge` package. | Behavior is reimplemented from inspected source rather than sharing code; parity depends on fixtures and review. |
| One connection per operation and mutex serialization | Matches existing client pattern and avoids concurrent response ownership. | Calls queue behind the mutex, including backoff; there is no independent coalescing queue. |
| Source binding uses `net.Dialer.LocalAddr` | Provides optional interface-address selection without interface-name assumptions or host route changes. | Host must assign the requested IP; failures surface to caller/status. |
| Read state by locating `AB AA`, then reading fixed contract length | Handles a fragmented or coalesced echo/state stream more robustly than discarding one arbitrary TCP read; `AB AA` is upstream response magic. | Echo framing is undocumented, so uniqueness of this marker in the echo is an assumption. Response length follows the 24-row shared contract. |
| Keep ACK confidence false and discard control response bytes | Firmware and PC Bridge discard those bytes; neither defines a validated ACK schema. | Status proves transport operation only and cannot establish lamp output. |
| Never retry `ALL_SET` | It may persist lamp storage and command receipt may be uncertain after transport failure. | Caller receives an error and must use read/reconcile policy rather than replay blindly. |
| Standard library only | Matches Phase 0.5 requirement and existing Go dependencies. | No third-party structured logger or test framework; runtime logging belongs to integration. |

No deviation from the approved language, package dependency direction, or shared method signatures was made. The assumptions and row-count discrepancy above remain open for integration review.

## 8. Known Limitations and Technical Debt

- The decoder rejects schedules shorter than 24 rows, despite firmware's parser accepting any `timeNum` up to 24. The contract does not define padding or reconstruction for missing rows.
- The state reader expects the complete 11-byte null-padded name field. Firmware's decoder tolerates a shorter name field when the received response is shorter, but this implementation's fixed response length/name recognition does not.
- Model echo has no explicit upstream length/framing; response-marker scanning is tested only with a synthetic textual echo.
- The transport does not coalesce pending transient outputs. There is no queue in the interface implementation; if runtime reconciliation introduces one, coalescing belongs at that boundary.
- No automatic background reconnect loop exists. Each call opens a new connection and safe commands retry within that call; integration must trigger future attempts and reconcile current desired output.
- Successful write status is not acknowledgement. The package cannot populate “last acknowledged output.”
- The control response drain ignores response contents and errors, matching upstream's best-effort drain; status must not reinterpret it as ACK.
- Errors are contextual wrapped errors rather than exported transport-specific typed categories.
- There is no package-level structured logging; caller/integration owns operational logging.
- Tests use local synthetic fixtures. Hardware compatibility, actual Mini/Pro names, short schedules, and lamp firmware variants are not verified.
- Go 1.22 test execution could not be completed due the local loader issue; checks passed with Go 1.24.12.

## 9. Integration Handover

1. Review and merge this branch's transport path only after resolving the schedule row-count contract question or explicitly accepting strict 24-row behavior.
2. Integrate the task 05 mock server/fixtures and verify success, malformed, delayed, partial, timeout, refusal, disconnection, and recovery cases. Keep unknown ACK behavior marked unknown in fixtures.
3. In workstream 06, map `K7_HOST`, `K7_PORT`, `K7_BIND_IP`, timeout and retry configuration into `transport.Config`; do not move network/routing management into this package.
4. Wire `contracts.Lamp` into the application/reconciler. Use `SetManual`/`Preview` for transient output and reserve `PushSchedule` for actual schedule writes. On recovery, calculate current output and reconcile; do not replay stale commands.
5. Propagate `Status()` as attempted/unknown until an acknowledgement protocol is proven. Lamp unavailability must remain a recoverable application state.
6. Confirm `AB AA` framing against simulator evidence and decide whether the protocol can guarantee the marker is unique outside state responses. Do not send exploratory commands to a physical lamp.
7. Integration order in the approved plan is transport (01), automation/domain (02), web API (03), tests (05), then integration assembly (06); packaging (04) follows settled executable/config/health behavior. This branch touches only its assigned transport directory and is not expected to conflict with the other workstreams' owned paths.

**Integration blockers:** Schedule responses with fewer than 24 rows have no approved mapping into the shared `domain.Schedule`. The model echo has no documented delimiter, so the marker scan needs simulator evidence/review. Transient coalescing is not provided by the synchronous transport and requires a defined integration queue if needed.

## 10. Git Information

- **Assigned branch:** `docker/transport`
- **Approved baseline:** `3ea41f0d7b98657ce9ebcae2c6ec4499a31629a8`
- **Implementation commit:** `9ef0b52e9537c59191f363edea8f819b04543cc0` — `feat(docker): implement serialized lamp transport`
- **Report commit:** this documentation-only commit, recorded in the completion message.
- **Working tree:** clean after the report commit; implementation commit was clean before this report was added.
- No merge or push was performed.

## 11. Acceptance Criteria

| Acceptance criterion | Assessment | Evidence |
| --- | --- | --- |
| Valid evidence-derived protocol fixtures round-trip and malformed/truncated responses fail explicitly | **Partially satisfied** | Synthetic valid response and malformed/truncated decoder cases pass in `TestDecodeStateAndRejectMalformedFrames`; evidence-derived task 05 fixture is not integrated. |
| Commands cannot overlap on a connection and cancellation/timeouts release the command owner | **Partially satisfied** | Concurrent manual calls serialize; cancellation and read/write deadline tests return promptly. The tests do not assert that a second waiting operation proceeds after cancellation; each call also owns a separate connection. |
| Retry is bounded; transient offline errors do not terminate a caller's process | **Partially satisfied** | Three-attempt configuration is capped; offline test returns an error promptly and status becomes disconnected. Exact attempt count and later reconnect recovery are not instrumented. |
| No schedule persistence command is sent by routine output reconciliation path | **Partially satisfied** | Transport exposes distinct `SetManual`/`Preview` commands and `PushSchedule`/`ALL_SET`; no reconciliation path exists in this workstream to test. |
| Transport reports attempted vs confirmed state honestly; no invented ACK behavior | **Satisfied** | `Acknowledgements` remains false; test asserts this; control payload is discarded. |
| `gofmt` and package tests pass; report exact commands/results | **Satisfied** | Go 1.24.12 formatter, `go test ./...`, vet, build, and race tests passed as listed above. |

## 12. Final Assessment

**Overall status: Partially Complete.** The transport implementation compiles, passes local unit/TCP tests, and stays within its assigned ownership boundary. It is suitable for integration review but should not be treated as hardware-verified or final protocol parity.

Before production integration, resolve the exact-24-row contract versus firmware's up-to-24 parser behavior, validate echo/state framing and name length with shared simulator fixtures, and ensure the application layer performs current-state reconciliation after offline intervals. Keep ACK status unknown until supported by protocol evidence. No physical hardware work was performed.
