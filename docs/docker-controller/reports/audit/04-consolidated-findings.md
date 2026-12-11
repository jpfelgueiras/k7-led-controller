# Stage 8 — Consolidated Independent Audit Findings

**Reviewed baseline:** ee0e30a95f8031e2a7983aedbea152f9322695e7
**Status:** Assessment only; no production source, tests, branches, images or lamp state were changed.
**Current hardware decision:** **NO-GO for physical hardware testing**, consistent with all three reviewers.

## Method and evidence

Reviewed AGENTS.md; approved architecture, interfaces and Lunar decision; workstream reports 01–05; Stage A and final integration reports; all three independent audits; and production app, domain, automation, API, transport, configuration, persistence, Docker and canonical UI source. ESP32 comparisons covered Effects.cpp, ApiServer.cpp, K7Lamp.cpp and Moon.cpp.

At this baseline, make check, make test-race, uncached go test -count=1 ./..., uncached go test -race -count=1 ./..., and python3 -m unittest -v packaging_test passed. The original audits report 345 passing Go tests; local uncached package runs also passed. These checks do not disprove source-visible security, state, parity or validation defects. Successful Docker Desktop runs are evidence only for behaviors they exercise, not browser, native-host, or lamp behavior.

## Why passing tests and builds did not catch these findings

The 345-test result and successful static/race checks are real but do not cover every security boundary or state transition:

| Cause | Why the finding remained | Examples |
|---|---|---|
| Incomplete requirements | The approved baseline required LAN binding and offline health but did not require authentication, CSRF, aggregate storage quotas or a native Linux routing proof. | C-01 through C-05, C-23 |
| Architectural assumptions | A connected TCP exchange and last attempted bytes were treated as sufficient to suppress output; state transition and network command ownership were split. | C-08 through C-10, C-18 |
| Missing integration scenarios | Unit/service tests did not combine invalid Mini data with persistence, failing storage with readiness, automatic Manual Lunar at a minute boundary, or model mismatch after initialization. | C-07, C-09, C-13, C-14, C-18 |
| Weak assertions | Tests prove a write was attempted and ACK stayed false, but cannot prove actual output; no assertion covered that unknown output must prevent suppression. | C-08, C-15 |
| Simulator limitations | The loopback server tests framing, delay and disconnects, but cannot establish lamp application of writes, power-loss behavior or ACK semantics; it also lacked all adversarial no-apply and resource-pressure scenarios. | C-02, C-08, C-22 |
| Narrow but valid fixtures | The three production-consumed golden cases work; they cover selected calculations, not the full mode/model/time/UI matrix. No evidence shows that the fixture values themselves are wrong. | C-20, C-33 |
| Upstream behavior not verified on hardware | Source reveals intended code paths but not firmware scheduling races, power behavior, physical channels or response meaning. | C-09, C-22 |
| Missing security requirements and tests | No auth/Origin/content-type policy, body duration budget, concurrency budget or exact image scan gate existed in the original validation suite. | C-01 through C-05 |
| Missing native Linux validation | Docker Desktop host networking differs from Linux host routing and firewall behavior. Successful container runs do not test the host's Ethernet/Wi-Fi route choice. | C-23, C-26 |
| Race detection scope | The race detector finds unsynchronized memory access; it does not reject correctly locked but stale logical transitions or an unsafe order of persisted state and queued commands. | C-08 through C-11, C-17 |

### Findings accepted, qualified or rejected

- **Confirmed:** Source supports the security, invalid-clock, K7 Mini validation, unknown-output deduplication, Lunar transition, preview, clock-step, persistence, Manual Lunar polling, shared UI status, empty warning, repeated timed-mode, model mismatch and Seasonal status findings.
- **Qualified:** The API accepts state-changing requests without authorization. Audit 02's text/plain browser-shaped handler probe establishes handler acceptance, not universal exploitability in all browsers. Browser local-network policies vary; direct LAN control exposure remains.
- **Rejected as stated:** Audit 01 TEST-01 says the three golden fixtures are not compared to the production evaluator. At this baseline, tests/consumers contains TestProductionAutomationConsumesESP32GoldenFixtures and invokes the production engine. This specific no-consumer claim is a false positive. Audit 03 AUD-TEST-01 remains valid: three cases do not establish broad parity.
- **Partly rejected:** Audit 01's matrix says the UI has no channel controls. Desktop and mobile have per-channel caps; desktop has chart-visibility controls and zeros hidden channels in buildPushBase. These are client/profile preferences, not consistently persisted/shared controller state; mobile has no equivalent hide-channel control, and domain preference fields are unused by the app.
- **Severity disagreement:** Audit 02 rates stale Go/Debian bases Medium; Audit 03 treats exact-image security evidence as release-blocking. Consolidated severity is High for public release only. No specific image CVE is asserted: source-graph govulncheck did not cover the Docker builder/runtime, and Docker Scout did not complete.
- **Hardware-test recommendation:** All reviewers say NO-GO now. Audit 03's conditional future bench path is not a current GO: reconsider only after software prerequisites, native Linux validation, independent re-audit and separate explicit authorization.

