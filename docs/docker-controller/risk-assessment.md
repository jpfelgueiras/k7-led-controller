# Docker Controller Risk Assessment

## Stage 10 remediation and validation status

At audit target ee0e30a95f8031e2a7983aedbea152f9322695e7, three independent audits unanimously recommended **NO-GO for physical hardware testing**. This remains a formal gate failure, and Gates A–E remain NO-GO. D-1–D-7 are approved and Tasks 01–09 plus supplemental 01B are integrated. On runtime candidate 71bffdc4400a2fd7060f97be1631d573218cc884, fresh uncached Go unit/race suites, make check, 50 race-enabled clock-sync repetitions, Linux AMD64/ARM64 cross-builds, and all 12 Playwright cases passed. Packaging ran 16 tests: 15 passed and the Docker BuildKit context test skipped because the Engine did not answer. Native macOS process checks covered standalone HTTPS, trusted proxy, warned loopback development, auth persistence across process replacement, slow-body handling, and SIGTERM; an offline local process served the UI and both preset catalogs. Docker CLI and Compose respond but the Docker Desktop Engine socket does not. No OCI images, container runtime evidence, image identifiers, or exact-image vulnerability results exist; Trivy is unavailable. Native Linux networking, volume, and packaged adjtimex validation remain pending. C-35 is open; C-36's serialized trust-gated correction passed 50 race-enabled repetitions and independent source review, while physical lamp clock effects remain C-22. No hardware communication was performed or is authorized. See reports/audit/09-remediation-results.md for current evidence and the exact native procedure.

Stage 4–7 Go tests, race tests, simulator tests, image builds and Docker Desktop runtime checks are evidence for covered software behavior only. They do not prove lamp output, ACK meaning or native Linux routing.

The authoritative register is reports/audit/04-consolidated-findings.md; prioritized correction and ownership are in reports/audit/05-remediation-plan.md; entry/exit criteria are in reports/audit/06-acceptance-gates.md.

## Highest-priority findings and residual validation risks

| Finding | Current risk | Required control |
|---|---|---|
| C-01, C-34 | Authenticated API modes and global password-work bounds are implemented and covered by API/process tests. | Retain secure defaults; browser tests and independent security re-audit remain required. |
| C-06, C-07, C-35 | Evaluator now withholds time-dependent output unless clock is explicitly valid; Mini physical channels validate before persistence; executable has a read-only Linux `adjtimex` provider. | Prove provider behavior in native Linux and the packaged non-root container; query failure stays unknown/fail-closed. |
| C-08 through C-10, C-36 | Output reconciliation is generation-aware, never infers ACK, and Preview and clock sync are serialized/gated. | Retain simulator and browser regression coverage; C-36 source review is complete, while actual output and clock-command effects remain hardware-dependent under C-22. |
| C-14, C-17 | Manual Lunar minute boundaries and same-mode timed-mode idempotency have regression coverage. | Preserve source-derived behavior; firmware task/API races remain hardware-dependent. |
| C-02, C-03, C-12, C-13 | API concurrency/body/profile bounds and atomic file/directory durability/error paths are implemented and tested. | Complete native Linux/read-only filesystem checks and keep readiness/error reporting under audit. |
| C-18, C-19 | Model mismatch blocks model-dependent writes; Seasonal calculation/status uses the shared evaluator helper. | Test explicit reconciliation and status in full assembled browser flow. |
| C-22, C-23 | Lamp semantics/ACK and native Linux interface routing are still unverified. | Simulator-only native Linux validation before any separately approved isolated bench. |
| C-15, C-16, C-20, C-21, C-24, C-32 | Truthful output/warnings and shared protocol vectors are implemented; owner-approved desktop/mobile browser acceptance is active. | Complete browser scenarios, broaden parity evidence, and retain actual-output unknown state. |
| C-05, C-25 through C-31 | Pinned bases, source metadata, license notice, hardening and build-context filtering are implemented. | Build/scan exact AMD64/ARM64 images and validate operator/rollback procedures when Docker and native Linux are available. |

## Hardware-dependent uncertainties

These are not implementation defects merely because evidence is absent. They require a separate approved physical test after Gate A prerequisites pass:

- Whether any control response is an ACK and whether it proves application.
- Output retention after controller, host, Wi-Fi or lamp power loss.
- Auto/Manual mode, Preview/Hand effects, lamp-clock interpretation, command rate limits and ALL_SET persistence/wear.
- Actual Mini/Pro identities, firmware variants, channel mapping and measured output.
- Reconnect behavior, AP addressing/association, response stream variations and Lunar output.
- Safety of any output fallback when the controller is offline or time is invalid.

No stocked-aquarium test is permitted by this assessment. See the acceptance-gates document for staged prerequisites, observers, abort conditions and separate authorization requirements.

## Non-negotiable controls retained

- Never report a TCP write/drain as ACK or known output.
- Preserve the last valid schedule on ErrIncompleteSchedule; never pad or invent data.
- Keep health liveness independent of lamp connectivity.
- Do not use persistent ALL_SET for routine updates.
- Do not expose the service to the Internet; host firewall and a specific bind remain necessary but do not replace authentication.
- No production-readiness or hardware-verified parity claim until evidence supports it.
