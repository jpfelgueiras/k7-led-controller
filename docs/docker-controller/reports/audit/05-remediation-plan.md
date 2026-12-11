# Stage 8 — Prioritized Remediation Plan

**Target baseline:** ee0e30a95f8031e2a7983aedbea152f9322695e7
**Status:** Proposed. No remediation implementation is authorized until this plan and the listed decisions are approved.
**Current release gates:** NO-GO for Gates A–E; details in 06-acceptance-gates.md.

## Proposed remediation baseline

Keep audited commit ee0e30a95f8031e2a7983aedbea152f9322695e7 immutable as the Stage 8 comparison point. After explicit approval, create one coordinator commit on feature/docker-controller containing the signed D-1–D-7 decision record, these task boundaries and any approved shared contract changes. Create new task branches/worktrees from that commit; do not reuse the five original implementation branches as remediation branches. Record the resulting commit hash before work starts.

## Plan principles

1. Keep the Go controller, host-managed networking, offline operation, transient schedule-following output and conservative ACK semantics.
2. Do not copy the unsafe invalid-clock fallback just because the ESP32 source returns 100%; resolve the safe Docker policy explicitly.
3. Keep attempts distinct from actual/acknowledged output. Never treat a TCP write or drain as proof.
4. Fix durable mutation ordering: validate all model/runtime invariants before saving or reporting success.
5. Add permanent tests beside the code that owns the behavior. Keep the external acceptance harness in a separate audit-test package.
6. Preserve existing upstream applications. Shared UI changes must remain additive and be exercised against all supported clients.
7. Do not contact a physical lamp as part of these tasks.

## Architecture and behavior decisions requiring approval

### D-1: LAN API trust boundary

**Current:** HTTP is bound to the configured specific LAN address, with no authentication. Host firewall guidance is incomplete.

**Options:** (a) remain unauthenticated and rely on LAN isolation/firewall; (b) bearer token or password/session over current HTTP; (c) built-in HTTPS with authenticated sessions; (d) require a separately managed TLS/auth reverse proxy.

**Trade-offs:** Network isolation is simple but does not stop another LAN client or all cross-origin request paths. A token over cleartext HTTP can be observed on the network. Built-in TLS/auth is self-contained but adds certificate/bootstrap and browser UX. A reverse proxy is mature but weakens the standalone out-of-box goal and requires careful bind/firewall rules.

**Recommendation:** LAN mutations require authenticated sessions and CSRF/Origin protection; transport credentials over HTTPS. Support either a documented reverse-proxy deployment or a minimal built-in TLS mode. Default LAN service must fail closed if no protected mode is configured. Keep loopback-only test mode. This is a significant runtime/config/UI contract change; do not implement before approval.

### D-2: Untrusted wall clock and acclimation

**Current:** invalid time can produce 100% acclimation.

**Options:** preserve source fallback; clamp to the configured acclimation start level; or withhold new schedule-derived output until time is sane.

**Recommendation:** fail closed: do not calculate/send a new time-dependent schedule output while time is untrusted; keep desired output unavailable/unknown, report clock fault and reevaluate immediately when time becomes sane. If a valid previous command exists, do not claim it remains actual. This may leave the lamp in its last state and therefore still requires physical failure-behavior testing.

### D-3: Detected/configured model mismatch

**Current:** app continues using persisted model after a conflicting complete read.

**Options:** silently adopt detected model; continue configured model; or stop output and require explicit reconciliation.

**Recommendation:** stop model-dependent writes, preserve saved schedule, expose mismatch, and require explicit user confirmation/validated conversion. This is a protective Docker addition to firmware behavior, not a claim that ESP32 performs the same check.

### D-4: Timed-mode clock steps and repeated start

**Current:** expiry is wall-clock based; same-mode start resets it.

**Options:** wall expiry only; monotonic elapsed time while running with persisted wall expiry for restart; or preserve restart-relative duration.

