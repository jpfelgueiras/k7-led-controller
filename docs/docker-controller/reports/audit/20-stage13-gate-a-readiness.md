# Stage 13 — Gate A Readiness Assessment

**Assessment date:** 2026-12-13
**Result:** **NOT READY / NO-GO**
**Scope:** Gate A readiness. The owner approved exact-RC3 D1/D14 C-35 and D3/D14 nonzero simulator work in disposable VM 114. Read-only isolation and exact archive checks passed. The helper's zero-mode query found kernel `TIME_ERROR`/ `STA_UNSYNC` already active before injection, with guest NTP disabled. No fault injection, image load, controller execution, simulator setup or D3 validation occurred. The baseline snapshot was restored. D1 and D3 are stopped pending a specific owner decision on a legitimate guest-only valid-clock baseline. No physical hardware validation has been authorized.

## Baseline and evidence status

- Runtime candidate remains source `e801e7317f529deeb7a394838575a44f3ba3fa4f`; RC3 archive and platform identities are preserved in Stage 12 evidence. No rebuild or artifact mutation occurred.
- Stage 12 documentation/evidence commit: `0b94e3cbc3930697e7851f8a727b033dca3b6e09`. `git fsck --full --strict` returned successfully with dangling objects only; target worktree was clean after commit. The `docker-controller/` runtime subtree remains identical to the approved source candidate.
- Stage 12 exact AMD64/ARM64 Trivy scans refreshed DB v2 to `2026-12-13 13:00:50 UTC`, matched exact image identities and reported zero findings at every severity. BuildKit SLSA dependency coverage is incomplete.
- Stage 11.2 records prior Linux/browser/security/persistence and simulator-only veth checks. Stage 12 reviewers inspected those results; they did not rerun the browser, full unit/race or full packaged validation programme. The Stage 12 testing auditor independently repeated only the exact-image scans required by database freshness.
- Full applicable ESP32 parity is not established. The matrix retains Planned/In progress/Not analysed rows. C-35 remains partial because exact RC3 did not observe a real kernel transition. No physical Wi-Fi/lamp evidence exists.

## Gate A readiness table

| Entry/readiness item | Evidence | Current result |
|---|---|---|
| Exact approved candidate and identity | Stage 12 archive/hash and distinct platform manifest/config identities verified; unchanged source subtree | **Ready** |
| No newly found Critical/High implementation defect | Three independent Stage 12 reviews found no new Critical/High defect | **Ready on reviewed scope**; earlier High C-35 implementation defect is corrected, exact-candidate evidence remains open |
| Exact-RC3 C-35 package kernel transition | Stage 11.2 records valid status in its historical validation environment but no transition. In VM 114, read-only helper queries twice returned state 5/status 0x40; no controller image was loaded and no fault injected. Snapshot rollback was verified | **Not met; Gate A entry blocker. Current guest cannot provide a valid starting state under D1 limits** |
| Software / race / UI evidence | Stage 11.2 historical logs passed the recorded suites/browser cases; Stage 12 reviewed, not rerun | **Evidence available**; no new run is implied |
| Native Linux routing/simulator | Stage 11.2 veth checks passed route selection/loss/recovery/fallback blocking; reconciliation output was zero. D3/D14 is approved, but no simulator setup occurred because the guest kernel clock is invalid and scheduled output is suppressed | **Partial**; D3 needs an approved valid-clock starting state before execution |
| Written bench protocol | Target is owner-reported K7 Pro V4 / SSID `K7_Pro54538`; exact serial/revision/firmware/physical map, numeric limits and confirmed replacement-light coverage are missing. Owner assumes single operator with logs/video, direct observation and physical cutoff; meter and second observer unavailable. Proposed proportional alternatives are documented but not approved | **Draft only; current formal meter/observer criteria remain in force** |
| Separate specific owner authorization | D1/D14 and D3/D14 software checks are approved subject to guest verification. Separate D15 physical bench authorization is not granted | **Software-test approval limited; physical test authorization absent** |
| Model, firmware, physical route and ACK evidence | No lamp was contacted or physically measured; source only provides generic Pro order | **Gate A test objectives; unverified** |

## Distinguishing entry, test objectives and exit

### Entry prerequisites

The exact-RC3 C-35 criterion must pass or receive an explicit owner-approved risk disposition; no unresolved high/output-affecting issue may remain; required software/simulator entry evidence must be reviewed; a completed model-specific protocol with justified limits and recovery must be independently reviewed; and the owner must issue separate specific physical-test authorization (D15). The D1/D3 methods were approved, but the verified VM returned `TIME_ERROR`/`STA_UNSYNC` before injection. The owner's separate instruction requires stopping and seeking a specific decision when the valid-clock prerequisite cannot be established within D1. The nonzero simulator run remains incomplete.

### Gate A test objectives

Only after entry and authorization, test model/firmware and channel mapping, physical low-output control, scheduled transition, lamp AP route/source selection, raw command/response and physical output, network interruption/recovery with nonzero desired output, controller restart/persistence, and lamp power-cycle behavior if that subtest is separately listed and authorized.

Unknown ACK meaning and physical Wi-Fi behavior are not automatic pre-entry blockers by themselves: they are central Gate A observations. The controller must report output/ACK state truthfully; no response or ambiguous response cannot be described as proof. Exact physical behavior must be recorded before Gate A can pass. Later Gate B's seven supervised days and Gate C's 30-day endurance period are not Gate A preconditions.

### Gate A exit

All authorized observations must be bounded and within preapproved model-specific limits, command order and current-state reconciliation must match expectations, restart/recovery must be safe, original lamp state must be restored, evidence must be complete and independently reviewed, and no unresolved high/output-affecting issue may remain. A deferred or unsafe step yields NO-GO; no automatic Gate B transition follows.

## Overall gate assessment

- **Gate A — NO-GO / not ready.** C-35 exact-RC3 criterion is open; D1/D14 stopped at the invalid kernel-clock precondition. D3 is also unexecuted for the same prerequisite. The proposed layered physical approach is not approved, protocol/device facts remain incomplete, and separate physical D15 authorization is absent.
- **Gate B — NO-GO.** Requires a passed Gate A, rollback/access/network readiness and at least seven supervised days; these are later requirements, not Gate A blockers.
- **Gate C — NO-GO.** Requires A+B, physical network/restart validation and 30-day monitored endurance.
- **Gate D — NO-GO.** Exact scans are current for the recorded database, but full release evidence, policy disposition for incomplete SLSA dependency coverage, support/security documentation and physical safety evidence remain.
- **Gate E — NO-GO.** Open parity rows and missing Mini/Pro/API/UI coverage prevent a full-parity claim.

## Decisions and authorizations awaiting the owner

See `21-stage13-owner-decisions.md`. D1/D14 and D3/D14 authorized bounded software validations in the disposable guest; after the read-only preflight found `STA_UNSYNC`, no fault or simulator operation was performed, evidence was preserved, and the snapshot was restored. D17 asks for a permitted way to establish a valid guest-clock baseline or an alternative disposition. D15 physical authorization, the proposed physical protocol amendments, and D16 gate decision remain pending. No risk has been accepted and no gate advanced.
