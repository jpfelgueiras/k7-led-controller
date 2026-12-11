# Independent Audit 02 — Security, Reliability and Aquarium Safety

**Target:** `ee0e30a95f8031e2a7983aedbea152f9322695e7`

**Audit date:** 2026-12-11

**Recommendation:** **NO-GO for controlled physical lamp testing at this commit.**
**Deployment recommendation:** **NO-GO for unattended production or public release.**

## Executive assessment

The integrated controller has sound baseline controls: it binds only the configured specific IP, starts without the lamp, keeps lamp connectivity out of liveness/readiness, bounds JSON bodies, validates many numeric fields, uses atomic replacement for persisted snapshots, runs as UID/GID 10001, does not request privileged mode or extra capabilities, and never reports a lamp acknowledgement that has not been proven. It also avoids routine `ALL_SET` schedule writes and does not synthesize missing schedule rows.

Those controls do not make the current unauthenticated HTTP surface acceptable on a home LAN. Any device that can reach the selected host address can read configuration and backups, change schedules and timed modes, control brightness, and restore configuration. A local handler probe also confirmed that a browser-simple cross-origin `text/plain` request containing JSON reaches the preview command. No Origin/CSRF check or authentication blocks it. A specific bind address limits interfaces; it does not authenticate clients or enforce a firewall.

The main aquarium-safety blockers are that a persisted schedule can be evaluated against an invalid system clock and produce an unacclimated scheduled value; K7 Mini schedules with nonzero unused channels can be accepted and persisted even though the engine rejects them; and output reconciliation uses the last attempted write to suppress future sends while the reported output remains unknown. Concurrent Lunar start/stop requests can also enqueue a one-shot result computed from a state snapshot that is no longer current.

The source and test evidence support offline application operation and conservative reporting, but they do not establish lamp output, acknowledgement semantics, physical behavior on disconnect/power loss, native Linux host networking, or complete ESP32 parity. Those unknowns remain material for production.

## Scope and evidence

The checkout was verified at the target commit with no pre-existing working-tree changes. I read `AGENTS.md`, the approved architecture and interface contracts, the risk assessment, implementation reports 01–05, and the final integration report. Relevant source review covered `cmd/k7-controller`, API handlers, application reconciliation and services, automation, domain validation, transport, configuration, persistence, the Dockerfile and Compose file.

Safe checks run during this audit:

| Check | Result |
| --- | --- |
| `go test -race ./...` from `docker-controller/` | Passed: 345 tests across 13 packages. |
| `go vet ./...` from `docker-controller/` | Passed with no diagnostics. |
| `go run golang.org/x/vuln/cmd/govulncheck@latest ./...` | Passed: no Go vulnerabilities found for the scanned source graph under the host Go 1.27.5 toolchain. The Docker builder toolchain and OS packages were not covered by this result. |
| Browser-shaped handler probe using `httptest` and a fake service | Reproduced: `POST /api/preview`, `Origin: https://attacker.example`, `Content-Type: text/plain`, and valid JSON returned HTTP 200 and invoked `preview`; `Access-Control-Allow-Origin` was empty. The probe file was removed. |
| `docker scout cves k7-controller:stage7-final-amd64` | Not completed: Docker Scout required Docker login. No full image CVE result is claimed. |

The handler probe proves request acceptance by the API, not a complete exploit from a remote website in every browser. Browser Local Network Access/private-network policies differ and may require user permission. A permitted browser, same-LAN client, compromised IoT device, or routed client can still send requests directly; CORS response blocking alone would not undo a state-changing request.

No physical lamp, lamp AP, or hardware simulator representing verified firmware was contacted. This audit did not modify production source or existing tests.

## Positive controls and acceptable documented limitations

- `HTTP_HOST` is required and must be a specific unicast address. The process binds exactly that address. The application does not configure Wi-Fi, routing, forwarding, or NAT.
- API bodies are limited to 1 MiB and parsed as one JSON object. Channel ranges, schedule dimensions, backup kind/schema, and several mode bounds are checked. Backup restore applies deeper domain/runtime validation. No path is taken from a backup and used as a filesystem path.
- Static assets are opened from an injected `fs.FS`, only served for GET/HEAD, and names containing `..` are rejected. No path traversal or directory listing was found in the reviewed serving path.
- Persistence uses a temporary file with mode `0600`, syncs the file, closes it, and renames it over the snapshot. Corrupt or future-version state is rejected rather than replaced with a generated schedule.
- The runtime container is configured as UID/GID 10001, uses host networking, and has no `privileged` setting, added Linux capability, or Docker socket mount. Host networking removes Docker network isolation, so firewall/segmentation remains necessary.
- No Wi-Fi password or other application secret is configured or logged. The app logs its listen address/version and transport/application errors; startup logs include the lamp IP but not credentials.
- Lamp command ownership is serialized at the transport socket boundary. Socket reads/writes have deadlines and are closed on context cancellation; retries are bounded, and `ALL_SET` is not retried.
- The application uses one cancellable runtime loop and stops its ticker on shutdown; SIGTERM marks readiness false and joins the app worker. The reconciler evaluates current state instead of replaying missed ticks, and its output queue is one-item latest-wins. No deadlock or data race was demonstrated by the audit's race suite, and I found no lock-order inversion in the reviewed paths. The semantic Lunar race in REL-02 and unbounded direct HTTP waiters in SEC-02 remain.
- The automation evaluator applies a fixed modifier order (`internal/automation/engine.go:110-182`). This audit did not establish a new precedence defect, but the implementation report and final integration report describe only a limited set of cross-implementation fixtures; they do not prove every modifier combination or full ESP32 parity.
- Liveness/readiness are application-local and do not become unhealthy solely because the lamp is offline, consistent with the contract. API-triggered persistence failure can still leave readiness stale as described in REL-05.
- A fresh installation does not invent a schedule while the lamp is offline. An incomplete read does not become a 24-row schedule. With a saved valid schedule, the controller retains that schedule and can reconcile from it; this is a deliberate recovery policy, but the lamp's current output remains unverified.
- It is appropriate for development that acknowledgement status remains false/unknown, `/api/wifi/signal` is unavailable, physical hardware and native Linux networking have not been tested, and feature parity remains incomplete. These are not evidence of production readiness.

