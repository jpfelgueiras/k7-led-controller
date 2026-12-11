# Audit Remediation 03 — Application Command Ownership and Recovery

## Objective and findings
Resolve C-08, C-09, C-10, C-11, C-13 and C-18 in the application runtime.

## Owned paths
- docker-controller/internal/app/app.go
- New runtime tests only: app_runtime_audit_test.go and app_command_audit_test.go.
Do not edit services.go, helpers, API, automation/domain, persistence/config, shared UI, packaging or existing app tests.

## Dependencies and decisions
D-2 through D-5 are approved. Consume the shared ClockStatus, ModelStatus, TimedModeStatus and PreviewLease contracts; coordinate persistence failure/readiness semantics with Task 05. Any further status schema changes go to the coordinator first.

## Requirements and regression tests
- Separate desired, attempted, ACK evidence and actual-output knowledge. An attempt alone never establishes matching known output.
- Serialize every lamp write, including transitions and finite Preview; every queued result carries the generation of its evaluated snapshot.
- Preview is eligible only with known schedule, valid/reconciled model, valid clock, connected transport and no active Feed/Maintenance override. Reject Mini unused channels. Invalidate Preview before newer schedule/manual/master/model/clock/Lunar/timed-mode transitions.
- Drop stale operations at dispatch and reconcile latest state after success, timeout or reconnect without replaying missed ticks.
- Give output-unknown state a bounded reassert/recovery policy; do not send every tick or claim ACK.
- On model mismatch, preserve the saved schedule and stop model-dependent output until explicit resolution.
- Require a `ClockStatusProvider`; publish validity/fault independently of lamp state, detect wall-clock discontinuities, invalidate cached deadlines and apply approved timed-mode semantics. Do not treat clock uncertainty as lamp-off or fabricate output.
- Keep in-memory health/status responsive during blocked transport work.
- Propagate persistence failures consistently and leave prior snapshot intact.
- Test competing Lunar/Preview/mode/schedule actions, Preview cancellation and lifetime, eligibility rejection, disconnected mid-lease/reconnect/shutdown behavior, no-apply transport, incomplete-read recovery, bounded retry, model mismatch, invalid clock and NTP/DST/forward/backward time changes, timed expiry/restart, failing store/readiness recovery and stale-generation suppression.

## Acceptance criteria
- No stale one-shot or preview is sent after a newer state generation.
- No command is suppressed solely because an unacknowledged write was attempted.
- Reassertions are bounded and transport writes remain serialized.
- The prior schedule is preserved on ErrIncompleteSchedule and model mismatch.
- Health/status stays responsive under blocked I/O; tests, vet and race checks pass.

## Deliverables and blockers
Deliver app changes, new runtime tests, transition notes and exact evidence. If safe output policy cannot be established from approved contracts, stop for a decision; do not contact a lamp.

Complexity: High. Validation: fake clock/store/lamp and extended loopback simulator.
