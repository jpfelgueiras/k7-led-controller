# Stage 8 — Acceptance Gates and Validation Protocol

**Baseline:** ee0e30a95f8031e2a7983aedbea152f9322695e7
**Current status:** **NO-GO at every gate.** Stage 12's three independent reviewers recommend NO-GO for Gate A at audit close and NO-GO for Gates B–E. These are review recommendations, not gate changes or requests for hardware access.

**Stage 12/13 status:** The independent re-audit is complete on the approved RC3 runtime candidate. The exact archive/platform identities and refreshed zero-finding scans remain as recorded; Stage 12 found open ESP32 parity and incomplete SLSA dependency coverage. On 2026-12-13, D1 ran the retained exact AMD64 RC3 image in isolated VM 114 using the owner-approved synthetic status baseline. Recovered helper journals and simulator protocol logs show actual kernel `STA_UNSYNC`, no output-changing commands during the eight-second invalid interval, verified restoration, and one current nonzero output attempt within one application tick. The baseline was synthetic, not NTP; the raw authenticated API JSON and later kernel sample were lost during a power outage and are not claimed as retained evidence. D3's full 60-second nonzero recovery scenario remains unrun. VM 114 recovered isolated with `STA_UNSYNC`; its D1 state must be rolled back to `baseline-isolated` and isolation/artifact identity reverified before D3. The layered physical approach remains a proposal and the owner has not authorized lamp contact. Gates A–E remain NO-GO. ACK meaning and physical Wi-Fi remain Gate A test objectives, not automatic pre-entry blockers. See reports 14–32 and `stage13-support/`.

**Stage 11.2 final update:** The selected Distroless Static Debian 13 RC3 images passed exact AMD64/ARM64 scans under the recorded database. Linux Chromium passed 12/12 twice; hardened AMD64 and QEMU ARM64 packaged checks, standalone HTTPS, authentication/session/CSRF, offline health/readiness, persistence/restart, trusted-proxy checks, deterministic clock tests and simulator-only veth recovery are recorded in `12-container-security-remediation.md`. A focused exact-image AMD64 startup with explicit `TZ=Europe/Lisbon` passed; the unchanged Go suite covers deterministic DST calculations, but packaged DST-boundary behavior remains unverified. C-35 remains partial; QEMU login exceeded the 5-second harness threshold; empty named-volume copy-up appeared as 0755 (files 0600); nonzero schedule recovery and physical Wi-Fi/lamp behavior are unverified; historical push attribution remains unresolved. Stage 11.2 remains historical and unchanged. The Stage 11.1 update below is historical and remains unchanged.

**Stage 11.1 final update:** Candidate `8daee57846960dc84d6e6a4dd614b0ad30976c6b` passes `make check` (30 packaging tests), fresh uncached unit and race suites, five repetitions of both corrected race regressions, and all 12 Linux Chromium Playwright cases. Final exact AMD64/ARM64 images have distinct verified identities, SBOM/provenance and Trivy reports; each has 46 HIGH, 58 MEDIUM, 68 LOW, 16 UNKNOWN and zero CRITICAL findings, so the vulnerability policy fails. C-37/C-38/C-39 scanner-integrity defects are corrected for current-candidate evidence. The packaged non-root container on standard kernel observed actual `STA_UNSYNC`, output suppression and recovery; this kernel masks `STA_CLOCKERR`, with error/query classifications covered by injected tests. Simulator-only native Linux veth routing, management coexistence, interface loss/recovery, fallback drops and schedule reconciliation passed. RTL8821CE is bound, but `wlp1s0` remained disconnected; the owner reports that the physical lamp AP is visible. No association or lamp command occurred. C-35 remains partial, C-23 virtual-routing scope passed but physical Wi-Fi remains unverified, and C-22 lamp semantics/ACK remain hardware-dependent. Independent review, residual HIGH risk disposition and all other gate criteria remain outstanding. Gates A–E remain NO-GO.

These gates are separate decisions with explicit dependencies: Gate B requires Gate A; Gate C requires Gate B; Gate D requires release criteria and Gate A safety evidence for each supported target, but does not require the 30-day Gate C qualification; Gate E requires parity evidence and hardware evidence wherever semantics require it. Passing one gate never implies another. A reviewer recommendation, test pass, Docker image build or simulator result is not a waiver. Hardware work requires separate explicit user authorization after prerequisites pass.

## Gate A — Safe isolated bench testing

**Purpose:** Exercise a physical K7 lamp disconnected from any stocked aquarium, with a human observer and independent output observation.