## Findings

Severity uses **High** where an untrusted client or runtime failure can change lighting or remove effective control; **Medium** where the primary consequence is resource/durability risk or bounded transient output uncertainty. Each acceptance criterion is intended to be testable without aquarium hardware.

### SEC-01 — Unauthenticated LAN control API is vulnerable to cross-origin actions

**Severity: High. Blocker for controlled hardware testing, unattended deployment, and public release.**

**Source references:** `docker-controller/internal/api/server.go:53-71,103-145,333-360,460-484`; `docker-controller/cmd/k7-controller/main.go:79-94`; `docker-controller/docker-compose.yml:7-22`; `docs/docker-controller/risk-assessment.md:5-9`; `docs/docker-controller/integration/final-integration-report.md:105-117`.

**Trigger and evidence:** A reachable client sends a state-changing API request. Routes include preview, manual brightness, schedule push, configuration, backup restore, timed modes, Lunar controls, and profile deletion. The API has no authentication, authorization, Origin validation, CSRF token, or CORS middleware. `decodeBody` accepts valid JSON without checking `Content-Type`. In the local probe, a `text/plain` POST with an attacker Origin returned 200 and invoked the command service. The browser need not read the response for the action to execute.

**Impact:** A compromised or guest LAN device can alter intensity, schedule, mode, or persistent configuration. A website opened by a user may also attempt a browser-simple request where browser policy permits access. HTTP is plaintext, so an attacker able to observe the LAN can see schedules/configuration and command traffic. `HTTP_HOST` and host firewall instructions reduce reachability only when configured correctly; the application does not enforce a trusted-client list.

**Observed behavior:** Requests reach handlers based on path and method only. No `Origin` or authorization decision occurs before `Services.Command`/`Update`. CORS absence can prevent script access to a response but does not prevent a simple request from being sent.

**Recommended remediation:** Add an explicit access-control design before physical testing: authenticate state-changing and sensitive read routes, authorize operations, reject cross-origin requests using a strict Origin/CSRF policy, and set appropriate browser security headers. If the intended model is a dedicated isolated VLAN plus host firewall, document and verify those controls and still protect against clients inside that segment. Do not treat a home LAN as inherently trusted.

**Acceptance criteria:** Unauthenticated GETs cannot retrieve backup/configuration and unauthenticated mutations return 401/403. Tests show cross-origin form/fetch requests cannot mutate state, including `text/plain` JSON and missing/forged Origin cases. An authenticated same-origin client can use the canonical UI. Deployment tests confirm only the intended interface/segment can reach the service.

### SEC-02 — Slow request bodies and unbounded HTTP concurrency can exhaust the process

**Severity: High. Blocker for unattended deployment and public release.**

**Source references:** `docker-controller/cmd/k7-controller/main.go:88-93`; `docker-controller/internal/api/server.go:460-484`; `docker-controller/internal/transport/transport.go:72-92,225-245`.

**Trigger:** One or more clients hold request bodies or many concurrent API connections open. The server configures `ReadHeaderTimeout` and `IdleTimeout`, but not `ReadTimeout`, `WriteTimeout`, `MaxHeaderBytes`, an active-connection limit, or a request semaphore. The body decoder caps bytes at 1 MiB, but `io.ReadAll` has no body-read deadline. The Go default header limit is finite, but is not explicitly set. Transport command callers serialize through a one-token channel with no bounded waiter queue or FIFO guarantee.

**Impact:** Slow bodies can retain handler goroutines and sockets. A burst of direct reads/previews/time commands can create many handlers waiting for the transport owner and consume memory; direct API operations bypass the reconciler's one-item latest-wins queue and normal read-probe backoff. The host-networked process shares the host's network namespace. An outage can therefore affect the UI/automation service even when the lamp itself is offline.

