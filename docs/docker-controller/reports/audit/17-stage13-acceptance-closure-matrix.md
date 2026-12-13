# Stage 13 — Prioritized Acceptance-Criteria Closure Matrix

**Status:** D1/D14 passed the exact-RC3 eight-second `STA_UNSYNC` suppression/restoration/current-output case on recovered helper journals, controller logs, and simulator records. Its raw API JSON and later kernel sample were lost and are disclosed. D3/D14 passed: the exact RC3 image evaluated a nonzero Siesta transition from 20 to 10 while an isolated simulator link was down for 60.012 seconds, then reconnected and attempted current value 10 without stale replay or zero/off command. The simulator intentionally does not ACK. The outage began about nine seconds before the boundary rather than the nominal 30 seconds; the full outage and transition criterion were met. VM 114 was restored to `baseline-isolated`. C-35 remains partial; all gates remain NO-GO.

Priority reflects safety/gate dependency, not severity alone. P0 is a current Gate A entry blocker. P1 is needed to prepare or complete Gate A safely. P2/P3 can be addressed in later acceptance/release work. The matrix does not add or weaken formal acceptance criteria.

## P0 — C-35 exact-candidate kernel invalid-clock behavior

- **Requirement / criterion:** Aquarium reliability and clock trust, `06-acceptance-gates.md` Gate A entry item 1. Exact packaged RC3, non-root and read-only, must observe valid status, real kernel `STA_UNSYNC`, withhold time-dependent output without inventing off, then recover and reconcile current state. No controller clock capability.
- **Current evidence:** D1 ran the exact retained AMD64 RC3 image with the controller unprivileged and without clock capability. The synthetic baseline set only `ADJ_MAXERROR=0` and cleared only `STA_UNSYNC`; it reached TIME_OK/status zero without changing wall time. The kernel then entered actual `STA_UNSYNC` for eight seconds. During that interval no output-changing command was received; after restoration RC3 attempted current output `[9,0,0,0,0,0]` within one application tick. Simulator writes are not ACKs. See report 32 and the sanitized, checksummed records. The raw API status JSON and later kernel read were lost in the outage.
- **Missing:** Kernel-level `STA_CLOCKERR` and query-error transitions remain unverified. The missing raw API JSON and later kernel sample reduce evidence completeness but do not contradict the retained command/clock records. No criterion change or risk disposition has been approved.
- **Gate effect:** **Blocks Gate A entry** under the current criterion. This does not block only because later hardware evidence is absent; the missing item is the explicit exact-candidate clock criterion.
- **Exact RC3:** Demonstrated without rebuild for the `STA_UNSYNC` case. Retain the image and helper outside the image.
- **Proposed method / environment:** D1 used a disposable snapshot, isolated simulator network, exact archive/manifest/config identity, the hardened controller, a bounded guest-only privileged helper outside the image, a nonzero scheduled output, and captured helper/protocol traces.
- **Expected result / pass-fail:** Valid → actual invalid transition detected within the documented 1-second evaluator tick plus bounded scheduling allowance; zero output commands while invalid; restore saved status; one current nonzero reconciliation; no replay, duplicate command, changed time, identity mismatch or privilege drift. Any inability to set/read/restore the flag or any output command while invalid fails; retain NO-GO.
- **Safety:** No physical lamp; no wall-clock set/step; no host clock/status changes; no `CAP_SYS_TIME` in controller; revert guest snapshot on failed restore.
- **Human approval:** D1/D14 and D17 baseline procedures were approved and executed within scope. Any further kernel fault type, additional injection, risk acceptance or criterion change requires separate authorization.

## P1 — Nonzero schedule reconciliation after network recovery

