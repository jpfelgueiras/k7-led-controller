# Task 01B — Global Authentication Work Budget

## Result

Implemented a fixed-state global password-verification budget in the API
security manager. It applies across distinct source addresses while preserving
the existing per-source login limiter and all D-1 authentication behavior.

The selected limits are:

- At most **2 concurrent password derivations** per API security manager.
- **10 immediate password checks**, then **30 checks per minute** shared across
  all source addresses.
- When the concurrency or rate budget is exhausted, login returns HTTP 429 with
  `Retry-After`. A saturated concurrency slot reports one second; rate limiting
  reports the rounded-up time until the next token.
- A concurrency rejection does not consume a global rate token. Password
  derivation occurs outside the budget mutex.

The API has one security manager in the assembled application. Its work budget
stores only a token count, timestamp and active count; it has no source map or
waiter queue. The existing per-source bucket remains capped at 4,096 entries,
with burst 5 and refill 10 per minute. A single administrator login uses one
global token and does not wait behind other verification work unless both
configured verifier slots are occupied.

The unexported verifier function field is initialized to `checkPassword` in
production and permits deterministic concurrency tests without weakening the
runtime configuration or adding a production bypass.

## Finding closure evidence

- **Global concurrency:** the permanent API test blocks the verifier while
  login requests arrive from 24 distinct source addresses. Exactly two reach
  verification; the rest promptly receive 429/`Retry-After: 1` before the
  blocked verifiers are released.
- **Global rate budget:** ten checks across source identities exhaust the
  shared token bucket; the next check is rejected with 429 and
  `Retry-After: 2`. The test advances its injected clock by two seconds and
  proves a valid login succeeds.
- **Limiter composition and recovery:** five checks from one source exhaust
  its existing burst while global tokens remain; a sixth is rejected by the
  per-source limiter without running the verifier. Other source identities can
  consume the remaining shared budget. After six simulated seconds, the first
  source can authenticate again.
- **Credential failure consistency:** wrong and empty credentials return the
  same HTTP 401 response body; rate-rejected and malformed attempts do not run
  PBKDF verification.
- Authentication policy, session handling, Origin/CSRF checks, security modes,
  and persistent schema were not changed.

## Validation

Passed:

- `gofmt -w docker-controller/internal/api/security.go docker-controller/internal/api/security_test.go`
- `go -C docker-controller test -count=1 ./internal/api` — passed.
- `go -C docker-controller test -count=20 -run 'TestGlobalLoginWorkBudgetBoundsConcurrentChecksAcrossSources|TestGlobalLoginRateBudgetComposesWithSourceLimitAndRecovers' ./internal/api` — passed.
- `go -C docker-controller test -race -count=10 -run 'TestGlobalLoginWorkBudgetBoundsConcurrentChecksAcrossSources|TestGlobalLoginRateBudgetComposesWithSourceLimitAndRecovers|TestLoginAuthenticationAttemptsAreRateLimitedAndRecover' ./internal/api` — passed.
- `go -C docker-controller vet ./...` — passed.
- `go -C docker-controller build ./...` — passed.
- `git diff --check` — passed.

Repository-wide validation was attempted sequentially after the API tests:

- `go -C docker-controller test -count=1 ./...` — **failed outside the API
  package**. `cmd/k7-controller` reported
  `TestProcessOfflineStartupPersistentScheduleAndGracefulRestart`; `internal/app`
  reported offline schedule recovery, superseded output, API security wiring,
  timed-mode reconciliation, restore clock validation, and production transport
  recovery failures; `tests/consumers` reported missing API security wiring and
  invalid-clock setup in automation fixtures. `internal/api` and the other
  unaffected packages passed.
- `go -C docker-controller test -race -count=1 ./...` — **same pre-existing
  integration failures**; `internal/api` passed under the race detector. The
  failing tests exercise application/clock/security wiring outside this task's
  exclusive ownership and were not altered.

The API package suite passed in both ordinary and race-enabled validation. The
repository-wide failures remain integration blockers for the coordinator to
resolve; they do not indicate a Task 01B regression because this task changes
only API authentication work admission and its tests.

## Changed paths and Git result

The assigned worktree was at the requested baseline and had one initial
untracked file: this task's own prompt, prepared by the coordinator. No other
pre-existing changes were present; the prompt is retained below as an owned
deliverable.

- `docker-controller/internal/api/security.go`
- `docker-controller/internal/api/security_test.go`
- `docs/docker-controller/tasks/audit-remediation/01b-global-auth-work-budget.md`
- `docs/docker-controller/implementation/audit-remediation/01b-global-auth-work-budget.md`

Code and test implementation commit: `e89037acc94e0a21dd1b3d8c0e245ef2dba470ab`.
The final branch commit includes this exact implementation commit as an
ancestor; its current hash is returned to the coordinator with this report.

## Residual risks and limitations

- The global budget is per API security manager, matching the current one-server
  application assembly. A future process hosting multiple independent API
  security managers would need a shared process-wide budget.
- Rate limits do not prevent an authorized network peer from consuming the
  bounded budget and temporarily delaying other logins; they cap verifier work
  and reject overload without building a queue.
- No hardware or network-facing deployment validation is applicable to this
  API-only correction.
