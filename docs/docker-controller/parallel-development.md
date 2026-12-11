# Phase 0.5 — Parallel Development Preparation

> Historical execution plan: workstreams 01–05 were integrated and Task 06 assembled on `feature/docker-controller`. Stage 8 audits at `ee0e30a95f8031e2a7983aedbea152f9322695e7` now place Gates A–E at NO-GO; no remediation has started. This file records only the original parallel setup. Current plan: `reports/audit/05-remediation-plan.md`.

## Status and boundary

Phase 0, Phase 0.5, Phase 0.6, and the remediation baseline decisions are approved. The table and ownership boundaries below describe how work was organized; all five workstreams have since been integrated and Task 06 remains coordinator-owned sequential work.

## Execution model

Use one Codex agent per workstream in an isolated Git worktree. Agents must not edit another workstream's owned paths. The coordinating agent owns the shared contracts/config, integration docs/decisions and sequential task 06. Existing worktrees were created from either scaffold commit `3ea41f0` or runtime-contract commit `0f39ab1`. Do not have agents share a worktree or rebase/merge each other's branches while implementation is active. Synchronization commands for preserving current branch tips and applying coordinator commits are in `integration/merge-plan.md`.

The Go controller should be a separate module under `docker-controller/`, following the Phase 0 proposal. Initially use only Go standard library dependencies. Do not refactor or move `pc-bridge/` packages as part of these tasks; reuse is by inspected behavior and compatible protocol/API contract unless a separately reviewed extraction is approved.

## Workstreams, boundaries and dependencies

| Workstream | Exclusive owned paths | Must not edit | Dependencies | Parallel status |
| --- | --- | --- | --- | --- |
| 01 Transport | `docker-controller/internal/transport/**` | all other `docker-controller/**`; `pc-bridge/**`; `arduino/**`; `shared-ui/**` | Contracts including `ErrIncompleteSchedule`; protocol source review | Remediate race, status lock, count framing and UTC before integration |
| 02 Automation | `docker-controller/internal/automation/**`; domain only if coordinator approves | all other `docker-controller/**`; existing platform source | Committed models/contracts, Lunar decision table, ESP32 behavior review, fixture coordination with 05 | Remediate timed intensity and Lunar coverage before integration |
| 03 Web API | `docker-controller/internal/api/**` | `cmd/**`, `internal/transport/**`, `internal/domain/**`, persistence and packaging; existing UI/platforms | `HealthProvider`; endpoint source review | Add health/status and exact route-schema coverage before integration |
| 04 Packaging | `docker-controller/Dockerfile`, `docker-controller/docker-compose.yml`, `docker-controller/.env.example`, `docker-controller/README.md`, `docker-controller/.dockerignore` | Go source, tests, existing deployment files | Config, executable and health contracts; final validation after app integration | Runtime-contract blocker resolved; ready to resume; final validation waits for 06 |
| 05 Testing | `docker-controller/tests/**`, `docker-controller/testdata/**` | production source and all other task-owned paths | Committed models/contracts and production consumers for corresponding cases | Simulator improvements can begin; consumer tests follow transport/automation/API availability |
| 06 Integration | `docker-controller/cmd/**`, `docker-controller/internal/app/**`, `docker-controller/internal/config/**`, `docker-controller/internal/persistence/**`, `docker-controller/internal/reconcile/**` | task-owned transport/domain/automation/api/test/package paths; existing platform code | 01–05 deliverables; committed contracts | Sequential assembly after remediations 01–05; task 05 owns all `tests/**`/`testdata/**` |

The ownership list is exclusive. New files outside a workstream's listed directories require coordinator approval. Shared interfaces are approved in advance and recorded in `interface-contracts.md`; if implementation requires a signature/schema change, stop and request a coordinated contract update before changing code.

### Safe parallel groups

1. **Before implementation:** from the committed bootstrap baseline plus the Phase 0.6 contract resolution, workstreams 01–05 may proceed concurrently in separate worktrees. Each uses local test doubles only where the approved contract allows them. Task 06 may prepare an integration design, but must not duplicate component implementations.
2. **Integration:** merge 01 transport, 02 automation/domain, 03 API, 05 test harness, then 06 assembly/reconciliation/persistence; merge 04 packaging after executable/config/health contracts settle. Rebuild and run full tests after each merge.
3. **Reliability pass:** sequentially resolve parity failures and protocol ambiguities. Hardware validation is a separate, explicitly authorized activity and cannot be parallelized with unapproved live lamp experiments.

## Shared working conventions

- Go module compatibility target: Go 1.22, following `pc-bridge/go.mod`. Prefer standard library only. Run checks with an available supported Go toolchain; report toolchain version when it differs.
- Format all Go with `gofmt`; use idiomatic package names, small interfaces at consumer boundaries and explicit context/deadline handling.
- Errors: return contextual errors with `%w`; never silently turn transport or persistence failures into success. API handlers map validation errors to 400, missing resources to 404, unavailable dependencies to 503 and unexpected failures to 500; do not expose internal paths or secrets.
- Concurrency: one serialized transport command owner; automation calculates desired state and never opens sockets; API handlers validate and invoke domain/application interfaces rather than mutate shared globals.
- Time: inject a clock or pass `time.Time`; do not read wall time inside pure calculations. Store timestamps with explicit UTC/offset semantics and retain configured IANA timezone for schedule interpretation.
- Logging: standard structured `log/slog` to stderr/stdout, no credentials or raw secrets. Lamp offline is a recoverable state, not process failure.
- Persistence: versioned schema and atomic replace are integration-owned. Component tasks must not invent separate on-disk formats.
- Tests: deterministic unit tests; mock TCP server and failure injection; no real lamp. Do not mark features implemented/tested beyond evidence in the test report and parity matrix.
- UI: use canonical `shared-ui/`; no edits to generated firmware/Android/PC copies. Any UI change requires separate coordination and compatibility review.
- Changes must stay within `docker-controller/` plus assigned docs/tests. No commits, pushes, releases, images or external messages without explicit authorization.

## Workstream acceptance overview

- **01:** protocol frames and decoding covered by fixtures; command serialization; deadlines; source bind; bounded retries; transient output coalescing; no fabricated ACK state.
- **02:** validated K7 Mini/Pro model; deterministic schedule/effect calculations matching identified ESP32 order; all time behavior injected; no IO or global mutable state.
- **03:** route/request/response compatibility with shared UI; injected dependencies; UI/API remains available when lamp offline; contract tests.
- **04:** reproducible minimal non-root Linux image; AMD64 baseline and ARM64 where supported; persistent `/data`; graceful foreground process, health check, configurable bind/network docs.
- **05:** simulator supports success, delay, malformed/partial frames, refusal, timeout, disconnect and reconnect; golden parity and contract test fixtures; no real lamp.
- **06:** versioned config/store, app wiring, single reconciliation loop, startup/shutdown and status reporting; only current state sent on recovery; full test/build and docs review.

## Blocker reporting

Every task prompt requires agents to stop before crossing ownership, changing shared contracts, making an undocumented protocol assumption, or sending a command to physical hardware. Report the exact file/contract, observed evidence, impact, narrow options, and which workstreams are blocked. Leave the worktree compiling where possible; do not invent a placeholder that looks production-ready.
