# Stage 13 — Gate A Readiness Assessment

**Assessment date:** 2026-12-13
**Result:** **NOT READY / NO-GO**
**Scope:** Gate A readiness. D1 and D3 software validations are complete on the exact RC3 image. D1 passed `STA_UNSYNC` suppression/restoration and current output reconciliation on recovered records; its raw API JSON and later kernel sample were lost and are disclosed. D3 passed a full 60.012-second isolated simulator outage spanning a nonzero Siesta transition, followed by current-value 10 reconciliation. The outage started nine seconds before the boundary rather than the nominal 30 seconds. The mock does not ACK and output remains unknown. VM 114 was restored to `baseline-isolated` and reverified. C-35 remains partial; no physical validation occurred; Gate A remains NO-GO.

**A0 handoff:** See the [physical readiness, verified runner and one-shot procedure](31-stage13-layered-physical-validation-proposal.md) and [consolidated owner checkpoint](21-stage13-owner-decisions.md#gate-a-immediate-owner-checkpoint). Current Gate A criteria and NO-GO decision still apply.

## Baseline and evidence status

- Runtime candidate remains source `e801e7317f529deeb7a394838575a44f3ba3fa4f`; RC3 archive and platform identities are preserved in Stage 12 evidence. No rebuild or artifact mutation occurred.
- Stage 12 documentation/evidence commit: `0b94e3cbc3930697e7851f8a727b033dca3b6e09`. `git fsck --full --strict` returned successfully with dangling objects only; target worktree was clean after commit. The `docker-controller/` runtime subtree remains identical to the approved source candidate.
- Stage 12 exact AMD64/ARM64 Trivy scans refreshed DB v2 to `2026-12-13 13:00:50 UTC`, matched exact image identities and reported zero findings at every severity. BuildKit SLSA dependency coverage is incomplete.
- Stage 11.2 records prior Linux/browser/security/persistence and simulator-only veth checks. Stage 12 reviewers inspected those results; they did not rerun the browser, full unit/race or full packaged validation programme. The Stage 12 testing auditor independently repeated only the exact-image scans required by database freshness.
- Full applicable ESP32 parity is not established. The matrix retains Planned/In progress/Not analysed rows. D1 observed an exact-RC3 kernel `STA_UNSYNC` transition; C-35 remains partial because kernel `STA_CLOCKERR` and query-error transitions remain unverified. No physical Wi-Fi/lamp evidence exists.

## Gate A readiness table

| Entry/readiness item | Evidence | Current result |
|---|---|---|
| Exact approved candidate and identity | Stage 12 archive/hash and distinct platform manifest/config identities verified; unchanged source subtree | **Ready** |
| No newly found Critical/High implementation defect | Three independent Stage 12 reviews found no new Critical/High defect | **Ready on reviewed scope**; earlier High C-35 implementation defect is corrected, exact-candidate evidence remains open |
| Exact-RC3 C-35 package kernel transition | D1 ran the retained image with the controller non-root and without clock capability. The synthetic baseline set only maxerror to zero and cleared `STA_UNSYNC`; the C-35 helper then held actual `STA_UNSYNC` for eight seconds. During the fault only a state read was received; after restoration a current nonzero output was attempted within one application tick. See report 32. The raw authenticated status JSON and later kernel sample were lost | **Partially met; `STA_CLOCKERR`/query-error kernel cases remain unverified and no risk disposition is approved** |
| Software / race / UI evidence | Stage 11.2 historical logs passed the recorded suites/browser cases; Stage 12 reviewed, not rerun | **Evidence available**; no new run is implied |
| Native Linux routing/simulator | Stage 11.2 zero-valued veth recovery passed. Stage 13 D3 passed exact-RC3 current-state recovery after a 60.012-second simulator-link outage spanning a nonzero 20-to-10 Siesta transition. Physical Wi-Fi/lamp recovery remains unverified. | **Simulator criterion tested; hardware unverified** |
| Written bench protocol | Target is owner-reported K7 Pro V4 / SSID `K7_Pro54538`; exact serial/revision/firmware/physical map, numeric limits and confirmed replacement-light coverage are missing. Owner assumes single operator with logs/video, direct observation and physical cutoff; meter and second observer unavailable. Proposed proportional alternatives are documented but not approved | **Draft only; current formal meter/observer criteria remain in force** |
| Separate specific owner authorization | D1/D14 and D3/D14 passed their approved software-only criteria after isolation checks. Separate D15 physical bench authorization is not granted | **Software-test approval limited; physical test authorization absent** |
| Model, firmware, physical route and ACK evidence | No lamp was contacted or physically measured; source only provides generic Pro order | **Gate A test objectives; unverified** |

## Distinguishing entry, test objectives and exit

### Entry prerequisites

The exact-RC3 C-35 criterion must pass or receive an explicit owner-approved risk disposition; no unresolved high/output-affecting issue may remain; required software/simulator entry evidence must be reviewed; a completed model-specific protocol with justified limits and recovery must be independently reviewed; and the owner must issue separate specific physical-test authorization (D15). D1 demonstrated the `STA_UNSYNC` transition, suppression and recovery case using the approved synthetic baseline. Kernel `STA_CLOCKERR` and query-error transitions remain unverified, the raw post-test API/kernel captures were lost, and D3 passed the full 60-second simulator-only nonzero recovery criterion. These residuals keep readiness at NO-GO.

### Gate A test objectives

Only after entry and authorization, test model/firmware and channel mapping, physical low-output control, scheduled transition, lamp AP route/source selection, raw command/response and physical output, network interruption/recovery with nonzero desired output, controller restart/persistence, and lamp power-cycle behavior if that subtest is separately listed and authorized.

Unknown ACK meaning and physical Wi-Fi behavior are not automatic pre-entry blockers by themselves: they are central Gate A observations. The controller must report output/ACK state truthfully; no response or ambiguous response cannot be described as proof. Exact physical behavior must be recorded before Gate A can pass. Later Gate B's seven supervised days and Gate C's 30-day endurance period are not Gate A preconditions.

### Gate A exit

All authorized observations must be bounded and within preapproved model-specific limits, command order and current-state reconciliation must match expectations, restart/recovery must be safe, original lamp state must be restored, evidence must be complete and independently reviewed, and no unresolved high/output-affecting issue may remain. A deferred or unsafe step yields NO-GO; no automatic Gate B transition follows.

## Overall gate assessment

- **Gate A — NO-GO / not ready.** D1 passed the exact-RC3 `STA_UNSYNC` suppression/restoration case on recovered records, but C-35 remains partial pending kernel-level `STA_CLOCKERR`/query-error evidence or an explicit risk disposition. D3 passed the bounded nonzero simulator outage/recovery scenario; its evidence records a nine-second-early outage start and no write ACK. The staged physical proposal is not approved, protocol/device facts remain incomplete, and separate physical D15 authorization is absent.
- **Gate B — NO-GO.** Requires a passed Gate A, rollback/access/network readiness and at least seven supervised days; these are later requirements, not Gate A blockers.
- **Gate C — NO-GO.** Requires A+B, physical network/restart validation and 30-day monitored endurance.
- **Gate D — NO-GO.** Exact scans are current for the recorded database, but full release evidence, policy disposition for incomplete SLSA dependency coverage, support/security documentation and physical safety evidence remain.
- **Gate E — NO-GO.** Open parity rows and missing Mini/Pro/API/UI coverage prevent a full-parity claim.

## Decisions and authorizations awaiting the owner

See `21-stage13-owner-decisions.md`. D1/D14 and D3/D14 are complete using the owner-approved synthetic baseline methods. D17's maxerror-only keeper ran in two bounded invocations for D3 and changed neither status bits nor wall-clock fields. D15 physical authorization, the proposed physical protocol amendments, and D16 gate decision remain pending. No risk has been accepted and no gate advanced.
