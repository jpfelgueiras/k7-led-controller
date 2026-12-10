# Remediation 01 — Make Lamp Transport Cancellation and Framing Reliable

## Original workstream

Workstream 01 — Linux Lamp Transport, branch `docker/transport`.

## Blocker and root cause

The cancellation race test fails reproducibly. `Transport.execute()` holds one mutex across socket I/O and `Status()` takes the same mutex, so status reads can block behind a lamp timeout. Mutex acquisition is not cancellable. A cancellation callback can also set an immediate socket deadline before later code overwrites it. The state reader reads a fixed 24-row/11-byte-name frame although ESP32 and PC Bridge consume the advertised row count up to 24 and allow variable received name length. Time serialization uses the caller's local offset, while ESP32 sync and `ALL_SET` serialize UTC fields.

## Required baseline commit

Start from transport tip `9e18a57ca590ee3cc850318f7d9ea3462e8e0493`. Verify `git rev-parse feature/docker-controller` equals the baseline hash reported by the coordinator; cherry-pick `0f39ab107ac37b45c1dcce724c2302b6f32b46d2`, then `feature/docker-controller`, before coding. Preserve every prior commit. Do not copy or merge other workstream implementation branches.

## File ownership

Own only `docker-controller/internal/transport/**`. Do not modify shared domain/contracts/config, task 05 simulator/testdata, API, packaging, upstream firmware/PC Bridge/Android, or shared UI. Add or adjust transport package tests only within the owned path.

## Dependencies and interfaces

Implement the existing `contracts.Lamp` interface and `transport.Config`. Map connection timeout to dial; map the approved 5s response timeout to full read-state response; retain the bounded 2s write timeout and 150ms best-effort control response drain. Control response contents are not ACK evidence. `PushSchedule`/`ALL_SET` stays single-attempt. Read `interface-contracts.md`, `tasks/01-transport.md`, the transport report, `arduino/src/K7Lamp.cpp`, `pc-bridge/internal/k7tcp/client.go`, and the task 05 simulator README before changing framing.

The shared schedule has exactly 24 rows. Parse bounded count-driven response frames accepting 0–24 rows. Return an error satisfying `contracts.ErrIncompleteSchedule` for fewer than 24 rows; do not fabricate, pad, or silently discard schedule data. The caller must preserve its existing persisted configuration on this error.

## Required changes

1. Separate command ownership from status snapshot synchronization. `Status()` must remain fast while a socket operation or retry is in progress.
2. Make command-owner acquisition cancellable. Ensure cancellation cannot be followed by a newly-installed later socket deadline that defeats cancellation.
3. Parse a bounded state response from its count and terminator, accepting up to 24 rows at the protocol layer and up to 11 available model-name bytes. Preserve marker, command and terminator validation; do not treat provisional echo text as hardware evidence.
4. For fewer than 24 rows, consume and validate the bounded frame, return an error satisfying `contracts.ErrIncompleteSchedule`, and do not claim a complete `LampSnapshot`.
5. Normalize UTC fields in `SyncClock` and `PushSchedule` payloads to match ESP32 behavior. Add explicit non-UTC input tests.
6. Keep `connected`/`LastExchangeAt` semantics at transport-operation level, keep ACK confidence false, and expose parse/command errors without presenting a write as acknowledged output.

## Testing requirements

- Run `gofmt` on owned Go files.
- Run `go test -race -count=5 ./internal/transport -run 'TestReadStateCancellationReleasesCommandOwner|TestReadStateHandlesFragmentedTCPResponse|TestConcurrentCommandsAreSerializedAndReportNoAckConfidence'` from `docker-controller/`.
- Add tests that prove `Status()` returns promptly during a blocked read, a canceled queued command never touches the server, deadline cancellation is not overwritten, row counts 0–24 are bounded/parsed without invented values, truncated/oversized frames fail, and variable name lengths are handled safely.
- Add exact UTC wire-field tests for a time in a non-UTC location.
- Run `make check`, `make test-race`, and `git diff --check` from repository root.
- Use only loopback mocks; do not contact physical hardware.

## Acceptance criteria

- The targeted race test passes five consecutive runs and the full race suite passes.
- `Status()` is responsive and independent of network-operation locking.
- Context cancellation releases the command owner promptly and reliably; a canceled queued command never reaches the server.
- Status snapshots return promptly during blocked transport operations.
- State reads are bounded and count-aware for 0, 1, 23, and 24 rows; incomplete schedules return the shared sentinel without padding or persistence mutation.
- UTC encoding matches ESP32 for sync and schedule writes.
- Fragmented, truncated, oversized-count, invalid-terminator and variable-name frames have deterministic tested results.
- No command, ACK schema, retry policy for `ALL_SET`, or hardware behavior is invented.
- The implementation remains within `internal/transport/**` and passes all stated checks.

## Deliverables and blocker reporting

Commit the transport-only fix on `docker/transport`, preserve earlier commits, and add an updated implementation report describing exact test commands/results and remaining protocol uncertainty. If a response-length or partial-schedule behavior cannot be implemented from source/simulator evidence, stop before guessing and report the evidence and decision needed.