**Recommendation:** same-mode repeated start is idempotent. During a running process, duration uses monotonic elapsed time; persist an absolute expiry for restart recovery. After restart, use validated wall time and report uncertainty if the clock is not sane. Do not silently extend an active mode after a clock rollback.

### D-5: Unknown output reassertion and preview ownership

**Current:** last attempted channels suppress output despite unknown actual output; Preview bypasses the reconciler.

**Options:** retry every tick; stop after one write; or use desired-change suppression plus a bounded refresh/recovery policy while actual remains unknown. Preview can remain direct or become a serialized, finite operation.

**Recommendation:** a single command owner serializes all lamp writes. Track desired, attempted, ACK evidence and actual knowledge separately. Reassert changed/current desired output under a bounded retry/refresh policy; never treat it as confirmed. Preview is a finite serialized override followed by evaluation of the latest desired state. Select concrete retry/refresh limits from transport budgets before implementation.

### D-6: Existing DATA_DIR ownership and permissions

**Current:** new directory requests mode 0750; existing mode/owner are preserved and writability is checked.

**Options:** preserve and warn; refuse unsafe owner/modes; or silently repair.

**Recommendation:** never silently chmod. Validate owner and reject group/other-writable or unexpected-owner paths with actionable diagnostics; allow an explicit documented override for user-namespace/NAS setups. Test native Linux UID mapping.

### D-7: Channel preference and diagnostics capability

**Current:** caps/visibility are partly client-side; output/warnings rendering is gated by logs capability.

**Options:** make preferences persistent controller settings; retain client-local preferences; or expose per-client capability differences.

**Recommendation:** keep existing UI-local behavior unless user approves persistent settings, but make desktop/mobile consistent and never discard a selected cap when applying a schedule. Add independent output-status and schedule-warning capabilities; do not overload logs.

## Compatibility, security and reliability implications of decisions

| Decision | Security and reliability implications | ESP32 compatibility |
|---|---|---|
| D-1 API trust boundary | Authentication reduces unauthorized writes; HTTPS or a trusted proxy adds certificate, credential recovery and availability dependencies. A firewall alone does not identify a user. | The ESP32/AP protocol is unchanged. Shared UI auth must be platform/capability aware so ESP32 and PC Bridge users are not broken. |
| D-2 invalid clock | Failing closed avoids full acclimation output from an invalid clock, but withholding new output leaves lamp state unknown and may preserve its last physical level. | ESP32 currently returns full acclimation at invalid/old time. The recommended Docker behavior is a documented safety deviation, not parity. |
| D-3 model mismatch | Halting model-dependent commands avoids sending a wrong channel profile; it may reduce availability until an operator resolves identity. | ESP32 setup selects a model and has no equivalent runtime mismatch gate. This is an additive Docker protection; do not silently rewrite schedules. |
| D-4 timed modes | Monotonic running expiry avoids wall-clock extension; restart still needs a trusted persisted wall deadline and explicit invalid-clock recovery. | Same-mode start is already a no-op on ESP32; clock-step and restart semantics must be documented as platform-specific where they differ. |
| D-5 output/preview ownership | A bounded reassert policy reduces stale output without creating retry storms; finite Preview restoration can still fail while offline and must remain unknown. | Keep transient Hand output and avoid routine ALL_SET. No ACK/output semantics can be inferred from code alone; hardware verification remains separate. |
| D-6 DATA_DIR policy | Rejecting unsafe ownership/modes prevents host-local tampering; strict checks can exclude NAS, rootless or user-namespace deployments, so an explicit override needs clear security tradeoffs. | Host filesystem checks do not affect ESP32 LittleFS. They are Linux deployment policy, not controller parity behavior. |
| D-7 preferences/status | Separate capability flags prevent misleading UI; persistent channel preferences add migration and cross-client consistency risk. | Shared UI changes must remain additive and preserve ESP32/PC Bridge routes. Keep local preferences local unless a schema change is approved. |

### Alternative trade-offs