## Unique finding summary

There are **33 consolidated entries: 10 High, 16 Medium and 7 Low**. One Low entry (C-33) is a rejected false positive retained for traceability; C-01 exploitability and C-32 UI wording are qualified rather than wholly rejected. High means a control/safety, audit, or release-blocking condition. Hardware-dependent uncertainty is not mislabeled as a software defect.

| Consolidated severity | Count | Interpretation |
|---|---:|---|
| High | 10 | Gate A, C, D or E blockers; includes confirmed defects, release blockers and hardware uncertainty. |
| Medium | 16 | Correctness, security hardening, parity, validation or operational gaps; gate-specific impact is listed per finding. |
| Low | 7 | Traceability, documentation, build hygiene, license/hardening items, plus the single rejected false positive. |

### Classification and confirmed-defect summary

- **Confirmed implementation/output defects:** C-06, C-07, C-08, C-09, C-12, C-13, C-14, C-17, C-18 and C-19.
- **Confirmed security vulnerability:** C-01. **Resource/security reliability concerns:** C-02 and C-03.
- **Feature-parity gaps:** C-14 through C-20 and C-32 where applicable; C-15 is a safety-relevant status presentation gap.
- **Missing coverage:** C-11, C-13, C-20 and C-24. The exact no-consumer assertion in TEST-01 is rejected at C-33.
- **Documentation/release deficiencies:** C-05 and C-25 through C-31, with C-05 a public-release blocker and no particular CVE asserted.
- **Intentional documented limitation/qualified concern:** C-04 preserves existing directory modes by contract; validation policy still needs approval.
- **Hardware-dependent uncertainty:** C-22. **Environment-validation gap:** C-23. **False positive:** C-33.

Gate shorthand: A safe isolated bench; B supervised stocked aquarium; C unattended deployment; D public release; E full ESP32 parity. “Blocks” means the gate cannot pass while the finding remains.

## Findings register

### C-01 — Unauthenticated LAN control and cross-origin request exposure

