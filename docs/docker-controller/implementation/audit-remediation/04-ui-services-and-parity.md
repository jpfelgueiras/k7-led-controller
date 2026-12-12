# Task 04 — UI and service parity remediation

## Scope and evidence

This task updates the Docker application service layer and the two shared browser clients. The implementation uses the ESP32 and PC Bridge only as compatibility references; it does not claim physical lamp parity. Production changes are limited to:

- `docker-controller/internal/app/services.go`
- `docker-controller/internal/app/service_helpers.go`
- `shared-ui/index.html` (desktop)
- `shared-ui/mobile.html` (mobile)

Regression coverage is in the new `docker-controller/internal/app/services_audit_test.go`. Existing test files were not edited.

## Changes

### Service behavior

- `Application.automationInput` now carries the validated `ClockStatus` into the automation engine. Seasonal, Lunar, Acclimation, and Siesta status responses report unavailable state and the clock fault when time is unknown or invalid; they do not present fallback numeric values as current. Lunar transitions are rejected while time is untrusted. Backup restore retains the imported state and defers a Lunar one-shot until the clock is valid.
- Config model changes require `reconcile:true`, validate the complete candidate snapshot, and call `Application.ReconcileModel`. A backup whose model differs from the configured model is rejected; the operator can explicitly reconcile first. Empty optional profile schedules remain accepted for legacy backup compatibility; nonempty schedule and manual channel data are validated against the configured model.
- Profile validation enforces 128 UTF-8 bytes per name, at most 100 profiles, 64 KiB per profile, and 16 MiB per serialized snapshot. Service-owned snapshot writes validate these quotas before persistence. Request validation errors and storage failures are reported through distinct API error classes.
- Repeating an active Feed or Maintenance start does not save a new expiry or queue another output. Timed-mode status uses the application’s active/inactive/suspended state. Suspended status has no `active` boolean, and the service does not derive a remaining countdown from wall time.
- Output status separates desired target from attempted output. A target is exposed only when the schedule, clock, model reconciliation, and current evaluation permit it. Physical output remains `unknown:true`, `actual_known:false`, `actual:null`, `acknowledged:false`; the compatibility field `last_write_ok` stays false until a verified lamp acknowledgement exists.
- Warning, output-status, and controller-status capabilities are independent of logs. Status and health reads do not perform lamp I/O.
- Preview commands validate model channel data and optional lease duration, then delegate to `Application.Preview` and `Application.CancelPreview`. Preview uses a bounded 10-second lease in the UI and never persists a schedule on stop.

### Shared browser clients

- Both clients obtain `/auth/csrf` before protected requests, keep the CSRF token in memory, attach `X-CSRF-Token` to mutations, show a password form on HTTP 401, and expose logout. Passwords and tokens are not stored in browser storage. A missing auth route permits legacy operation only after `/api/capabilities` identifies ESP32 or PC Bridge; unknown platforms and Docker auth misconfiguration block protected access.
- Both clients gate warnings and output status on their own capabilities. Desired output is shown as unverified/estimated unless actual output is explicitly marked known and acknowledged. Green is reserved for verified actual output; failed/disconnected attempts are red; otherwise status remains pending or estimated.
- Channel caps and visibility are browser-local, stored per model under local-storage preferences, synchronized across tabs, and applied once before a schedule/manual/Preview request. They are excluded from profile save payloads and ignored when loading legacy profile cap fields. Mobile now has visibility controls matching desktop.
- Docker model selection asks for explicit confirmation and sends `{device, reconcile:true}`. Cross-model profiles are rejected in both clients.
- Feed/Maintenance suspended states and time-dependent UI labels show unavailable/suspended explicitly. The clients do not turn missing countdowns or clock-dependent values into zero.

## Contract and integration gaps

- At this task's implementation commit, the service and both UIs used `/api/preview/cancel`, but the route was still pending coordinator integration. The route and generation-response regression were subsequently integrated in commit `ddbe8bc`. Current API tests verify stale generations return `cancelled:false`; the browser suite covers cancellation before and after a mocked lease response. Successful live Preview remains gated by clock/model/connection eligibility.
- The timed-mode DTO has no trustworthy monotonic remaining duration. This task reports `countdown_available:false` rather than computing a wall-clock countdown. A future contract change is needed if clients must show reliable remaining time while also supporting clock correction and restart recovery.
- Browser automation was outside this task's ownership. Task 06 later added and passed 12 owner-approved Playwright desktop/mobile cases covering login, CSRF, logout, preferences and Preview UI flows; successful lease issuance remains mocked and is not a lamp-output test.

## Regression coverage and verification

The new audit tests cover trusted/untrusted clock propagation and status, Mini channel and model validation, profile quotas and model data, storage-error classification, idempotent timed-mode starts, suspended timed-mode reporting, desired target versus unknown actual output, Preview lease and cancellation delegation, and empty legacy profile schedules.

Checks run from this worktree:

- `make fmt-check` — passed.
- `git diff --check` — passed.
- `go vet ./...` — passed.
- `go build ./...` — passed.
- Focused service audit tests under `go test -race` — passed (17 test cases, including subtests).
- `go test -count=1 ./internal/app` — 61 passed; four failures remain in pre-existing tests that encode behavior this task intentionally changes: cross-model backup restore (`TestRestoreMigratesESP32BackupState`) and Lunar one-shot execution without a trusted clock (`TestESP32BackupRestoreRunsLunarOneShot`, two subtests plus parent test). These fixtures need the coordinator’s approved migration.
- `make check` and `make test-race` — did not pass because they run the full pre-existing suite. In addition to the app failures above, the run reported `TestProcessOfflineStartupPersistentScheduleAndGracefulRestart` (offline startup status expectation); consumer fixture tests `TestProductionAutomationConsumesESP32GoldenFixtures` (three untrusted-clock cases) and `TestProductionAutomationLunarOneShotAndSchedulerState`; and `TestProductionAPIStaysResponsiveWhileRealTransportIsBlocked` (HTTP 503 readiness response). The separate vet and build checks passed.

## Physical lamp checks still required

No physical lamp communication was attempted. Before making a hardware parity claim, test with the supported lamp variants and record captures/observations for:

1. Detected model behavior, explicit reconciliation, Mini channel rejection, and restoration from same-model and cross-model backups.
2. The proprietary transport’s real acknowledgement semantics, whether a successful TCP exchange means the lamp applied the output, and whether the firmware can report actual channel values. Until this is established, `actual_known` must stay false.
3. Full schedule and manual output vectors across all channels, including zero and maximum values, master brightness interaction, and profile restore.
4. Preview application, expiry, explicit cancellation, and recomputation of the persisted schedule/manual/timed-mode output after cancellation or transport loss. Verify that Preview leaves persistent configuration unchanged.
5. Feed/Maintenance activation, same-mode repeated starts, stop behavior, expiry boundaries, and startup suspension with invalid time.
6. Seasonal and Lunar transitions using a trusted clock, including NTP corrections, restart recovery, and failure/recovery around each time-dependent output transition.
7. Warning and status behavior during connection loss, model mismatch, unacknowledged writes, clock fault, persistence failure, and recovery.

These checks require explicit physical-test approval and must not be inferred from simulator or unit-test results.