| Decision | Alternatives and practical trade-offs |
|---|---|
| D-1 | No auth is simplest but leaves LAN mutations exposed; bearer secrets over HTTP are vulnerable to network observation; built-in TLS protects credentials but adds certificate/bootstrap UX; a reverse proxy is mature but adds an operational dependency. |
| D-2 | Source fallback is compatible but can command full output at invalid time; clamping can be predictable but invents a time-derived level; withholding new output avoids fabrication but may leave a previous lamp level active and unknown. |
| D-3 | Silent adoption is available but can reinterpret persisted data; continuing the configured model can drive wrong channels; stopping writes is safest but reduces availability pending operator resolution. |
| D-4 | Wall-only expiry is simple but clock steps alter duration; monotonic runtime is stable but restart needs wall-time recovery; restart-relative expiry silently extends modes. |
| D-5 | Retry every tick can create command storms; one attempt can leave output stale indefinitely; bounded refresh/recovery improves convergence but still cannot confirm output. Direct Preview is simple but races; serialized finite Preview is safer but needs cancellation/restoration policy. |
| D-6 | Preserve-and-warn maximizes deployment compatibility but may use permissive shared storage; reject unsafe ownership is secure but excludes some NAS/rootless setups; silent chmod is surprising and can break mounts. |
| D-7 | Persistent preferences centralize UI behavior but alter schema and migration; local preferences preserve current clients but differ across devices; capability-specific UI gives truthful support but needs a stable contract. |

## Remediation workstreams

No previous five-agent branch layout is assumed. The ownership table avoids concurrent edits to the same runtime files. A task may add tests only within its owned paths; the integration acceptance harness is owned by task 06.