**Observed behavior:** There is a per-body byte cap and per-socket lamp deadlines, but no application-level request concurrency/backpressure control. The one-item automation queue bounds only reconciler commands, not HTTP requests waiting for direct transport calls.

**Recommended remediation:** Set an overall request-read deadline and explicit header/body limits; bound active handlers and lamp-operation waiters; reject overload promptly with 429/503; ensure cancellation releases waiters; consider rate limits for read/preview/time endpoints. Keep health/status paths responsive under saturation.

**Acceptance criteria:** A slow body is closed within a configured finite deadline. Flood tests with blocked lamp operations prove handler count, waiting commands, memory, and file descriptors stay within configured bounds; excess work is rejected; after release/cancellation the controller recovers and health endpoints remain responsive.

### SEC-03 — Profile writes have no count or aggregate storage quota

**Severity: Medium. Blocker for unattended deployment if untrusted clients can write; public release blocker.**

**Source references:** `docker-controller/internal/api/server.go:460-484,572-580`; `docker-controller/internal/app/services.go:288-305`; `docker-controller/internal/persistence/file_store.go:26-45,67-80`.

**Trigger:** Repeated valid `POST /api/profiles` calls use distinct names and profile bodies. Each request is capped at 1 MiB, but the number of profiles, name length, per-profile semantic size, and aggregate snapshot size are not bounded. Each save marshals and rewrites the complete snapshot; startup reads the entire file into memory.

**Impact:** Disk usage, save latency, startup memory, and JSON decode work grow without bound. Disk exhaustion makes later settings/profile writes fail. This interacts with SEC-01 because the route has no client access control. The API surfaces a save error, but `saveSnapshot` does not mark readiness failed for an API-triggered persistence error.

**Observed behavior:** A profile body is stored as arbitrary `json.RawMessage` under a trimmed user-provided key. No count/aggregate quota is checked before persistence.

**Recommended remediation:** Validate name length/characters and profile shape; set per-profile, count, and total snapshot limits; reject before mutating; expose persistence failure in readiness/diagnostics; add disk-space/error handling and a defined retention/export path.

**Acceptance criteria:** Tests cover maximum accepted profile count/size, reject the next profile without changing the prior snapshot, and verify bounded startup memory/work on the largest supported file. Simulated disk-full save errors are returned and make readiness/diagnostics accurately indicate persistence failure.

### SEC-04 — Existing bind-volume permissions are not checked

**Severity: Medium. Local-host threat; public deployment-hardening blocker.**

**Source references:** `docker-controller/internal/config/config.go:158-184`; `docker-controller/internal/persistence/file_store.go:82-115`; `docker-controller/Dockerfile:35-45`; `docker-controller/docker-compose.yml:21-22`.

**Trigger:** The operator mounts an existing `DATA_PATH` directory with group/other write permission or unexpected ownership. `PrepareDataDir` creates missing directories as `0750`, but explicitly preserves existing permissions and checks only that the process can create a temporary file. Snapshot files are `0600`; a directory writable by an untrusted local principal can permit replacement/removal depending on its ownership and sticky-bit policy, so file mode alone does not close the directory boundary.

**Impact:** A host-local user with write access to the mount can tamper with controller schedules/runtime state, potentially causing different lighting output on restart. This is not a remote network exploit; it is a host-volume trust boundary.

**Recommended remediation:** At startup validate ownership and reject group/other-writable data directories unless an explicit unsafe override is set. Document UID/GID and mode for both named volumes and bind mounts. Keep the snapshot at `0600`; consider no-follow/symlink protections for the configured path.

**Acceptance criteria:** Startup rejects or clearly warns on insecure volume ownership/mode according to the chosen policy. Tests exercise restrictive, group-writable, world-writable, wrong-owner, and symlink cases without modifying an existing unsafe directory silently.

### SEC-05 — Image toolchain and runtime base are stale, mutable tags; image CVE status is unknown

**Severity: Medium. Blocker for public release; production hardening item.**

**Source references:** `docker-controller/Dockerfile:3,25-45`; `docker-controller/go.mod`; `docs/docker-controller/implementation/04-packaging.md` sections 2, 7–8; `docs/docker-controller/integration/final-integration-report.md:112-117`.

**Trigger/evidence:** The builder is `golang:1.22.12-bookworm`, and runtime is `debian:12.9-slim`; neither is digest-pinned. The module declares Go 1.22 and has no external Go module dependencies. `govulncheck` found no vulnerabilities in the scanned module/source graph using host Go 1.27.5. Docker Scout could not scan the local image because the CLI required Docker login. No OS-package or exact Go 1.22.12 binary CVE result is available.

**Impact:** The builder uses an unsupported Go release line at this audit date, the runtime tag is an old Debian point release, and mutable tags do not establish reproducible image contents. This report does not assert a specific CVE; image vulnerability status is unknown.

**Recommended remediation:** Move to a supported Go toolchain and maintained Debian runtime (or a smaller supported runtime), pin both by digest, automate base-image and compiled-binary vulnerability scans, and record SBOM/provenance for released images. Retain the non-root runtime identity and required timezone/certificate data.

