# Proposed Remediation Synchronization and Merge Plan

## Gate and baseline

The user approved Stage 1/2, remediation strategy, integration order, partial-schedule behavior, Lunar source-derived state, additive `HealthProvider`, and runtime timeouts. This file authorizes no merge by itself. Each workstream must first cherry-pick the coordinator baseline and complete its remediation acceptance criteria. No integration branch has been merged.

Current coordinator parent before this preparation: `0f39ab107ac37b45c1dcce724c2302b6f32b46d2` (`feature/docker-controller`). The committed remediation baseline is the `feature/docker-controller` ref reported with this document. Verify that ref still resolves to the reported baseline hash before synchronizing any worktree.

| Workstream | Branch | Existing implementation | Existing report tip | Worktree |
| --- | --- | --- | --- | --- |
| 01 Transport | `docker/transport` | `9ef0b52e9537c59191f363edea8f819b04543cc0` | `9e18a57ca590ee3cc850318f7d9ea3462e8e0493` | `../k7-led-controller-wt-transport` |
| 02 Automation | `docker/automation` | `3b70d0e43546c925bae5b294a8d7d2a03ab5ce0c` | `0150e73dc860bdc9e862ae6113e29d9b05595974` | `../k7-led-controller-wt-automation` |
| 03 Web API | `docker/web-api` | `050fb0cb3d387ae73e55eb22552a232ad3c0907b` | `dfe1f2916e644ce28caafd8fef43856c04c73c73` | `../k7-led-controller-wt-api` |
| 04 Packaging | `docker/packaging` | `54ee6b26120c327e5a075e09e6182385ee29a400` | `fc036c07602c29c1fe3c59c55158e24e76d18eb1` | `../k7-led-controller-wt-packaging` |
| 05 Tests | `docker/tests` | `85310e48103d821f065f0880183431b156e8aec9` | `2df7babb378b45217260aea4b1d9774532de96de` | `../k7-led-controller-wt-tests` |

## Exact worktree synchronization commands

First verify `git rev-parse feature/docker-controller` equals the remediation baseline hash reported by the coordinator. Branches 01, 02, 03 and 05 started at `3ea41f0`, so first cherry-pick the approved Phase 0.6 commit `0f39ab107ac37b45c1dcce724c2302b6f32b46d2`, then cherry-pick `feature/docker-controller`. Packaging already contains `0f39ab1` and needs only the new coordinator commit. Run each sequence in its own shell. Create a backup ref first; these commands preserve existing implementation history and do not merge implementation branches.

```sh
git -C ../k7-led-controller-wt-transport status --short --branch
git -C ../k7-led-controller-wt-transport rev-parse feature/docker-controller
git -C ../k7-led-controller-wt-transport branch backup/docker-transport-pre-contract-sync 9e18a57ca590ee3cc850318f7d9ea3462e8e0493
git -C ../k7-led-controller-wt-transport cherry-pick 0f39ab107ac37b45c1dcce724c2302b6f32b46d2
git -C ../k7-led-controller-wt-transport cherry-pick feature/docker-controller
git -C ../k7-led-controller-wt-transport status --short --branch

git -C ../k7-led-controller-wt-automation status --short --branch
git -C ../k7-led-controller-wt-automation rev-parse feature/docker-controller
git -C ../k7-led-controller-wt-automation branch backup/docker-automation-pre-contract-sync 0150e73dc860bdc9e862ae6113e29d9b05595974
git -C ../k7-led-controller-wt-automation cherry-pick 0f39ab107ac37b45c1dcce724c2302b6f32b46d2
git -C ../k7-led-controller-wt-automation cherry-pick feature/docker-controller
git -C ../k7-led-controller-wt-automation status --short --branch

git -C ../k7-led-controller-wt-api status --short --branch
git -C ../k7-led-controller-wt-api rev-parse feature/docker-controller
git -C ../k7-led-controller-wt-api branch backup/docker-web-api-pre-contract-sync dfe1f2916e644ce28caafd8fef43856c04c73c73
git -C ../k7-led-controller-wt-api cherry-pick 0f39ab107ac37b45c1dcce724c2302b6f32b46d2
git -C ../k7-led-controller-wt-api cherry-pick feature/docker-controller
git -C ../k7-led-controller-wt-api status --short --branch

git -C ../k7-led-controller-wt-packaging status --short --branch
git -C ../k7-led-controller-wt-packaging rev-parse feature/docker-controller
git -C ../k7-led-controller-wt-packaging branch backup/docker-packaging-pre-contract-sync fc036c07602c29c1fe3c59c55158e24e76d18eb1
git -C ../k7-led-controller-wt-packaging cherry-pick feature/docker-controller
git -C ../k7-led-controller-wt-packaging status --short --branch

git -C ../k7-led-controller-wt-tests status --short --branch
git -C ../k7-led-controller-wt-tests rev-parse feature/docker-controller
git -C ../k7-led-controller-wt-tests branch backup/docker-tests-pre-contract-sync 2df7babb378b45217260aea4b1d9774532de96de
git -C ../k7-led-controller-wt-tests cherry-pick 0f39ab107ac37b45c1dcce724c2302b6f32b46d2
git -C ../k7-led-controller-wt-tests cherry-pick feature/docker-controller
git -C ../k7-led-controller-wt-tests status --short --branch
```

