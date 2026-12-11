# Audit Remediation 01 — Access Control and Request Bounds

## Objective and findings
Resolve C-01 and the API-side portion of C-02: protect state-changing LAN routes and impose an API concurrency budget that also bounds HTTP-generated command waiters. Coordinate server body-read deadlines with Task 07.

## Owned paths
- Production: docker-controller/internal/api/**
- Tests: new API security and stress tests in internal/api/** only.
- Documentation: security configuration docs assigned by the coordinator.
Do not edit app, automation, persistence, packaging, shared UI or upstream platform code. HTTP server wiring in cmd/k7-controller/main.go is reserved for Task 07 after API middleware requirements are fixed.

## Dependencies and decisions
Requires explicit approval of D-1 in reports/audit/05-remediation-plan.md before production changes. Do not treat LAN binding or a firewall as authentication.

## Requirements and regression tests
- Implement approved authenticated access and CSRF/Origin protections for every mutation route.
- Bound active API handlers, body size and HTTP-generated queued calls; return documented overload errors. Task 07 owns HTTP server body-read deadlines and the assembled slow-body test.
- Reject unsupported content types for mutation JSON bodies. Never log credentials.
- Test each mutation unauthenticated/authorized, same/hostile Origin, text/plain, malformed/oversized/slow bodies, concurrent calls, cancellation, health responsiveness and bounded waiters.

## Acceptance criteria
- No mutation succeeds without approved authorization; cross-origin requests cannot mutate.
- Slow/flooded clients cannot grow active work or waiters without a configured bound.
- Existing route schemas remain compatible for authenticated clients.
- Focused API tests, vet and race tests pass.

## Deliverables and blockers
Deliver code, permanent regression tests, configuration/security docs and exact test output. If D-1 is not approved or a larger security architecture is required, stop and report options. Do not ship an unauthenticated workaround.

Complexity: High. Validation: Go/API stress tests and browser-origin checks; no lamp or image is required.
