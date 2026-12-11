# Stage 9 — Architecture Decision Review and Remediation Approval Package

**Audit baseline:** `b3dbcda4d1aff8f55f1ef46d317e84170dc5cf2c` (audit target `ee0e30a95f8031e2a7983aedbea152f9322695e7`).
**Status:** D-1 through D-7 and the nine-task strategy are approved by the project owner. This package records approved decisions; remediation implementation has not started. Gates A–E remain NO-GO until their independent acceptance criteria pass.

## Executive recommendation

The project owner approved D-1 through D-7 with the clarifications in the authoritative records under ../../decisions/audit-remediation/. The coordinator has committed the shared remediation baseline before launching any task. The accepted set preserves the standalone Go controller and upstream applications while making the LAN control surface secure by default, preventing time/model ambiguity from creating new lamp output, and keeping desired, attempted, acknowledged and actual output states distinct. D-2 is an explicit Docker safety deviation from the ESP32 invalid-clock fallback and must not be introduced silently.

The nine-task strategy is approved. After the common coordinator baseline is committed, Tasks 01, 02, 05 and 09 can execute in parallel in their disjoint paths. Task 06 fixture/browser case preparation and Task 08 documentation can start independently. Task 03 runtime ownership follows domain/time and persistence contracts; Task 04 services/UI follows Tasks 02–03 and storage semantics; Task 06 acceptance follows production corrections; Task 07 final packaging follows security/config and runtime changes; Task 08 native Linux evidence follows integrated packaging.

**Current gates remain NO-GO:** A isolated bench; B supervised stocked aquarium; C unattended deployment; D public release; E full ESP32 parity. The minimum bench remediation is specified below. Passing it would still require a fresh independent review and separate explicit authorization before any lamp contact.

## Decision register

### D-1 — API security and trust boundary

**Current behavior and confirmed problem:** HTTP binds to a specific LAN address but has no user authentication, authorization, CSRF or Origin protection. C-01; resource concerns C-02 and C-03. A handler-level cross-origin probe was accepted, but it does not prove universal browser exploitability.

**Practical consequence:** Any client that can reach the LAN listener may attempt lighting changes, profile changes or backup restore. Text/plain body acceptance and unbounded active work increase exposure. A specific IP and firewall reduce reachability; neither authenticates callers.

**Alternatives:**

- **A. Keep unauthenticated LAN access and document firewall/VLAN isolation.** Advantage: no credential/bootstrap work and current clients continue unchanged. Disadvantage: any compromised or guest LAN client can control lighting; browser cross-origin protections vary. Safety/security: weakest; not acceptable as a secure default.
- **B. Add a bearer token over current HTTP.** Advantage: relatively small change and route-level authorization. Disadvantage: the token can be observed on the LAN, and browser storage/CSRF handling is difficult. Security is incomplete without TLS.
- **C. Built-in HTTPS with authenticated same-origin sessions, CSRF/Origin checks and fail-closed startup.** Advantage: standalone deployment, protected credentials and explicit authorization. Disadvantage: certificate provisioning/trust, first-run credential recovery and browser UX add complexity and can prevent startup if misconfigured.
- **D. Require a separately managed HTTPS/auth reverse proxy.** Advantage: mature, externally managed identity/certificates. Disadvantage: adds a required service and configuration burden, weakening the standalone out-of-box goal; proxy headers and bind exposure must be constrained.

**Approved:** Standalone mode uses built-in HTTPS, authentication, secure sessions and CSRF/Origin validation. Trusted-proxy mode retains app authentication, trusts forwarding only from explicitly configured proxy CIDRs, and documents/restricts direct backend exposure. Insecure development requires explicit configuration, is loopback-only and visibly reported; no silent unauthenticated fallback. No external identity provider is required. Preserve future machine-to-machine compatibility without adding MQTT/Home Assistant. See ../../decisions/audit-remediation/D-1-api-security.md.

**Safety, security and compatibility:** Authentication prevents unauthorized schedules and modes; it must not make the application unavailable after certificate/secret rotation without a documented recovery path. ESP32 protocol and firmware remain unchanged. Shared UI requests remain same-origin and additive; ESP32 and PC Bridge UI/API paths must not acquire Docker-only authentication accidentally.

