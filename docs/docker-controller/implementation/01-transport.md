# Workstream 01 - Linux Lamp Transport Implementation Report

## 1. Executive Summary

Assigned workstream: 01 - Linux Lamp Transport and its approved remediation task.

Implementation status: Partially Complete overall; remediation scope complete. All assigned transport defects are corrected and covered by regression tests. The approved integration gate still requires testing against the task 05 simulator. Real echo behavior and hardware compatibility remain unverified.

Delivered behavior includes serialized, cancellable lamp operations; fast independent status snapshots; bounded TCP state-frame scanning; variable-length parsing; ErrIncompleteSchedule without partial schedules; UTC clock fields; bounded retries for safe operations; no retry for persistent ALL_SET; and status reporting that never treats a write as a verified lamp acknowledgement.

Original scope versus delivered scope: Existing transport API and command set were retained. Remediation added cancellation-safe ownership and sockets, status snapshot isolation, a bounded 0-24 row decoder, short-name and filler-byte handling, UTC serialization, and regression coverage. The shared simulator is not integrated in this branch. Application recovery/reconciliation, persistent-state preservation, structured runtime logging, and hardware validation remain integration responsibilities.

## 2. Implementation Details

### Architecture and design

The package docker-controller/internal/transport uses only the Go standard library and approved contracts and domain packages. Each operation opens and closes its own TCP connection. A cancellable one-token channel serializes complete operations, including retries. Status uses a separate sync.RWMutex, so status reads do not wait for command ownership or socket I/O.

The protocol reader buffers at most 32 pre-response bytes plus one maximum state frame. It locates AB AA, then uses the advertised row count to find the mode, bounded model name, and BB terminator. It preserves bytes coalesced with the model echo. Preamble bytes are not interpreted as a model name or acknowledgement. The historical textual echo exists only as a provisional test fixture; production parsing does not depend on that text.

The decoder accepts 0-24 schedule rows and 0-11 model-name bytes. A structurally complete response with fewer than 24 rows returns contracts.ErrIncompleteSchedule and a zero LampSnapshot; no partial schedule is returned. Callers must retain their last valid persisted schedule. The approved domain model remains exactly 24 ordered rows.

Clock sync and trailing clock fields in ALL_SET are converted with Time.UTC() before serialization. Existing channel order and schedule row order are preserved. Response bytes 2-3 are skipped as upstream does; request command 0x1008 remains encoded and is asserted by local TCP tests. Response magic and BB terminator are validated.

Context cancellation registers a socket-close callback, so cancellation interrupts reads, writes, and drains without a later deadline assignment masking it. Read-state parsing occurs while the operation owns the command token, preventing an older parse error from overwriting a newer command's status. A context deadline simultaneous with a socket timeout is reported as context.DeadlineExceeded.

### Physical K7 Pro IV READ_ALL observation

One supervised A0 read on the installed K7 Pro IV yielded a four-byte prelude beginning with `AB AA`, followed by a separate 222-byte state frame. The prelude's meaning remains unverified. Offsets below start at the state frame marker.

| Offset (decimal) | Observed field |
| --- | --- |
| 0–1 | `AB AA` response marker |
| 2–3 | `10 08` in this capture. Existing decoders skip these bytes, and the observation establishes no general response-command rule. |
| 4–9 | Six manual channel bytes, all within 0–100 |
| 10 | Row count 24 |
| 11–202 | 24 eight-byte rows. Hour and minute are followed by six channel bytes. Times were valid and strictly increasing, and all channel values were within 0–100. |
| 203 | Mode `01` (Auto under existing nonzero-is-Auto semantics) |
| 204–220 | 11 ASCII name bytes followed by six zero bytes |
| 221 | `BB` terminator |

The observation establishes a 17-byte wire name field on this lamp. Existing documentation and fixtures described up to 11 wire bytes. A single device cannot establish which models or firmware versions use this layout. Neither the name nor the prelude independently identifies the hardware revision.

A0 now accepts the observed field width alongside the legacy layout, validates zero padding and preserves all raw bytes in the backup. The reassembled capture produced a complete private backup through loopback replay. The ESP32 reader has a 256-byte buffer and copies up to 11 logical name bytes; source inspection shows the separated state fits without losing meaningful name data. The PC Bridge decoder accepted the separated physical state in an offline test and preserved all 24 rows and the full logical name. Both upstream readers discard an initial read as echo and can lose state bytes if the prelude and state are coalesced or the prelude is split across reads. End-to-end upstream behavior was not exercised on hardware.

