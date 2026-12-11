# Audit Remediation 01 — Access Control and Request Bounds

## Objective and findings
Resolve C-01 and the API-side portion of C-02: protect state-changing LAN routes and impose an API concurrency budget that also bounds HTTP-generated command waiters. Coordinate server body-read deadlines with Task 07.

## Owned paths
- Production: docker-controller/internal/api/**
- Tests: new API security and stress tests in internal/api/** only.
- Documentation: security configuration docs assigned by the coordinator.
Do not edit app, automation, persistence, packaging, shared UI or upstream platform code. HTTP server wiring in cmd/k7-controller/main.go is reserved for Task 07 after API middleware requirements are fixed.

## Dependencies and decisions
D-1 is approved; follow docs/docker-controller/decisions/audit-remediation/D-1-api-security.md exactly. Consume contracts.AuthStateStore for hashed credentials/session signing state; do not persist password text. LAN binding and firewall rules are not authentication.

## Requirements and regression tests
- Implement approved authenticated access and CSRF/Origin protections for every mutation route.
- Enforce at most 32 concurrent API handlers, a 1 MiB request-body cap, and a 15-second body-read deadline (server wiring in Task 07); bound HTTP-generated queued calls and return documented overload errors.
- Rate-limit authentication attempts to 10/minute per source with a burst of 5; do not use permanent account lockout.
- Reject unsupported content types for mutation JSON bodies. Never log credentials.
- Test each mutation unauthenticated/authorized, same/hostile Origin, text/plain, malformed/oversized/slow bodies, concurrent calls, cancellation, health responsiveness and bounded waiters.

## Acceptance criteria
- No mutation succeeds without approved authorization; cross-origin requests cannot mutate.
- Slow/flooded clients cannot grow active work or waiters without a configured bound.
- Existing route schemas remain compatible for authenticated clients.
- Focused API tests, vet and race tests pass.

## Deliverables and blockers
Deliver code, permanent regression tests, configuration/security docs and exact test output. Do not weaken the approved modes or add an external identity provider. Stop only if the approved contract cannot be implemented without a materially different architecture.

Complexity: High. Validation: Go/API stress tests and browser-origin checks; no lamp or image is required.
