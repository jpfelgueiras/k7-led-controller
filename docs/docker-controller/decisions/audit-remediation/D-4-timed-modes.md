# D-4 — Timed-Mode Clock and Restart Semantics

**Status:** Approved by project owner, 2026-12-11. **Scope:** monotonic runtime expiry, persisted wall expiry, suspension and idempotent activation are implemented and covered by tests; native Linux clock-step evidence remains open.

## Decision

Use a monotonic deadline for Feed/Maintenance expiry during one process lifetime and persist the corresponding absolute wall-clock expiry for restart recovery. A repeated activation of the already active mode is idempotent and does not extend it. Starting the other mode follows approved Feed/Maintenance exclusivity and source-derived precedence.

On startup with an invalid wall clock, preserve the persisted mode and expiry record but mark the override suspended/uncertain; do not emit timed or schedule-derived output until time is valid under D-2. Once valid, compare the original expiry to current time: clear and persist an expired mode, otherwise resume only for the remaining interval. Never restart the full duration or extend on a backward step. DST changes do not alter monotonic elapsed runtime.

## Consequences and compatibility

Same-mode idempotency matches ESP32. Monotonic runtime and clock-invalid restart suspension are documented Docker-specific persistence behavior. The UI displays active, suspended, expiry and fault distinctly.

## Acceptance evidence

Test forward/backward steps, NTP synchronization, DST, restart during an active mode, expired persisted mode, invalid startup clock, valid-clock recovery and duplicate activation. Verify exclusivity, no stale output, persisted record retention while time is invalid, and remaining-time-only resume.
