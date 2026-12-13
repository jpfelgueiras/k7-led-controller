# Stage 13 — Gate A Readiness and Validation Closure Plan

**Status:** Planning deliverable only. Stage 13.0 is committed at `0b94e3cbc3930697e7851f8a727b033dca3b6e09`. This plan, the closure matrix, C-35 assessment, protocol and readiness report do not authorize any validation run or gate transition.

## Objective and immutable baseline

Prepare the outstanding evidence and a controlled, reviewable Gate A procedure while preserving the approved runtime source `e801e7317f529deeb7a394838575a44f3ba3fa4f`, the retained RC3 archive and its exact AMD64/ARM64 identities. Do not rebuild, relabel, mutate or publish the runtime artifact. Future validation must first verify the archive SHA-256 and the exact platform manifest/config identities in the Stage 12 evidence.

Stage 12 is the independent audit baseline. Its report and traceability matrix distinguish Stage 12 executed scan/repository checks from Stage 11.2 runtime and browser evidence that reviewers only inspected. The three Gate A reviews recommend NO-GO at audit close; Gates A–E remain NO-GO.

## Work completed by Stage 13 documentation preparation

1. Review and checksum Stage 12 report, raw scans, scan metadata and sidecars; verify the Stage 11.2 evidence root, candidate identity and unchanged runtime subtree.
2. Update the stale parity/security summary, risk register, gate criteria, execution register and current project status.
3. Record requirements-to-evidence boundaries in `15-stage12-criteria-evidence-traceability.md`.
4. Prioritize remaining work in `17-stage13-acceptance-closure-matrix.md`.
5. Assess exact-RC3 C-35 feasibility without performing clock manipulation in `18-stage13-c35-feasibility.md`.
6. Prepare a bounded controlled bench procedure in `19-stage13-gate-a-bench-protocol.md` and summarize readiness/owner decisions in `20-stage13-gate-a-readiness.md`.

## Validation work that is deliberately not executed here

The following all require a later, explicit owner authorization because they execute or alter a runtime, VM, clock, Docker resource, browser or physical device:

1. Exact-RC3 `STA_UNSYNC` test in a disposable Linux guest using a separate privileged test helper.
2. Simulator-only nonzero-output network-loss/recovery run against the exact RC3 image.
3. Packaged timezone/DST transition run in a disposable guest.
4. Repeatable QEMU ARM64 startup measurements and empty-volume mode reproduction.
5. Any additional browser reproduction, UI/model-parity test or authenticated command run.
6. Any physical Wi-Fi association, lamp command, observation or Gate A bench run.

Do not change the project acceptance criteria during these steps. If exact RC3 cannot meet a criterion, stop and present evidence and a formal risk-disposition proposal to the owner. Do not accept the risk or change the criterion on the owner's behalf.

## Suggested post-approval sequence

| Order | Work | Prerequisite | Evidence expected | Stop rule |
|---|---|---|---|---|
| 1 | C-35 exact-RC3 guest kernel transition | Owner approves the disposable guest, helper and bounded method; exact archive verified | Raw before/active/after status, container identity/security, clock status and simulator command trace | Any wall-clock change, failure to restore, invalid-state output transmission, unexpected command or identity mismatch |
| 2 | Nonzero simulator reconciliation | Exact RC3 and a deterministic nonzero schedule fixture | Desired output before loss, unknown/unavailable state during loss, one bounded current-state reconcile after recovery, no stale replay | Duplicate/unbounded command, stale output or false ACK/status |
| 3 | Packaged IANA/DST and QEMU/volume checks | Owner authorizes disposable test runtime; no shared environment changes | Exact-image startup/zone and transition result; latency distribution; volume owner/mode results | Any image mismatch or change to approved production data |
| 4 | Resolve applicable feature-parity rows | Source/applicability review; any implementation gap triggers a separate change proposal | Row-by-row ESP32-derived semantics and deterministic/API/UI results | Do not describe an unimplemented item as tested; no runtime edit in this stage |
| 5 | Review and complete bench data sheet | Known model/firmware, safe limits, operator, independent observer, measured cutoff and OEM recovery | Filled protocol and approved test table | Any missing safety value or uncertain recovery blocks physical entry |
| 6 | Decide Gate A separately | C-35 and software entry conditions met or owner-approved risk disposition; protocol reviewed | Specific, written owner authorization naming lamp, firmware, location, time, command scope and participants | No authorization, no hardware contact |
| 7 | Conduct Gate A only after authorization | All entry conditions and protocol signatures present | Raw observations and pass/fail assessment | Any abort condition returns to NO-GO; no automatic advancement |

Stages 1–5 do not imply Gate A approval. Gate A pass does not imply Gates B–E. No stocked aquarium, unattended deployment, release, publication or push is covered by this plan.

## Ownership and records

The owner decides whether to authorize each validation environment and every physical test. The operator executes only the approved written procedure; a separate observer controls the independent cutoff and signs output measurements. Preserve raw logs, exact artifact identities, time source and checksum manifest with each later evidence set. Keep secrets out of logs. Any deviation requires stopping and returning to the owner for a revised authorization.
