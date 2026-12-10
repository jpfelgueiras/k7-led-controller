# Task 01 — Linux Lamp Transport

## Objective and scope

Implement the Go TCP transport for one K7 Mini/Pro lamp, based on Phase 0 findings and the approved `interface-contracts.md`. Scope is packet encoding/decoding, serialized commands, deadlines, optional source-IP binding, bounded recovery and transport status. Do not implement automation, HTTP or Docker behavior.

## Required context

Read repository `AGENTS.md`, `docs/docker-controller/{architecture,feature-parity,networking,risk-assessment,interface-contracts,parallel-development}.md`, `arduino/src/K7Lamp.cpp`, `arduino/src/K7Lamp.h`, `pc-bridge/internal/k7tcp/client.go`, `pc-bridge/go.mod`, and test fixtures under `docker-controller/testdata/` if present. Inspect current Git status and branch before work.

## Assigned files and directories

Own only `docker-controller/internal/transport/**`. Add transport unit tests within that package only if they stay under this path; shared TCP simulator and shared testdata belong to task 05.

## Must not modify

Do not modify `arduino/`, `android/`, `pc-bridge/`, `shared-ui/`, root build files, `docker-controller/internal/{domain,automation,api,app,config,persistence,reconcile}/`, `docker-controller/tests/**`, packaging files or other tasks' files. Do not change approved shared interfaces without stopping for coordinator review.

## Dependencies and contracts

Requires approved contract and scaffold. Implement the consumer-facing behavior in `interface-contracts.md`: read state, transient manual/preview, mode/time/schedule operations, status, cancellation. Preserve six-channel wire order. Current firmware and Go both discard ACK content; do not report confirmed/acknowledged output without proven response semantics. The protocol is `AA A5 cmdHi cmdLo [data] BB`; read-all consumes model echo and then a response. Use only commands found in source.

The coordinator-owned `internal/config` parser resolves `K7_HOST`, `K7_PORT`, optional `K7_BIND_IP`, `K7_CONNECT_TIMEOUT` and `K7_RESPONSE_TIMEOUT`; the app passes parsed values into the transport. Do not read environment variables directly or duplicate their defaults/validation in the transport package.

## Implementation requirements

- Use Go standard library and `context.Context` for operations/deadlines.
- Serialize all operations through one command owner; do not let callers race writes/read responses.
- Distinguish hand/preview updates from persistent `ALL_SET`; never use schedule writes for routine output.
- Validate framing, bounds, channels, response lengths and decoded model/schedule rows. Return typed or classifiable errors with context.
- Bound connect/read/write timeouts and retry attempts. Retry only operations proven safe/idempotent; avoid automatic repeat of persistent writes.
- Support optional local source IP as configured; expose bind errors clearly. Do not hardcode interface names or alter host routing.
- Track last exchange, last attempt/error and ACK confidence; offline/timeouts are status, not fatal process errors.
- Coalesce only pending transient channel updates if the contract specifies a queue; never reorder a mode or persistent operation.
- Do not add a protocol command or assume an ACK format.

## Testing requirements

Add deterministic tests for framing/decoding, valid and malformed read responses, partial reads, deadlines, cancellation, command serialization, write errors and source-bind validation where feasible. Use task 05 simulator/fixtures when available. Do not access physical hardware.

## Acceptance criteria

- Valid evidence-derived protocol fixtures round-trip and malformed/truncated responses fail explicitly.
- Commands cannot overlap on a connection and cancellation/timeouts release the command owner.
- Retry is bounded; transient offline errors do not terminate a caller's process.
- No schedule persistence command is sent by routine output reconciliation path.
- Transport reports attempted vs confirmed state honestly; no invented ACK behavior.
- `gofmt` and package tests pass; report exact commands/results.

## Expected deliverables

Transport implementation and tests under the owned path; brief report listing protocol behavior reused from firmware/PC Bridge, deviations, tests, and remaining protocol/hardware unknowns. Do not commit or push.

## Blocker reporting

Stop and report if source behavior conflicts, protocol ACK/echo interpretation is ambiguous, contract signatures are insufficient, fixture data is absent, or implementation requires edits outside owned paths. Include exact source/contract references, evidence, impact, narrow options and blocked tasks. Do not probe a real lamp.
