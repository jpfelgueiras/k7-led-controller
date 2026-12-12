# D-3 — Configured and Detected Lamp Model

**Status:** Approved by project owner, 2026-12-11. **Scope:** model validation/reconciliation controls are implemented and covered by Go tests; native Linux and physical model/channel evidence remain separate gates.

## Decision

Before any model-dependent write, compare the detected complete lamp read with the configured K7 Mini/Pro model. On mismatch, preserve schedule/configuration, stop model-dependent writes, and expose an actionable mismatch in controller status and diagnostics. Resume only after explicit model reconciliation. Reject invalid model-specific channel data before persistence at API, schedule, profile and backup boundaries. Never truncate, reinterpret or remap values.

The status contract carries configured model, detected model when available, and mismatch state. Resolution validates a complete schedule for the selected model and requires explicit user confirmation; it does not silently adopt a model or mutate stored channels.

## Consequences and compatibility

Availability may pause after lamp replacement until an operator resolves the fault. This is an additive Docker protection; ESP32 setup selects its model but has no identical runtime mismatch gate. Shared UI presents a clear fault without altering ESP32/PC Bridge routes.

## Acceptance evidence

Test Mini unused channels at every mutation/import boundary with no state change on rejection; Pro six-channel acceptance; Mini-to-Pro and Pro-to-Mini mismatch before and after restart; preservation of prior snapshots/backups; no writes while mismatched; explicit resolution required before resumed output.