**Acceptance criteria:** CI records the resolved builder/runtime digests, runs a vulnerability scan against the exact release image and compiled binary, fails on the agreed severity threshold, and documents exceptions with expiry. A rebuild from the same declared inputs produces the intended reproducible artifact policy.

### SAFE-01 — Invalid system time can bypass acclimation and send full scheduled output

**Severity: High. Blocker for controlled physical testing and unattended deployment.**

**Source references:** `docker-controller/internal/automation/engine.go:65-110,271,305-324`; `docker-controller/internal/app/app.go:287-334,410-435`; `docs/docker-controller/risk-assessment.md:22,37`.

**Trigger:** The host starts with a pre-sane or otherwise incorrect wall clock while a valid persisted schedule and acclimation settings are present. `Evaluate` validates that `At` is nonzero but does not reject an unsane time for ordinary schedule evaluation. `acclimationPercent` returns 100% when Unix time is at/before `1700000000`; the `timeIsSane` guard is used for Lunar/Seasonal paths, not as a global output gate. When a valid schedule is known and the lamp is reachable, the app sends the evaluated result.

**Impact:** An acclimation schedule intended to start at a lower percentage can be evaluated at 100%, potentially producing the configured maximum channel intensity before the host clock is corrected. The effect is especially relevant after host power loss before NTP/time synchronization.

**Observed behavior:** The engine has a deterministic invalid-clock fallback of 100% acclimation rather than a not-ready/error result. The application does not wait for time synchronization before reconciling an existing schedule.

**Recommended remediation:** Add a global trustworthy-clock gate for time-dependent automation. On invalid time, retain configuration, keep the lamp output explicitly unknown, and use a documented fail-safe policy that does not infer an appropriate schedule. Clear the gate only after a defined time-validity check; re-evaluate current state after correction. Do not silently substitute an arbitrary zero or maximum output.

**Acceptance criteria:** Deterministic-clock app tests start with epoch/old time and an active acclimation schedule whose output is 100% at steady state; no full-intensity command is sent before clock validity. Tests cover clock becoming valid, persisted restart, and operator-visible reason/status. No hardware test is required to establish this gate.

### SAFE-02 — K7 Mini invalid channels can be persisted while the API reports success

**Severity: High. Blocker for controlled physical testing and unattended deployment.**

**Source references:** `docker-controller/internal/api/server.go:504-553`; `docker-controller/internal/app/services.go:218-280`; `docker-controller/internal/app/app.go:311-334,557-569`; `docker-controller/internal/domain/model.go:201-239`; `docker-controller/internal/automation/engine.go:74-99`.

**Trigger:** A caller submits a valid-range six-channel `/api/hand` or `/api/push` payload for a K7 Mini with a nonzero value in channel slots 4–6. The API validates 0–100 and row shape but does not validate those slots against the configured model. `ControllerConfig.Validate` also does not enforce Mini zero slots. The automation engine later rejects a Mini schedule or manual output containing a nonzero unused channel. `schedulePush` records an automation error and returns without returning it to the caller; `/api/push` then returns `{ "ok": true }` after the bad state has already been persisted.

**Impact:** The last valid light output can remain in place indefinitely while the engine repeatedly evaluates the invalid state. The periodic loop leaves `nextEval` unchanged on evaluation error, so it retries/logs on each one-second tick. Depending on the prior lamp state, this can mean unexpected prolonged brightness or darkness. A malformed backup/config can reach the same model-specific gap.

**Observed behavior:** General channel range validation passes, config/runtime persistence succeeds, model-specific validation fails only in `Evaluate`, and the handler still returns success. No output is fabricated or sent after the engine error, but the previous output is not known to be safe.

**Recommended remediation:** Enforce model-specific channel invariants at the shared domain/config and every API/import boundary before persistence. Propagate `schedulePush` evaluation failures to the API. On a persisted state that cannot evaluate, mark automation not ready and apply an explicit recovery policy; do not hot-loop error logging.

**Acceptance criteria:** For Mini, nonzero unused schedule/manual channels are rejected with 4xx before persistence; `controller.json` remains byte-for-byte unchanged and no lamp command is emitted. Pro accepts supported channel values. Backup restore follows the same checks. An evaluation error is visible in readiness and uses bounded retry/backoff rather than one-second error churn.

### REL-01 — Unknown output is treated as matching the last attempted write

**Severity: High. Blocker for controlled physical testing and unattended deployment.**

**Source references:** `docker-controller/internal/app/app.go:311-334,372-377,410-435,448-465`; `docker-controller/internal/transport/transport.go:151-163,202-218,415-422`; `docker-controller/internal/api/server.go:227-233`; `docs/docker-controller/interface-contracts.md:76-80,96-99,121-123`.