**Contract and complexity:** High. Approve TLS/certificate and credential sources, first-run bootstrap, session/cookie and CSRF rules, healthcheck trust, proxy mode, config names, error responses and loopback behavior. This changes config, API middleware, command healthcheck and Compose contracts.

**If postponed:** C-01 remains a Gate A–D blocker; no accessible LAN control listener is acceptable for physical testing or release.

**Acceptance tests:** Every mutation fails without authorization and succeeds for an authorized same-origin session; hostile Origin/CSRF and text/plain attempts cannot mutate; credentials never appear in logs; invalid TLS/auth configuration fails closed; healthcheck works without a bypass; direct and proxy modes reject untrusted forwarded headers; desktop/mobile UI login and session recovery work.

### D-2 — Invalid time and acclimation

**Current behavior and confirmed problem:** `timeIsSane` protects selected Lunar/Seasonal calculations, but ordinary schedule/acclimation evaluation proceeds. `acclimationPercent` returns 100 when time is invalid or too old. C-06.

**Practical consequence:** A bad host clock can produce full schedule output during an acclimation intended to limit intensity.

**Alternatives:**

- **A. Preserve the ESP32 fallback of 100 percent.** Advantage: exact source behavior. Disadvantage: known full-output escalation on invalid time; conflicts with the aquarium safety requirement.
- **B. Clamp to the configured acclimation start percentage.** Advantage: bounded value and predictable behavior. Disadvantage: fabricates a time-derived schedule and may hold a low level indefinitely without communicating the clock fault.
- **C. Withhold new time-dependent output while the clock is untrusted.** Advantage: no invented schedule and no full-intensity fallback. Disadvantage: the lamp may retain its previous physical level; actual output remains unknown and cannot be made safe by assumption.

**Approved:** Withhold new time-dependent output, preserve persisted config, expose a clock fault, do not switch off the lamp or invent output. Resume only after validating time and recomputing current desired output; never replay missed ticks. This is an intentional Docker safety deviation from ESP32. See ../../decisions/audit-remediation/D-2-invalid-time.md.

**Safety, security and compatibility:** Avoids a new full-intensity command but does not guarantee dim/off behavior. It creates no network security change. ESP32 parity must record this deviation. Shared UI must show clock fault and unknown output rather than a successful schedule.

**Contract and complexity:** Medium/high. Add explicit clock validity/error to automation result and controller status; decide whether it changes readiness (recommend application readiness remains ready if local state/API work, while automation status reports blocked). Do not report output as known.

**If postponed:** C-06 blocks Gates A–E wherever acclimation is enabled; tests cannot justify the unsafe fallback.

**Acceptance tests:** Fixed-clock tests for pre-epoch, below sanity threshold, valid boundary, forward/backward steps and recovery; verify no output command is created while invalid, previous schedule/config remains persisted, status is faulted/unknown, and valid time causes a fresh current-state evaluation without replay.

### D-3 — Detected lamp model mismatch

**Current behavior and confirmed problem:** A complete lamp read seeds model only when no schedule is known. A later detected Mini/Pro model that conflicts with persisted configuration is ignored. C-18. Mini-only channel constraints are not rejected before persistence (C-07).

**Practical consequence:** The controller can apply six-channel Pro profiles or schedules to a Mini, or reinterpret saved values after a lamp swap.

**Alternatives:**

- **A. Silently adopt detected model.** Advantage: self-healing after a device replacement. Disadvantage: can reinterpret and overwrite persisted schedule/profile data without consent.
- **B. Continue using configured model.** Advantage: stable persisted behavior. Disadvantage: may issue wrong channel profiles to connected hardware.
- **C. Stop model-dependent writes, preserve stored data, report mismatch, require explicit reconciliation.** Advantage: fail-safe against wrong model mapping. Disadvantage: reduced availability until operator confirms or safely converts data.

**Approved:** Block model-dependent writes on mismatch, preserve schedule/config, expose mismatch and require explicit model reconciliation. Reject invalid Mini/model-specific data before persistence; never truncate, reinterpret or remap. This is additive Docker protection. See ../../decisions/audit-remediation/D-3-model-mismatch.md.

