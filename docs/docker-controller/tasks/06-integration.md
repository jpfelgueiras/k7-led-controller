# Task 06 — Application Assembly, Persistence and Reconciliation

## Objective and scope

After component workstreams are reviewed, compose the Go controller: command entry point, configuration, versioned persistence, reconciliation loop, lifecycle and health/status wiring. This is intentionally sequential and does not replace task-owned transport, automation, API or test implementations.

## Required context

Read `AGENTS.md`, all `docs/docker-controller/*.md` relevant to architecture/contracts/parallel execution, task reports and reviewed branches 01–05, `pc-bridge/cmd/k7-bridge/main.go`, `pc-bridge/internal/bridge/server.go`, `arduino/src/main.cpp`, and `arduino/src/Effects.cpp`. Inspect Git status/branch and preserve user changes. Do not begin until coordinator confirms component contracts and merge order.

## Assigned files and directories

Own only `docker-controller/cmd/**`, `docker-controller/internal/app/**`, `docker-controller/internal/config/**`, `docker-controller/internal/persistence/**`, and `docker-controller/internal/reconcile/**`. The Phase 0.6 files `internal/config/config.go` and `internal/config/config_test.go` are shared coordinator scaffolding: preserve their contract and extend them only with coordinator review. The shared `go.mod` and root build configuration are bootstrap-owned; change them only with coordinator approval. Tests colocated in task 06-owned package directories follow task 06 ownership. Task 05 exclusively owns `docker-controller/tests/**` and `docker-controller/testdata/**`; coordinate consumer/end-to-end cases with it rather than creating duplicate files.

## Must not modify

Do not edit task-owned `internal/{transport,domain,automation,api}/`, `tests/**` or `testdata/**` without owner/coordinator approval. Do not touch existing platform sources, shared UI, packaging, AGENTS or unrelated docs. No unapproved protocol/API contract changes.

## Dependencies and contracts

Requires approved contracts and reviewed outputs from tasks 01–05. Use their interfaces; do not clone calculations or protocol behavior. Persistence schema remains versioned and preserves accepted config/backup fields. Config variable names/defaults must align with `networking.md` and approved packaging. Timed modes store absolute expiry, not monotonic timestamps.

Phase 0.6 and the remediation baseline supply `internal/config` parsing/data-directory scaffolding and the exact runtime/health contract. Implement `cmd/k7-controller/main.go` at the agreed path and wire the required environment variables, exact `HTTP_HOST:HTTP_PORT` bind, health endpoints, controller status, foreground lifecycle and `k7-controller healthcheck` subcommand. Preserve the contract's distinction between liveness, readiness and lamp connection state. Health/status snapshots must be fast in-memory reads, independent of transport locks/I/O. Treat `contracts.ErrIncompleteSchedule` as a failed read and preserve the last valid persisted 24-row schedule. Map `LunarActive` and `LunarStopped` per the approved decision table.

## Implementation requirements

- Validate environment configuration at startup; invalid required values fail clearly, lamp offline does not.
- Compose a single process with graceful SIGTERM cancellation and structured `slog` output.
- Implement atomic persistence (write temp, sync/close as appropriate, rename; retain/validate backup strategy) and explicit schema migrations. Avoid unnecessary high-frequency writes.
- Reconcile one current desired output at a time; recompute after reconnect, process startup, clock step, settings change and mode expiration. Never replay stale tick history.
- Serialize all lamp commands and coalesce redundant transient outputs only when prior state is known. Unknown output remains unknown; do not equate write success with ACK.
- Expose application liveness/readiness/automation state separately from lamp status. Lamp disconnection must leave API and UI live.
- Ensure API mutations are validated, persisted with clear failure semantics and then trigger current-state recomputation.
- Wire version/build metadata and diagnostics without sensitive data.

## Testing requirements

Use task 05 simulator, fake clock and failure fakes. Test config validation, migration, atomic persistence failure behavior, signal shutdown, offline startup, reconnect/current-state reconciliation, no stale replay, no overlapping commands, coalescing and mode expiry across restart. Run `go test ./...`, `go vet ./...` and Linux build after integration; report actual results. Run Compose/image checks once task 04 is integrated. Never run physical lamp tests.

## Acceptance criteria

- Integrated service builds and starts with lamp absent, serves UI/API and reports offline status.
- `/health/live` returns 200 with the lamp absent; `/health/ready` becomes ready after local startup prerequisites pass; `/api/controller/status` reports unknown/disconnected lamp state without changing liveness/readiness.
- Restart reloads configuration and safely recomputes current desired output.
- Persistence interruption does not replace a valid state with partial JSON.
- Reconnect emits only present appropriate output, with bounded retries and no write amplification.
- Shutdown closes workers/server cleanly.
- Integrated tests/builds and docs are reviewed; unknown hardware behavior stays explicit.

## Expected deliverables

Application wiring, config/persistence/reconciliation, integration tests only in approved path, finalized setup documentation edits if assigned, and an integration report listing branches, changed files, commands/results and unresolved risks. Do not commit or push unless explicitly authorized.

## Blocker reporting

Stop if component signatures disagree, ACK semantics are asserted without evidence, safe recovery depends on unknown lamp behavior, storage schema migration risks losing user data, or implementation requires touching unowned files. Report the exact conflict, evidence, impact, choices and which workstreams are blocked; request a contract decision before proceeding.