**Trigger:** A `SetManual` write succeeds at the TCP write/drain layer but the lamp does not apply the command, or the response/actual output cannot be verified. `sendOutput` correctly keeps `Output.Unknown=true` and clears `LastError` on a nil transport error. The transport explicitly discards control response bytes and does not validate an ACK. Later `outputKnownMatches` compares desired channels with `LastAttempted`, checks only `LastError==""` and connected TCP status, and does not check `Output.Unknown` or a read-back value.

**Impact:** The controller can suppress a needed reassertion based on an unacknowledged attempt. This is most visible when lamp reads are incomplete: `recordLampError` marks the transport connected, does not set `forceOutput`, and the saved schedule may remain eligible. After the first attempt, a later evaluation of the same desired output may be considered a match although actual output is still unknown. The app may leave output wrong until a later full read, desired change, or connection transition.

**Observed behavior:** API status truthfully reports unknown, but internal reconciliation uses weaker evidence than the approved “suppress only when last state is known” contract. Complete successful state reads force an output send on the normal one-minute probe cadence, which partly mitigates this case and also increases transient `HAND` command frequency. Incomplete reads do not trigger the same force-reconcile path.

**Recommended remediation:** Base deduplication on an explicit known/read-back state, not `LastAttempted`. Separate “bytes written,” “transport exchange,” “read-back observed,” and “lamp acknowledgement proven.” When output remains unknown, choose a bounded reconciliation policy that safely reasserts the current calculated output without replaying stale queued commands or creating an uncontrolled loop. Preserve `ALL_SET` single-attempt behavior.

**Acceptance criteria:** Tests simulate a TCP write that returns success without applying output, followed by incomplete reads; the status remains unknown and the controller does not suppress required bounded reconciliation. A matching observed state suppresses duplicates only when evidence supports that state. Tests assert a configured upper bound on routine `HAND` frequency and prove no recurring `ALL_SET` is emitted.

### REL-02 — Lunar one-shot outputs can race with later persisted transitions

**Severity: High. Blocker for controlled physical testing and unattended deployment.**

**Source references:** `docker-controller/internal/app/services.go:377-409`; `docker-controller/internal/app/app.go:519-555`; `docker-controller/internal/automation/engine.go:185-234` (`StartLunar`/`StopLunar`); `docs/docker-controller/implementation/02-automation.md` sections 5 and 8; `docs/docker-controller/risk-assessment.md:16`.

**Trigger:** Concurrent Lunar start and stop API requests interleave. `saveSnapshot` protects each persistence mutation with `mutationMu`, but the lock is released before `automationInput`, `StartLunar`/`StopLunar`, and `queue`. `queue` assigns the generation current at queue time rather than carrying a generation tied to the snapshot used for evaluation. An older one-shot result can therefore be queued after a newer transition and appear to have the newer generation.

**Impact:** A stale start/restore brightness command can briefly override the latest persisted Lunar state. The worker re-evaluates after sending a queued output, which can correct it on a later tick, but the one-shot result can still reach the lamp first. The report's known ESP32 task/API races do not excuse this application-level race; the Linux integration contract calls for serialized transitions and stale-command discard.

**Observed behavior:** Transport serialization guarantees one socket operation at a time, not semantic ordering across save/evaluate/queue. There is no transition-wide lock or compare-and-discard generation check around the one-shot calculation.

**Recommended remediation:** Serialize each transition as one operation from state mutation through evaluation and enqueue, or calculate from a versioned immutable snapshot and discard if that version is no longer current. Apply the same rule to any API operation that produces a command from a saved snapshot.

**Acceptance criteria:** A deterministic barrier-based concurrency test interleaves start/stop at each boundary and asserts every emitted command corresponds to the latest committed runtime state; repeated `go test -race` does not reveal a state race. The final status and returned API state agree with the command that can reach the lamp.

### REL-03 — Preview commands bypass controller reconciliation and can override desired output

**Severity: Medium. Controlled hardware testing blocker until live-preview behavior is bounded; production blocker.**

**Source references:** `docker-controller/internal/app/services.go:197-217`; `docker-controller/internal/app/app.go:257-338,410-435,541-555`; `docker-controller/internal/transport/transport.go:158-163,225-245`.

**Trigger:** A preview request arrives concurrently with an automation output or another API command. The service calls `lamp.Preview` directly from the HTTP handler rather than placing the preview in the app reconciler's latest-wins queue. Transport ownership serializes full socket exchanges, but it does not guarantee which waiting caller acquires the token first or couple preview to a desired-state transition. A successful preview does not update the app's desired state or request immediate reconciliation.

**Impact:** A preview can reach the lamp after a scheduled/manual desired output and temporarily override it. The next complete lamp read normally forces output reconciliation on the minute probe, but incomplete reads do not force that path; the preview command itself has no expiry/restore guarantee in verified protocol evidence. A flood can also delay reconciler operations behind direct transport waiters (SEC-02).

**Observed behavior:** The transport returns success after TCP write while ignoring response bytes, and controller output remains unknown. The direct preview call refreshes transport status but does not enter the app's command queue or bind the request to a preview lease/deadline.