| Task | Primary findings | Exclusive production/documentation ownership | Dependencies |
|---|---|---|---|
| 01 Access control and request bounds | C-01, C-02 | internal/api/** and API-owned tests/security design docs. HTTP body-read deadlines remain in cmd/k7-controller/main.go under Task 07; API active-handler limits bound HTTP-generated command waiters. | D-1 approval first; coordinate C-02 budgets with Tasks 03/07. |
| 02 Time/model/automation invariants | C-06, C-07, C-14, C-16, C-19 | internal/domain/**; internal/automation/** and their package-local tests. | D-2 and D-3 decisions; does not edit app runtime. |
| 03 Application command ownership and recovery | C-08, C-09, C-10, C-11, C-13, C-18 | internal/app/app.go; app.go-owned tests only. | Task 02 contracts; D-4 and D-5 decisions. |
| 04 UI services and parity behavior | C-03, C-15, C-17, C-19, C-32 | internal/app/services.go, service_helpers.go and their helper tests; canonical shared-ui/**. | Tasks 02–03; D-7; no concurrent edits to app.go. |
| 05 Persistence and data-directory policy | C-04, C-12, C-13 | internal/persistence/**; internal/config/**; persistence/config tests. App readiness mapping is specified for Task 03/04, but this task does not edit internal/app. | D-6; coordinate the save-error contract with Tasks 03–04. |
| 06 Parity corpus and assembled acceptance tests | C-20, C-24 and regression coverage for all | New docker-controller/tests/audit/** plus new browser harness files only; do not edit production source or existing tests. | Production fixes merge first for consumer tests; fixture corpus can be prepared in parallel. |
| 07 Container and release hardening | C-05, C-25, C-29, C-30, C-31 | Dockerfile, Compose, root .dockerignore, Makefile, image build metadata, cmd/main.go only after Task 01; packaging tests owned here. | D-1/D-6; Task 01 before HTTP/runtime config edits. |
| 08 Native Linux and operator evidence | C-22, C-23, C-26, C-27, C-28 | Networking/troubleshooting/README/runbook and audit evidence docs only; no production code. | Native Linux environment for C-23; physical tests remain separately authorized. |
| 09 Protocol conformance vectors | C-21 | New shared protocol vector files plus new tests in transport and PC Bridge protocol packages; no production codec edits. | Review vector provenance against both clients; no hardware needed for pure vectors. |

### Parallel and sequential execution

- **Can start in parallel after applicable decisions:** Task 01 API middleware; Task 02 domain/automation; Task 05 persistence/config; Task 09 protocol vectors; Task 08 documentation preparation; Task 06 fixture-corpus preparation. Task 07 can prepare digest/SBOM/context/license changes that do not alter runtime config. D-1 is required before implementing protected API behavior; D-2 through D-7 are required before the specific dependent corrections.
- **Must be sequential:** Task 02 before Task 03 for clock/model/Lunar contracts; Task 03 and Task 05 storage semantics before Task 04 error mapping; Task 03 before Task 04 for status and command ownership; Task 01 before Task 07 server/config changes; Tasks 01–05 before Task 06 consumer/browser acceptance; Task 07 runtime packaging after executable/config changes; Task 08 native Linux evidence after packaging/runtime stabilizes.
- **Single-owner constraint:** Tasks 03 and 04 share the internal/app package but own disjoint files. They must not concurrently edit common app tests. Task 06 adds new external tests only and must not modify package tests owned by other tasks.
- **Integration order:** coordinator decision baseline; Task 02 + Task 05 + Task 09; Task 01; Task 03; Task 04; Task 06; Task 07; Task 08 native Linux; full gates; independent audit. Parallel commits may be reviewed together, but integrations follow this order.

## Focused task documents

1. tasks/audit-remediation/01-access-control-and-request-bounds.md
2. tasks/audit-remediation/02-time-model-and-automation-invariants.md
3. tasks/audit-remediation/03-application-command-ownership.md
4. tasks/audit-remediation/04-ui-services-and-parity.md
5. tasks/audit-remediation/05-persistence-and-data-directory.md
6. tasks/audit-remediation/06-parity-and-assembled-tests.md
7. tasks/audit-remediation/07-container-release-hardening.md
8. tasks/audit-remediation/08-native-linux-and-operator-evidence.md
9. tasks/audit-remediation/09-protocol-conformance.md

Each task names the finding IDs, owned paths, exclusions, prerequisites, permanent tests, acceptance criteria, validation environment and blocker-reporting rules.

## Verification and release sequence

1. Approve D-1 through D-7; commit the decision baseline.
2. Complete parallel-safe tasks; review diffs against ownership before integration.
3. Run focused regression tests for each task before merging its branch.
4. Run full gofmt check, vet, uncached tests, full race suite and transport stress repetitions on the integrated tree.
5. Run the production simulator suite, including transport failure/recovery, incomplete schedules, no-apply writes, bounded queue pressure, and app current-state recovery.
6. Run browser-level desktop/mobile tests against the assembled app, offline and under denied/slow lamp operations.
7. Fault-inject persistence, quota, directory permissions, clock steps, process restart, mode expiry and shutdown.
8. Build and scan exact AMD64/ARM64 images; run with non-root UID, read-only root if approved, persistent data, health and offline lamp. Verify SBOM, source revision and license contents.
9. Validate routes, source binding, firewall and Wi-Fi/Ethernet separation on native Linux. Do not contact a lamp.
10. Obtain independent re-audit. Only after a fresh GO may the user separately authorize isolated bench testing.
11. Stocked-aquarium and unattended gates require their own criteria in 06-acceptance-gates.md; passing bench tests is insufficient.

## Baseline and integration safeguards

Proposed new baseline: a documentation-only coordinator commit on feature/docker-controller containing the three audit reports, consolidated register, this plan, acceptance gates, task prompts, and updated status/risk/parity docs. Remediation branches must derive from that commit. Preserve all prior history; do not cherry-pick duplicate baselines, force-push, merge to the default branch, publish images or contact hardware.

Every confirmed implementation defect requires a permanent regression test in its owning package. Audit review and passing legacy tests are not substitutes.
