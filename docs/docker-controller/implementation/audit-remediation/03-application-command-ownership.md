# Task 03 — Application Command Ownership and Recovery

## Implemented

- Missing clock validation is surfaced as `ClockUnknown`; invalid/unknown status blocks time-derived evaluation while the process, health and local status remain available. Clock validity recovery triggers a current-state evaluation. Large wall/monotonic deltas invalidate transient Preview and make output unknown.
- Model mismatch is exposed and blocks evaluation/dispatch. Lamp reads preserve the saved schedule; `ReconcileModel` is the explicit, validating recovery boundary.
- Timed mode startup preserves and suspends the persisted mode when clock trust is unavailable. Runtime deadlines use monotonic time; a validated clock resumes only the remaining wall-expiry duration and immediately expires an already-past mode.
- App-owned scheduled output queue items carry the snapshot generation used for evaluation. Dispatch drops stale, ineligible or disconnected work. Writes leave output unknown and do not infer ACK evidence. Reassertion is event triggered and capped at three attempts per minute with a five-second minimum interval.
- Added finite Preview app primitives (10 second default, 30 second maximum), eligibility checks, lease cancellation/expiry, state/clock/disconnect/shutdown invalidation, and generation-checked dispatch. Lunar activation is cleared and persisted when its eligibility probe no longer returns a Lunar output.
- Snapshot validation precedes store writes. Failed writes preserve the in-memory snapshot and set persistence readiness to failed; a later successful write restores persistence readiness.
- Incomplete lamp reads now force immediate evaluation from the saved schedule after marking output unknown; an unknown schedule remains ineligible. Timed-mode deadline refreshes on any kind/expiry change, while same-mode updates preserve an existing deadline. Preview lease validation/creation is serialized with persisted state mutations, and cancellation queues restoration even when its HTTP context is canceled.
- A successful disconnected-to-connected lamp read resets the bounded reassert limiter once, giving the current desired output an immediate reconciliation opportunity. Ordinary reads while connected do not reset it. Added both limiter behavior coverage and a production TCP simulator recovery regression using an advancing trusted clock.
- Added audit tests for clock withholding/recovery, missing-validator status, Preview bounds/cancel and concurrent state transition, mismatch/reconciliation, unknown output evidence, monotonic expiry and invalid-start suspension, timed-mode switching, incomplete reads, Lunar eligibility clearing, queue generation, bounded reassertion, persistence failure, and responsive health/status during blocked transport.

## Verification

Run from `docker-controller/`:

- `go test -count=1 ./internal/app -run Audit`: **passed**, 14 tests.
- `go test -count=1 ./internal/app`: **failed**, 17 legacy cases; 29 passed. The incomplete-read legacy test also fails because its helper has no trusted clock provider; this correctly prevents output and is a Task 06 fixture migration, while `TestAuditIncompleteLampReadReconcilesSavedSchedule` proves recovery with a trusted clock. Other remaining failures are timed-mode tests expecting expiry with an untrusted clock (Task 04/06), fake lamp snapshots missing the now-required model (Task 05), write-reconciliation tests assuming output with no trusted clock (Task 06), and HTTP/backup tests missing `SecurityOptions` and trusted clock wiring (Task 07). No production gate was weakened.
- `go test -race -count=1 ./internal/app`: **failed** with the same 17 legacy cases; 29 passed.
- `go test -race -count=50 ./internal/app -run 'TestAudit(Preview|Health|Transport|Model|Persistence|Clock|Expired|Queued|Timed|Incomplete|Stale)'`: **passed**, 600 tests.
- `go test -count=1 ./internal/app -run 'TestAuditProductionTransportReconcilesAfterReconnect|TestAuditSuccessfulReconnectResetsReassertLimiterOnce'`: **passed**, 2 tests.
- `go test -race -count=1 ./internal/app -run 'TestAuditProductionTransportReconcilesAfterReconnect|TestAuditSuccessfulReconnectResetsReassertLimiterOnce'`: **passed**, 2 tests.
- `go test -count=1 ./internal/app -run Audit`: **passed**, 16 tests.
- The pre-existing `TestApplicationReconcilesThroughProductionTransportAndRecovers` was also invoked directly and **failed** in this worktree because its `newTestApplication` helper supplies no trusted clock provider; its application correctly withholds time-dependent output. The new production transport regression passes with a trusted, advancing clock. This existing test fixture migration is outside Task 03's allowed test files.
- `go vet ./...`: **passed**.
- `go build ./...`: **passed**.
- `git diff --check`: **passed** before final report update; rerun before commit.

## Ownership limits and remaining work

`services.go` still performs direct Preview and clock-sync transport calls and assigns some transition writes outside this runtime queue. API handlers also need to pass `api.SecurityOptions` through `HandlerWithSecurity`. These files are explicitly outside Task 03 ownership and must be migrated by Task 07 before the application can claim complete single-owner serialization or secure HTTP assembly. Legacy tests outside the two new audit test files require their owning tasks to migrate them. There is no physical lamp communication or hardware verification in this task.