**Recommended remediation:** Model preview as a bounded, state-aware operation owned by the app command actor. Define its lifetime/restore semantics from verified upstream behavior; after expiry or cancellation, recalculate and reconcile the latest desired state. Keep preview operations within the same bounded queue/backpressure policy as other commands.

**Acceptance criteria:** Deterministic concurrent preview/schedule tests prove the latest committed desired state is restored within a documented bounded interval, canceled previews cannot later apply stale output, and request flooding cannot starve the reconciler. API and status responses continue to distinguish write attempt from confirmed output.

### REL-04 — Wall-clock steps are not explicitly reconciled and can extend/shorten timed modes

**Severity: Medium. Unattended production blocker until behavior is defined and verified.**

**Source references:** `docker-controller/internal/app/app.go:257-335,385-397`; `docker-controller/internal/automation/engine.go:589-635`; `docker-controller/internal/domain/model.go:106-130`; `docs/docker-controller/interface-contracts.md:84,94,98`.

**Trigger:** The host clock steps backward/forward, or crosses a daylight-saving transition while the app holds an absolute `nextEval` and a persisted `ExpiresAt`. There is no explicit wall-clock step detector. `expireTimedMode` compares the stored wall instant to current wall time; a backward correction can keep Feed/Maintenance active longer than its intended real elapsed duration, and a forward correction can expire it early. The scheduler computes local next-hour boundaries; a repeated DST hour is not separately treated as a wall-clock discontinuity.

**Impact:** The current profile can be retained or removed at an unexpected time. A complete lamp read normally forces a fresh evaluation on the one-minute probe, which bounds many ordinary schedule-staleness cases; when reads are incomplete/blocked, evaluation can wait for the cached boundary. The duration behavior across host clock correction/restart remains undefined and untested in the app layer.

**Observed behavior:** The pure engine tests timezone and DST calculations for explicit instants, but those tests do not exercise runtime detection of OS clock steps, app timer state, or timed-mode expiry during a correction. Persisted absolute expiry follows wall-clock semantics.

**Recommended remediation:** Define whether timed modes measure elapsed duration or civil/wall time across reboot and clock correction. Detect discontinuities, invalidate cached `nextEval`, recompute from the current instant, and use monotonic elapsed time while running where appropriate without persisting monotonic values. Keep restart recovery deterministic and report mode changes.

**Acceptance criteria:** Deterministic app tests step time both directions during Feed and Maintenance, cross both DST transitions, restart before/after expiry, and confirm the documented duration and immediate current-state recomputation. No historical tick or stale command is replayed.

### REL-05 — Snapshot rename durability and persistence failure reporting are incomplete

**Severity: Medium. Unattended production hardening blocker.**

**Source references:** `docker-controller/internal/persistence/file_store.go:67-116`; `docker-controller/internal/app/app.go:467-475,519-538`; `docker-controller/internal/config/config.go:158-184`; `docs/docker-controller/interface-contracts.md:92-94,123,131-134`.

**Trigger:** A host/power failure occurs after rename but before the containing directory entry is durable, or the directory cannot be opened/synced. `FileStore.Save` ignores both directory-open and directory-sync failures and returns nil. Separately, API-triggered `saveSnapshot` failures return to the handler without calling `setPersistenceFailure`; readiness can continue to report ready after a failed state mutation.

**Impact:** A successful API response may precede a crash that restores the prior snapshot or loses the newest rename on filesystems requiring directory fsync. A disk-full or volume failure can leave `/health/ready` and application diagnostics stale. Corrupt state is rejected on restart and causes startup failure/restart rather than falling back to an older valid copy; this avoids inventing state but can leave the lamp uncontrolled until manual recovery.

**Observed behavior:** The file content itself is synced and replaced atomically. No last-known-good snapshot or corruption recovery exists. The startup failure on invalid state is fail-closed and consistent with the contract; the ignored directory sync and API readiness behavior are not.

**Recommended remediation:** Treat directory open/sync errors as save errors where supported, document filesystem guarantees, and only return success after the chosen durability boundary. Make persistence errors update readiness/diagnostics consistently; preserve the old in-memory snapshot and make the failed mutation explicit. Provide an operator recovery path for corrupted state without fabricating a schedule.

**Acceptance criteria:** Fault-injection tests cover temp creation/write/file sync/rename/directory open/directory sync failures and prove no success is reported when durability fails. API mutation failure changes readiness/diagnostics and does not replace in-memory/persisted last-good state. Corrupt/future schema tests document startup and manual recovery behavior.

## Failure analysis

The table records expected behavior from the approved contracts, observed behavior at this commit, and practical residual risk. “Unknown” means the application has no evidence of the lamp's physical output; it is not an assertion that the lamp is off.

