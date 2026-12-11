# Audit Remediation 04 — UI Services and Parity Behavior

## Objective and findings
Resolve C-03, C-15, C-17, C-19 and C-32 in service adapters and canonical UI. Task 02 produces warnings and seasonal calculations; Task 04 exposes them.

## Owned paths
- docker-controller/internal/app/services.go
- docker-controller/internal/app/service_helpers.go
- New services_audit_test.go only
- shared-ui/**
Do not edit app.go, domain/automation, persistence/config, API server, Docker files, existing app tests or other platforms. Shared UI changes must remain additive.

## Dependencies and decisions
D-4 and D-7 are approved. Follow the D-7 UI-local preference contract and D-4 repeated-mode behavior. Consume Task 02 calculations and Task 03 status/error semantics. Profile quotas coordinate with Task 05 snapshot limits.

## Requirements and regression tests
- Enforce shared limits: profile name <=128 UTF-8 bytes, <=100 profiles, <=64 KiB per profile, and <=16 MiB serialized snapshot before mutation.
- Return Mini validation errors before success; do not save invalid data.
- Same-mode Feed/Maintenance start is idempotent and does not reset expiry.
- Expose warning and output-status capabilities independently of logs; do not mark unsupported functionality available.
- Render disconnected, unknown, attempted and acknowledged (only if verified) distinctly on desktop/mobile. Unknown must never look green/confirmed.
- Preserve the existing Preview request shape; default omitted duration to 10 seconds, enforce the 30-second ceiling, expose the returned lease generation/expiry, and provide explicit cancellation. UI must not display a completed/confirmed Preview as lamp actual output.
- Return real Seasonal shift. Specify channel cap/visibility behavior without applying UI preferences twice.
- Test limits/no-mutation failures, repeated starts, capabilities independent of logs, truthful unknown/unacknowledged status, warning/Seasonal values, Mini/Pro desktop/mobile local preferences applied once, Preview lease start/expiry/cancel and API compatibility, profile and backup round trips.

## Acceptance criteria
- Profile changes remain within approved storage quota.
- Invalid Mini data and persistence errors return truthful failure responses.
- Repeated same-mode start leaves expiry unchanged.
- Desktop/mobile show unknown output and connection state accurately.
- Warnings and Seasonal status match Task 02 results.
- Shared UI remains compatible with ESP32 and PC Bridge, or changes are capability-gated and tested.

## Deliverables and blockers
Deliver service/UI code, local tests and updated route/capability notes. If persistent preference schema is needed, stop for coordinator review.

Complexity: High. Validation: service tests and browser/UI compatibility; no lamp required.
