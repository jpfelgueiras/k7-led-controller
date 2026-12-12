# Stage 10 — Remediation Integration and Validation Plan

## Current status

The Stage 8 audit at `ee0e30a95f8031e2a7983aedbea152f9322695e7` remains the immutable reference point. The project owner approved D-1–D-7 and the remediation strategy. The Stage 9 shared baseline is `6fcdf7a5fe0655e27bc55f92e6c891fe53c2a7af`; implementation has since been integrated incrementally on `feature/docker-controller`.

Tasks 01, 01B, 02, 03, 04, 05, 06, 07, 08 and 09 are integrated. The command-process fixture uses explicit loopback development security and authenticated CSRF requests. The current controller `make check` and `make test-race` pass. All 12 owner-approved Playwright desktop/mobile cases pass; Task 08's local macOS simulator/operator drill passed. Native Linux and packaged-container checks remain unavailable.

Stage 10 found that the executable omitted `ClockStatusProvider`, which left the D-2 fail-closed runtime at `ClockUnknown` and withheld all scheduled output. The coordinator added a read-only Linux `adjtimex` provider and injected it into the executable. Unit tests, Linux cross-builds, command-package vet/build and formatting passed. Native Linux and non-root container behavior are still unverified. The Docker daemon currently does not answer `docker info`; do not restart it. No current image/runtime or scan result is claimed.

Task 08's disposable simulator drill then found `/api/time` could send a clock-sync frame while trust was unknown and bypass the command owner. The coordinator routed clock sync through the owner, added clock-trust and queue rechecks plus regression tests, and added a visible warning for the explicit foreign-owner override. C-36 is corrected in source and independently reviewed; native Linux clock trust and exact-image behavior remain unverified.

All acceptance Gates A–E remain **NO-GO**. No lamp communication, stocked-aquarium test, push, publication, release, or upstream merge is authorized.

## Authoritative records

- Findings and closure evidence: `reports/audit/04-consolidated-findings.md`
- Approved remediation plan and ownership: `reports/audit/05-remediation-plan.md`
- Gate entry/exit criteria: `reports/audit/06-acceptance-gates.md`
- Owner approvals: `reports/audit/07-architecture-approval-package.md`
- Live execution state: `reports/audit/08-execution-register.md`
- Decisions: `decisions/audit-remediation/D-1-api-security.md` through `D-7-ui-status-preferences.md`
- Task prompts: `tasks/audit-remediation/01-*.md` through `09-*.md`

## Integrated implementation waves

| Wave | Work | Status and remaining evidence |
|---|---|---|
| Shared approved baseline | D-1–D-7, contracts, DTOs and task boundaries | Committed at `6fcdf7a5fe0655e27bc55f92e6c891fe53c2a7af`. |
| Independent component corrections | Tasks 01/01B/02/05/09 | Integrated; focused unit/race, vet and build evidence is recorded in task reports and register. |
| Runtime and API/UI corrections | Tasks 03/04/07 plus Preview cancellation route and coordinator test migrations | Integrated; `make check` and `make test-race` passed. C-35 clock adapter is implemented but native validation remains. |
| Consumer acceptance | Task 06 Go and Playwright acceptance | Integrated; 12 desktop/mobile Playwright cases pass. Preview success and some output status use explicit fixtures, not a live lamp lease or ACK. |
| Operator evidence | Task 08 documentation/runbooks and local simulator drill | Integrated; local macOS checks pass, but no native Debian/Ubuntu target is currently available. |

## Remaining dependency order

1. Complete and independently inspect Task 06 Playwright tests and Task 08 operating/networking documentation. These can proceed in parallel because their file ownership is separate.
2. Restore Docker daemon availability without restarting or disrupting unknown workloads; then materialize the BuildKit context, build Linux AMD64 and ARM64 images, scan the exact image digests, and run offline authenticated container checks.
3. Run native Debian/Ubuntu Linux validation with the simulator only: verify `adjtimex` clock status under the actual non-root container/seccomp settings, host networking, Ethernet default route, Wi-Fi source binding, firewall behavior, lamp-outage recovery, and persistence. Do not substitute Docker Desktop results.
4. Obtain an independent re-audit of every High finding and the D-2/D-3/D-5 paths. All Gate A entry criteria and a written bench protocol must pass before any separately authorized bench test.

## Mandatory integration gates

- **Code gate:** `make check`, `make test-race`, uncached full unit/race suites, shared protocol vectors, production simulator tests, clock/timed-mode fault cases, security/concurrency stress and persistence fault injection all pass. No stale command replay; no unacknowledged output is presented as actual.
- **Browser gate:** Playwright covers desktop and mobile login, CSRF mutation rejection/acceptance, auth logout, offline lamp status, unknown-output rendering, preferences applied once, Preview denial/cancel and failure visibility. Keep any mocked lease test explicitly labeled; it cannot establish a real controller lease.
- **Packaging gate:** Build and test both Linux architectures; verify UID/GID 10001, read-only root filesystem, dropped capabilities, secret and data mounts, TLS/auth startup, `/data` persistence, health and SIGTERM. Scan the exact immutable image digests and retain SBOM/provenance.
- **Native Linux gate:** Execute the Task 08 checklist on Debian/Ubuntu with separated host interfaces and simulator-only lamp endpoint. Record actual routes, source IP, firewall and clock status; a cross-build is not runtime evidence.
- **Independent audit gate:** A reviewer other than the implementers checks finding-to-test mapping, source changes, exact image digests and Linux evidence. Gates remain NO-GO until their separate acceptance criteria pass.

## Safety controls

Preserve the last valid schedule on `ErrIncompleteSchedule`; do not invent, pad, or silently discard schedule data. An invalid clock withholds new time-dependent output but does not send an assumed-safe off command; recovery recomputes current state and never replays missed ticks. Model mismatch blocks model-dependent writes. Keep health liveness independent of lamp state, clock/model faults, and authentication failures; readiness reflects local service availability. Retain the distinction among desired, attempted, acknowledged and actual-known output.

Task 08 must not contact a physical lamp. Gate A remains closed until software/security, exact-image, native Linux and independent-review prerequisites pass, the written bench protocol is accepted, and the project owner separately authorizes physical communication.