| Scenario / trigger | Expected behavior | Observed implementation behavior | Potential lamp impact | Detection and recovery | Residual risk / mitigation |
| --- | --- | --- | --- | --- | --- |
| First startup, lamp offline, no saved schedule | UI stays up; schedule remains unknown; do not invent/send output. | App starts offline and gates reconciliation on `ScheduleKnown`; this is fail-closed. | Lamp retains whatever firmware/hardware state it has; not established. | Status exposes unknown/disconnected; read probes back off to 60s and retry. | Lamp's fallback is unverified. Do not treat controller liveness as lighting safety. |
| Persisted JSON malformed, unsupported schema, or invalid runtime | Reject state; do not replace it with a default schedule. | `Load` returns an error; app initialization fails and Compose restart policy can repeat startup. | No controller command is sent; existing lamp output is unknown and may persist. | Startup logs error; health endpoint never becomes ready. Operator must repair/restore data. | No last-known-good fallback or documented in-app recovery. Keep external backups and prepare a manual repair procedure. |
| Incomplete read on fresh install | Preserve unknown schedule and avoid fabricating rows. | Returns incomplete error; no snapshot is saved as a valid schedule and no output should be sent while schedule unknown. | Existing lamp output remains unknown. | Status records connected transport plus incomplete-read error; later probes retry. | No output control until a complete read or separately valid saved schedule exists. |
| Incomplete read with a valid saved schedule | Retain controller's valid schedule and calculate current desired output; never pad missing lamp rows. | Saved schedule is preserved; tests assert it may remain eligible for reconciliation. The incomplete response is not output evidence. | Controller may reassert its saved desired output; if stored intent is stale, it may differ from lamp-side state. | Status exposes incomplete-read error; later full read/reconciliation can refresh transport evidence. | Treat controller persistence as desired authority only after operator accepts it; output stays unknown. |
| K7 Mini invalid channel in hand/push/backup | Reject before persistence and do not leave old output silently active under a “success” response. | Range/shape checks accept 0–100 in all six slots; engine rejects nonzero unused slots after save; API may return `ok`. Evaluation errors can repeat every second. | Previous light output can persist with no known safe state; either excess light or prolonged darkness is possible. | Automation LastError/logs; API response is not reliable detection. | Fix model-specific validation, propagate errors, and add bounded failure/backoff before hardware test. |
| Host starts with unsynchronized/incorrect clock and acclimation enabled | Hold time-based output until time is valid under a declared fail-safe policy. | Ordinary schedule evaluation runs; invalid acclimation time maps to 100%; app can send it. | Unexpected full scheduled intensity is possible. | Status reports mode/evaluation, not clock trust; no dedicated clock-valid check exists. | Gate output on valid time; test invalid/valid clock transitions with fake clock. |
| Backward/forward clock step or DST fold during timed mode | Recompute current output promptly and apply documented expiry semantics. | A complete read forces fresh evaluation within normal probe cadence; otherwise cached `nextEval` can persist. Absolute wall expiry can extend or shorten a mode. | Feed/Maintenance profile may persist too long or end early; output changes unexpectedly. | Automation status and logs show mode/error but do not flag clock step. | Define elapsed-vs-wall mode semantics, detect clock steps, and test DST/restart behavior. |
| Lamp disconnects during write / Wi-Fi interruption | Bound retries, keep desired state, mark actual output unknown, reconcile current state after recovery; never replay stale command history. | `SetManual` retries are bounded/idempotent; `ALL_SET` is single attempt. Read-probe backoff grows to 60s. Complete recovery read forces current desired output. | The lamp may retain last output, revert to internal schedule, or change after power cycle; none is physically verified. | Transport status/error; next successful complete read logs recovery and reconciles. | Unknown lamp fallback is a hardware blocker; verify model/firmware and command behavior before deployment. |
| Recovery returns only incomplete reads after a successful but unacknowledged write | Do not assume the previous attempt applied; use bounded current-state reconciliation. | Output remains reported unknown, but `outputKnownMatches` can suppress on LastAttempted + no error + connected. Incomplete reads do not set `forceOutput`. | Wrong prior output may remain until full read, desired change, or another evaluation. | Incomplete schedule error visible; internal status can still label TCP connected. | Correct deduplication/reconcile evidence; test lost application with mock lamp. |
| Controller SIGTERM, crash, host power loss, or lamp power cycle | Stop workers cleanly; do not claim a safe lamp state; restore config and calculate current state on restart. | SIGTERM marks readiness false, cancels workers, shuts down HTTP within 15s; no shutdown lamp command is sent. Process restart loads persisted snapshot and probes lamp. | Actual output when controller stops/reboots or lamp powers up is unknown. | Process/container status and startup logs; no physical output sensor/ACK. | Explicitly documented unknown; physical characterization required before unattended use. Do not add a guessed “safe” command. |
| Timed mode expires while controller is offline/restarting | Expire against declared time semantics; reconcile current calculated output after reconnect, not old commands. | Absolute `ExpiresAt` persists; expired mode is excluded on evaluation and timer clears state; wall-clock changes can alter expiry. Recovery read triggers fresh output. | A timed profile may persist at lamp until reconnect or until host recomputes; the lamp does not receive an expiry command while unreachable. | Persisted mode/status and reconnect diagnostics. | Host cannot change a disconnected lamp; verify how lamp holds output and define clock/expiry semantics. |
| Concurrent Lunar start/stop, or API mutation while an output is queued | Serialize transition and ensure a queued command corresponds to the latest durable snapshot. | Save calls serialize individually; Lunar helper evaluation and queue occur after lock release; queue stamps current generation at enqueue, not source snapshot. | A stale one-shot output can briefly override the newer mode. | May be visible in command/status logs, but no lamp ACK proves effect. Worker later reevaluates after queued output. | Add versioned snapshot check/transition-wide serialization and deterministic interleaving tests. |
| Duplicate persistent `ALL_SET` during normal automation | Avoid unnecessary persistent writes; never retry an ambiguous write. | Application reconciliation uses transient `SetManual`; transport exposes `PushSchedule` as one attempt, and no routine app call was found. | No recurring persistent schedule write was observed. | Transport command logs/tests; no hardware write behavior established. | Keep this separation; explicit schedule-write UI/backup semantics still need review and hardware-approved testing. |
| Concurrent direct preview/read/time API flood | Preserve command order and backpressure; keep health/UI alive. | Transport serializes sockets but callers can wait without a bounded queue. Preview is called directly outside reconciler and can interleave by owner acquisition order. | Preview may temporarily override desired output; command starvation may delay reconciliation. | API latency and transport status; no queue-depth metric. | Add request/operation bounds and route preview through a serialized state-aware command path with explicit restore/reconcile. |