**Safety, security and compatibility:** Prevents wrong channel mapping and schedule loss. No authentication impact. ESP32 setup chooses a model but has no equivalent runtime mismatch gate; document this additive Docker protection. Shared UI must present a clear model fault without changing existing ESP32 behavior.

**Contract and complexity:** Medium. Define detected/configured model fields and mismatch status in controller status; make domain/model validation model-aware; define explicit resolution API semantics. Requires domain, automation, app and API/UI coordination.

**If postponed:** C-07 and C-18 block Gate A and full parity; operator identification alone is insufficient if the software continues writing.

**Acceptance tests:** Mini rejects nonzero hidden slots before persistence, API returns 4xx and snapshot is unchanged; Pro retains all six channels; complete read mismatch before/after restart blocks commands, preserves backup/schedule, surfaces actionable status and only resumes after explicit matching configuration.

### D-4 — Timed-mode clock behavior and repeated start

**Current behavior and confirmed problem:** Feed/Maintenance expiry uses persisted wall-clock instants; wall-clock changes can alter duration. Starting the same active mode resets its expiry, unlike ESP32’s same-mode early return. C-11 and C-17.

**Practical consequence:** Clock rollback can extend or shorten a mode unpredictably; duplicate UI retries can prolong a Feed/Maintenance interval.

**Alternatives:**

- **A. Wall-clock absolute expiry only.** Advantage: simple restart persistence. Disadvantage: clock steps change duration.
- **B. Monotonic elapsed timer while running plus persisted wall expiry for restart.** Advantage: stable duration during runtime and restart recovery with valid time. Disadvantage: restart must resolve clock trust; monotonic values cannot survive restart.
- **C. Restart-relative duration on every boot.** Advantage: no wall-time dependency. Disadvantage: silently extends timed output after every restart.

**Approved:** Use monotonic runtime expiry plus persisted wall expiry; same-mode activation is idempotent. On restart with invalid time, preserve stored mode/expiry, mark suspended and withhold time-dependent output under D-2. Once time validates, expire if past or resume only for remaining time; never restart the full duration. Preserve Feed/Maintenance exclusivity and precedence. See ../../decisions/audit-remediation/D-4-timed-modes.md.

**Safety, security and compatibility:** Prevents accidental Feed/Maintenance extension and stale override after clock rollback. No security impact; D-1 still protects every route. Same-mode idempotency matches ESP32; monotonic runtime and invalid-clock restart handling are documented Docker-specific persistence behavior. Shared UI mode controls must tolerate duplicate/retried starts and display the effective expiry.

**Contract and complexity:** Medium/high. Define runtime monotonic deadline plus persisted UTC expiry/recovery status; snapshot schema migration and `AutomationStatus` may change. Coordinate timed mode events with the single app command owner.

**If postponed:** C-11/C-17 block supervised and unattended use of timed modes; disable those modes for any narrower test.

**Acceptance tests:** Duplicate starts do not change start/expiry; cross-mode transition matches source; forward/backward clock step does not extend running duration; restart with sane clock restores only unexpired mode; invalid restart clock clears uncertain override, reports fault and sends no stale mode output; DST does not change elapsed runtime.

### D-5 — Output state and Preview command ownership

**Current behavior and confirmed problem:** Output snapshots keep actual output unknown, but reconciliation suppresses sends when last attempted values match and transport is connected. Preview writes directly from the HTTP request path. Lunar one-shots persist/evaluate/enqueue outside a single transition generation. C-08, C-09, C-10.

**Practical consequence:** A successful TCP write that the lamp did not apply can suppress a needed update; Preview and stale one-shots can overwrite a newer schedule.

**Alternatives:**

- **A. Retry on every scheduler tick while actual output is unknown.** Advantage: repeated convergence attempts. Disadvantage: command storm, excess lamp traffic and unverified write wear.
- **B. Send once and suppress identical desired output after transport success.** Advantage: minimal traffic. Disadvantage: current defect; success is not application or ACK.
- **C. One serialized state owner, coalesced latest desired output, finite Preview and bounded retry/reassert only on defined triggers.** Advantage: no stale queued output and controlled convergence. Disadvantage: the lamp can remain unapplied while actual output is unknown; trigger/budget must be explicit.

