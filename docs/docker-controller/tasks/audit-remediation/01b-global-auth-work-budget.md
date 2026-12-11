# Task 01B — Bound Global Authentication Work

## Objective and scope

Close the additional Stage 10 security finding that a distributed set of login sources can each pass the per-source limiter and trigger concurrent 600,000-iteration PBKDF2 checks. This task supplements Task 01 under approved D-1. It must bound password-verification CPU work globally without weakening authentication, CSRF, Origin, session, or trusted-proxy policy.

## Required context

- Read repository `AGENTS.md` and `docs/docker-controller/decisions/audit-remediation/D-1-api-security.md`.
- Read `docs/docker-controller/interface-contracts.md` and Task 01's report.
- The Stage 10 baseline is `d1097ed1b885bfd0f8b5a5c4ee7072ecd296769f`.
- Independent review confirmed each admitted login can perform 600,000 PBKDF2-HMAC-SHA256 iterations; source limiting is per client and the global HTTP limit alone permits 32 simultaneous requests.

## Exclusive file ownership

You may modify only:

- `docker-controller/internal/api/security.go`
- `docker-controller/internal/api/security_test.go`
- This task document.
- `docs/docker-controller/implementation/audit-remediation/01b-global-auth-work-budget.md`

Do not modify API routes outside `security.go`, app/config/cmd wiring, other tasks, shared contracts, or another worktree. Do not edit the consolidated audit register; the coordinator will record this supplemental finding during integration.

## Dependencies and contract

- D-1 is approved. Preserve built-in authentication in Standalone and Trusted Proxy modes, explicit loopback-only Insecure Development mode, secure sessions, Origin/CSRF checks, and the per-source limiter.
- No shared contract change is authorized. The global control is an implementation safeguard on login password verification.
- Login may establish a session; all controller API routes remain authenticated.

## Implementation requirements

- Add a process-wide or per-security-server global bound on concurrent password derivations and a global work-rate budget in addition to the per-source limit. The limit must apply across distinct source addresses.
- Do not let overload requests queue behind password derivation. Reject them promptly with the existing rate-limit/overload response and an appropriate `Retry-After` where practical.
- Keep password derivation outside shared state locks. Bound any state retained by the global limiter.
- Keep the controls deterministic and testable with an injected clock or narrowly scoped internal test hook; do not introduce a production bypass.
- Return the same externally visible authentication failure for invalid credentials; do not reveal whether the account or verifier exists.
- Document chosen concurrency/rate budgets and why normal single-admin use remains practical.

## Testing requirements

- Add a deterministic test proving simultaneous requests from many distinct sources cannot exceed the configured concurrent PBKDF limit.
- Test global work-budget exhaustion and prompt rejection without waiting for a queued KDF slot.
- Test the per-source and global controls compose correctly and recover when budget windows expire.
- Test valid login remains possible after throttling windows recover; invalid-credential responses remain indistinguishable.
- Run focused API tests and race tests, full controller unit/race tests, `go vet`, `go build`, and `git diff --check`.

## Acceptance criteria

- Concurrent password derivations never exceed the documented global maximum.
- Global login work is rate-bounded across multiple source identities, with no unbounded waiter queue.
- Authentication policy, session security, Origin/CSRF validation, and existing per-source limits remain intact.
- API focused tests and race tests pass; no API test becomes dependent on wall-clock sleeps.
- Changes remain within assigned files and the worktree is clean after a focused commit.

## Deliverables

- API security implementation and permanent regression tests.
- This completed task prompt and an implementation report at `docs/docker-controller/implementation/audit-remediation/01b-global-auth-work-budget.md` documenting exact commands, outputs, commit hash, limitations, and whether the supplemental finding is closed.

## Blocker reporting

If the proposed bounds require changing a shared contract, persistent auth schema, or D-1 behavior, stop and report the exact conflict. Do not silently relax the limits or authentication policy. Do not contact hardware, merge branches, push, publish images, or create releases.