RC3 is affected. Its `locateStateFrame` checks only through the 11-byte name terminator position, and its independent `decodeState` rejects the 222-byte frame at the 216-byte cap. Both failures reproduced with the private capture using unchanged RC3 Go code. A production patch should update the bounded receive and frame calculations, locate the exact 17-byte variant while keeping legacy framing, and validate padding before extracting a name of at most 11 bytes. Keep existing incomplete-schedule handling and response deadlines. Verify with a sanitized loopback transport fixture using a fragmented and coalesced prelude/state, legacy frames, malformed padding, truncation and invalid rows, plus one private-capture replay. Keep the approved RC3 artifact as the historical baseline. The A0 change does not alter production code.

RC4 implements this bounded receive change. It retains the 32-byte prelude bound, accepts legacy fields up to 11 wire bytes or the observed 17-byte field, and requires any bytes after the logical name to be zero. The same schedule and model validations apply to both layouts. The Go transport tests use synthetic names and rows, and the original physical response remains private.

The name field is receive-only in the reviewed implementations. The payload-free `READ_ALL` request and outgoing clock, mode, brightness, preview and schedule encoders do not serialize it. Failed production reads can block state import and model identification, which can affect later automation. This read supplies no new evidence about control acknowledgements or write behavior.

### Components and behaviors

- Config.normalized() supplies 192.168.4.1:8266, 500 ms connect, 5 s read, 2 s write, two retry attempts, and 100 ms initial backoff. It validates ports, timeouts, retry bounds, and optional source IP.
- Transport implements contracts.Lamp: ReadState, SetManual, Preview, SetMode, SyncClock, and PushSchedule. Status() provides a copied status snapshot.
- Transport.execute() acquires command ownership cancellably, applies bounded exponential retries, updates transport status, and releases ownership on every return path.
- interruptOnCancel(), connect(), write(), and readStateFrame() provide socket cancellation, optional source-IP binding, deadlines, complete writes, and bounded state response parsing.
- locateStateFrame() and decodeState() perform count-driven framing and validate response marker, row count, time/channel bounds, name length/model, and terminator. Incomplete schedules return a sentinel error without a partial snapshot.
- encodeTime() and encodeSchedule() serialize wire clock fields in UTC.
- SetManual uses 0x1005; Preview uses 0x1006; PushSchedule uses 0x1007 (ALL_SET) and is single-attempt. Control-response draining is best effort and is not acknowledgement validation.
- Status() copies timestamp pointers. ConnectionConnected and LastExchangeAt indicate a completed transport operation only. Acknowledgements remains false.

### Upstream behavior reused and dependencies

No upstream source files were imported or modified. Command IDs, channel order, framing, response marker/terminator, row layout, name bound, UTC clock behavior, and the 0-24 row parser were checked against arduino/src/K7Lamp.cpp and pc-bridge/internal/k7tcp/client.go. The task 05 simulator README was used as provisional fixture documentation, not evidence of physical lamp behavior. No Go module dependency was added.

## 3. Files Created and Modified

The remediation changed only the assigned transport path and this report. No files were deleted, and no files owned by another workstream were modified.

| File | Change and purpose |
| --- | --- |
| docker-controller/internal/transport/protocol.go | Bounded response parsing, 0-24 row handling, ErrIncompleteSchedule, variable name lengths, response filler handling, validation, and UTC payload encoding. |
| docker-controller/internal/transport/transport.go | Cancellable command ownership, independent status snapshots, socket-close cancellation, deadline normalization, bounded frame scanning, and parse/error status ordering. Existing methods, retries, and ACK confidence semantics are preserved. |
| docker-controller/internal/transport/transport_test.go | Regression coverage for cancellation races, blocked-read status, canceled queued work, row/name bounds, malformed and oversized responses, echo/prefix handling, UTC payloads, and status snapshot isolation; retains original tests. |
| docs/docker-controller/implementation/01-transport.md | This implementation and remediation handover report. |

Original implementation commit: 9ef0b52e9537c59191f363edea8f819b04543cc0. Remediation source commit: 1b5044e3eb9f46ff432907071bbf0df7246856e6. This report update is committed separately after the source change.

## 4. Requirements Traceability

