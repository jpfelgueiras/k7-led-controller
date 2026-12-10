# Parallel Integration Plan

## Bootstrap status and implementation gate

Phase 0 and Phase 0.5 are approved. Shared model/interface/build scaffolding is prepared on `feature/docker-controller`; this bootstrap commit must be the common base for all task worktrees. It contains no workstream functionality. The coordinator creates the task worktrees after recording the bootstrap commit hash; independent work may start only within assigned paths and after the commit is verified.

## Proposed Git and worktree strategy

1. Preserve existing `master` and all uncommitted user files. Confirm `origin` and `upstream` remotes and the repository's default branch without changing them.
2. The approved bootstrap is on `feature/docker-controller`; do not use `master` for agent implementation.
3. Create one sibling worktree per independent task, each on a topic branch based on the bootstrap commit: `feature/docker-transport`, `feature/docker-automation`, `feature/docker-api`, `feature/docker-packaging`, and `feature/docker-tests`. Workstream 06 integration stays in the coordinator worktree/branch and starts after the independent branches are reviewed.
4. Give each agent its standalone task prompt plus `AGENTS.md` and the referenced docs. Assign exact owned paths from `parallel-development.md`. Agents do not merge, rebase or cherry-pick one another's work.
5. Agents report completion with branch, changed paths, test/build commands and actual results, unresolved assumptions, interface deviations and blockers. Do not commit unless separately asked. If commits are approved later, keep one reviewable Conventional Commit per workstream; do not push.
6. Coordinator reviews `git diff --check`, file ownership, API/interface deviations and test evidence in each branch. Integrate in the order below. Use merge commits or cherry-picks only after reviewing the chosen repository workflow; preserve all source history and never force-push.

All worktrees share Git objects but not files. Keep worktree directories outside the main repository directory, such as sibling `../k7-led-controller-wt-transport`. The coordinator creates the five independent worktrees from the shared scaffold commit; do not launch implementation until the bootstrap commit and worktree bases are verified. Avoid parallel writes to shared documentation; task 06 updates integration docs only after collecting outcomes.

## Shared scaffold delivered by Phase 0.5

Phase 0.5 provides `docker-controller/go.mod` (Go 1.22), common directories, `internal/domain` models and validation, `internal/contracts` component interfaces, root build/test targets, and documented interface contracts. This is shared scaffolding, not production behavior. Agents must treat bootstrap model/contract files and common build files as coordinator-owned. Do not let agents race to modify them.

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