**Current decision: NO-GO.** Stage 12 independently verified the exact RC3 images and refreshed scan policy; Stage 11.2 software/runtime/simulator evidence remains reviewed evidence. D1 now demonstrates the exact-RC3 kernel `STA_UNSYNC` suppression/restoration/current-state behavior on retained records, but C-35 remains partial because kernel `STA_CLOCKERR` and query-error transitions have not been demonstrated at the kernel level and the raw post-test API/status captures were lost. D3's full 60-second nonzero recovery remains unrun. The protocol is not completed for confirmed V4 device details, and separate specific physical authorization is absent. Unknown ACK meaning and physical Wi-Fi routing are Gate A subjects to measure; later stocked-aquarium and endurance results are not pre-entry conditions for Gate A.

**Entry criteria:**

1. C-01, C-06, C-07, C-08, C-09, C-14, C-15 and C-36 are corrected or explicitly treated under an approved deviation, and independently reviewed. **For the exact retained RC3 candidate**, D1 demonstrated non-root/read-only clock status observation, an eight-second actual kernel `STA_UNSYNC` transition, output suppression and current nonzero reconciliation after restoration. The synthetic baseline used `ADJ_MAXERROR=0` plus one `STA_UNSYNC` clear; it is not NTP synchronization. The raw authenticated API and later kernel sample were lost, as disclosed in report 32. Kernel `STA_CLOCKERR` and query-error transitions remain unverified at kernel level; injected application tests are not kernel evidence. No added controller clock capabilities are allowed.
2. No unresolved high-severity software safety finding remains; medium items that can alter command ordering/output are closed.
3. Full unit, race, simulator, assembled app and UI tests pass on the final candidate. The unchanged RC3 source passed `make check`, uncached unit/race suites, and Linux Chromium 12/12 twice; exact RC3 scans report zero findings at every severity. This software-test portion is met for the candidate, subject to independent review and the separate hardware-dependent criteria.
4. Native Linux simulator-only veth routing/source binding/firewall checks pass on RC3 with management LAN coexistence, link loss/recovery, fallback-route blocking and cleanup. D1's nonzero clock-recovery command was recorded. The distinct D3 60-second network-outage/recovery scenario remains pending; physical Wi-Fi/lamp compatibility is not claimed.
5. A written, executable bench protocol names lamp model/firmware, command scope, safe low-intensity schedule, independent measurement, observer, abort criteria, rollback and power/network recovery steps. The Stage 13 draft is a template until its model-specific fields are completed, independently reviewed and separately approved; it is not authorization.
6. User separately authorizes the specific isolated lamp test. No stocked aquarium is involved.

**Exit criteria:** Record raw request/response evidence, observed output and timing for each command; verify Mini/Pro identity and mapping; characterize disconnect, reconnect, controller stop and lamp power cycle; document ACK meaning only if independently proven. Any mismatch, unexplained output, stale command or uncertain rollback aborts the test and returns to NO-GO.

## Gate B — Supervised stocked aquarium

**Purpose:** Limited supervised operation with livestock present and an informed person continuously able to stop the controller and restore a known lighting state.

**Current decision: NO-GO.**

**Entry criteria:** Gate A passed for the exact lamp model/firmware and command set; no open high findings; migration/backup/restore and operator rollback tested; secure access control deployed; native Linux network validated; conservative schedule and supervision/abort plan approved.

**Exit criteria:** At least seven consecutive days of predeclared supervised operation for the exact lamp/firmware and schedule, covering schedule transitions, a timed mode, Lunar, restart and network interruption. Record actual output, controller/lamp status and every intervention. Any unexpected intensity, unbounded command, state loss or unclear operator status fails the gate. Passing does not authorize unattended operation.

## Gate C — Unattended production deployment

**Purpose:** Continuous autonomous operation on a stocked aquarium.

**Current decision: NO-GO.**

**Entry criteria:** Gates A and B pass; C-02, C-03, C-04 policy, C-05, C-08 through C-13, C-17, C-18, C-23 physical Wi-Fi scope, C-26 and C-27 are closed; exact AMD64/ARM64 images are scanned and pinned; persistence recovery and host/network restart are validated; no open high or output-affecting medium finding; independent review approves. RC3 has exact scanner-visible package inventories and zero findings at every severity in the recorded scan; the independent audit must confirm those reports and the remaining entry criteria.

**Exit criteria:** At least 30 days of monitored endurance on the specified production-equivalent host/lamp, including planned network, controller and host restart scenarios; no unexplained output, lost configuration, stale command replay or unbounded retry; recovery and backup restoration meet documented timing. Human monitoring remains in place during this qualification. Only a separate operational decision can permit removal of monitoring.

