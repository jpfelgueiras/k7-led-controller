# D-2 — Invalid Clock and Time-Dependent Output

**Status:** Approved by project owner, 2026-12-11. **Scope:** intentional Docker safety deviation; no behavior is implemented here.

## Decision

When the clock is invalid, do not calculate or send a new time-dependent lighting output. Preserve persisted configuration and the last valid schedule. Do not switch the lamp off or invent a safe output. Report a clear clock fault in controller status and diagnostics. Liveness and local API service continue; automation reports blocked/unknown. Once time passes the approved sanity checks, immediately recompute the current desired output and resume without replaying missed ticks.

Add a typed clock status to the shared status contract: validity, fault code/message suitable for operators, and last validation time. The runtime must receive explicit trust status from a host clock validator; a missing/unavailable validation signal is invalid. It must not require Internet access as a hard dependency, but must document which local host time source establishes validity and test that source on native Linux. Do not expose secrets or treat invalid time as a lamp connectivity failure. A prior write remains attempted/unknown, never actual by assumption.

## Consequences and compatibility

This avoids the current 100-percent acclimation fallback but may leave the lamp at its previous physical level; this cannot be called safe without hardware evidence. ESP32 behavior remains unchanged and is explicitly not matched for this condition. The shared UI must show the fault and unknown output.

## Acceptance evidence

Deterministic tests cover invalid startup, below-threshold time, valid boundary, forward/backward steps, NTP synchronization, timezone/DST, persisted-state preservation, no command while invalid, immediate current-state recomputation after validation, and no missed-tick replay.