- **Requirement / criterion:** Networking/recovery §§7.3/9; Gate A entry item 4 currently records simulator-only routing, and Gate A exit must observe current state after disconnect/reconnect. Existing simulation reconciled a zero-valued schedule.
- **Current evidence:** Stage 11.2 simulator-only veth loss/recovery passed with zero output. Stage 13 D3 additionally passed exact-RC3 nonzero recovery with a 60.012-second outage spanning the 20-to-10 Siesta transition; reconnect was followed by a state read and current 10 attempt. No ACK was claimed.
- **Result:** D3’s deterministic nonzero schedule transition and full 60-second simulator-veth outage passed. The runner began about nine seconds before the transition instead of the nominal 30 seconds before; the transition remained inside the full outage. VM 114 was restored and reverified. Remaining physical network/lamp behavior is still unverified.
- **Gate effect:** Not separately written as a Gate A entry criterion today. It is a readiness closure recommended before physical interruption testing and a Gate A objective/exit observation. Any safety/output defect found blocks Gate A.
- **Exact RC3:** Yes; use retained image in simulator-only environment.
- **Proposed method / environment:** Disposable Linux VM or isolated clone, exact image, mock K7 TCP endpoint and deterministic nonzero schedule. Remove only the test VM's lamp-facing virtual link for a bounded interval, restore it, capture route/firewall and protocol events.
- **Expected result / pass-fail:** During loss output becomes honestly unknown/unavailable and no unbounded retry occurs. On recovery controller calculates current desired output and records bounded current-state write attempts; no stale missed commands. The prepared mock intentionally sends no write ACK, so receipt is never represented as acknowledgement. Any off/full-intensity fabrication, duplicate storm, old schedule replay or false ACK fails.
- **Safety:** No physical Wi-Fi/lamp and no shared-route change; test link/firewall only inside disposable environment.
- **Human approval:** D3/D14 and the bounded maxerror-only keeper are approved for VM 114. No shortening of the outage or change to D3 criteria is authorized.

## P1 — Physical Wi-Fi route and lamp acknowledgement semantics

- **Requirement / criterion:** C-22/C-23 and Gate A purpose/exit criteria. This is a physical test objective, not automatically a Gate A pre-entry blocker by itself.
- **Current evidence:** No physical AP association or lamp command. Owner reports a K7 Pro V4 with SSID `K7_Pro54538`, presently above a stocked 85L reef, and two TMC Reef iON 30 fixtures available as possible replacements. Serial, revision, firmware, V4 channel map and replacement coverage remain unconfirmed. Simulator-only veth results do not prove physical association, ACK meaning, output retention or power behavior.
- **Missing:** Lamp model/firmware and channel mapping, direct Wi-Fi association/source-route behavior, measured physical output, raw response correlation, disconnect/reconnect, power/retention observations.
- **Gate effect:** Central Gate A test objectives and exit evidence; must be measured to close Gate A. Unknown ACK meaning alone should not require Gate B/C evidence before entry. Any unsafe or false success reporting fails Gate A.
- **Exact RC3:** Yes, for the selected target architecture. Verify its retained identity before the test; no rebuild.
- **Proposed method / environment:** Controlled, non-stocked bench protocol in `19-stage13-gate-a-bench-protocol.md`; host-managed dedicated lamp Wi-Fi, Ethernet management kept separate, no bridge/forward/NAT, no Internet exposure, independent power cutoff. The owner's realistic resource profile is operator-only with logs/video and direct visual observation, no calibrated meter or second observer. `25-stage13-bench-proportionality.md` proposes alternatives but has not changed the existing criterion.
- **Expected result / pass-fail:** Output and channel mapping stay within preapproved physical ceilings; every command is authorized and serialized; raw response is described as ACK only if proven; app reports unknown otherwise; loss/recovery/restart/power results match explicit expected bounds. Any unexplained output, mismatch or non-restorable state fails/aborts.
- **Safety:** Never attached to a stocked aquarium; low values and exposure limits must be set for the selected model by the owner/observer before power-on.
- **Human approval:** Separate specific written D15 authorization for the named lamp/firmware, location, operator, approved measurement/observation alternative, values, steps, duration and abort conditions remains mandatory. Stage 13 software-test approvals do not authorize hardware contact.

## P1 — ESP32 feature-parity coverage

- **Requirement / criterion:** §5.1 and Gate E. Open rows include lamp config/model read, Preview, channel visibility/preferences, named profiles, Effective Today, diagnostics/warnings/status, preset/community catalog equivalence and other rows still Planned/In progress/Not analysed.
- **Current evidence:** Stage 12 architecture auditor inspected the implementation and parity matrix; full parity was not claimed. Interface contract documents some UI-local fields and desktop/mobile differences.
- **Missing:** Applicability/source-behavior review for each open row; complete Mini/Pro fixtures; integrated API/UI tests; physical semantics where applicable.
- **Gate effect:** **Blocks Gate E and full-parity/release claims.** Not a Gate A blocker unless the row affects a safety control or an authorized Gate A operation.
- **Exact RC3:** Source review and tests can establish behavior already present. A missing behavior or backend contract gap cannot be closed by testing the unchanged image; it requires a separately approved implementation candidate and new identity.
- **Proposed method / environment:** Row-by-row ESP32 comparison against `arduino/`, `shared-ui/` API inventory and PC Bridge contracts; mark applicability and expected semantics, add deterministic Mini/Pro fixtures and API/browser tests only after a separately authorized implementation/test stage.
- **Expected result / pass-fail:** Each applicable row has traceable source semantics, implementation path, named tests and result; each unsupported row is either proven not applicable or remains open. Any unimplemented row prevents full parity.
- **Safety:** Do not use a physical lamp to infer software-only contracts; physical outputs remain separately authorized.
- **Human approval:** Read-only source review needs no new runtime approval. New tests that start the packaged runtime or any code change require separate approval under the current Stage 13 stop condition.

