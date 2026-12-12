# Stage 8 — Acceptance Gates and Validation Protocol

**Baseline:** ee0e30a95f8031e2a7983aedbea152f9322695e7
**Current status:** **NO-GO at every gate.** All three independent reviewers recommend NO-GO for physical hardware testing. This is a formal gate failure, not a request for hardware access.

**Stage 11 update:** Exact AMD64 and QEMU-emulated ARM64 images were built and exercised on Debian 13.8. Hardened runtime, security modes, storage/restore, offline assets, browser tests and synchronized non-root clock query produced native evidence. The full race suite failed two tests; Trivy found 57 HIGH findings per architecture; the configured OCI scan target failed; C-23 Wi-Fi/two-host testing and C-35 live clock-state transitions remain open. These results do not change any gate disposition: A–E remain NO-GO.

These gates are separate decisions with explicit dependencies: Gate B requires Gate A; Gate C requires Gate B; Gate D requires release criteria and Gate A safety evidence for each supported target, but does not require the 30-day Gate C qualification; Gate E requires parity evidence and hardware evidence wherever semantics require it. Passing one gate never implies another. A reviewer recommendation, test pass, Docker image build or simulator result is not a waiver. Hardware work requires separate explicit user authorization after prerequisites pass.

## Gate A — Safe isolated bench testing

**Purpose:** Exercise a physical K7 lamp disconnected from any stocked aquarium, with a human observer and independent output observation.

**Current decision: NO-GO.** Stage 11 built and exercised exact AMD64 and QEMU-emulated ARM64 images, and verified a synchronized read-only clock query in the non-root image. The full race suite failed two tests; Trivy found 57 HIGH findings per architecture; the OCI scan target failed. Live invalid/error/recovery clock states, simulator Wi-Fi/source/firewall evidence, the final independent gate review, written bench protocol and separate specific authorization remain outstanding.

**Entry criteria:**

1. C-01, C-06, C-07, C-08, C-09, C-14, C-15 and C-36 are corrected or explicitly treated under an approved deviation, and independently reviewed. C-35 requires native Linux confirmation that the packaged unprivileged process can query host clock synchronization state and transitions from fail-closed to valid only under the documented conditions.
2. No unresolved high-severity software safety finding remains; medium items that can alter command ordering/output are closed.
3. Full unit, race, simulator, assembled app and UI tests pass on the final candidate. Stage 11's race suite failed in internal/app and tests/consumers, so this criterion is not met.
4. Native Linux host networking/source binding/firewall checks pass with simulator only.
5. A written bench protocol names lamp model/firmware, command scope, safe low-intensity schedule, independent measurement, observer, abort criteria, rollback and power/network recovery steps.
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

**Entry criteria:** Gates A and B pass; C-02, C-03, C-04 policy, C-05, C-08 through C-13, C-17, C-18, C-23, C-26 and C-27 are closed; exact image is scanned and pinned; persistence recovery and host/network restart are validated; no open high or output-affecting medium finding; independent review approves.

**Exit criteria:** At least 30 days of monitored endurance on the specified production-equivalent host/lamp, including planned network, controller and host restart scenarios; no unexplained output, lost configuration, stale command replay or unbounded retry; recovery and backup restoration meet documented timing. Human monitoring remains in place during this qualification. Only a separate operational decision can permit removal of monitoring.

## Gate D — Public release

**Purpose:** Distribute images/binaries and deployment instructions to external users.

**Current decision: NO-GO.**

**Entry criteria:** Gate A safety evidence exists for each publicly supported lamp/firmware target; C-01 through C-05, C-12/C-13, C-25 through C-31 are closed; exact multi-architecture images have SBOM, source identity, license notices and vulnerability scan; maintained digests are pinned; authentication/TLS defaults are safe; backup, upgrade, rollback and troubleshooting docs are exercised; issue/known-limitations and supported hardware/firmware policy is explicit. Gate C's 30-day deployment qualification is not required for release if independent safety/release evidence satisfies these criteria.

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
| 2 — Integrated software | gofmt check, vet, uncached full tests, full race tests, repeated transport race suite, production simulator, persistence fault injection, assembled app and browser UI tests. | Reproducible logs; no flaky/retry-only passes; all offline/unknown cases bounded. |
| 3 — Security and packaging | Auth/CSRF negative tests, slow-body/concurrency stress, quota tests, exact image scan/SBOM, AMD64/ARM64 build and hardened runtime. | Reported image digests, test results and scan exceptions; no unauthenticated mutation. |
| 4 — Native Linux | Validate route table, source IP, firewall, Ethernet default route, lamp Wi-Fi isolation, restart and host bind using simulator only. | Native Linux report with host/kernel/adapter and observed route/source. Docker Desktop is not a substitute. |
| 5 — Independent audit | Reviewer checks source, exact candidate commit, tests, reports and all open risks. | Explicit GO/NO-GO for Gate A; no implicit approval. |
| 6 — Isolated physical bench | Only after Gate A entry and separate user authorization. | Raw measurements and abort/success report. |
| 7 — Supervised/endurance | Gate B then monitored 30-day Gate C qualification. | Dated logs, interventions, restart/recovery evidence and reviewer sign-off. |
| 8 — Release/parity | Gate D and Gate E assessed independently. | Security/release review and complete parity evidence; publication still requires its own authorization. |

## Stop conditions

Stop and return the relevant gate to NO-GO on: any output not derived from current valid state; invalid clock producing a full-intensity schedule; model mismatch with writes continuing; unknown output presented as confirmed; unbounded or stale command; persistence reported successful after failed durability; unexpected network route; inability to abort safely; or any test requiring undocumented physical commands.

No hardware communication is authorized by this document.
