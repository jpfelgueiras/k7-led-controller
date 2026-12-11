# Task 03 — Application Command Ownership and Recovery

## Implemented

- Missing clock validation is surfaced as `ClockUnknown`; invalid/unknown status blocks time-derived evaluation while the process, health and local status remain available. Clock validity recovery triggers a current-state evaluation. Large wall/monotonic deltas invalidate transient Preview and make output unknown.
- Model mismatch is exposed and blocks evaluation/dispatch. Lamp reads preserve the saved schedule; `ReconcileModel` is the explicit, validating recovery boundary.
- Timed mode startup preserves and suspends the persisted mode when clock trust is unavailable. Runtime deadlines use monotonic time; a validated clock resumes only the remaining wall-expiry duration and immediately expires an already-past mode.
- App-owned scheduled output queue items carry the snapshot generation used for evaluation. Dispatch drops stale, ineligible or disconnected work. Writes leave output unknown and do not infer ACK evidence. Reassertion is event triggered and capped at three attempts per minute with a five-second minimum interval.
- Added finite Preview app primitives (10 second default, 30 second maximum), eligibility checks, lease cancellation/expiry, state/clock/disconnect/shutdown invalidation, and generation-checked dispatch. Lunar activation is cleared and persisted when its eligibility probe no longer returns a Lunar output.
- Snapshot validation precedes store writes. Failed writes preserve the in-memory snapshot and set persistence readiness to failed; a later successful write restores persistence readiness.
- Added audit tests for clock withholding/recovery, missing-validator status, Preview bounds/cancel, mismatch/reconciliation, unknown output evidence, monotonic expiry and invalid-start suspension, Lunar eligibility clearing, queue generation, bounded reassertion, persistence failure, and responsive health/status during blocked transport.

## Verification

Run from `docker-controller/`:

- `go test -count=1 ./internal/app -run Audit`: **passed**, 11 tests.
- `go test -count=1 ./internal/app`: **failed**, 17 legacy test cases; 26 passed. Failures are existing test assumptions requiring downstream migration: timed-mode recovery tests expect expiry with an untrusted clock (Task 04); fake lamp snapshots omit the now-required model (Task 05); write-reconciliation tests assume output with no trusted clock (Task 06); HTTP tests use `Handler()` without security options, and backup/import tests need trusted clock/security wiring (Task 07). No production gate was weakened to satisfy these tests.
- `go test -race -count=1 ./internal/app`: **failed** with the same 17 legacy cases; 26 passed.
- `go test -race -count=50 ./internal/app -run 'TestAudit(Preview|Health|Transport|Model|Persistence|Clock|Expired|Queued)'`: **passed**, 400 tests.
- `go vet ./...`: **passed**.
- `go build ./...`: **passed**.
- `git diff --check`: **passed** before report addition; rerun at commit.

## Ownership limits and remaining work

`services.go` still performs direct Preview and clock-sync transport calls and assigns some transition writes outside this runtime queue. API handlers also need to pass `api.SecurityOptions` through `HandlerWithSecurity`. These files are explicitly outside Task 03 ownership and must be migrated by Task 07 before the application can claim complete single-owner serialization or secure HTTP assembly. Legacy tests outside the two new audit test files require their owning tasks to migrate them. There is no physical lamp communication or hardware verification in this task.