## Gate D — Public release

**Purpose:** Distribute images/binaries and deployment instructions to external users.

**Current decision: NO-GO.**

**Entry criteria:** Gate A safety evidence exists for each publicly supported lamp/firmware target; C-01 through C-05, C-12/C-13, C-25 through C-31 and C-34 are closed; exact multi-architecture images have SBOM, source identity, license notices and verified platform-specific vulnerability scans; maintained digests are pinned; authentication/TLS defaults are safe; backup, upgrade, rollback and troubleshooting docs are exercised; issue/known-limitations and supported hardware/firmware policy is explicit. RC3 exact-image reports currently pass the HIGH/CRITICAL policy; the independent audit and hardware-dependent safety evidence remain outstanding. Gate C’s 30-day deployment qualification is not required for release if independent safety/release evidence satisfies these criteria.

**Exit criteria:** Independent security/release audit has no unresolved release blocker; reproducible artifact hashes and support policy are published. This gate does not authorize publication by this assessment.

## Gate E — Full ESP32 feature parity

**Purpose:** Claim complete applicable parity against the ESP32 implementation.

**Current decision: NO-GO.**

**Entry criteria:** Every applicable row in feature-parity.md has source-derived behavior, deterministic tests for both Mini and Pro where applicable, integrated UI/API coverage, and hardware evidence wherever physical semantics matter. C-06 through C-21, C-22, C-24 and C-32 are closed or formally marked not applicable with evidence. No partial status is described as complete.

**Exit criteria:** A reviewed matrix maps each ESP32 feature to implementation, fixtures, integration tests and named hardware results. Exceptions are explicit; no “full parity” label is used while any applicable behavior is untested or uncertain.

## Validation stages and mandatory gates

| Stage | Required work | Exit evidence |
|---|---|---|
| 0 — Shared remediation baseline | Record approved D-1 through D-7 ADRs, additive DTO/storage contracts, task ownership, and regression criteria; commit before worktrees are created. | Signed decision records and baseline commit; no implementation begins against ambiguous behavior. |
| 1 — Focused corrections | Run package tests for each task; retain permanent regression test per confirmed defect. | Exact targeted test output; all defect-specific criteria pass. |
| 2 — Integrated software | gofmt check, vet, uncached full tests, full race tests, repeated transport race suite, production simulator, persistence fault injection, assembled app and browser UI tests. | Reproducible logs; no flaky/retry-only passes; all offline/unknown cases bounded. RC3 passed `make check`, fresh uncached unit/race suites, and Linux Chromium 12/12 twice. The exact-image vulnerability policy passes; remaining limitations and independent review are recorded in the Stage 11.2 report. |
| 3 — Security and packaging | Auth/CSRF negative tests, slow-body/concurrency stress, quota tests, exact per-platform image scan/SBOM/provenance, Go dependency scan, AMD64/ARM64 build and hardened runtime. | RC3 has distinct verified AMD64/ARM64 identities, BuildKit SPDX/SLSA attestations, scanner-visible Debian 13.8 packages, zero findings in exact scans, and hardened runtime/auth checks. Preserve exact report hashes and DB timestamp; no unauthenticated mutation. |
| 4 — Native Linux | Validate route table, source IP, firewall, Ethernet default route, simulator-only namespace/veth route isolation, restart and host bind using loopback/veth simulators only. | RC3 native Linux veth validation passed source selection, management-LAN coexistence, loss/recovery, fallback blocking and cleanup. Reconciliation used a zero-valued schedule. `wlp1s0` remained disconnected; no physical Wi-Fi/lamp claim. |
| 5 — Independent audit | Reviewer checks source, exact candidate commit, tests, reports and all open risks. | Explicit GO/NO-GO for Gate A; no implicit approval. |
| 6 — Isolated physical bench | Only after Gate A entry and separate user authorization. | Raw measurements and abort/success report. |
| 7 — Supervised/endurance | Gate B then monitored 30-day Gate C qualification. | Dated logs, interventions, restart/recovery evidence and reviewer sign-off. |
| 8 — Release/parity | Gate D and Gate E assessed independently. | Security/release review and complete parity evidence; publication still requires its own authorization. |

## Stop conditions

Stop and return the relevant gate to NO-GO on: any output not derived from current valid state; invalid clock producing a full-intensity schedule; model mismatch with writes continuing; unknown output presented as confirmed; unbounded or stale command; persistence reported successful after failed durability; unexpected network route; inability to abort safely; or any test requiring undocumented physical commands.

No hardware communication is authorized by this document.