- **Original IDs / severity:** SEC-01, AUD-SEC-01 / High.
- **Classification / validity:** Security vulnerability; confirmed, with exploitability dependent on client network and browser policy.
- **Components / evidence:** internal/api/server.go, cmd/k7-controller/main.go, shared-ui/*. API mutations have no authorization middleware; JSON decoding does not require application/json. Audit 02's probe demonstrates handler acceptance, not universal browser exploitability.
- **Root cause / impact:** Network reachability is treated as authorization. Reachable clients can mutate lighting/configuration; an attacker page may induce requests in browsers that permit them.
- **Aquarium impact:** Unauthorized brightness, schedule or timed-mode changes.
- **Correction / regression tests / acceptance:** Approve and implement enforceable access control plus CSRF/origin handling. Test every mutation unauthenticated/authorized, hostile Origin, text/plain, same-origin UI and secret redaction. No mutation succeeds without the chosen authorization.
- **Dependencies / complexity / environment / gates:** Requires explicit security architecture approval; medium/high complexity; API and browser tests. Blocks A–D. Physical hardware: no.

### C-02 — Unbounded HTTP work, slow bodies and lamp-command waiters

- **Original IDs / severity:** SEC-02 / Medium.
- **Classification / validity:** Reliability concern and missing security/resource-bound coverage; confirmed. No universal exploit is asserted.
- **Components / evidence:** cmd/k7-controller/main.go has header/idle timeouts but no body-read deadline or active-handler bound. API caps each body at 1 MiB but not concurrent handlers. Transport serializes operations while concurrent callers may wait without a bounded waiter policy.
- **Root cause / impact:** Per-request size limits do not bound aggregate duration, goroutines or queue waiters; slow clients/floods can delay reconciliation and local status.
- **Aquarium impact:** Delayed commands or unavailable control UI; no lamp failure observed.
- **Correction / tests / acceptance:** Bound body time, active requests and command waiters; return explicit overload errors. Test slow uploads, concurrent calls, cancellation, health responsiveness and finite waiters/memory.
- **Dependencies / complexity / environment / gates:** Coordinate API and app/transport queue policy; medium; local stress tests. Conditional for A only on an isolated single-client bench; blocks B–D. Physical hardware: no.

### C-03 — Unbounded profile count and persistent snapshot growth

- **Original IDs / severity:** SEC-03 / Medium.
- **Classification / validity:** Reliability concern; confirmed resource-exhaustion exposure, not a separately demonstrated exploit.
- **Components / evidence:** internal/app/services.go stores arbitrary profile JSON under caller-named keys. No count, per-profile or total snapshot quota exists; 1 MiB request cap does not bound accumulated storage.
- **Root cause / impact:** Persistence has no aggregate resource budget; disk exhaustion can prevent schedule/config saves.
- **Aquarium impact:** Prior lighting state may remain active after failed updates.
- **Correction / tests / acceptance:** Bound name, count, profile bytes and serialized snapshot size before mutation. Test exact limits, rejection without mutation, largest supported startup file and disk-full.
- **Dependencies / complexity / environment / gates:** Coordinate persistence error policy C-13; medium; temporary filesystem tests. Blocks C–D. Physical hardware: no.

### C-04 — Existing DATA_DIR owner and write permissions are not validated

- **Original ID / original severity:** SEC-04 / Medium.
- **Classification / validity:** Intentional documented limitation and architectural/security concern; behavior confirmed, but preserving existing permissions is not itself a violation of the approved contract.
- **Components / evidence:** config.Config.PrepareDataDir creates missing directories as 0750, preserves existing permissions and checks writability only. Snapshot files are 0600.
- **Root cause / impact:** The approved contract forbids silently chmodding existing host data, but does not reject group/other-writable directories or unexpected owner. A host-local writer may replace controller state.
- **Aquarium impact:** Persistent schedule/runtime tampering can alter output on restart.
- **Correction / tests / acceptance:** Preserve existing modes but inspect owner/permissions and fail or surface an explicit warning under an approved policy. Test owner, group/world write, symlink and read-only mounts; never silently chmod.
- **Dependencies / complexity / environment / gates:** Requires ownership policy; low/medium; native Linux tests. Blocks D and C on multi-user hosts; not necessarily A with disposable isolated storage. Physical hardware: no.

### C-05 — Stale mutable image bases and missing exact-image vulnerability evidence

- **Original IDs / severity:** SEC-05, AUD-REL-01 / High for public release; SEC-05 rates Medium.
- **Classification / validity:** Missing exact-image security test evidence and reliability/release concern; confirmed stale mutable base references, with CVE status unknown and no confirmed vulnerability.
- **Components / evidence:** Dockerfile uses golang:1.22.12-bookworm and debian:12.9-slim tags without digest pinning. Source-graph scanning used host Go 1.27.5 and does not cover image OS/builder; Docker Scout did not complete.
- **Root cause / impact:** Inputs are old/mutable and no exact artifact scan or SBOM evidence exists.
- **Aquarium impact:** Indirect supply-chain compromise can affect control.
- **Correction / tests / acceptance:** Use supported maintained digests; produce SBOM/provenance; scan exact images and binaries against an agreed threshold; document expiring exceptions.
- **Dependencies / complexity / environment / gates:** Packaging; medium; BuildKit, image registry metadata and scanner. Blocks D. Physical hardware: no.

### C-06 — Invalid host time can bypass acclimation and send full output

- **Original IDs / severity:** SAFE-01 / High.
- **Classification / validity:** Confirmed implementation defect.
- **Components / evidence:** automation.Engine.Evaluate permits an old but nonzero instant; acclimationPercent returns 100% at Unix time <= 1700000000. The app can send that result for a known schedule. Lunar/Seasonal clock guards do not gate ordinary schedule output.
- **Root cause / impact:** A fallback is treated as a valid schedule result without clock trust.
- **Aquarium impact:** Full configured intensity may be sent before the intended acclimation start level.
- **Correction / tests / acceptance:** Approve a fail-closed clock policy. While time is untrusted, do not send a new time-dependent result; keep output unknown, expose a clock error and reevaluate immediately when time is trusted. Test startup, restart, time-valid transition and forward/backward steps.
- **Dependencies / complexity / environment / gates:** Explicit behavior decision because it departs from source fallback; automation + app; medium; fake clock. Blocks A–C and time-dependent claims in E. Physical hardware: no.

### C-07 — K7 Mini unused channels can be persisted while API reports success

- **Original IDs / severity:** SAFE-02 / High.
- **Classification / validity:** Confirmed implementation defect.
- **Components / evidence:** API/domain accept six values 0–100; ControllerConfig.Validate lacks Mini zero-slot checks. Evaluate rejects nonzero unused channels later. Command push saves first; schedulePush records the error but does not return it, so the endpoint can report ok.
- **Root cause / impact:** Model invariants are checked after durable mutation.
- **Aquarium impact:** Old output can persist while the user is told the schedule was accepted; evaluation may retry/log every second.
- **Correction / tests / acceptance:** Reject nonzero Mini unused schedule/manual slots at model, API, profile and backup boundaries before save. Return 4xx; leave snapshot unchanged; Pro retains six channels. Evaluation failures must be surfaced and bounded.
- **Dependencies / complexity / environment / gates:** Domain before app; low/medium; API/backup/app tests. Blocks A–C and model claims in E. Physical hardware: no.

### C-08 — Unknown output is suppressed using the last attempted write

- **Original IDs / severity:** REL-01 / High.
- **Classification / validity:** Confirmed implementation defect.
- **Components / evidence:** app.outputKnownMatches compares LastAttempted, empty output error and connected transport, not observed/acknowledged state. sendOutput keeps Output.Unknown true; transport discards response bytes. Incomplete reads mark transport connected and do not force reconciliation.
- **Root cause / impact:** Attempted bytes are used as state evidence, contrary to contract that only known state can suppress sends.
- **Aquarium impact:** Current output may be suppressed while lamp state is unknown/different.
- **Correction / tests / acceptance:** Separate attempts from observed/ACK state; use a bounded current-state reassert policy while unknown, never stale replay or routine ALL_SET. Simulate write-success-without-application/incomplete reads; assert bounded HAND frequency and suppression only with valid evidence.
- **Dependencies / complexity / environment / gates:** App reconciler; medium/high; simulator needs no-apply mode. Blocks A–C and output claims in E. Physical hardware: no.

### C-09 — Lunar one-shot outputs can race newer persisted state

- **Original IDs / severity:** REL-02 / High.
- **Classification / validity:** Confirmed implementation defect.
- **Components / evidence:** App saves Lunar state, releases mutation lock, calculates from another snapshot, then queues. queue stamps current generation at enqueue, not evaluation generation.
- **Root cause / impact:** Mutation, calculation and enqueue are not one version-checked transition.
- **Aquarium impact:** Stale Lunar start/restore can briefly override newer mode.
- **Correction / tests / acceptance:** Serialize transition through calculation/enqueue or carry immutable snapshot generation and discard stale results at dispatch. Barrier-test start/stop and other mode interleavings.
- **Dependencies / complexity / environment / gates:** App command owner; medium/high; deterministic app and race tests. Blocks A–C and Lunar parity in E. Physical hardware: no.

### C-10 — Preview bypasses state-aware command ownership

- **Original IDs / severity:** REL-03 / Medium.
- **Classification / validity:** Reliability concern; confirmed.
- **Components / evidence:** Application.Command preview calls lamp.Preview in the HTTP path; it does not enter the app queue, update desired state, define expiry, or guarantee restore.
- **Root cause / impact:** A transient command is outside the desired-state reconciler and can race current output or delay it.
- **Aquarium impact:** Preview may override light without bounded restoration.
- **Correction / tests / acceptance:** Route preview through app command owner with finite lifetime and latest-state restore; canceled/superseded preview must not apply later. Test preview vs schedule/mode/cancel/flood.
- **Dependencies / complexity / environment / gates:** App actor; medium; fake clock and simulator. Blocks A for preview tests, B–C and preview parity in E. Physical hardware: no.

### C-11 — Wall-clock steps can change timed-mode duration and cached evaluation

- **Original IDs / severity:** REL-04, AUD-TEST-04 / Medium.
- **Classification / validity:** Reliability concern and missing test coverage; confirmed.
- **Components / evidence:** App persists wall-clock expiry and absolute nextEval without step detection. Pure DST tests do not exercise app timers across OS clock changes.
- **Root cause / impact:** Reboot/clock-step semantics are unspecified; backward correction can extend a mode, forward correction can end early.
- **Aquarium impact:** Feed/Maintenance profile lasts an unexpected interval.
- **Correction / tests / acceptance:** Approve expiry semantics; detect discontinuity, invalidate cached deadlines and reevaluate current time. Test forward/backward steps, DST, restart and no stale replay.
- **Dependencies / complexity / environment / gates:** App timer policy; medium; injected clock and restart tests. Blocks C; blocks B when timed modes are exercised; E timed-mode parity. Physical hardware: no.

### C-12 — Snapshot rename durability ignores directory-sync failure

- **Original IDs / severity:** REL-05 / Medium.
- **Classification / validity:** Confirmed reliability defect.
- **Components / evidence:** FileStore.Save syncs the temp file and renames it but ignores parent directory open/sync errors and returns success.
- **Root cause / impact:** Success is weaker than durable atomic-save contract on filesystems requiring directory fsync.
- **Aquarium impact:** Power loss may restore an older schedule after API success.
- **Correction / tests / acceptance:** Surface directory sync failure where supported; document filesystem guarantees. Fault-inject open/sync failures and prove no durable success is reported.
- **Dependencies / complexity / environment / gates:** Persistence package; low/medium; fault injection and native Linux check. Blocks C–D. Physical hardware: no.

### C-13 — API persistence failures do not consistently change readiness/diagnostics

- **Original IDs / severity:** REL-05, AUD-TEST-03 / Medium.
- **Classification / validity:** Confirmed implementation defect and missing coverage.
- **Components / evidence:** Application.saveSnapshot returns errors without marking readiness failed. Some service updates wrap save errors as invalid input; others return raw errors. No app-level failure test asserts consistent state/readiness.
- **Root cause / impact:** Persistence failure policy is split across handlers and lifecycle.
- **Aquarium impact:** A mutation may appear accepted while only the prior state will survive restart.
- **Correction / tests / acceptance:** Centralize storage errors. Keep prior snapshot, return server-side error (not validation 4xx), update readiness/diagnostics per contract and recover only after successful storage. Fault-inject each API mutation path.
- **Dependencies / complexity / environment / gates:** App + persistence; medium; fake failing store and HTTP tests. Blocks B–D. Physical hardware: no.

### C-14 — Automatic Lunar entry in Manual mode may wait nearly an hour

- **Original IDs / severity:** PAR-01 / High.
- **Classification / validity:** Confirmed feature-parity defect.
- **Components / evidence:** app.evaluate probes Auto eligibility, but automation.nextEvaluation schedules a minute check only if LunarActive is already true. Manual + automatic Lunar enabled but inactive schedules next local hour. ESP32 lunarSchedulerTask checks every 60s independent of Auto mode.
- **Root cause / impact:** Deadline calculation misses pending automatic eligibility while in Manual.
- **Aquarium impact:** Lunar begins late; manual output may persist into expected Lunar window.
- **Correction / tests / acceptance:** Schedule minute checks when Manual + Lunar enabled + not stopped; test entry/exit, stop override and schedule threshold at fixed instants.
- **Dependencies / complexity / environment / gates:** Automation before app integration; low; deterministic tests. Blocks B–C and Manual Lunar parity in E. Physical hardware: no.

### C-15 — Shared UI hides or overstates unknown output and lamp status

- **Original IDs / severity:** UI-01 / Medium.
- **Classification / validity:** Feature-parity/safety presentation gap; confirmed.
- **Components / evidence:** Both UIs gate warning/output status on logs capability; Docker sets logs false. UI does not consume controller status. Output styling ignores unknown and can mark last_write_ok green, although it reflects a write attempt, not ACK.
- **Root cause / impact:** Logs capability conflates diagnostics; UI maps attempted state to success.
- **Aquarium impact:** Operator may mistake unknown output for confirmed correct lighting.
- **Correction / tests / acceptance:** Separate diagnostics capability; show connection and desired/attempted/unknown distinctly on desktop/mobile. Never show confirmed output without verified evidence. Browser tests cover disconnected, unknown, failed and connected-unacknowledged.
- **Dependencies / complexity / environment / gates:** Access policy and backend contract first; medium; browser suite. Blocks A–D when using UI; E status parity. Physical hardware: no.

### C-16 — Schedule warnings are empty despite an ESP32 analyzer

- **Original IDs / severity:** API-01 / Medium.
- **Classification / validity:** Feature-parity gap; confirmed.
- **Components / evidence:** app copies AutomationResult.Warnings; engine does not populate them. ESP32 buildWarningsDoc computes dark-duration, photoperiod and peak warnings.
- **Root cause / impact:** Warning behavior was not ported; empty output implies analysis found nothing.
- **Aquarium impact:** User loses advisory visibility into schedules with long/short dark periods or peaks.
- **Correction / tests / acceptance:** Implement deterministic source-matched analysis and fields, or explicitly report capability unavailable. Test each warning and no-warning case against source-derived fixtures and UI.
- **Dependencies / complexity / environment / gates:** Automation/API/UI; medium; schedule fixtures, no hardware. Blocks B–D and warning parity in E. Physical hardware: no.

### C-17 — Repeated same-mode start resets Feed/Maintenance expiry

- **Original IDs / severity:** PAR-02 / Medium.
- **Classification / validity:** Feature-parity defect; confirmed.
- **Components / evidence:** Each app feed.start/maintenance.start replaces StartedAt/ExpiresAt. ESP32 startFeed/startMaintenance returns when the same mode is already active.
- **Root cause / impact:** Repeated request is not idempotent.
- **Aquarium impact:** Timed profile lasts longer than requested.
- **Correction / tests / acceptance:** Same-kind repeated start is a no-op while active; keep settings separate. Test repeated start, different-kind policy, stop and expiry.
- **Dependencies / complexity / environment / gates:** App timed mode; low; fake clock. Blocks B–C and timed-mode parity in E. Physical hardware: no.

### C-18 — Persisted model can disagree with detected lamp model

- **Original IDs / severity:** ARC-01 / Medium.
- **Classification / validity:** Architectural/reliability defect; confirmed.
- **Components / evidence:** internal/app/app.go adopts detected model only when ScheduleKnown is false. A later complete read with a different model does not alert or reconcile configuration.
- **Root cause / impact:** Device identity is treated as initial setup, not a runtime invariant.
- **Aquarium impact:** Model-specific channel/timed-mode profiles may target the wrong hardware layout.
- **Correction / tests / acceptance:** On mismatch, preserve schedule and stop model-dependent writes; expose a persistent actionable fault until explicit user resolution. Test Mini↔Pro mismatch before and after restart; never silently relabel stored schedules.
- **Dependencies / complexity / environment / gates:** App status/API contract; medium; simulator. Blocks A–C and model parity in E. Physical hardware: no.

### C-19 — Seasonal status reports zero rather than effective shift

- **Original IDs / severity:** API-02 / Medium.
- **Classification / validity:** Feature-parity defect; confirmed.
- **Components / evidence:** internal/app/services.go returns current_shift_minutes: 0; automation calculates seasonal shift from day-of-year.
- **Root cause / impact:** Status adapter does not expose evaluator calculation.
- **Aquarium impact:** UI misreports the schedule shift, reducing operator understanding.
- **Correction / tests / acceptance:** Return the same deterministic shift calculation used by evaluation at configured local date; test boundaries and leap years against ESP32 source.
- **Dependencies / complexity / environment / gates:** Automation/API; low/medium; deterministic clock. Blocks B–D and Seasonal parity in E. Physical hardware: no.

### C-20 — Three golden cases do not establish feature parity breadth

- **Original IDs / severity:** AUD-TEST-01 and the parity-evidence portion of TEST-01 / High for Gate E.
- **Classification / validity:** Missing coverage and feature-parity gap; confirmed. The claim that no fixture consumer exists is rejected separately in C-33.
- **Components / evidence:** tests/consumers executes three fixtures through Engine.Evaluate. Matrix includes many schedules, modifiers, precedence combinations, backup and route behavior not covered by those fixtures.
- **Root cause / impact:** Representative happy-path fixtures are mistaken for broad behavioral equivalence.
- **Aquarium impact:** Modifier combinations may differ from firmware without detection.
- **Correction / tests / acceptance:** Build a source-indexed fixture corpus across Mini/Pro, modifiers, timed modes, Lunar boundaries, DST and invalid inputs. Compare exact outputs and precedence; independently review fixture provenance. No full-parity label until every applicable matrix row has evidence.
- **Dependencies / complexity / environment / gates:** Automation and tests; high; ESP32 source comparison, no hardware for deterministic cases. Blocks E. Physical hardware: no.

### C-21 — Protocol implementation is duplicated without shared conformance vectors

- **Original IDs / severity:** ARC-02 / Medium.
- **Classification / validity:** Missing conformance-test coverage; confirmed protocol duplication creates drift risk but no incompatibility is demonstrated.
- **Components / evidence:** docker-controller/internal/transport and pc-bridge/internal/k7tcp separately encode/decode the proprietary stream. No shared cross-implementation vectors establish equivalent framing/time behavior.
- **Root cause / impact:** Independent protocol fixes can drift.
- **Aquarium impact:** Future drift could corrupt schedule/time commands.
- **Correction / tests / acceptance:** Add documented byte-level conformance vectors consumed by both implementations, or record a decision why module extraction is not justified. Do not restructure protocol code solely to remove duplication.
- **Dependencies / complexity / environment / gates:** Cross-platform test ownership; medium; unit tests. Blocks E claim of protocol parity, not isolated bench after transport-specific gates. Physical hardware: no.

### C-22 — Lamp behavior, acknowledgements and recovery remain hardware-dependent

- **Original IDs / severity:** AUD-HW-01 / High gate uncertainty.
- **Classification / validity:** Hardware-dependent uncertainty, not an implementation defect.
- **Components / evidence:** No physical lamp was contacted. Simulator does not prove whether writes change output, persist, ACK, or what lamp does after controller/Wi-Fi/power loss. Reports explicitly retain these unknowns.
- **Root cause / impact:** Proprietary firmware semantics are not observable from source alone.
- **Aquarium impact:** Actual brightness after command loss, restart or timeout is unknown.
- **Correction / tests / acceptance:** After software and native-network prerequisites pass, run an approved isolated bench protocol with independent output observation and power/network failure cases. Record model/firmware and raw evidence; no ACK claim from a drain.
- **Dependencies / complexity / environment / gates:** Requires explicit separate hardware authorization and isolated lamp; physical bench. Blocks A now, B–C and hardware-dependent portions of E. Physical hardware: yes, only after all Gate A entry criteria and separate user authorization.

### C-23 — Native Linux Wi-Fi routing/source binding is unvalidated

- **Original IDs / severity:** AUD-NET-01 / High for deployment.
- **Classification / validity:** Missing environment validation; confirmed limitation, not code defect.
- **Components / evidence:** Runtime tests used Docker Desktop Linux VM on macOS, including emulated AMD64. No native Linux host networking, interface routing, source IP or firewall test exists.
- **Root cause / impact:** Docker Desktop host networking differs from Linux host networking.
- **Aquarium impact:** Lamp traffic may use the wrong interface or fail after deployment.
- **Correction / tests / acceptance:** Validate on native Linux with Ethernet default route and dedicated lamp Wi-Fi; capture route/source selection, LAN HTTP bind/firewall and recovery with lamp simulator, before physical testing.
- **Dependencies / complexity / environment / gates:** Packaging/networking; medium; native Linux host required. Blocks A–D. Physical hardware: no.

### C-24 — No assembled browser-level shared UI contract suite

- **Original IDs / severity:** AUD-TEST-02 / Medium.
- **Classification / validity:** Missing test coverage; confirmed.
- **Components / evidence:** API fake-service tests plus assembled HTTP tests exist, but no browser-driven desktop/mobile test verifies rendered unknown state, route payloads, capability-driven controls, profile/backup workflows and static assets together.
- **Root cause / impact:** Handler tests do not prove canonical UI consumption.
- **Aquarium impact:** Incorrect UI may conceal failed or unknown lighting state.
- **Correction / tests / acceptance:** Add browser automation against assembled app using lamp unavailable and simulator cases. Assert all control/display flows and fail on external-network dependency.
- **Dependencies / complexity / environment / gates:** C-15 UI corrections and security policy; medium; browser runner. Blocks B–D and E UI parity. Physical hardware: no.

### C-25 — Build artifact lacks source revision identity

- **Original IDs / severity:** AUD-REL-02 / Low.
- **Classification / validity:** Documentation deficiency; confirmed source-revision identity is absent.
- **Components / evidence:** cmd version defaults to dev, Git reports unknown, build disables VCS metadata and Docker image has no source/revision labels.
- **Root cause / impact:** Running binary/image cannot be tied to source commit.
- **Aquarium impact:** Delays incident diagnosis and rollback selection.
- **Correction / tests / acceptance:** Inject version and revision reproducibly; add OCI source/revision labels and expose non-secret build identity in diagnostics. Test exact commit identity in binary and image inspection.
- **Dependencies / complexity / environment / gates:** Packaging/build; low; CI/build checks. Blocks D. Physical hardware: no.

### C-26 — Host network/firewall setup guidance is incomplete

- **Original IDs / severity:** AUD-DEPLOY-01 / Medium.
- **Classification / validity:** Documentation deficiency; confirmed.
- **Components / evidence:** networking/troubleshooting docs do not provide a complete host-interface route, source-bind, firewall and subnet-conflict procedure validated on Linux.
- **Root cause / impact:** Host-specific network configuration is a core deployment prerequisite.
- **Aquarium impact:** Controller may be unreachable or lamp commands misrouted.
- **Correction / tests / acceptance:** Document verified Debian/Ubuntu steps, route checks, firewall ports, safe rollback and subnet conflicts; distinguish examples from tested facts.
- **Dependencies / complexity / environment / gates:** C-23 native Linux evidence; low/medium; native Linux. Blocks C–D. Physical hardware: no.

### C-27 — Backup, upgrade and rollback procedures are incomplete

- **Original IDs / severity:** AUD-DEPLOY-02 / Low.
- **Classification / validity:** Documentation deficiency; confirmed.
- **Components / evidence:** No complete tested operator procedure for backup, restore, schema migration, image rollback and recovery after corrupt data.
- **Root cause / impact:** Atomic file replacement alone does not provide operational recovery.
- **Aquarium impact:** Upgrade failure may leave controller unavailable or old schedule restored unexpectedly.
- **Correction / tests / acceptance:** Write and exercise versioned backup/restore/rollback steps using disposable data; document compatibility and recovery outcomes.
- **Dependencies / complexity / environment / gates:** C-12/C-13 policy; low/medium; disposable Linux data volume. Blocks C–D. Physical hardware: no.

### C-28 — README retains pre-assembly claims

- **Original IDs / severity:** AUD-DOC-01 / Low.
- **Classification / validity:** Documentation defect; confirmed at audited baseline.
- **Components / evidence:** README says executable/handlers are absent and image cannot be built, despite cmd and Dockerfile being integrated.
- **Root cause / impact:** Stage 7 documentation update missed primary user entry point.
- **Aquarium impact:** Operator may follow incorrect deployment expectations.
- **Correction / tests / acceptance:** Update README from verified current runtime; add a doc check for obsolete phrases and validate commands.
- **Dependencies / complexity / environment / gates:** None; low. Blocks D until corrected. Physical hardware: no.

### C-29 — Go tests and fixtures enter Docker build context

- **Original IDs / severity:** AUD-PKG-01 / Low.
- **Classification / validity:** Architectural/build-boundary defect; confirmed build context includes test sources, with no evidence of secret leakage.
- **Components / evidence:** Root .dockerignore re-includes docker-controller/** to supply the module; Go tests and testdata are therefore available to BuildKit.
- **Root cause / impact:** Context rules include source needed for compile but do not exclude non-build inputs.
- **Aquarium impact:** No direct output impact; increases build transfer and source exposure to build stages.
- **Correction / tests / acceptance:** Exclude test files/fixtures after copying required module sources, while retaining assets and reproducible builds. Inspect context manifest and build both platforms.
- **Dependencies / complexity / environment / gates:** Packaging; low; BuildKit. Blocks D only if secret/sensitive files are present; otherwise cleanup. Physical hardware: no.

### C-30 — Runtime image omits repository license notice

- **Original IDs / severity:** AUD-REL-03 / Low.
- **Classification / validity:** Documentation/distribution deficiency; confirmed runtime image omits the repository license notice.
- **Components / evidence:** Dockerfile does not copy root LICENSE into runtime filesystem.
- **Root cause / impact:** Recipients of the image do not receive the upstream MIT notice in the artifact.
- **Aquarium impact:** None; legal/distribution risk.
- **Correction / tests / acceptance:** Include applicable license and third-party notices; inspect image contents.
- **Dependencies / complexity / environment / gates:** Packaging; low; image inspection. Blocks D. Physical hardware: no.

### C-31 — Runtime lacks optional read-only filesystem and capability hardening

- **Original IDs / severity:** AUD-SEC-02 / Low.
- **Classification / validity:** Reliability concern and optional security hardening gap; confirmed absence, not an exploit.
- **Components / evidence:** Compose has no read_only setting, tmpfs policy or explicit capability drop. Container is already non-root and requests no added capability.
- **Root cause / impact:** Compromise has more writable filesystem surface than needed.
- **Aquarium impact:** A compromised process could alter container-local files; persistent /data remains needed.
- **Correction / tests / acceptance:** Prefer read-only root, tmpfs for bounded temp, drop all unnecessary capabilities; verify startup, health and persistence under those settings.
- **Dependencies / complexity / environment / gates:** Packaging/app temp-file audit; low/medium; Docker runtime. Blocks D, not A. Physical hardware: no.

### C-32 — Channel preference and model-specific UI parity is partial

- **Original IDs / severity:** Audit 01 parity-matrix row “Per-channel brightness limits and channel visibility”, qualified / Medium.
- **Classification / validity:** Feature-parity gap; partially confirmed.
- **Components / evidence:** Desktop/mobile have channel caps; desktop visibility is local and zeroes hidden channels during buildPushBase. Mobile lacks hide-channel controls; domain preference fields are not consistently persisted/applied by app.
- **Root cause / impact:** UI preference behavior is not a shared backend contract.
- **Aquarium impact:** A channel the user expects hidden may be included in pushed schedule on another client.
- **Correction / tests / acceptance:** Specify whether channel caps/visibility are UI-local or persistent controller settings; preserve upstream behavior and make desktop/mobile consistent. Test Mini/Pro, profile export/restore and schedule push.
- **Dependencies / complexity / environment / gates:** Requires product/contract decision; UI + app; medium; browser tests. Blocks E. Physical hardware: no.

### C-33 — Audit 01 claim that no fixture-consumer test exists is false

- **Original ID / original severity:** TEST-01 / no severity assigned; consolidated Low for traceability only.
- **Classification / validity:** False positive with supporting evidence.
- **Components / evidence:** tests/consumers/consumers_test.go defines TestProductionAutomationConsumesESP32GoldenFixtures and executes the production evaluator for the three checked-in fixtures.
- **Root cause / impact:** Audit 01 missed the later Stage A consumer test.
- **Aquarium impact:** None directly. Broader corpus insufficiency remains C-20.
- **Correction / tests / acceptance:** No code correction. Retain the permanent consumer test and cite this finding as rejected; continue expanding the corpus under C-20.
- **Dependencies / complexity / environment / gates:** None; no physical hardware. Does not block a gate. Physical hardware: no.

## Gate impact at this baseline

| Gate | Decision | Current blockers |
|---|---|---|
| A — Safe isolated bench | **NO-GO** | C-01, C-06 through C-09, C-14, C-15, C-22 and C-23. Before any lamp write, resolve unauthorized control, clock/full-output behavior, Mini mutation, unknown-output suppression, stale Lunar actions and UI ambiguity; validate networking on native Linux. This does not authorize contact. |
| B — Supervised stocked aquarium | **NO-GO** | A plus C-02, C-10, C-11, C-17, C-18, C-24. Supervision does not replace safe command-state behavior or security controls. |
| C — Unattended production | **NO-GO** | B plus C-03, C-04 policy, C-12, C-13, C-19, C-26, C-27 and endurance validation. |
| D — Public release | **NO-GO** | C plus C-05, C-25, C-28, C-30, C-31 and access-control decision. |
| E — Full ESP32 parity | **NO-GO** | C-06 through C-21 as applicable, C-22 evidence, C-24 and C-32; a complete matrix and independent evidence review are required. |

These gate decisions are assessment only. Physical testing remains separately unauthorized until the user approves a plan after remediation and independent review.