Stop if status is not clean or the branch tip differs from the recorded report tip. Do not force-push, reset, discard files, or run `cherry-pick --abort` without first recording the conflict state and coordinating. The baseline touches shared model/contracts/config and docs; it should not overlap the implementation paths, but doc reports or packaging files may require a reviewed conflict resolution.

## Dependency order

Remediation may run concurrently after synchronization:

- 01 transport, 02 automation, and 03 API production fixes are independent by path.
- 04 can fix root build context and local UI/preset assets concurrently; image validation waits for executable assembly.
- 05 can improve the isolated simulator/fixture helper first; its production-consumer tests wait for transport, automation, and API respectively.

Merge and validate in this order:

| Order | Branch | Gate before merge | Dependencies / likely conflicts |
| --- | --- | --- | --- |
| 1 | `docker/transport` | Repeated cancellation race and full race suite pass; fast `Status()`; count-driven 0–24 parser; UTC wire tests; simulator coverage | Uses shared `ErrIncompleteSchedule`; no production overlap expected. Review contracts/config additions in cherry-pick. |
| 2 | `docker/automation` | Active timed intensity bounds; Lunar state/gate/output tests; combined source-derived order tests; parity review | Depends on coordinator `LunarActive`; package tests only. |
| 3 | `docker/web-api` | Exact health/status schemas; route and capability tests; no blocked-transport dependency | Depends on `HealthProvider`; do not change app assembly. |
| 4 | `docker/packaging` | Root context includes module, shared UI and local presets; `.env.example` is exact; Compose security assertions pass | Image cannot build until task 06; root `.dockerignore` is exclusive packaging ownership. |
| 5 | `docker/tests` | Real transport consumer, engine fixture execution, offline health and incomplete schedule preservation tests pass | Depends on integrated 01–03; does not edit production or package unit-test paths. |
| 6 | Sequential task 06 on `feature/docker-controller` | App/persistence/reconciler/runtime tests, local offline startup, snapshot responsiveness, restart and SIGTERM checks pass | Depends on 01–05. Task 05 owns `tests/**`; task 06 tests stay colocated under its owned packages. |
| 7 | Final Docker validation | Exact image build and container/Compose checks; local assets work offline; health remains live lamp-offline | Requires task 06 and Docker daemon/Linux host. No image publication. |

## Expected integration risks and conflicts

- Cherry-picking the coordinator baseline adds `LunarActive` to the shared model and `ErrIncompleteSchedule`/`HealthProvider` to contracts. Confirm each existing worktree still compiles after sync; preserve prior JSON snapshots (missing Lunar flag defaults false).
- Transport must not hold state/status locks during socket I/O. API health/status must read in-memory snapshots and never wait for transport command ownership.
- Automation and app must treat a partial lamp schedule as an error and preserve the last valid persisted 24-row schedule.
- Packaging context changes from module-local to repository root. Inspect the root ignore rules so `shared-ui/` and `community-presets/index.json` are included without secrets/build artifacts.
- App assembly must serialize transition commands, which is more deterministic than the ESP32 FreeRTOS races. Document the mismatch instead of claiming identical transient ordering.

## Validation checkpoints

At each merge gate: inspect exact `git diff <parent>...<branch>`, confirm exclusive paths, read updated report, run package tests, `make check`, `make test-race`, `git diff --check`, and relevant Compose/build checks. Record actual outputs in `integration/integration-log.md` and `integration/test-results.md`. After each successful workstream merge, make a focused coordinator integration commit if resolution was required; do not amend or rewrite workstream history.

If a gate fails, do not merge that branch. Keep its original branch and backup ref, open a supplemental remediation task, and continue only with independent work. Roll back an integration by reverting the coordinator merge/integration commit; do not reset shared history or delete branches. Physical validation, external publishing, and upstream default-branch work remain separately gated and unauthorized.
