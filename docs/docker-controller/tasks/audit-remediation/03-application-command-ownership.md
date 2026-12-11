# Audit Remediation 03 — Application Command Ownership and Recovery

## Objective and findings
Resolve C-08, C-09, C-10, C-11, C-13 and C-18 in the application runtime.

## Owned paths
- docker-controller/internal/app/app.go
- New runtime tests only: app_runtime_audit_test.go and app_command_audit_test.go.
Do not edit services.go, helpers, API, automation/domain, persistence/config, shared UI, packaging or existing app tests.

## Dependencies and decisions
Requires Task 02 clock/model contracts and approved D-4/D-5. Coordinate storage error/readiness semantics with Task 05. Propose status schema changes to coordinator before editing.

## Requirements and regression tests
- Separate desired, attempted, ACK evidence and actual-output knowledge. An attempt alone never establishes matching known output.
- Serialize every lamp write, including transitions and finite preview operations; every queued result carries the generation of its evaluated snapshot.
- Drop stale operations at dispatch and reconcile latest state after success, timeout or reconnect without replaying missed ticks.
- Give output-unknown state a bounded reassert/recovery policy; do not send every tick or claim ACK.
- On model mismatch, preserve the saved schedule and stop model-dependent output until explicit resolution.
- Detect clock discontinuities, invalidate cached deadlines and apply approved timed-mode semantics.
- Keep in-memory health/status responsive during blocked transport work.
- Propagate persistence failures consistently and leave prior snapshot intact.
- Test competing Lunar/preview/mode/schedule actions, no-apply transport, incomplete-read recovery, bounded retry, model mismatch, clock steps, timed expiry, failing store, readiness recovery and stale-command suppression.

## Acceptance criteria
- No stale one-shot or preview is sent after a newer state generation.
- No command is suppressed solely because an unacknowledged write was attempted.
- Reassertions are bounded and transport writes remain serialized.
- The prior schedule is preserved on ErrIncompleteSchedule and model mismatch.
- Health/status stays responsive under blocked I/O; tests, vet and race checks pass.

## Deliverables and blockers
Deliver app changes, new runtime tests, transition notes and exact evidence. If safe output policy cannot be established from approved contracts, stop for a decision; do not contact a lamp.

Complexity: High. Validation: fake clock/store/lamp and extended loopback simulator.