## P2 — Packaged IANA timezone and DST transition

- **Requirement / criterion:** Automation timezone/DST and system clock changes, §5.3; packaged local zone loading and effective schedule behavior.
- **Current evidence:** Exact RC3 AMD64 startup with `TZ=Europe/Lisbon` passed `time.LoadLocation`; both platform SBOMs include zoneinfo; deterministic Go DST tests passed in historical suites. No packaged DST boundary was crossed.
- **Missing:** Packaged exact-image behavior immediately before/after an actual DST boundary, with correct local-time schedule, stable UTC/lamp time handling and no duplicate/skipped command.
- **Gate effect:** Not a Gate A entry blocker under current wording; supports Gate D and applicable Gate E time behavior.
- **Exact RC3:** Yes, without rebuild, if the test can control only a disposable guest's time. Otherwise the source-level deterministic test is supporting evidence only.
- **Proposed method / environment:** Owner-approved disposable Linux guest/snapshot with the exact image and mock lamp. Set the guest date on either side of the `Europe/Lisbon` transition, or use an owner-approved equivalent time-injection facility. Do not change the physical host clock or shared VM clock. Keep all network routes simulator-only.
- **Expected result / pass-fail:** Application loads the IANA zone from the image; selected local schedule/output follows documented fold/gap precedence once, with no duplicate/omitted unsafe output, invalid-time fabrication, or stale replay. Record local time, UTC time, timezone offset and commands. Any inconsistent conversion fails.
- **Safety:** No physical lamp; disposable guest only. Time manipulation requires explicit approval and reliable snapshot restore.
- **Human approval:** Required before changing even a disposable guest clock or running exact-image validation.

## P2 — ARM64 QEMU startup latency

- **Requirement / criterion:** Docker multi-architecture and operational support; no Gate A timing threshold is specified in the current gate document.
- **Current evidence:** Exact RC3 QEMU ARM64 login exceeded a five-second harness bound and succeeded within 30 seconds; native ARM64 startup is unmeasured.
- **Missing:** Repeatable cold/warm startup and readiness distribution, test host/CPU/cache conditions, and an owner-approved user-facing bound. Existing five-second harness threshold must not be silently changed.
- **Gate effect:** Not Gate A. Supports Gate D support claims; does not establish native ARM64 performance.
- **Exact RC3:** Yes, against exact ARM64 manifest/config, no rebuild.
- **Proposed method / environment:** Isolated QEMU test with same CPU/memory settings, no concurrent builds, at least five cold and five warm launches, measure process start, liveness and local readiness separately; retain raw monotonic timings.
- **Expected result / pass-fail:** Compare every run and p50/p95/worst to a threshold the owner has approved before testing. If existing ≤5-second criterion is retained and missed, it fails; do not average away timeout runs. Native ARM64 claim remains unsupported until tested natively.
- **Safety:** No lamp network; resource limits to avoid shared VM impact.
- **Human approval:** Required before new container/QEMU runtime validation or VM resource use.

## P2 — Empty named-volume permissions

- **Requirement / criterion:** §8.2 requires newly initialized data paths at 0750, UID/GID 10001, files 0600, fail-closed validation; no silent chmod/chown.
- **Current evidence:** Stage 11.2 observed empty named-volume copy-up at 0755 and files at 0600; preinitialized non-empty volume remained 0750. No group/other write bit was observed.
- **Missing:** Exact reproduction and tested deployment initialization procedure proving the controller rejects or safely handles the empty-volume mode without silently changing it.
- **Gate effect:** Deployment/packaging and Gate D/C evidence. Not Gate A unless a bench data volume fails strict validation.
- **Exact RC3:** Yes for reproduction. A Docker volume copy-up default cannot be changed by runtime code without a new candidate; a preinitialized bind mount/volume can meet the existing mode requirement without modifying the image.
- **Proposed method / environment:** Disposable Docker engine/volume only. Verify owner, mode and file mode before and after first run, test uninitialized and explicitly initialized paths, and remove only the test volume after owner-approved cleanup.
- **Expected result / pass-fail:** New/initialized directory has UID/GID 10001 and mode 0750; files 0600; uninitialized 0755 path either fails clearly or is initialized by documented external procedure before controller startup. Any silent permission mutation fails.
- **Safety:** Never touch `/data` in a shared or production volume; preserve persistent test evidence.
- **Human approval:** Required before Docker resource creation or new runtime validation.