| Assigned requirement | Status | Implementation and supporting tests | Remaining limitation |
| --- | --- | --- | --- |
| Keep Status() fast and independent of blocked network operations | Satisfied | Separate statusMu; TestReadStateReturnsIncompleteScheduleWithoutBlockingStatus | No application-wide status aggregator here. |
| Return independent status snapshots | Satisfied | Timestamp pointers copied in Transport.Status; TestStatusSnapshotDoesNotExposeMutableTimestamps | Status remains transport-only. |
| Acquire command ownership cancellably and serialize complete operations | Satisfied | Transport.execute; TestCanceledQueuedCommandDoesNotReachLamp and TestConcurrentCommandsAreSerializedAndReportNoAckConfidence | Token channel does not promise FIFO fairness. |
| Ensure cancellation interrupts sockets and cannot be overwritten by later deadlines | Satisfied | interruptOnCancel, preferContextError; TestReadStateCancellationReleasesCommandOwner, TestReadStateDeadlineCancellationIsNotOverwritten, TestReadStateDeadlineReturnsOfflineError | OS scheduling still applies; context error precedence is explicit. |
| Parse bounded response frames with 0-24 rows and 0-11 name bytes | Satisfied | readStateFrame, locateStateFrame, decodeState; TestDecodeStateAcceptsEveryBoundedScheduleRowCount, TestDecodeStateAcceptsVariableBoundedModelNameLengths, TestReadStateRejectsOversizedResponsePrefix | Physical echo content and firmware variants are unverified. |
| Reject malformed, oversized, truncated, and invalid bounded data | Satisfied | TestDecodeStateAndRejectMalformedFrames and stream tests for fragmented/coalesced, arbitrary prefixes, and oversized prefix | Stream truncation is bounded by response timeout; no physical lamp is available for validation. |
| Return ErrIncompleteSchedule for fewer than 24 rows and no partial snapshot | Satisfied | decodeState and ReadState; row-count and incomplete-read tests | Caller-side persistence preservation remains for application assembly/task 05. |
| Serialize clock fields as UTC | Satisfied | encodeTime, encodeSchedule; TestClockAndSchedulePayloadsUseUTC | Lamp timezone interpretation is hardware-unverified; UTC follows ESP32 source. |
| Preserve command/terminator validation without inventing ACK semantics | Satisfied | Outgoing 0x1008 asserted by TCP servers; response marker and terminator validated; Acknowledgements remains false | Response bytes 2-3 are upstream filler, not a response command. Control bytes are discarded. |
| Preserve bounded retries; never retry ALL_SET | Satisfied | execute, PushSchedule; TestRetryBoundedAndStatusOffline, TestPushScheduleUsesSingleAttemptAndScheduleCommand | A failed socket cannot prove whether the lamp received a write. |
| Add required race and regression tests | Satisfied | Named tests above and full package suite | Shared task 05 consumer/simulator tests are pending integration. |
| Respect workstream ownership and avoid hardware access | Satisfied | Diff is limited to transport files and this report; no hardware was contacted | None. |

## 5. Interface Contracts

Transport implements the approved contracts.Lamp interface without changing shared contracts. It consumes domain.Channels, the fixed 24-row domain.Schedule, contracts.LampMode, domain.LampSnapshot, and contracts.TransportStatus. ReadState returns a zero snapshot with an error satisfying errors.Is(err, contracts.ErrIncompleteSchedule) when a valid response contains fewer than 24 rows.

transport.Config contains Host, Port, SourceIP, ConnectTimeout, ReadTimeout, WriteTimeout, RetryAttempts, and RetryBackoff. Defaults align with shared configuration: lamp 192.168.4.1:8266, connect 500ms, response 5s, write 2s, retry count 2, initial backoff 100ms. Application assembly must map internal/config.Config into this struct. This package does not configure host Wi-Fi, routing, or interfaces.

Transport failures update LastError and disconnected state. A complete TCP state response updates connection/exchange status even if state parsing fails; parse errors are returned and copied into LastError while the transport remains connected. A canceled queued call returns before touching the network. A successful write or short response drain is not an acknowledgement and never marks ACK confidence true.

There are no shared-contract deviations. Callers must honor ErrIncompleteSchedule by preserving the last valid persisted schedule and not replacing it with a fabricated or partial snapshot. Runtime assembly must trigger later operations and reconcile current desired output after connectivity returns. This package has no background reconnect loop or transient-output coalescing queue.

## 6. Testing and Validation

### Tests implemented

Tests cover command framing and channel order; valid and malformed response decoding; filler bytes; row counts 0-24; variable model-name lengths 0-11; invalid row times, channels, and models; fragmented and coalesced responses; no echo and unverified echo prefixes; bounded oversized prefixes; context cancellation and deadline races; blocked-read status; canceled queued commands; command serialization; UTC time and schedule fields; source binding; config; bounded retry behavior; single-attempt ALL_SET; independent status snapshots; and ACK confidence remaining false.

