# Parallel Integration Plan

## Approved baseline and current state

Phase 0, Phase 0.5, Phase 0.6, and the Stage 1/2 assessment and remediation order are approved. The Stage 1/2 review adds the following shared contracts before any remediation begins:

- `K7_RESPONSE_TIMEOUT=5s`; `K7_CONNECT_TIMEOUT=500ms`; preserve the transport-owned bounded write timeout and best-effort drain as non-ACK evidence.
- Additive `contracts.HealthProvider` with fast in-memory liveness/readiness/status snapshots, independent of transport locks and lamp connectivity.
- Parse bounded, count-driven 0–24 row state frames; fewer than 24 returns `contracts.ErrIncompleteSchedule`; preserve stored schedule and never synthesize, pad or silently discard data.
- Add independent `RuntimeState.LunarActive` and `LunarStopped` flags. Their start/stop mapping and source-derived mode precedence are recorded in `decisions/lunar-precedence.md`; unresolved ESP32 task races and physical behavior remain explicit limitations.

These coordinator changes form the new remediation baseline. The coordinator will insert the exact commit hash after committing. No implementation branch has been merged. Do not start remediation before its branch has cherry-picked that baseline and the task ownership/dependency table below is observed.

## Existing branches and worktrees

| Workstream | Branch | Worktree | Existing report |
| --- | --- | --- | --- |
| 01 Transport | `docker/transport` | `../k7-led-controller-wt-transport` | `implementation/01-transport.md` |
| 02 Automation | `docker/automation` | `../k7-led-controller-wt-automation` | `implementation/02-automation.md` |
| 03 Web API | `docker/web-api` | `../k7-led-controller-wt-api` | `implementation/03-web-api.md` |
| 04 Packaging | `docker/packaging` | `../k7-led-controller-wt-packaging` | `implementation/04-packaging.md` |
| 05 Tests | `docker/tests` | `../k7-led-controller-wt-tests` | `implementation/05-testing.md` |

Preserve all branches and commits. Remediation agents must continue on their original workstream branch, commit additive fixes, and not merge/rebase/force-push. Branches 01, 02, 03 and 05 must first cherry-pick Phase 0.6 contract commit `0f39ab1`, then the new remediation baseline; packaging already contains `0f39ab1` and cherry-picks only the new baseline. Create backup refs and verify clean status before syncing. Exact commands are in `integration/merge-plan.md`.

## Exclusive file ownership

| Owner | Writable paths | Reserved paths / constraints |
| --- | --- | --- |
| 01 Transport | `docker-controller/internal/transport/**` | Shared contracts/domain/config, simulator and `testdata` are read-only. Transport package tests stay with transport. |
| 02 Automation | `docker-controller/internal/automation/**`; domain only when coordinator explicitly approves | Bootstrap `internal/domain/model.go` and `model_test.go` are now coordinator-owned/read-only. Unit tests stay in `internal/automation`. |
| 03 API | `docker-controller/internal/api/**` | Shared contracts and app wiring are read-only. API unit tests stay in this package. |
| 04 Packaging | Existing `docker-controller/{Dockerfile,docker-compose.yml,.env.example,README.md,.dockerignore}` plus repository-root `.dockerignore` for approved root build context | No Go/API/app/UI/community preset edits. Image/runtime validation waits for task 06 and Docker daemon. |
| 05 Tests | `docker-controller/tests/**`, `docker-controller/testdata/**`, its assigned README/report | Does not edit production Go or API package tests. Consumer tests depend on their production consumers. |
| 06 Assembly | `cmd/**`, `internal/app/**`, `internal/persistence/**`, `internal/reconcile/**`; config extension only after coordinator review | Sequential after 01–05. Config scaffold files remain coordinator-owned. Package-local tests follow package ownership; task 05 exclusively owns `tests/**`/`testdata/**`. |
| Coordinator | shared model/contracts/config, common build, root `.dockerignore` ownership decision, integration docs/decisions | Review any cross-package contract changes before work proceeds. |

Reports remain historical handover records. Integration findings and post-remediation results go in `docs/docker-controller/integration/`.

## Dependencies and concurrency

After synchronization, these remediation efforts can begin concurrently:

- 01 transport fixes (cancellation, status locking, frame parsing, UTC encoding).
- 02 automation timed-mode validation and approved Lunar behavior.
- 03 API health/status endpoints and route-schema tests.
- 04 root-context/UI/preset packaging changes; image build remains blocked until task 06.
- 05 simulator self-tests and fixture provenance/shape improvements.

Within task 05, consumer test work has explicit gates: production transport cases after 01 is present; engine golden execution after 02 is present; health/API handler checks after 03 is present; full app reconnect/health tests after 06 is present. Task 05 must not copy production code to bypass dependencies.

Task 06 application assembly remains sequential and begins only after remediations 01–05 have been reviewed and merged and the contracts are frozen. Task 04 can prepare assets/config earlier; final image and runtime validation is after task 06.

## Integration order and gates

1. Commit the coordinator remediation baseline, then synchronize all five branches by cherry-pick.
2. Complete and integrate 01 transport only after its targeted race passes five runs, full race suite passes, simulator cases cover count-driven framing/cancellation, and source review confirms UTC fields.
3. Complete and integrate 02 automation only after active intensity bounds, Lunar state/gate/mode tests, combined modifier tests, and source review pass. Keep unresolved asynchronous ESP32 races as limitations.
4. Integrate 03 API after exact health/status contracts and UI/ESP32 route tests pass. Handlers and health snapshots must not block on transport work.
5. Integrate 04 packaging configuration/assets after Compose assertions, root context inspection and `.env.example` match the approved runtime table. Do not claim image validation before task 06.
6. Integrate 05 consumer tests after 01–03 production packages are available; tests must exercise production transport, automation fixtures, offline health, and incomplete schedule preservation.
7. Start sequential 06 app assembly on the coordinator branch after 01–05 are integrated and verified. Implement persistence, reconciler, executable, cached status, signal lifecycle and assets using the frozen interfaces.
8. Perform final image build and end-to-end Docker validation after 06; record Docker/Linux host limitations accurately. No physical lamp tests.

The exact commit order may be adjusted only for a dependency discovered in review; document the reason and preserve each workstream's original commits.

## Validation and stop conditions

For every integrated branch, inspect path ownership and source diff, run `make -C . check`, `make -C . test-race`, and `git diff --check`, plus the package-specific tests from its remediation prompt. Verify no existing Arduino, Android, PC Bridge or canonical shared UI source changed. Stop on any shared-contract mismatch, unexplained output precedence, fabricated ACK claim, or branch containing unreviewed unrelated changes.

No physical lamp access, protocol probing, experimental writes, image publication, remote push, default-branch merge or release is authorized. The active implementation may proceed only on the approved isolated workstream branches after the common baseline is synchronized.
