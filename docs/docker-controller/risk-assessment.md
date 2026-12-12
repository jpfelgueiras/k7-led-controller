# Docker Controller Risk Assessment

## Stage 11.1 native Linux validation status

The Stage 8 unanimous **NO-GO** for physical hardware remains controlling; Gates A–E remain NO-GO. Final candidate `8daee57846960dc84d6e6a4dd614b0ad30976c6b` passed `make check`, fresh uncached unit and race suites, five repetitions of both corrected race regressions, and all 12 Linux desktop/mobile browser cases. Final AMD64 and ARM64 images were built, container-validated, and scanned as distinct identities. Each scan found 46 HIGH and zero CRITICAL findings, so security policy fails. The nested-index and platform-selection scanner defects are corrected and covered by synthetic tests; the exact scans now complete and expose the residual policy risk. Packaged current-kernel `STA_UNSYNC` suppression/recovery and simulator-only veth route/firewall/reconnect tests passed. A real kernel `STA_CLOCKERR` state was masked by the kernel. Physical Wi-Fi/lamp behavior and independent Stage 12 review remain outstanding. Full evidence is in `reports/audit/11-validation-remediation.md`.

Stage 4–7 and original Stage 11 results remain evidence only for their exact candidate and environment. Candidate `5f14baa` and its OCI archive are historical checkpoints: the initial nested-index scan stopped before Trivy and yielded no vulnerability result. The later integrated candidate `8daee` passed the final uncached Linux race suite, all 12 Playwright cases, exact AMD64/ARM64 OCI build and scans, container validation, packaged `STA_UNSYNC` suppression/recovery, and simulator-only veth routing. The exact scans found 46 HIGH findings on both platforms and fail the security policy. No lamp was contacted.

The authoritative register is reports/audit/04-consolidated-findings.md; prioritized correction and ownership are in reports/audit/05-remediation-plan.md; entry/exit criteria are in reports/audit/06-acceptance-gates.md.

## Highest-priority findings and residual validation risks

| Finding | Current risk | Required control |
|---|---|---|
| C-01, C-34 | Authenticated API modes and global password-work bounds are implemented and covered by API/process tests. | Retain secure defaults; browser tests and independent security re-audit remain required. |
| C-06, C-07, C-35 | On final candidate `8daee`, the packaged non-root app observed standard-kernel `STA_UNSYNC`, reported invalid status, suppressed new time-dependent output without a synthetic off command, then became valid and reconciled current desired output after restoration. The simulator write count did not increase while invalid. The kernel masked `STA_CLOCKERR`; query-error and clock-error classifications have injected provider coverage. | Preserve read-only `adjtimex` with no production clock capabilities. C-35 remains partial until kernel error/query-error conditions can be safely observed. Approval is pending for a disposable snapshot-backed guest with a controlled fault injector. Lamp time-sync effects remain hardware-dependent under C-22. |
| C-08 through C-10, C-36 | Output reconciliation is generation-aware, never infers ACK, and Preview and clock sync are serialized/gated. | Retain simulator and browser regression coverage; C-36 source review is complete, while actual output and clock-command effects remain hardware-dependent under C-22. |
| C-14, C-17 | Manual Lunar minute boundaries and same-mode timed-mode idempotency have regression coverage. | Preserve source-derived behavior; firmware task/API races remain hardware-dependent. |
| C-02, C-03, C-12, C-13 | API concurrency/body/profile bounds and atomic file/directory durability/error paths are implemented and tested. Stage 11 verified the read-only container root, `/data` ownership/modes and same-image backup/restore. | Exercise unwritable/read-only DATA_DIR, migration, cross-image rollback and durability-failure recovery on native storage; keep readiness/error reporting under audit. |
| C-18, C-19 | Model mismatch blocks model-dependent writes; Seasonal calculation/status uses the shared evaluator helper. | Test explicit reconciliation and status in full assembled browser flow. |
| C-22, C-23 | The simulator-only Linux veth topology passed on final candidate: source binding used `k7lab0`, management stayed on `eth0`, live link loss/recovery worked, route fallback to `eth0` was dropped by scoped nftables, and schedule reconciliation completed. RTL8821CE is bound, but `wlp1s0` remained disconnected; lamp semantics/ACK are unverified. | C-23 virtual-routing scope is validated. Do not associate with the physical AP or send lamp traffic. This test does not establish physical Wi-Fi or lamp compatibility; preserve C-22 bench restriction. |
| C-15, C-16, C-20, C-21, C-24, C-32 | Truthful output/warnings and protocol fixtures remain; all 12 Linux desktop/mobile browser cases passed on `8daee`. | Broaden ESP32 feature/model parity evidence; preserve actual-output unknown state. |
| C-05, C-25 through C-31 | Debian 13.8 remains pinned, with pinned Go 1.27.5 builder and five exact runtime package updates. Final exact-image scans found 46 HIGH, 58 MEDIUM, 68 LOW, 16 UNKNOWN and zero CRITICAL findings on each architecture. The 11 HIGH CVEs and package/version list are in the final scan evidence; Trivy listed no fix versions for the HIGH records. Go vulnerability scans found zero Go findings. The applicability review found no justified package removal that preserves the approved minimal runtime requirements. | Treat HIGH findings as a release blocker; do not suppress. Track upstream Debian fixes or obtain explicit owner risk acceptance before deployment. Keep final SBOM/provenance, archive and per-platform identities. |
| C-37 | Historical Stage 11 ARM64-named Trivy JSON was actually AMD64. Final exact scans now use distinct verified AMD64/ARM64 manifest and config identities. | Corrected for current candidate by scanner identity checks and independent final reports; preserve old report as invalid historical evidence. Residual 46 HIGH findings still block release. |
| C-38 | First Stage 11.1 Buildx archive used a nested OCI index the scanner did not traverse; the first scan failed before Trivy. Recursive digest-verified scanning is integrated; the final archive scanned both platforms successfully. | Corrected for current candidate; keep regression coverage and preserve the failed-input metadata as historical evidence. The final scans fail policy, not scanner execution. |
| C-39 | Trivy 0.77.0 resolved AMD64 while asked for ARM64 from a multi-platform OCI layout. Scanner now materializes a separate verified single-platform layout for each architecture; final reports confirm distinct identities. | Corrected for current candidate and covered by a fake-Trivy regression that reproduces ignored `--platform`. Residual findings remain subject to policy. |
| Stage 11 race suite | The app assertion could go stale after its read deadline, and the consumer login setup used a three-second timeout for non-cancelable PBKDF2. These were test-harness timing failures; no production defect was established. | Test-only fixture ordering and login-only bounded context are integrated. Five focused repetitions and two complete uncached full Linux race suites passed on the corrected candidate. |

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