## P2 — Incomplete SLSA dependency coverage

- **Requirement / criterion:** §8 Docker reproducibility/supply-chain and Gate D exact SBOM/provenance/source identity. Stage 12 found exact subjects/base/platforms but BuildKit marks `resolvedDependencies` incomplete.
- **Current evidence:** SPDX/SLSA subjects map to exact scanned platform manifests; source revision and pinned final bases match; build-stage `linux/arm64` is consistent with `$BUILDPLATFORM`; `resolvedDependencies=false`.
- **Missing:** Complete dependency closure or a release-policy decision accepting the residual metadata limitation. Exact transitive build inputs are not asserted by that provenance statement.
- **Gate effect:** Not Gate A. Gate D/release decision if project policy requires complete provenance.
- **Exact RC3:** Existing immutable statement cannot be made complete by rescanning the image. An independent inventory bound to the exact digest can add evidence but does not rewrite/upgrade the original attestation. If policy demands complete BuildKit provenance, exact RC3 cannot close it without a new build/attestation, outside this authorization.
- **Proposed method / environment:** Read-only provenance/SBOM policy assessment; enumerate pinned frontend, builder, modules, final bases and package layer identities and determine whether an independent supplemental attestation is acceptable. Preserve the original attestation unchanged.
- **Expected result / pass-fail:** Either documented policy explicitly accepts the incomplete flag with digest-bound supplemental evidence, or the release remains blocked pending a separately approved rebuild. Do not call the flag resolved by the zero-vulnerability scan.
- **Safety:** No runtime or image mutation; no implication that the full transitive dependency graph was proven.
- **Human approval:** Owner/release-policy decision required. Rebuild/new artifact requires separate explicit approval.

## P3 — Historical browser timeout

- **Requirement / criterion:** Shared UI/browser integration, access/session handling and reliable manual override. Current browser evidence is 12/12 twice; earlier unexplained logout timeout remains.
- **Current evidence:** Stage 12 reviewed two passing suites; the timeout was not reproduced in later runs and root cause is unknown.
- **Missing:** Original trace/host-load attribution or controlled reproduction on the exact build/browser; establish whether it affects logout, session invalidation or a safety workflow.
- **Gate effect:** Not a Gate A blocker unless reproduced in an operation used for safe stop/recovery. Must be documented before release/support claims if unexplained.
- **Exact RC3:** Yes for controlled reproduction; it cannot retrospectively identify an old transient without its complete trace and machine state.
- **Proposed method / environment:** Review original browser artifacts first; only if useful, run a small number of desktop/mobile Playwright cases on isolated local UI with exact source/image identity and instrumentation focused on logout/session. No broad suite rerun.
- **Expected result / pass-fail:** Logout completes within the preexisting harness budget, session is invalidated and no authenticated control remains active. A reproducible timeout or state mismatch is a defect; non-reproduction remains “cause unknown.”
- **Safety:** No lamp attached; avoid weakening timeouts or retrying until a test passes.
- **Human approval:** Required before new browser/runtime execution. Historical artifact inspection is read-only.

## P3 — Historical Git tracking-reference attribution

- **Requirement / criterion:** Repository governance and traceability; not an application acceptance criterion.
- **Current evidence:** Local reflog records the update to `origin/feature/docker-controller` but does not identify an actor or prove authorization. Stage 12 had no provider/credential logs.
- **Missing:** Authorized Git provider audit events and credential/session records for the exact time; reconcile the `update by push` record.
- **Gate effect:** Not Gate A and not a runtime safety finding. May require governance disposition before contribution/release if required by owner policy.
- **Exact RC3:** No; artifact/image validation cannot identify the actor.
- **Proposed method / environment:** Owner or repository administrator retrieves read-only provider audit/security logs for the timestamp and matching push/ref SHA. Preserve records under access controls and summarize attribution without exposing secrets.
- **Expected result / pass-fail:** Actor, credential context and authorization are attributable or documented unavailable after the defined retention search. No local inference from reflog text alone counts as proof.
- **Safety:** No Git fetch/push/ref update during inquiry; do not expose credentials or personal data unnecessarily.
- **Human approval:** Repository-owner/admin authorization required to access provider logs.