**Approved:** One generation-aware command/reconciliation owner serializes all lamp writes and state transitions. Preserve distinct desired, attempted, ACKed-if-proven and actual-known state. Preview is serialized, cancellable, non-persistent and bounded; reject/cancel offline, never queue for reconnect, supersede on safety/mode transitions, recompute current state when ending and cancel at shutdown without assumed-safe output. See ../../decisions/audit-remediation/D-5-output-preview-owner.md.

**Safety, security and compatibility:** Avoids stale commands and unbounded retries; D-1 remains necessary because serialization is not authorization. The response drain remains non-ACK evidence. ESP32 transient Hand behavior and no routine persistent `ALL_SET` are preserved; exact retry frequency remains unverified. Shared UI must label attempted versus actual unknown.

**Contract and complexity:** High. Define `OutputSnapshot` known/attempted fields, immutable generation, Preview lifetime/restore semantics, cancellation, retry budget and triggers. May require adding a generation/operation result to app-facing contracts.

**If postponed:** C-08/C-09/C-10 block Gates A–C; no lamp testing should rely on write-success state.

**Acceptance tests:** Write-success-without-application simulator; unknown state is never marked known; bounded command count; stale generation and simultaneous Lunar start/stop barrier tests; Preview versus schedule/mode/cancel tests; reconnect sends current state only; no routine `ALL_SET`; API remains responsive during blocked writes.

### D-6 — DATA_DIR ownership and permissions

**Current behavior and confirmed problem:** At the audited implementation, new directories requested mode 0750 and write access was probed, while existing directory mode/owner were not checked. C-04. This behavior conflicted with the later approved D-6 policy and is superseded by that decision.

**Practical consequence:** A writable but group/world-writable or unexpected-owner directory may permit local tampering with schedules, credentials or snapshots. Strict checks can also exclude legitimate NAS, user-namespace and rootless deployments.

**Alternatives:**

- **A. Preserve and warn.** Advantage: compatible with existing mounts. Disadvantage: unsafe permissions remain operational.
- **B. Validate owner/mode and fail closed by default, with explicit documented override.** Advantage: secure default and visible incompatibility. Disadvantage: UID mapping and NAS ACLs complicate checks.
- **C. Silently chmod/chown existing path.** Advantage: normalized mode. Disadvantage: violates preservation contract, may fail on mounts or alter user-managed data unexpectedly.

**Approved:** Validate owner, permissions, path type, writability and persistence guarantees; fail closed by default and never silently chown/chmod. A narrow explicit foreign-owner override may bypass owner mismatch only; not mode/path/write/atomicity/durability checks. Document volume setup and UID/GID 10001. See ../../decisions/audit-remediation/D-6-data-directory.md.

**Safety, security and compatibility:** Protects persistent control configuration from host-local modification that could change aquarium lighting; avoids destructive permission changes. Does not alter ESP32 LittleFS. This host policy is invisible to the shared UI, but startup errors must be shown clearly. Docker host UID/GID 10001, rootless and NAS behavior must be explicitly tested/documented.

**Contract and complexity:** Medium. Add a config override and startup diagnostic/readiness behavior; update `.env.example`, migration/deployment docs and Linux tests. This implements approved D-6 and changes the existing permission-validation contract.

**If postponed:** C-04 blocks unattended operation and public release on multi-user/shared hosts; use only a private disposable directory for isolated software validation.

**Acceptance tests:** Owner/mode matrix including 0750, group-write, world-write, wrong owner, user namespace, symlink, read-only mount and NAS override; no silent chmod; writes remain atomic and existing data preserved.

### D-7 — UI preferences, status and capability model

**Current behavior and confirmed problem:** Channel caps exist in desktop/mobile UI; desktop visibility is local and zeros hidden channels on push, mobile lacks equivalent hiding. Backend preference fields are not consistently used. UI gates status/warnings on the `logs` capability, can overstate `last_write_ok`, and ignores unknown output. Seasonal status is hard-coded zero and warnings are empty. C-15, C-16, C-19, C-32; profile growth is C-03.

**Practical consequence:** Users may not see unknown/disconnected output or diagnostics; channel preference behavior differs by client; displayed status may not match the submitted schedule.

