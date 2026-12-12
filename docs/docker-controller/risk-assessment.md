# Docker Controller Risk Assessment

## Stage 11 native Linux validation status

At audit target ee0e30a95f8031e2a7983aedbea152f9322695e7, three independent audits unanimously recommended **NO-GO for physical hardware testing**. That remains a formal gate failure; Gates A–E remain NO-GO. D-1–D-7 are approved and Tasks 01–09 plus supplemental 01B are integrated. Stage 11 built and ran exact AMD64 and QEMU-emulated ARM64 OCI images from runtime candidate 71bffdc4400a2fd7060f97be1631d573218cc884 on Debian 13.8. Native make check, 12 Linux Playwright cases, container security-mode, offline asset, persistent-storage and graceful-shutdown checks passed. The full Linux race suite failed two tests. Trivy reported 57 HIGH findings and no CRITICAL findings on each architecture; the Make image-scan target did not accept the OCI archive. Synchronized read-only adjtimex querying passed in the non-root package. Invalid/error/recovery clock transitions and the dedicated Wi-Fi/source/firewall procedure remain open. C-22 hardware behavior remains untested. No hardware communication was performed or is authorized. See reports/audit/09-remediation-results.md and reports/audit/10-stage11-native-linux.md.

Stage 4–7 Go tests, race tests, simulator tests, image builds and Docker Desktop runtime checks are evidence for covered software behavior only. They do not prove lamp output, ACK meaning or native Linux routing.

The authoritative register is reports/audit/04-consolidated-findings.md; prioritized correction and ownership are in reports/audit/05-remediation-plan.md; entry/exit criteria are in reports/audit/06-acceptance-gates.md.

## Highest-priority findings and residual validation risks

| Finding | Current risk | Required control |
|---|---|---|
| C-01, C-34 | Authenticated API modes and global password-work bounds are implemented and covered by API/process tests. | Retain secure defaults; browser tests and independent security re-audit remain required. |
| C-06, C-07, C-35 | Evaluator withholds time-dependent output unless clock is explicitly valid; the exact non-root Linux image returned valid on the synchronized host with default seccomp and no capabilities. | Exercise invalid, query-error and recovered states live in the packaged container; query failure must remain unknown/fail-closed. |
| C-08 through C-10, C-36 | Output reconciliation is generation-aware, never infers ACK, and Preview and clock sync are serialized/gated. | Retain simulator and browser regression coverage; C-36 source review is complete, while actual output and clock-command effects remain hardware-dependent under C-22. |
| C-14, C-17 | Manual Lunar minute boundaries and same-mode timed-mode idempotency have regression coverage. | Preserve source-derived behavior; firmware task/API races remain hardware-dependent. |
| C-02, C-03, C-12, C-13 | API concurrency/body/profile bounds and atomic file/directory durability/error paths are implemented and tested. Stage 11 verified the read-only container root, `/data` ownership/modes and same-image backup/restore. | Exercise unwritable/read-only DATA_DIR, migration, cross-image rollback and durability-failure recovery on native storage; keep readiness/error reporting under audit. |
| C-18, C-19 | Model mismatch blocks model-dependent writes; Seasonal calculation/status uses the shared evaluator helper. | Test explicit reconciliation and status in full assembled browser flow. |
| C-22, C-23 | Lamp semantics/ACK remain unverified. Only management Ethernet, loopback and an empty internal Docker bridge were available; there was no Wi-Fi adapter or second simulator host. | Obtain the dedicated simulator Wi-Fi and second host, then run the native source-binding, firewall, conflict and recovery procedure. Hardware remains separately gated. |
| C-15, C-16, C-20, C-21, C-24, C-32 | Truthful output/warnings, protocol fixtures and 12 Linux desktop/mobile browser cases are tested. | Broaden the ESP32 feature and model parity evidence; preserve actual-output unknown state. |
| C-05, C-25 through C-31 | Pinned bases, source metadata, license notice, hardening, SBOM/provenance and OCI builds are verified. | Resolve 57 HIGH findings per architecture and correct the Trivy OCI input path; then repeat exact-image scanning and release review. |
| Stage 11 race suite | The full race command failed an app status test and a consumer login setup; the app test passed alone, while consumer login exceeded its 3-second timeout under race instrumentation. | Investigate timing and test-fixture assumptions, then rerun the uncached complete race suite on the exact candidate. |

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