### Toolchain and exact validation commands

Validation used Go 1.27.5 on darwin/arm64 (the module declares Go 1.22). Commands were run from the module directory unless stated otherwise.

| Command | Result |
| --- | --- |
| gofmt -w internal/transport | Passed; formatted assigned Go files. |
| go test ./internal/transport | Passed: 56 checks in the transport package. |
| go test -race -count=5 ./internal/transport -run 'TestReadStateCancellationReleasesCommandOwner&#124;TestReadStateHandlesFragmentedTCPResponse&#124;TestConcurrentCommandsAreSerializedAndReportNoAckConfidence' | Passed: 15 test executions. |
| go test -race -count=25 ./internal/transport -run 'TestReadStateDeadlineCancellationIsNotOverwritten' | Passed: 25 test executions. |
| go test -race ./... | Passed: 80 tests/checks across four controller packages; contracts has no test files. |
| make check (repository root) | Passed: formatting check, go vet ./..., go test ./..., and go build ./.... |
| make test-race (repository root) | Passed: race tests for all controller packages. |
| git diff --check | Passed after final report and source changes. |

During development, a race run once observed a socket timeout instead of context.DeadlineExceeded at the context deadline. preferContextError() now resolves that boundary in favor of the caller context, and the 25-run regression plus final full race suite passed. A lock imbalance found by a focused test was corrected before final validation. No tests were skipped in the final commands.

### Untested scenarios and hardware requirements

The shared task 05 simulator was not executable from this worktree; local TCP servers and synthetic response frames were used. No physical lamp validation was performed. Before claiming device compatibility, validate Mini/Pro identities, real echo/preamble behavior, row counts/name lengths, response timing, and command effects against the shared simulator and separately approved hardware. Do not infer ACK semantics from the provisional fixture.

## 7. Architectural Decisions

| Decision | Rationale and alternatives | Trade-off or assumption |
| --- | --- | --- |
| Separate command-owner token and status lock | Status must not wait behind network I/O; context-selectable token allows queued calls to cancel. A single mutex could not satisfy both. | The token is serialized but not FIFO. |
| Close the socket on context cancellation | Reliably interrupts blocked reads and writes without racing by resetting a later deadline. | A canceled operation may report cancellation even if bytes were just written; no acknowledgement is inferred. |
| Bound stream search to 32 bytes before a frame and one maximum frame | Matches upstream readers' bounded echo consumption and caps memory/work. Searching arbitrary TCP chunks would lose coalesced response bytes. | The physical echo is undocumented; 32 bytes is based on upstream reader behavior, not hardware evidence. |
| Use count-driven row parsing and return the shared incomplete sentinel | Upstream accepts up to 24 rows, while shared domain state requires exactly 24. Returning a partial domain schedule would invite accidental persistence. | Caller must preserve stored data on the sentinel error. |
| Ignore state response bytes 2-3 | ESP32 and PC Bridge decoders skip them; simulator uses zero filler. Treating them as a response command was unsupported. | Outgoing command ID remains encoded and checked in request fixtures. |
| Convert explicit times to UTC | Matches ESP32 clock-sync and schedule-write behavior, regardless of Go caller location. | Lamp-side timezone behavior has not been verified on hardware. |
| Parse within command ownership; keep parse error separate from transport success | Prevents status races and prevents malformed state from causing blind TCP retries. | A complete transport exchange can have connected status with a parse LastError. |
| Keep ALL_SET single-attempt and ACK confidence false | Command may persist lamp storage; neither source defines a verified acknowledgement schema. | Recovery/reconciliation must be decided by the application, not automatic schedule replay. |

No architecture, language, dependency, or shared-interface deviation was introduced.

## 8. Known Limitations and Technical Debt

- The actual lamp echo bytes and frame timing remain undocumented. The production parser searches for AB AA in a bounded 32-byte preamble; the historical AB AA K7Pro BB text is only a provisional test fixture.
- The task 05 simulator/consumer suite has not been run against this branch. The approved merge plan requires simulator coverage before integration acceptance.
- The domain contract requires exactly 24 rows; shorter lamp responses return ErrIncompleteSchedule. Application code must preserve the last valid persisted schedule.
- The decoder recognizes names containing K7Mini or K7Pro; additional firmware name variants are not known.
- The transport does not run a background reconnect worker, perform output reconciliation, coalesce queued transient outputs, persist configuration, or provide structured application logging.
- Successful TCP operations are not lamp acknowledgements. Acknowledgements remains false and acknowledged output is unavailable.
- No physical lamp was contacted; protocol, output behavior, and firmware variant compatibility remain unverified.
- Runtime validation used Go 1.27.5. Go 1.22 runtime execution was previously blocked by a local macOS loader error (missing LC_UUID); this remediation does not claim a Go 1.22 runtime test.

