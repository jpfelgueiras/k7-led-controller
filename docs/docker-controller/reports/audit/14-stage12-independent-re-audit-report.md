# Stage 12 — Independent Re-audit Report

**Audit result:** Review complete. **Recommendation: NO-GO for Gate A at this audit close; Gates B–E remain NO-GO.** These are reviewer recommendations only. This report neither approves an acceptance gate nor authorizes physical hardware testing, release, publication, deployment, or a Git push.

## 1. Scope and audit method

The audit used the approved runtime source `e801e7317f529deeb7a394838575a44f3ba3fa4f` and final Stage 11.2 documentation baseline `5b1fc1395dd713559331f777d50f7d76f6606a19`, on branch `stage11-2-distroless-prototype`. The three auditors worked in fresh detached worktrees at the exact documentation baseline:

| Workstream | Worktree | Result |
| --- | --- | --- |
| Architecture and ESP32 feature parity | `/private/tmp/k7-stage12-architecture` | Independent source, parity matrix and gate review completed. |
| Security, reliability and operational safety | `/private/tmp/k7-stage12-security` | Independent source and prior evidence review completed. |
| Testing, packaging, evidence integrity and release readiness | `/private/tmp/k7-stage12-testing` | Independent evidence review and current exact-image scans completed. |

The reviewers did not exchange preliminary conclusions. Each reported findings, severity, defects versus coverage limits, remediation effectiveness, residual risks, and recommendations for Gates A–E. No auditor modified source, runtime configuration, prior validation evidence or gate decisions.

The scope included the approved decisions and contracts, prior consolidated findings and supplemental findings, the Stage 11.2 remediation report and execution plan, source implementation, current risk and gate criteria, previous Linux/browser/runtime evidence, image identities, checksums, attestations and exact AMD64/ARM64 vulnerability scans. No physical AP association, lamp probe or lamp command occurred. No infrastructure, clock, container, image or daemon state was changed by the audit.

## 2. Baseline, repository and evidence integrity

- Both specified commits exist. `e801e731…` is the parent of the documentation/evidence changes leading to `5b1fc139…`; the runtime subtree is identical between them.
- The Stage 11.2 final evidence-root `SHA256SUMS` passed verification. Its sidecar matched the authorized SHA-256 `9a69c9309d3af828a7e70279dd0553bc276789a37a67f342eefedcb5dc22d8f2`.
- The Mac repository passed `git fsck --full --strict` with exit 0; Git reported dangling objects but no integrity errors. The three detached review worktrees remained clean. The VM repository and validation worktree were at `e801e731…`, clean, and passed strict Git object checks.
- Read-only VM inspection confirmed hostname `k7-controller` and the approved endpoint `192.168.1.82`. The retained OCI archive at `/home/k7dev/k7-validation-evidence/stage11-2-distroless-df139e2-20261213T0924Z/k7-controller.oci` hashed to the authorized `3a5983154121ffe50b6b757d08d5fc41a47b6993cdbb1ff83e9d23ad19378b63`.
- The authorized detached candidate refs and earlier source history remain identifiable. The existing root checkout has an unrelated untracked `12-container-security-remediation.md`; it was left untouched and was not part of the detached audit baseline.
- Local reflog evidence records the unexplained `origin/feature/docker-controller` update on 2026-12-12 at 20:18:35 UTC from `01e2b935…` to `8daee578…`, but cannot identify its actor or authorization. The audit had no provider or credential logs and did not attempt attribution. This remains an unresolved repository-governance issue, not a confirmed product defect.

## 3. Image identity, scan refresh and supply-chain evidence

The retained archive, committed OCI indexes, platform configs, SBOM subjects, provenance subjects and scanner-resolved images map consistently:

| Platform | Manifest digest | Config/image digest | Current scan |
| --- | --- | --- | --- |
| AMD64 | `sha256:2f484f4147c046c5a4fde697aaab2aa5a900d963b31944e260a31cb4383414b9` | `sha256:f507ddf085bcf6035231ab19ee58c2e566f9c965cd217a3e7f2eef9b1cbf46bf` | Debian 13.8; 6 OS and 2 Go package records; zero findings at every severity. |
| ARM64 | `sha256:a96b8f8cbd7bbfd37e1637bea7d6ae1f8e859dbc433e83bcb663595f44f71d02` | `sha256:075d8185d533b6db25054614bef64d385897afab90377f09494d28a677d29b02` | Debian 13.8; 6 OS and 2 Go package records; zero findings at every severity. |