**Alternatives:**

- **A. Persist channel preferences in controller config and apply server-side.** Advantage: consistent across browsers/devices and profiles. Disadvantage: new schema/migration and double-application risk because clients already modify push schedules.
- **B. Keep preferences client-local, make desktop/mobile behavior consistent, and treat submitted schedule as canonical.** Advantage: preserves current desktop behavior and avoids backend transformation ambiguity. Disadvantage: settings differ by browser and are not centrally backed up.
- **C. Expose client-specific capability differences without unifying preferences.** Advantage: least behavior change. Disadvantage: mobile remains functionally different and status can still be misleading unless separately corrected.

**Approved:** Keep caps/visibility UI-local and apply exactly once before push; make desktop/mobile consistent. Separate status and warning capabilities from logs, do not advertise unsupported features and never present unknown/unverified output as confirmed. Preserve shared UI compatibility where practical and document deviations. See ../../decisions/audit-remediation/D-7-ui-status-preferences.md.

**Safety, security and compatibility:** No backend duplicate dimming; status never claims observed output, which supports safe operator decisions. Preferences/status add no authorization and cannot replace D-1. Persistent preference storage is deferred and not implied. Shared UI modifications must be additive, capability-gated and tested with ESP32 and PC Bridge routes; no platform should silently lose status features.

**Contract and complexity:** Medium. Approve independent `output_status` and `schedule_warnings` capability semantics, UI-local preference scope, response schemas and truthful `last_write_ok` meaning. Update API docs and may need additive capability/status contract fields.

**If postponed:** C-15/C-16/C-19/C-32 block Gates A and E; leave status/warnings explicitly unavailable rather than showing green/empty as success.

**Acceptance tests:** Desktop/mobile Mini/Pro caps and hide-channel tests; schedule push contains exactly once-capped values; state/profile/backup round trips do not claim server persistence of local preferences; disconnected/unknown/failed/connected-unacknowledged UI states; warnings and Seasonal boundaries against ESP32-derived fixtures; capabilities independent of `logs`; ESP32 and PC Bridge shared UI regression suite.

## Remediation workstreams

