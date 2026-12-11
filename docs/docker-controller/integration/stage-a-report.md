# Stage A — Production Consumer Test Report

## Scope

Stage A exercises the integrated transport, automation engine, HTTP API, and loopback simulator before Task 06 application assembly. It makes no claim about persistence, startup, reconciliation, shutdown, or hardware behavior.

## Tests added

- `docker-controller/tests/consumers/consumers_test.go` calls the production `transport.Transport` against the loopback simulator for 0, 1, 23, and 24 schedule rows; malformed and oversized frames; recovery after a mid-response disconnect; and a held-open read while the production API responds.
- The consumer suite runs `automation.Engine.Evaluate` against all three source-derived ESP32 fixtures, checks deterministic repeated outputs, and covers configured automatic Lunar, scheduler-derived Lunar in manual mode, and one-shot Lunar start/stop.
- The API consumer test sends real HTTP requests to the production handler for live/readiness/status, cached local state, capabilities, desktop/mobile/static assets, and the documented unavailable Wi-Fi signal route. It observes `unknown` before the first lamp attempt, `disconnected` during blocked I/O, and unknown output/false ACK confidence.
- The simulator now supports an explicit response gate, request observation, and raw read-response body injection. It remains loopback-only and emits no command acknowledgement.
- The post-integration test plan now includes the deadline-cancellation and canceled-queued-command race regressions, and points its consumer commands at the implemented package.

## Verification

Using Go 1.27.5 darwin/arm64, the following uncached Stage A command passed: `go test -count=1 ./tests/... ./internal/transport ./internal/automation ./internal/api` (282 tests across seven packages). The same packages passed under `go test -race -count=1`.

Five transport regressions—command-owner cancellation, cancellation deadline preservation, fragmented response handling, serialized command/status behavior, and canceled queued commands—passed `go test -race -count=20` (100 executions).

From the repository root, `make check`, `make test-race`, and `git diff --check` passed. The root `make check` ran vet, tests, and build; contracts has no standalone tests. Docker image execution and application-level persistence/recovery/shutdown are not part of Stage A.

## Gate result

Stage A acceptance is met for the production component consumers described above. Stage B remains required to validate the assembled application, persisted schedule retention, offline startup, current-state reconciliation, timed-mode restart recovery, and graceful shutdown. No physical lamp was contacted; source-derived fixture results are not firmware or hardware verification.