Because the Stage 11.2 Trivy database had passed its recorded next-update time, the testing auditor reran the approved image-scan wrapper against the exact retained archive. Trivy 0.77.0 / DB v2 was updated at `2026-12-13 13:00:50 UTC`; the scans completed `16:32:56–16:33:04 UTC`. Both exact platform scans exited successfully with zero CRITICAL, HIGH, MEDIUM, LOW and UNKNOWN findings. This supersedes the older database timestamp for present scan status; it does not assert future vulnerability-free status.

The refreshed raw reports and metadata are retained under [`evidence/stage12-independent/trivy-20261213/`](evidence/stage12-independent/trivy-20261213/). Its checksum manifest and sidecar both verify. The report hashes are AMD64 `7b77d33048a8032d1322e86f8e49a1d2b57e9d24b094f7a3b652b40b7b2c50fc`, ARM64 `19ccb3ae298d7641254b1d8694e978b028f1565bf373ac67c4e74e6a1be86553`, and metadata `649f67353965452f5b5d221d60417af9d4ddb3a3792a662c01d98daf0c0f9bf0`.

The SPDX 2.3 subjects and SLSA provenance subjects map to the exact platform manifest digests. Both provenance statements record source revision `e801e731…`, version `11.2.0-rc3`, and the pinned Distroless base index `sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5`; final base platform references match the corresponding target image. The provenance labels the Dockerfile frontend and Go build stage `linux/arm64` because that stage is declared `FROM --platform=$BUILDPLATFORM`; these labels do not change the AMD64 target identity. **Low severity evidence limitation:** BuildKit marks `resolvedDependencies` incomplete, so the provenance is not a complete dependency-closure statement. This limitation does not contradict the verified platform subjects or image identities.

## 4. Independent findings

### A-1 — Medium: applicable ESP32 parity and UI/API coverage remain incomplete

The parity matrix still marks lamp configuration/model read, Preview, per-channel visibility/preferences, named profiles, Effective Today, setup equivalence, diagnostics, warning/status work and preset/community catalog equivalence as Planned, In progress or Not analysed. The interface contract states that channel limit/visibility fields are UI-local and not applied by the backend; desktop/mobile behavior differs for channel visibility. This establishes an open requirements and integration-coverage gap, not a newly demonstrated wrong physical output. Full applicable parity cannot be claimed. Evidence: `feature-parity.md:9-40`; `interface-contracts.md:66,74-80,98-104`.

### A-2 — Low: parity matrix has stale Stage 11.1 image/security status

The matrix still cites the Stage 11.1 candidate, old archive digest and 46 HIGH findings, while the Stage 11.2 report and refreshed exact-image scan identify RC3 and zero findings under the current database. Treat the Stage 11.2 scan as authoritative for RC3. This is a documentation/traceability defect; it does not change runtime behavior. Evidence: `feature-parity.md:3,43-44`; `reports/audit/12-container-security-remediation.md:21-53,107-108`; Section 3 above.

### S-1 — High historical finding, now corrected in code; C-35 remains a Gate A coverage blocker

C-35 was originally a confirmed High composition defect: the production executable omitted its trusted clock provider. The read-only Linux `adjtimex` provider is now wired, and deterministic injected tests cover valid/invalid clock status, `STA_UNSYNC`, `STA_CLOCKERR` and query errors. The Stage 11.1 package observed `STA_UNSYNC`, suppression and recovery, but it was a prior binary. Stage 11.2 RC3 exercised its packaged valid-clock path; it did **not** induce a real kernel `STA_UNSYNC` transition on the exact RC3 image. Actual kernel `STA_CLOCKERR` and query-error transitions remain unavailable. This is a confirmed prior code defect with effective implementation remediation and a remaining exact-candidate validation gap, not a newly discovered clock code defect. The gate document's explicit Gate A item 1 remains unmet unless the owner accepts an evidence-based deviation. No clock capabilities or production test bypass were found. Evidence: `reports/audit/04-consolidated-findings.md:407-415`; `reports/audit/12-container-security-remediation.md:99-101,115`; `06-acceptance-gates.md` Gate A item 1.

### R-1 — Low: empty Docker volume mode observation

