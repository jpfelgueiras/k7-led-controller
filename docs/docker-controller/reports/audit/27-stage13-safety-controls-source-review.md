# Stage 13 — Gate A safety controls source review

**Scope:** Narrow read-only review of the unchanged RC3 source candidate for controls used by the proposed Gate A procedure. This is not a parity audit or runtime execution. No tests, API calls, Docker commands, clock query or lamp communication were performed.

## Findings from source

- `docker-controller/internal/app/app.go`: Preview requires a known schedule, model-valid channel values, valid clock, connected transport and no active Feed or Maintenance; the lease is bounded to 30 seconds. Cancellation/expiry clears the lease and schedules restoration. Commands are rechecked against generation, eligibility, connectivity and lease before sending.
- Persisted Feed/Maintenance/configuration changes increment command generation and clear Preview, so stale queued preview/output work is rejected. Feed/Maintenance reject Preview.
- A configured/detected model mismatch marks output unknown and blocks output until explicit model reconciliation validates the persisted snapshot.
- Clock invalidity marks output unknown, clears Preview and blocks time-derived output. Restoration recalculates the current state; the engine does not blindly replay missed schedule points.
- Reconnect logic uses a successful complete lamp-state read to reset bounded reassertion and immediately reevaluates the current state. Source limits reassertion to at most three per minute and at least five seconds apart.
- Output write results are recorded as attempts, not ACKs. API/controller status will not claim known output or acknowledgement when semantics are not verified.
- `docker-controller/internal/transport/protocol.go` and `arduino/src/K7Lamp.cpp` agree on protocol command IDs. `0x1007` writes the persistent schedule; the proposed simulator recovery scenario must observe zero such writes.

## Safety assessment

The reviewed controls support a Gate A procedure using a complete known model-valid schedule, no active Feed/Maintenance or Preview, valid trusted time, one command owner, a short Preview lease if Preview is authorized, current-state reconciliation, and explicit unknown/unacknowledged status. No source-level defect in these specific controls was identified by this focused review.

This review does not prove runtime behavior or lamp output. It does not close C-35 or C-23; exact-RC3 kernel transition and nonzero simulator runs are separately authorized but not executed. The real V4 model map, ACK meaning, power retention and Wi-Fi route remain unverified. Any unexpected source behavior in D1/D3 is a stop and must be preserved for read-only diagnosis under D2.

## Bench-use restrictions derived from source

1. Begin with a complete persisted schedule and explicitly selected `pro` model; do not depend on the lamp to initialize an unknown or mismatched configuration during a test.
2. Keep channel values within source limits, but do not equate protocol values with optical output.
3. Disable timed modifiers and Preview for the initial output/recovery sequence unless separately authorized; do not overlap Feed, Maintenance and manual control.
4. Keep each command one-at-a-time. Log a transmitted frame as attempted/unacknowledged unless raw response and physical result establish more.
5. Never infer physical channel identity from the generic six-byte order alone; compare to V4-specific OEM evidence and direct observation.