## 9. Integration Handover

1. Follow docs/docker-controller/integration/merge-plan.md: transport is merge order 1, after the common remediation baseline. This branch replayed the approved Phase 0.6 and coordinator baseline changes; it does not merge or push other workstream branches.
2. Before integration acceptance, run the task 05 simulator consumer tests against this transport. Include successful, fragmented/coalesced, malformed, delayed, partial, timeout, refusal, disconnect, and recovery cases. Preserve unknown ACK semantics in fixtures.
3. In application assembly, map K7_CONNECT_TIMEOUT (500 ms) to dial and K7_RESPONSE_TIMEOUT (5 s) to the complete read-state operation. Keep write timeout at 2 s and best-effort control drain at 150 ms.
4. On ErrIncompleteSchedule, preserve persisted 24-row schedule state; do not save or expose the zero error snapshot as a valid schedule.
5. Compose the transport with the single reconciler. After reconnect, calculate current desired output and reconcile it; do not replay stale commands. Keep ALL_SET for intentional schedule persistence only.
6. Expose transport connection, last error, and last operation as transport evidence only. Keep acknowledged output unknown unless a documented protocol acknowledgement is established.
7. Ownership is limited to docker-controller/internal/transport/** plus this report. No direct source overlap with other workstreams is expected. The transport branch is reviewed before task 05 consumer and sequential task 06 assembly gates; no merge conflict is known.

**Outstanding integration blocker:** shared task 05 simulator coverage is required by the approved merge plan and has not been run. Hardware validation is separately gated and unauthorized in this task. There is no blocker to continuing independent integration work while that simulator check is prepared.

## 10. Git Information

- Assigned branch: docker/transport
- Original scaffold baseline: 3ea41f0d7b98657ce9ebcae2c6ec4499a31629a8
- Approved Phase 0.6 source commit: 0f39ab107ac37b45c1dcce724c2302b6f32b46d2, replayed locally as 74679fd
- Approved coordinator baseline: 8ddce9968ec732cfeaff92065b4a719b525a7bc3, replayed locally as fac2b32
- Existing implementation/report commits: 9ef0b52e9537c59191f363edea8f819b04543cc0 and 9e18a57ca590ee3cc850318f7d9ea3462e8e0493
- Remediation source commit: 1b5044e3eb9f46ff432907071bbf0df7246856e6
- Backup ref created before baseline replay: backup/docker-transport-pre-contract-sync at 9e18a57ca590ee3cc850318f7d9ea3462e8e0493
- No workstream branch was merged and no changes were pushed.

## 11. Acceptance Criteria

| Acceptance criterion | Assessment | Evidence |
| --- | --- | --- |
| Branch includes the approved Phase 0.6 and remediation baseline before transport changes | Satisfied | 74679fd and fac2b32 replay the approved 0f39ab1 and 8ddce99 changes after the original implementation/report commits. |
| Status is responsive during blocked network operations and returns independent snapshots | Satisfied | Separate lock and copied timestamp pointers; blocked-read and pointer-isolation regression tests pass. |
| Command serialization is cancellable; canceled queued work never reaches the lamp | Satisfied | Token acquisition selects on ctx.Done(); TestCanceledQueuedCommandDoesNotReachLamp and repeated command serialization race tests pass. |
| Cancellation interrupts socket I/O and deadline races return the caller context error | Satisfied | Socket-close callback, deadline normalization; TestReadStateCancellationReleasesCommandOwner and 25-run deadline race test pass. |
| State parser handles bounded 0-24 rows and up to 11 name bytes, validating marker/terminator and rejecting malformed, oversized, and truncated data | Satisfied | Count/name/malformed/stream tests pass; outgoing request fixture checks command 0x1008. Physical echo remains unverified. |
| Fewer than 24 rows return ErrIncompleteSchedule without a partial snapshot | Satisfied | Row-count and read tests assert sentinel identity and zero snapshot. Application persistence preservation remains downstream. |
| Clock and ALL_SET time fields use UTC | Satisfied | Non-UTC input regression covers both encoded payloads. |
| Transport status does not claim an acknowledgement; ALL_SET is not retried | Satisfied | Status/ACK and single-attempt schedule tests pass. |
| Targeted repeated race tests, full race suite, make check, and make test-race pass | Satisfied | Exact final commands and results are recorded in Section 6. |
| Shared simulator coverage and physical hardware verification | Partially satisfied | Local mock TCP coverage passes; shared simulator gate remains outstanding. Hardware verification is outside this task and was not performed. |

## 12. Final Assessment

**Remediation status: Complete. Overall transport workstream status: Partially Complete pending integration evidence.** The assigned code defects are resolved, regression tests pass under race instrumentation, and required build/check targets pass. The branch is ready for integration review under the approved transport-first order.

The remaining gate is to run the task 05 shared simulator consumer suite against this branch and verify caller behavior for ErrIncompleteSchedule. Physical lamp behavior remains explicitly unverified; no ACK or hardware compatibility claim is made. Do not merge or push this branch as part of the transport remediation task.

## 13. RC4 AMD64 candidate evidence

RC4 runtime source is `6c9eb4e5400bbeeb809579afbb41586780318306`. The native VM 111 build used the pinned Dockerfile. The final OCI archive includes SBOM and provenance attesting to the AMD64 manifest.

| Identity | Digest |
| --- | --- |
| OCI archive SHA-256 | `4308b6ad006d2e08cd9d803a7e6e23ce44304fb2c79910dc90821245de47889a` |
| BuildKit image index | `sha256:82e39b59dfddd6645cf28c284cf8d6509c40942d6d86f62b9c64b600a87cf0b2` |
| AMD64 image manifest | `sha256:08e51b1ad21446b689fbc9d75b835cb2f387e64739b50d4ee4752f27e90eef3f` |
| AMD64 image config | `sha256:5c69fa57f4359ccaec94e6104e93bbf5bc0f6cd94467034e8edc9a86941e5563` |

- Focused Go transport tests, `make check`, and `make test-race` passed. The Docker-dependent build-context test skipped locally and passed on VM 111. Private loopback replay through the production transport accepted the actual response with fragmented and coalesced delivery. It recovered the complete logical name, Auto mode, all six manual channel values and all 24 schedule rows.
- The initial archive build used an extraction umask that made packaged assets unreadable to UID 10001. The isolated smoke test caught this. Re-extracting the same Git archive with preserved file modes inside the private build directory produced the final archive above. The exact final manifest passed standalone HTTPS startup, Docker and CLI health checks, liveness, readiness with the lamp endpoint unavailable, and graceful shutdown. The smoke container used Docker network mode `none`.
- Trivy 0.77.0 scanned an isolated OCI layout derived from the verified AMD64 manifest and reported the matching config digest. It found zero vulnerabilities and zero secrets using DB v2 updated 2026-12-13 at 13:00:50 UTC. The HIGH/CRITICAL policy passed. Keep the final scan and runtime logs with the RC4 archive.
- RC3 artifacts remain separate. Earlier evidence for unchanged automation, API and UI behavior, storage, host networking, and startup configuration remains applicable to those implementations. RC3 image identities, image scans, and read-state compatibility results remain specific to RC3. RC4 supersedes them for the new AMD64 artifact and corrected receive path.
- RC4 was initially staged for isolated use on VM 111. Before unattended operation, verify supervised physical read and backup, then separately authorize output acknowledgement, disconnect/recovery and automation checks on the physical lamp. A public release still needs release-time scanning of its exact artifacts, AMD64 deployment acceptance and completion of the applicable gates. ARM64 build, exact-image scan and runtime verification are deferred. Start with one separately authorized A0 read using the dedicated read-only runner. The production controller can reconcile lighting after a read and must remain stopped during A0.

The subsequent [RC4 physical handover](../reports/audit/35-rc4-physical-handover.md) records the completed A0, supervised RC4 read and first end-to-end Maintenance test.

### RC4 physical response evidence

The K7 Pro IV returned the same four-byte stream, `AB AA A5 A1`, after both
captured Hand commands during the supervised Maintenance test. The requested
channel values differed. These captures establish the observed bytes and their
ordering. They do not establish message boundaries, command acceptance, or
applied output. The operator separately observed the Maintenance light and
its restoration. A later READ_ALL reported all 24 original rows and Manual
mode with zero manual values. The test did not establish the lamp's behavior
across a power cycle.