The prior exact-image run observed a first-mounted empty named volume at mode `0755`, not requested `0750`; files were mode `0600` and the directory was not group/other writable. A preinitialized non-empty volume retained `0750`. The evidence provides a volume initialization procedure. This is a documented packaging/initialization deviation, not an observed unsafe permission or newly reproduced persistence defect. Evidence: `evidence/stage11-2-final/linux-runtime/README.md` and `validation-report.md`.

### No new Critical/High implementation or vulnerability defect found

The source audit found no new Critical or High API security or command-ownership defect. The security reviewer inspected fail-closed auth construction, HTTPS/TLS, signed sessions, CSRF and Origin checks, trusted-proxy peer validation, bounded request/body/concurrency/login work, generation-aware command serialization, preview lease invalidation, model mismatch handling, clock trust checks and fail-closed persistence. These are source-review conclusions; only the Stage 11.2 runtime scenarios cited in the committed report were exercised on Linux. Exact-image refreshed vulnerability scans disclosed no current findings.

## 5. Reconciliation of previous findings and remediation effectiveness

This audit retains the historical findings rather than treating passing tests as evidence of physical lamp behavior.

| Findings | Stage 12 disposition |
| --- | --- |
| C-01, C-02, C-03, C-04, C-34 | D-1/D-6 and global work-budget changes are present in source and the security auditor found no new source defect. Prior auth, request bounds, persistence and login-work evidence is recorded. Cross-image rollback, native durability faults and some resource-pressure cases remain unverified. |
| C-05, C-25–C-31 | RC3 exact per-platform package visibility, SBOM/provenance and refreshed vulnerability scans pass. The older Debian closure's 38 HIGH per architecture and the rejected data-only scan remain historical candidate evidence only. Release documentation and supported hardware policy remain incomplete. |
| C-06–C-10, C-12–C-13, C-14, C-17–C-19, C-36 | Approved clock, command ownership, model mismatch, timed mode, serialization, truthful output and persistence corrections are represented in current source; deterministic/app tests and Stage 11.2 packaged checks provide evidence. Actual lamp output, acknowledgement, time-sync effects and firmware races remain hardware-dependent under C-22. |
| C-11, C-15–C-16, C-20–C-21, C-24, C-32 | No new wrong-output defect was proven by this audit. Coverage and shared-UI parity remain incomplete; the feature-parity matrix has open rows, and broad Mini/Pro UI/API equivalence is not established. |
| C-22 | Physical Wi-Fi, lamp model/firmware, command acknowledgement meaning, output retention, measured brightness, disconnect/power-loss behavior and reconnect remain unverified. No physical communication was authorized or performed. |
| C-23 | Simulator-only Linux veth route selection, management-LAN coexistence, link loss/recovery, fallback blocking and cleanup have evidence. Physical Wi-Fi association/routing remains unverified. Recovery reconciliation used a zero-valued schedule; nonzero-output recovery is a specific remaining coverage gap. |
| C-33 | Retained as a rejected false positive in the historical register; the production-consumed fixture test exists. Broader corpus limitations remain under C-20. |
| C-35 | Prior High code defect corrected; remains **partial** as described in S-1. Earlier-binary evidence is supporting evidence, not exact RC3 kernel-transition evidence. |
| C-37, C-38, C-39 | The historical scanner-integrity failures (mislabelled ARM64 result, nested OCI index input handling, and ignored platform selection) are corrected for current RC3 evidence. Exact archive, manifest/config identities and both current scans verify independently. |

Previous Stage 11.2 remediation is effective for source-level controls and the exercised runtime scope. It does not close feature-parity breadth, exact-RC3 kernel fault validation, nonzero-output recovery, packaged DST-boundary validation, or any physical hardware uncertainty.

## 6. Required limitations and evidence boundaries

- **C-35 kernel behavior:** No genuine kernel `STA_UNSYNC` transition was run on exact RC3. Genuine kernel `STA_CLOCKERR` and query failure are also unverified. Earlier Stage 11.1 evidence uses the same clock-status source files but a different binary and is supporting evidence only.
- **Network recovery:** Simulator-only veth loss/recovery passed, but the exercised schedule was zero-valued. Nonzero desired-output reconciliation was not demonstrated.
- **DST:** Explicit `TZ=Europe/Lisbon` packaged startup and deterministic source tests passed; the package did not cross a DST boundary.
- **ARM64:** QEMU ARM64 login exceeded the 5-second harness threshold and succeeded within the 30-second diagnostic bound. This is emulation/startup latency, not native ARM64 performance evidence.
- **Physical behavior:** Physical Wi-Fi association, lamp communication, acknowledgement semantics and measured output are not verified.
- **Browser timeout:** A prior logout wait timed out once and did not recur in later 12/12 desktop/mobile runs. Its cause is unknown; the audit did not rerun the browser suite.
- **Git attribution:** The local reflog cannot identify the actor or authorization for the earlier tracking-ref update; external provider/credential logs are needed.
- **Packaged volume mode:** Empty named-volume copy-up yielded `0755`; the documented initialized volume path yielded `0750`. No app-side chmod/chown was observed.
- **Provenance:** Target identities and subjects match, but the SLSA dependency list is expressly incomplete.

