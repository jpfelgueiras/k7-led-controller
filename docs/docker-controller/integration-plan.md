# Stage 8 — Independent Audit and Remediation Coordination

## Current status

The integrated audit baseline is ee0e30a95f8031e2a7983aedbea152f9322695e7. Three independent audits unanimously recommend **NO-GO for physical hardware testing**. This is a formal gate failure. There has been no remediation implementation and no hardware communication.

The consolidated register, nine focused tasks, and five acceptance gates are in `reports/audit/04-consolidated-findings.md`, `reports/audit/05-remediation-plan.md`, `reports/audit/06-acceptance-gates.md`, and `tasks/audit-remediation/`. Current Gate A through E status is NO-GO. This plan is awaiting explicit approval; do not start its implementation tasks before approval of the architecture decisions.

Stage 4–7 integration remains useful evidence but does not override the audit findings. The review reran `make check`, `make test-race`, uncached `go test -count=1 ./...`, uncached `go test -race -count=1 ./...`, and five packaging tests successfully. These results establish regression status only for covered scenarios.

## Required decision baseline

Resolve D-1 through D-7 in the remediation plan before implementation:

1. API authentication, CSRF/Origin and protected transport policy.
2. Invalid-clock behavior during acclimation.
3. Detected versus persisted model mismatch handling.
4. Timed-mode clock-step and repeated-start semantics.
5. Output-unknown reassertion and serialized finite Preview behavior.
6. Existing data-directory owner and permission policy.
7. Channel preferences, warnings and output-status capability semantics.

Record each decision, its compatibility impact and tests in a coordinator-owned decision document. Changes that alter approved behavior require explicit approval. Do not start a parallel task against an unresolved decision.

## Remediation workstreams

The new workstream boundaries are the exclusive paths in tasks/audit-remediation/01 through 09. They replace the earlier five-workstream plan for remediation:

- Tasks 01, 02, 05 and 09 can begin in parallel after the relevant architecture decisions are approved. Task 06 may prepare source-indexed fixtures in parallel, but consumer/browser acceptance waits for production corrections.
- Task 03 depends on Task 02's time/model/Lunar contracts and coordinates persistence errors with Task 05.
- Task 04 depends on Tasks 02 and 03 for evaluator, warning, seasonal, output and persistence semantics. It owns service adapters and canonical shared UI; it must not overlap Task 03's app runtime files.
- Task 07 may prepare digest, SBOM, context and license improvements in parallel, but executable/server configuration work waits for Task 01 and the auth decision.
- Task 08 may prepare documentation and a bench protocol immediately; native Linux evidence waits for Tasks 01–07. It must not contact a lamp.
- Task 06 consumer and browser execution waits until the corresponding production fixes are integrated. It owns only new audit/browser test paths.

## Proposed integration sequence

1. Approve and commit the D-1–D-7 decision baseline; establish task worktrees from it.
2. Integrate parallel-safe Task 02, Task 05 and Task 09 changes; integrate Task 01 after security design review. Prepare, but do not yet gate on, Task 06 fixtures.
3. Integrate Task 03 application command ownership after Task 02 and persistence contracts are stable.
4. Integrate Task 04 services/UI after Tasks 02–03, then Task 06 permanent consumer and browser tests.
5. Integrate Task 07 container/release hardening after server, config, persistence and packaging behavior stabilize.
6. Run Task 08 native Linux simulator-only network and operator validation.
7. Run all validation stages in `reports/audit/06-acceptance-gates.md`, then obtain a fresh independent audit.
8. Only after a fresh explicit GO for Gate A and separate user authorization may an isolated physical bench test be considered. Gates B–E require their own criteria; no approval is implied.

## Integration controls

- Keep implementation branches based on the approved new coordinator baseline. Preserve commit history; do not cherry-pick duplicate baselines, force-push, push, merge to the default branch, publish images or contact physical hardware.
- Each confirmed implementation defect must retain a permanent regression test in its owning package. New cross-component tests belong only under the Task 06 paths.
- Review ownership, shared contract changes and diffs before each integration. Run focused tests before integration and the full uncached/race suite after integration.
- Keep the previous runtime's conservative limits: no unsupported ACK claims, no fabricated schedule, no routine persistent ALL_SET, lamp-independent liveness, and no known-output claim without evidence.
- A passing test, simulator, Docker Desktop image, or reviewer note cannot waive a gate.

## Evidence and gate status

See `reports/audit/04-consolidated-findings.md` for finding-by-finding evidence, classifications, gate impact and accepted/rejected audit claims. See `reports/audit/05-remediation-plan.md` for ownership, decisions, dependencies and corrections. See `reports/audit/06-acceptance-gates.md` for objective entry and exit criteria. The current formal recommendation is **NO-GO for Gates A, B, C, D and E**.
