# Stage 9 — Approved Remediation Baseline and Execution Plan

## Status

The Stage 8 audit target remains `ee0e30a95f8031e2a7983aedbea152f9322695e7`. The project owner approved D-1 through D-7 and the nine-task remediation strategy. This document and the linked ADRs/contracts constitute the committed shared baseline; no individual remediation workstream has started. The Stage 8 unanimous physical-testing NO-GO remains a formal failure. Gates A–E remain NO-GO until their independent exit criteria pass.

Authoritative records:
- Findings: `reports/audit/04-consolidated-findings.md`
- Approved remediation plan: `reports/audit/05-remediation-plan.md`
- Acceptance gates: `reports/audit/06-acceptance-gates.md`
- Owner-facing approval package: `reports/audit/07-architecture-approval-package.md`
- Decision records: `decisions/audit-remediation/D-1-api-security.md` through `D-7-ui-status-preferences.md`
- Task scopes: `tasks/audit-remediation/01-*.md` through `09-*.md`

## Approved common contracts

1. **Security:** Standalone defaults to built-in HTTPS and authenticated sessions; trusted-proxy mode still authenticates in the app and trusts forwarding only from configured peer CIDRs; explicit insecure development is loopback-only, visibly reported and never a fallback.
2. **Clock:** Invalid wall time blocks new time-dependent output, preserves persistence, reports a fault, never turns the lamp off or invents an output, and resumes only by recomputing current state after time validates. Missed ticks are not replayed.
3. **Model:** A detected/configured mismatch blocks model-dependent writes and preserves data until explicit reconciliation. Model-specific channel values are rejected before persistence; no truncation/remapping.
4. **Timed modes:** Runtime expiry uses monotonic time; restart uses persisted wall expiry. Same-mode activation is idempotent. With invalid startup time, preserve and suspend the mode, report a fault, then expire or resume only remaining duration once time is trusted.
5. **Command/output:** One generation-aware owner serializes every lamp write and transition. Desired, attempted, ACKed-if-proven and actual-known states remain distinct. Preview is bounded, cancellable, non-persistent, not queued offline, and ending it recomputes current desired state.
6. **Persistence:** Validate directory owner, permissions, path type, writability and durability. Fail closed by default; no silent chmod/chown. A narrowly scoped foreign-owner override may bypass owner mismatch only.
7. **UI:** Caps/visibility remain local and are applied exactly once before push; desktop/mobile are consistent. Status/warning capabilities are separate from logs; unknown output is never presented as confirmed.

The shared compile-time contract adds clock/model/security/timed-mode status DTOs and typed Preview request/lease/cancellation. These are schema scaffolding only. Runtime enforcement belongs to the assigned tasks.

## Exclusive task ownership and merge order

Use fresh task worktrees from the committed Stage 9 baseline. Do not reuse the original five workstream branches. Keep each merge focused, retain task commits and reports, and merge only after its gate passes.

| Order | Task | Primary owned paths | Required predecessors |
|---:|---|---|---|
| 1 | 01 API access control and request bounds | `internal/api/**`, API security tests/docs | Common baseline |
| 2 | 02 time/model/automation invariants | `internal/domain/**`, `internal/automation/**` | Common baseline |
| 3 | 05 persistence and data-directory policy | `internal/persistence/**`, `internal/config/**`, package tests | Common baseline |
| 4 | 09 cross-client protocol conformance | New vectors/tests in transport and PC Bridge only | Common baseline; no codec changes |
| 5 | 03 application command ownership | `internal/app/app.go`, app-owned tests | Tasks 02 and 05 |
| 6 | 04 UI/services and parity | `internal/app/services.go`, `service_helpers.go`, helper tests, `shared-ui/**` | Tasks 02, 03 and 05 |
| 7 | 06 parity and assembled acceptance tests | New `tests/audit/**` and browser-harness paths only | Production corrections 01–05 and 09 |
| 8 | 07 container/release hardening | Dockerfile, Compose, root `.dockerignore`/Makefile, packaging tests, `cmd/**`, plus D-1-only additions to `internal/config/config.go` and a new security config test | Tasks 01, 03–05, 06 runtime config; Task 05 DATA_DIR policy remains unchanged |
| 9 | 08 native Linux/operator evidence | Networking, troubleshooting, README/runbooks/reports only | Tasks 01–07 integrated |

Tasks 01, 02, 05 and 09 can run independently after the common baseline. Task 06 may prepare fixture/browser cases early but cannot make acceptance claims until the production fixes land. Task 08 may prepare documents/protocols early but must not run lamp tests. Task 07 may prepare digest/SBOM/context/license changes independently; server/runtime configuration waits for Task 01 and the integrated executable.

Do not split Task 03’s state transitions, generation checks, clock recovery, model mismatch and reconciliation across agents: they share runtime state and must have one owner. Task 04 owns API service/UI mapping and must not edit Task 03’s `app.go`. Task 05 owns storage invariants and must not duplicate persistence in app services. Task 06 adds only new tests; it must not modify existing tests or production code.

## Validation gates between waves

### Baseline gate
- Review ADRs and shared DTOs against all nine task prompts and the findings register.
- Run `gofmt`, `make check`, `make test-race`, uncached `go test -count=1 ./...` and `go test -race -count=1 ./...`.
- Confirm only coordinator-owned contracts/docs changed, inspect all path ownership, and commit before worktrees are created.

### Component gate (Tasks 01, 02, 05, 09)
- Each task runs focused negative/boundary tests, package race tests, vet and build.
- Integrate one task at a time in the table order; after each merge run full check and race suites.
- No task may weaken unknown-output, invalid-clock, model mismatch, auth or storage failure behavior to make tests pass.

### Runtime/UI gate (Tasks 03–04)
- Injected clock and persistence failures; transition barriers for mode/Preview/reconnect/shutdown.
- Verify API error mapping/readiness, authenticated browser flows, status truthfulness and desktop/mobile behavior.
- Re-run all component consumer tests before Task 06.

### Assembled acceptance gate (Task 06)
- Permanent production simulator, automation fixture, API and browser tests.
- Offline startup, blocked-I/O health, persistence preservation, clock steps, timed-mode expiry/restart, Preview cancellation, model mismatch and stale-command suppression.
- All focused, full uncached, race, vet and build checks pass.

### Packaging/native Linux gate (Tasks 07–08)
- Exact AMD64/ARM64 image digest builds, SBOM/vulnerability scans and hardened runtime tests.
- Native Linux host network with Ethernet default route and separate lamp-facing Wi-Fi; verify HTTP LAN bind, source binding, route/firewall and recovery with simulator only.
- Documentation and rollback procedures exercised against disposable data.

### Independent audit gate
- Reviewer not authoring the fixes inspects each finding and regression test, task diffs, exact images, docs and Linux evidence.
- All High findings are closed with evidence; accepted exceptions have owner, scope and expiration.
- All Gates remain NO-GO until separately evaluated under `06-acceptance-gates.md`. This plan does not authorize hardware communication or change any gate.

## Current next action

Create fresh isolated worktrees from this committed `feature/docker-controller` baseline and record its hash in each task report before implementation begins. Do not reuse the original Stage 4–7 worktrees. No physical lamp access, release, push or image publication is authorized.
