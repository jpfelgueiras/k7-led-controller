# Stage 13 — Decisions and Authorizations Required from the Owner

**State:** No Stage 13 validation or hardware authorization is recorded. Items below are not implicitly approved by the Stage 13 request.

## Decisions before additional software/runtime validation

1. **C-35 environment and helper:** Approve or decline a disposable Debian guest/snapshot with isolated simulator networking, exact retained RC3 image, and a separate test-only helper that can set/restore only `ADJ_STATUS|STA_UNSYNC`. Confirm no physical-host clock operation, no production controller clock capability and a clean snapshot revert are mandatory. The exact method is in `18-stage13-c35-feasibility.md`.
2. **C-35 failure disposition:** If the guest cannot expose/restore `STA_UNSYNC` or exact RC3 fails, choose whether to request additional technical investigation or consider a formal risk-disposition proposal. Only the owner can approve a risk or change an acceptance criterion; Gate A stays NO-GO while unresolved.
3. **Nonzero simulator recovery:** Approve a bounded exact-image run in an isolated disposable VM with a nonzero schedule and mock K7 endpoint. This is recommended before any physical network-interruption test.
4. **Packaged DST time control:** Approve or decline a disposable guest-only time transition across the `Europe/Lisbon` boundary. The physical host clock, shared VM and network must remain unchanged. Without this, packaged boundary behavior remains open.
5. **QEMU/volume validation:** Approve any dedicated QEMU and disposable Docker-volume runs, host resource ceiling, test count, cleanup limits and objective startup threshold. Do not weaken the existing five-second harness result; choose a support bound before measuring.
6. **Browser timeout:** Decide whether the historical logout timeout warrants a small targeted Playwright reproduction before release. It is not a Gate A blocker unless it affects an authorized stop/recovery workflow.
7. **SLSA policy:** Decide whether incomplete BuildKit `resolvedDependencies` is acceptable with a digest-bound independent dependency inventory, or whether release policy requires a new complete provenance statement. A new build/attestation would create a different artifact and is outside this Stage 13 authorization.
8. **Feature parity implementation:** If row-by-row source/applicability review confirms a missing behavior, decide whether to authorize a new implementation candidate after Stage 13. The existing RC3 candidate and artifacts remain unchanged; testing cannot establish unimplemented parity.
9. **Git attribution:** Authorize a repository administrator to request read-only provider/credential audit logs for the unexplained historical tracking-ref update, or document that attribution is unavailable. No Git ref change is part of this inquiry.

## Data required before a physical Gate A request

10. Select one supported K7 model, serial, hardware revision, firmware and channel map; identify exact intended host architecture and build the full lamp/device configuration record from OEM-supported information.
11. Owner and independent observer provide numerical per-channel and total optical ceilings, meter type/calibration/geometry, exposure windows, allowed schedule values, maximum command count, retry/timeout limits, and expected lamp power/reconnect behavior. No generic brightness percentage is assumed safe.
12. Name the isolated non-stocked bench, operator, independent observer, physically independent cutoff, network topology, rollback method, OEM recovery procedure, data backup owner and emergency contacts.
13. Complete and peer review `19-stage13-gate-a-bench-protocol.md` for those exact values, verify its command list against documented upstream protocol behavior, and sign the preflight checklist.

## Separate approvals required

14. Approve any additional runtime validation one environment/task at a time; the audit and planning instruction alone does not grant blanket permission for clock, Docker, QEMU, browser or network changes.
15. After exact-RC3 C-35 and all Gate A entry criteria are met or formally dispositioned, make a **separate specific written decision** authorizing or declining the named physical bench procedure. The authorization must state lamp identity/firmware, host, location, command/time/output bounds, participants and test window.
16. After Gate A observations, make a separate gate decision based on reviewed evidence. No Stage 13 planning document, test result or Gate A pass automatically advances Gate B–E, authorizes stocked-aquarium use, unattended operation, release, publication or deployment.

## Current decisions

| Decision | Current state |
|---|---|
| C-35 disposable guest transition | Pending; no clock/kernel manipulation performed |
| Additional simulator/runtime checks | Pending; no Stage 13 runtime validation performed |
| Physical lamp access / Gate A test | Not authorized; no hardware contact |
| Risk acceptance / criterion change | None |
| Gate status | Gates A–E remain NO-GO |
| Artifact status | RC3 preserved; no rebuild, publication or replacement |
