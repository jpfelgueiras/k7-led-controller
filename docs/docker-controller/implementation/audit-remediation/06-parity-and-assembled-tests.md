# Audit Remediation 06 — Test Evidence

## Scope and provenance

Added a six-case production-evaluator corpus at `docker-controller/testdata/audit/automation-parity.json` and a consumer test in `docker-controller/tests/audit/parity_test.go`. The corpus covers K7 Mini and Pro at midnight and the final minute, Mini schedule-shift plus acclimation, and the Pro siesta → master → lunar combination. Each case cites the exact ESP32 source/formula used. The existing three-case golden consumer remains untouched.

Added `docker-controller/tests/audit/security_modes_test.go` to exercise API construction and reject unauthenticated mutations under standalone HTTPS, trusted-proxy HTTPS, and loopback development mode. It also checks missing TLS, missing trusted-proxy CIDRs and a non-loopback development bind fail closed, while liveness remains available from the local peer.

Added `docker-controller/tests/audit/transport_cancellation_test.go`. It drives the production TCP transport against a loopback peer that reads a command and provides no application response, then verifies context cancellation is bounded and status does not promote a write/drain into verified acknowledgement. This does not claim that a real lamp applied or acknowledged the write.

## Existing assembled coverage

The baseline already contains permanent package/consumer regressions covering the requested application and HTTP scenarios, including blocked transport responsiveness, offline unknown output, Preview eligibility/cancellation and mode races, clock invalidation and recovery, model mismatch and reconciliation, persistence failure, restart/expiry, stale-generation suppression, and production transport malformed/partial/disconnect/recovery cases. These tests are owned by their respective workstreams and remain unchanged. `go test -list` was used to verify the relevant named cases; consumer and owner package suites were executed below.

## Browser coverage blocker

No browser automation framework or browser runner is present in this worktree. The requirement for permanent desktop/mobile DOM acceptance tests cannot be met with Go HTTP consumer tests, which only verify the canonical assets are served and status/API responses. I did not add an unapproved framework. Coordinator decision is required to approve a browser runner (for example Playwright) or to accept a manual browser procedure as a documented interim gap. Consequently C-24's browser-specific unknown/unacknowledged rendering, Mini/Pro preference application, Preview UI lifetime/cancellation and ESP32/PC Bridge regression assertions remain open.

## Commands and results

- `go test -v ./tests/audit` — passed; six fixture subtests, six security-mode/configuration cases, and the production transport cancellation case.
- `go test -count=1 ./tests/consumers ./tests/simulator ./internal/app ./internal/api ./internal/transport` — passed, 401 tests across five packages.
- `go test -count=1 ./...` — failed only at existing `cmd/k7-controller` test `TestProcessOfflineStartupPersistentScheduleAndGracefulRestart`; its unauthenticated `/api/controller/status` poll never observes the expected status after the API became authenticated. Reproduced by `go test -count=1 -v ./cmd/k7-controller`. The test is outside this task's ownership and was not changed.
- `go test -race -count=1 ./...` — same existing `cmd/k7-controller` failure; all other package tests passed (542 passed, 1 skipped in the aggregate runner output).

No hardware, native lamp, container image, or real acknowledgement behavior was tested. Full feature parity and C-24 browser acceptance remain unverified.