| Task | Title and findings | Severity | Exclusive file ownership | Dependencies and decisions | Complexity | Gates affected | Parallel status | Required regression tests |
|---|---|---|---|---|---|---|---|---|
| 01 | Access control/request bounds; C-01, C-02 | High, Medium | `internal/api/**`; API tests/docs only. HTTP server body-read deadline stays Task 07. | D-1; coordinate bounded calls with Task 03 and Task 07. | High | A–D | C-02 API bounds can begin separately; auth waits for D-1. | Auth/CSRF/Origin, content-type, overload, body-size, cancellation and hostile-origin tests. |
| 02 | Time/model/automation invariants; C-06, C-07, C-14, C-16, C-19 | High, Medium | `internal/domain/**`, `internal/automation/**` and package-local tests. | Approved D-2/D-3; coordinate warning/Seasonal response with Task 04. | High | A, B, C, E | Parallel from the common baseline; no `internal/app` edits. | Invalid clock, Mini channels, model limits, minute Lunar boundaries, warnings and Seasonal fixtures for Mini/Pro. |
| 03 | Application command ownership/recovery; C-08–C-11, C-13, C-18 | High, Medium | `internal/app/app.go` and new app.go-owned tests only. | Task 02 contracts; D-4/D-5; coordinate persistence errors with Task 05. | High | A–C, E | Sequential after Task 02 and agreed storage semantics. | Attempt-vs-known, generation barriers, preview races, wall-clock steps, model mismatch and persistence fault response. |
| 04 | UI services/parity; C-03, C-15, C-17, C-19, C-32 | Medium | `internal/app/services.go`, `service_helpers.go`, helper tests, `shared-ui/**`. | Tasks 02–03 and Task 05 quota limits; D-7. | High | A–E | Sequential after Tasks 02/03; independent of packaging. | Profile quotas, repeat-mode idempotency, seasonal/warnings, desktop/mobile unknown output, capability and compatibility tests. |
| 05 | Persistence/data-directory policy; C-04, C-12, C-13 | Medium | `internal/persistence/**`, `internal/config/**` and package-local tests. No `internal/app` edits. | Approved D-1/D-6; implement credential/session storage and coordinate error type/readiness semantics with Tasks 01/03/04. | Medium | C, D | Parallel from the common baseline; its storage/error contract must land before app error mapping. | Directory fsync fault injection, permission/owner matrix, atomic replacement, disk-full and failed-save recovery. |
| 06 | Parity corpus/assembled acceptance; C-20, C-24 and regressions | High for Gate E | New `tests/audit/**`, `tests/browser/**`, `testdata/audit/**` only. | Fixture prep parallel; consumers after Tasks 01–05. | High | A–E | Preparation can parallel; acceptance runs after code fixes. | Full source-indexed evaluator corpus, production simulator consumers, browser offline/status/control flows, race and persistence failure scenarios. |
| 07 | Container/release hardening; C-05, C-25, C-29–C-31 | High for release, Low/Medium otherwise | Dockerfile, Compose, `.dockerignore`, Makefile, `cmd/k7-controller/main.go` only after Task 01, packaging tests. | Approved D-1/D-6; runtime server config after Task 01; filesystem constraints after Task 05. | Medium/high | C, D | Digest/SBOM/context/license subset can parallel; runtime changes are sequential. | Exact image scan/SBOM, source identity, context manifest, license, read-only runtime, AMD64/ARM64 health/persistence/SIGTERM. |
| 08 | Native Linux/operator evidence; C-22, C-23, C-26–C-28 | High for A/C; Low for docs | Networking, troubleshooting, README, runbooks and reports only. No code or hardware. | Tasks 01–07 for native tests; physical uncertainty remains separate. | Medium | A–D | Documentation/protocol prep can parallel; native validation follows integrated runtime. | Native route/source/firewall simulator checks; backup/upgrade/rollback rehearsal; verified docs command checks. |
| 09 | Cross-client protocol conformance; C-21 | Medium | New shared vectors in `docs/docker-controller/protocol-vectors/**`; new transport and PC Bridge test files only. No codec edits. | Source-backed vectors; no hardware; shared-code extraction requires new approval. | Low/medium | A, E | Independent in parallel after baseline; no production file overlap. | Both Go clients consume common framing/time/schedule/error vectors; no unsupported ACK assertions. |

## Execution waves and integration order

### Wave 0 — Owner decisions and shared contract baseline

D-1 through D-7 are approved. The coordinator records the accepted alternatives, explicit ESP32 deviations, status/config schemas, migration policy and regression requirements in the ADRs and shared contract. The committed common baseline is the required parent for remediation branches.

Shared contract changes likely required before code: auth/TLS/bootstrap configuration and API errors (D-1); automation clock-fault state (D-2); detected/configured model and mismatch status (D-3); monotonic runtime plus persisted timed expiry (D-4); output-known/attempt/generation and finite Preview semantics (D-5); permission override/readiness behavior (D-6); independent capabilities and UI preference scope (D-7).

### Wave 1 — Parallel, decision-scoped components

After the common baseline, Tasks 01, 02, 05 and 09 can run independently in separate worktrees. Task 06 may prepare fixtures/browser cases, Task 08 may draft docs with native facts labeled unverified, and Task 07 may prepare digest/SBOM/context/license changes in parallel. None of these preparations constitutes gate acceptance.

### Wave 2 — Serialized application state owner

Integrate Tasks 02 and 05 contracts first. Task 03 is best owned by the controller because it changes the single safety-critical application command/state transition path: generation-aware writes, finite Preview, time/mode recovery, persistence error semantics and model mismatch. Do not split Lunar, output and preview across agents; they share state and command ordering. The controller also owns Wave 0 decisions, shared contract edits, integration sequencing and final go/no-go review.

### Wave 3 — Services and shared UI

After Task 03 status/error semantics and Task 02 calculations are stable, integrate Task 04. Keep its file ownership separate from `app.go`; do not run two agents in common app tests. Validate both shared UI clients and upstream ESP32/PC Bridge compatibility.

### Wave 4 — Permanent consumers and packaging integration