## 7. Gate recommendations and conditions

These are recommendations only; the owner alone may change gate decisions. The independent reviews do **not** require later stocked-aquarium or endurance results before Gate A. They also do not treat unknown ACK or physical Wi-Fi behavior by itself as a reason to block entry to a controlled bench test; those are central Gate A observations. However, Gate A's current written entry criterion expressly requires exact-candidate packaged `STA_UNSYNC` suppression/recovery evidence. The repository has an earlier unfilled bench worksheet, but no completed executable protocol or separate specific hardware authorization was part of this audit.

| Gate | Independent recommendation | Conditions / remaining evidence |
| --- | --- | --- |
| **A — Isolated, non-stocked bench** | **NO-GO at audit close.** | Before the owner considers separately authorizing the test: resolve the exact-RC3 C-35 criterion or explicitly approve a deviation; resolve any newly surfaced high/output-affecting issue; complete and review an executable protocol naming lamp model/firmware, bounded low-output commands, independent measurement, observer, abort criteria, rollback and power/network recovery; then obtain separate specific authorization. An earlier unfilled protocol worksheet exists but is not a completed procedure or approval. Keep the lamp off any stocked aquarium. Gate A exit evidence should characterize Mini/Pro identity and mapping, actual output, ACK meaning only if proven, disconnect/reconnect, controller/host/lamp power behavior and safe rollback. Do not claim these in advance. Clarify the gate document's wording that cites unknown C-22 ACK behavior as a Gate A NO-GO reason even though the gate purpose and exit criteria are to characterize that behavior. |
| **B — Supervised stocked aquarium** | **NO-GO.** | Requires Gate A passed for the exact lamp/firmware, safe rollback and backup/restore, secure access, validated physical network, conservative schedule and continuous supervision. Then run the defined seven consecutive supervised days covering transitions, timed mode, Lunar, restart and network interruption. |
| **C — Unattended production** | **NO-GO.** | Requires A and B, physical Wi-Fi/network and persistence/restart validation, closure of output-affecting findings, exact pinned image scan evidence, and at least 30 days of monitored production-equivalent endurance with recovery scenarios. No unattended claim is supported now. |
| **D — Public release** | **NO-GO.** | Current exact scans, identity and SBOM evidence pass the recorded policy, but parity, Gate A safety evidence for each claimed hardware target, support policy, upgrade/rollback/troubleshooting exercise and release documentation remain incomplete. No publication is authorized. |
| **E — Full ESP32 feature parity** | **NO-GO.** | Close every applicable Planned/In progress/Not analysed row with source-derived behavior, deterministic Mini/Pro cases, integrated UI/API coverage, and hardware evidence wherever semantics require it. Reconcile stale matrix data before claiming parity. |

### Hardware-only evidence versus pre-entry work

The following are only answerable through physical lamp testing: actual measured output/channel mapping, whether a response is an acknowledgement of application, output retention, firmware/model-specific behavior, physical AP association and route behavior, and lamp/host/controller power-loss and reconnect semantics. Gate A is the controlled venue for these questions, after its pre-entry software/review/protocol conditions and separate authorization are met. Seven-day supervised operation belongs to Gate B; 30-day endurance belongs to Gate C. Neither is required to recommend whether a safe isolated Gate A test can begin.

### Final status

Stage 12 independent review is complete. Refreshed exact-image scans pass with zero reported vulnerabilities for the current database. The review recommends **NO-GO for Gate A at this time** because the exact-RC3 C-35 entry evidence is absent, the existing bench worksheet is not a completed executable protocol, and separate hardware authorization is not present. Gates B–E are **NO-GO**. No acceptance gate was approved or changed; no physical hardware or release action occurred.