## Prioritized risk register

| Priority | Finding | Risk | Gate |
| --- | --- | --- | --- |
| P0 | SEC-01 | Unauthenticated LAN control and browser-shaped cross-origin mutation | Hardware test, production, public release |
| P0 | SAFE-01 | Invalid system time can bypass acclimation and send full schedule values | Hardware test, production |
| P0 | SAFE-02 | Invalid K7 Mini channels can be accepted, persisted, and leave stale output | Hardware test, production |
| P0 | REL-01 | Unacknowledged attempted output is used as a deduplication match | Hardware test, production |
| P0 | REL-02 | Concurrent Lunar transition can enqueue a stale one-shot output | Hardware test, production |
| P1 | SEC-02 | Slow-body/request flood and unbounded command waiters | Production, public release |
| P1 | SEC-03 | Unbounded profile/persistent snapshot growth | Production, public release |
| P1 | SEC-04 | Existing bind volume permissions are not validated | Public release; production if host is multi-user |
| P1 | SEC-05 | Unsupported/stale base references and no exact image CVE result | Public release |
| P1 | REL-03 | Preview can override desired output and delay reconciliation | Hardware test, production |
| P1 | REL-04 | Clock changes can alter timed-mode expiry/cached evaluation | Production |
| P1 | REL-05 | Directory fsync failures are ignored and API persistence errors may not affect readiness | Production |

## Gate decisions

### Controlled physical hardware testing — **NO-GO**

Do not connect this commit to a live aquarium lamp under the current controller behavior. SEC-01 permits reachable clients to issue lighting/configuration commands; SAFE-01 can produce an unacclimated output before clock synchronization; SAFE-02 accepts model-invalid Mini channel state; REL-01 does not base suppression on acknowledged/read-back output; REL-02 permits transition races; REL-03 leaves preview lifetime/reconciliation unbounded by verified semantics. The protocol, ACK meaning, lamp output persistence, power-loss behavior, and supported firmware remain unverified. Reconsider after those software blockers have deterministic mock tests and a separately approved, isolated test plan with model/firmware, conservative schedule, observer, expected commands, and rollback. This audit did not contact hardware and does not authorize a later test.

### Unattended production deployment — **NO-GO**

The unauthenticated control surface and high safety/reconciliation findings remain. Native Linux host networking and real Wi-Fi source routing are unvalidated. There is no evidence for lamp behavior on controller stop, disconnect, or power cycle, and feature parity is not complete. These gaps directly conflict with the production-aquarium reliability requirements.

### Public release — **NO-GO**

In addition to the production blockers, the image uses an unsupported Go builder line and old, digest-unpinned base tags, and no exact-image vulnerability scan was available. The API lacks access control, profiles have no storage quota, and full ESP32 parity/hardware compatibility are not established. No image should be published from this audit.

### Acceptable documented limitations

The following are acceptable for continued code review and offline development, provided they remain explicit: ACK/output status remains unknown; the lamp may retain or alter output on controller/host/lamp failure; incomplete reads never manufacture schedules; a fresh installation with no valid schedule sends no output; lamp outage does not make local liveness fail; `/api/wifi/signal` remains unavailable; native Linux and physical hardware checks remain separate gates; and full ESP32 parity remains unclaimed. They must not be used to imply safe unattended operation.

## Final recommendation

**NO-GO for controlled physical hardware testing at commit `ee0e30a95f8031e2a7983aedbea152f9322695e7`.** Resolve the P0 findings, add deterministic recovery/clock/concurrency tests, and review the resulting source before preparing a separately approved physical test plan. The audit found no confirmed Go module vulnerability in the scanned source graph; it did not establish that the exact Docker image is free of vulnerabilities.