Integrate Task 06 after production corrections: full evaluator fixture corpus, simulator no-apply/recovery tests, API/browser tests, resource-pressure and persistence-fault tests. Integrate Task 07 runtime packaging after auth/config, persistence and executable interfaces stabilize. Require exact AMD64/ARM64 image evidence.

### Wave 5 — Native Linux, independent audit and gates

Task 08 validates real Linux Ethernet default route, lamp-Wi-Fi source binding, firewall, bind, disconnect and restart using the simulator only. Run the full acceptance-gate suite and commission an independent re-audit of the exact candidate commit. Physical hardware is still forbidden until fresh Gate A GO and separate explicit authorization.

**Integration order:** coordinator decision baseline → Tasks 01/02/05/09 parallel subsets → Task 03 → Task 04 → Task 06 → Task 07 runtime integration → Task 08 native Linux → full validation → independent audit. This sequence preserves file ownership and prevents stale state contracts from being implemented twice.

## Gate blockers by target

| Gate | Finding groups that must close or be explicitly bounded | Additional required evidence |
|---|---|---|
| A — isolated bench | C-01, C-06 through C-11, C-13 through C-15, C-17 and C-18; close medium issues that can alter command ordering/output. C-21 vectors must establish source-level codec agreement. | Full regression/security/simulator/UI tests; native Linux route/source/firewall checks; written low-intensity bench protocol; fresh independent Gate A GO; then separate owner authorization. C-22 is the uncertainty tested at the bench, not a software defect. |
| B — supervised stocked aquarium | Gate A plus C-02, C-11, C-16, C-17, C-19 and C-24 where the tested use enables those features. | Exact lamp/firmware Gate A results, backup/rollback, secure access, seven consecutive supervised days, observation and abort record. |
| C — unattended deployment | Gate B plus C-03 through C-05, C-12/C-13, C-18, C-23, C-26/C-27 and every remaining output-affecting medium finding. | Native Linux qualification, 30 monitored days including host/network/lamp interruption evidence, exact-image scan/pinning, durable restore and re-audit. |
| D — public release | C-01 through C-05, C-12/C-13 and C-25 through C-31; no unresolved security/release blocker. | Maintained pinned AMD64/ARM64 artifacts, SBOM, source identity, license, security scan, user docs and independent release review. Gate C duration is not automatically required. |
| E — full ESP32 parity | C-06 through C-21 as applicable, C-22 evidence, C-24 and C-32; every applicable parity row must have evidence. | Source-derived Mini/Pro fixtures, full UI/API coverage, hardware evidence where output semantics require it, and independent matrix review. |

## Priority and minimum scope

### Minimum remediation before isolated bench can be considered

Do not weaken Gate A. At minimum close D-1 and C-01; D-2/C-06; D-3/C-07/C-18; D-5/C-08/C-09/C-10; Manual Lunar deadline C-14; truthful operator status C-15; and every medium issue that can affect command ordering, intensity or state recovery, including C-11, C-13 and C-17. Add C-21 conformance vectors. Complete simulator/app/UI tests, native Linux routing/source/firewall validation and the written abort/rollback protocol. A fresh independent audit must return GO for Gate A. Only then may the owner separately authorize a disconnected-lamp bench test. C-22 remains an uncertainty the bench would investigate, not an implementation defect to be assumed away.

### Complete scope for first production-ready release

Complete Gate A and Gate B; close C-01 through C-19 where applicable; close C-20/C-24 parity and assembled evidence; close C-23 and run native Linux qualification; close C-25 through C-31 release supply-chain, identity, license, hardening and operations gaps; close or document C-32 under D-7; resolve C-21 protocol conformance; complete supervised seven-day evaluation and monitored 30-day endurance required by the approved gates; obtain fresh independent security/safety/release review. Gate D and Gate E remain separate. No release, image publication or hardware test is authorized by this package.

## Validation checkpoints and approval requested

D-1 through D-7 and the execution strategy are approved. The coordinator is preparing the shared baseline; after commit, new isolated worktrees will be created. Each task must pass focused regressions; the integrated candidate must pass uncached full tests, race tests, simulator, security, persistence-fault, browser, image and native Linux stages in `06-acceptance-gates.md`. An independent audit must review the exact final commit before any gate changes.

**No implementation is started by this package. Physical testing remains NO-GO; no lamp was contacted.**
