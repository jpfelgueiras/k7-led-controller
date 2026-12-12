# D-5 — Output Reconciliation and Preview Ownership

**Status:** Approved by project owner, 2026-12-11. **Scope:** command ownership and Preview behavior are implemented; independent audit and hardware output evidence remain distinct gates.

## Decision

One generation-aware application command owner serializes all lamp writes and state transitions, including time synchronization. Clock sync requires explicitly valid host-clock trust and rechecks it immediately before dispatch. Track desired, attempted, acknowledged-if-proven, and actual-known output separately. A transport write or response drain never proves ACK or actual output. Suppress only work made stale by a newer generation or a state that is actually known; use bounded retries/reassertion on defined events, never every scheduler tick and never routine persistent ALL_SET.

Preview is a serialized, cancellable, non-persistent, bounded lease (default 10 seconds, hard maximum 30 seconds per request). The backward-compatible request accepts the existing channel payload and an optional `duration_ms`; success returns an additive lease generation and expiry. `POST /api/preview/cancel` accepts that lease generation. Reject Preview unless a complete schedule is known, the configured model is valid and reconciled, the clock is valid, transport is connected, and no Feed/Maintenance override is active. Reject Mini values in unused channels before command dispatch.

A newer schedule, master/manual, model, clock, Lunar or timed-mode transition invalidates the Preview generation before applying its state. Preview never changes persisted configuration. On lease end or explicit cancellation, recompute and enqueue only the latest valid desired state. If the lamp disconnects mid-lease, invalidate it and send no restoration while disconnected; reconnect reconciles the current persistent state, never the old preview. On shutdown cancel the lease and do not send an assumed-safe command. A clock fault or model mismatch cancels Preview and withholds new output. No queued preview survives any of these transitions.

## Consequences and compatibility

This prevents stale output replay and command races but cannot ensure lamp application without protocol evidence. It preserves ESP32 transient Hand behavior and avoids routine ALL_SET. The UI sees preview expiry/cancellation and unknown output explicitly.

## Acceptance evidence

Barrier tests cover stale generations, write success without application, ACK remaining false, bounded retries, Preview timeout/cancel/disconnect/reconnect/shutdown, concurrent schedule/mode/Lunar changes, and current-state-only reconciliation.
