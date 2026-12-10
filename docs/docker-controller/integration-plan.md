# Parallel Integration Plan

## Bootstrap status and implementation gate

Phase 0, Phase 0.5 and Phase 0.6 are approved. Shared model/interface/build/runtime-configuration scaffolding is on `feature/docker-controller`. Baseline `3ea41f0` is the common ancestor and the runtime-contract resolution is now committed on the coordinator branch. Workstream branches with commits after `3ea41f0` should cherry-pick the contract commit after preserving their own work; a branch still at `3ea41f0` can fast-forward to it. Do not merge unfinished workstream branches into the coordinator branch.

## Proposed Git and worktree strategy

1. Preserve existing `master` and all uncommitted user files. Confirm `origin` and `upstream` remotes and the repository's default branch without changing them.
2. The approved bootstrap is on `feature/docker-controller`; do not use `master` for agent implementation.
3. Existing sibling worktrees are assigned as follows: `docker/transport`, `docker/automation`, `docker/web-api`, `docker/packaging`, and `docker/tests`. Do not rename or recreate them while they contain active work. Workstream 06 integration stays in the coordinator worktree/branch and starts after the independent branches are reviewed.
4. Give each agent its standalone task prompt plus `AGENTS.md` and the referenced docs. Assign exact owned paths from `parallel-development.md`. Agents do not merge, rebase or cherry-pick one another's work.
5. Agents report completion with branch, changed paths, test/build commands and actual results, unresolved assumptions, interface deviations and blockers. Do not commit unless separately asked. If commits are approved later, keep one reviewable Conventional Commit per workstream; do not push.
6. Coordinator reviews `git diff --check`, file ownership, API/interface deviations and test evidence in each branch. Integrate in the order below. Use merge commits or cherry-picks only after reviewing the chosen repository workflow; preserve all source history and never force-push.

All worktrees share Git objects but not files. Existing paths are sibling `../k7-led-controller-wt-transport`, `-automation`, `-api`, `-packaging`, and `-tests`. Workstream branches with commits after baseline `3ea41f0` should cherry-pick the runtime-contract commit from `feature/docker-controller` after their own work is committed and clean; packaging, still at baseline when inspected, can fast-forward merge it. Avoid parallel writes to shared documentation; task 06 updates integration docs only after collecting outcomes.

## Shared scaffold delivered by Phase 0.5 and 0.6

Phase 0.5 provides `docker-controller/go.mod` (Go 1.22), common directories, `internal/domain` models and validation, `internal/contracts` component interfaces, root build/test targets, and documented interface contracts. Phase 0.6 adds `internal/config` environment parsing/data-directory validation and health response DTOs plus runtime lifecycle/API contracts. This is shared scaffolding, not production behavior: the executable, handlers, app wiring and Docker packaging are still unimplemented. Agents must treat bootstrap model/contract/config files and common build files as coordinator-owned. Do not let agents race to modify them.

Do not lock a storage technology yet. First define snapshot semantics and schema in interface docs; integration can choose versioned JSON with atomic replace unless a specific requirement favors SQLite.

## Dependency graph and merge order

```text
Approved contracts + scaffold
        ├── 01 Transport ─────┐
        ├── 02 Automation ────┤
        ├── 03 Web API ───────┼──> 06 Integration / app assembly
        ├── 04 Packaging ─────┤             │
        └── 05 Testing ───────┘             └──> full reliability review
```

Recommended integration order:

1. Merge 01 transport and 02 domain/automation independently; run their isolated package tests.
2. Merge 05 shared simulator, fixtures and contract test harness. Resolve any fixture assumptions against actual protocol source and record unknown ACK semantics.
3. Merge 03 API handlers against agreed injected interfaces; run route contract tests using fakes.
4. Merge 06 app assembly, configuration, persistence, reconciliation and command entry point; replace fakes with real components and run full tests.
5. Merge 04 Docker/Compose/docs against the actual executable and health/config contract; build and run container with simulator.
6. Run complete automated suite, static checks/builds and API/UI smoke review; update parity/risk docs with evidence. Hardware tests remain separately authorized.

Tasks 01/02/03/04/05 can progress concurrently after shared contracts/scaffold. Task 02 and 05 coordinate fixture shapes but own disjoint paths. Task 04 may draft packaging concurrently, but final validation is after task 06. Task 06 is sequential after core contracts and component branches are ready. Storage schema, config names, `OutputStatus` ACK semantics and API schema changes are coordination decisions, never independent agent choices.

## Sequential decisions and stop conditions

- Contract/schema changes require coordinator review and all affected tasks to pause until the contract is updated.
- No shared `pc-bridge` or ESP32 source extraction during these workstreams; any extraction is a separately approved follow-up.
- No physical lamp access, protocol probing or experimental writes. Hardware validation is separate and requires explicit approval.
- Do not claim ACK/confirmed output without evidence. If protocol evidence conflicts with proposed status model, report and stop before coding that claim.
- Resolve model channel mapping, modifier precedence, clock/timezone and timed mode restart semantics from ESP32 source and deterministic fixtures before reporting parity.
- No push, merge to default branch, image publication or release.

## Final integration acceptance

- Every task's owned paths are respected and no upstream app behavior changed unexpectedly.
- `go test ./...` and Linux target build pass in the integrated module; failures are reported accurately.
- Simulator covers listed failures and confirms recovery without stale command replay or process exit.
- API contract tests match canonical shared UI route methods/payloads, including offline lamp behavior.
- `docker compose config` and image build succeed; container stays live with lamp absent and data persists after replacement.
- Feature parity and risk matrices report tested vs hardware-verified truthfully; no hardware claim without records.
- Git status, diff, tests, known limitations and any unresolved user decision are reported before requesting next approval.
