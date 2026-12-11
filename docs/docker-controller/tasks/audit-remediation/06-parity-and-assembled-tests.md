# Audit Remediation 06 — Parity Corpus and Assembled Acceptance Tests

## Objective and findings
Close evidence gaps C-20 and C-24 and add consumer regressions for every confirmed defect.

## Owned paths
- New files under docker-controller/tests/audit/**
- New browser harness files under docker-controller/tests/browser/**
- New fixtures under docker-controller/testdata/audit/**
Do not edit production source, existing tests or package-local tests owned by other tasks.

## Dependencies and decisions
Fixture preparation may proceed in parallel, with source references. Production consumer tests depend on Tasks 01–05. The project owner approved Playwright for permanent desktop and mobile acceptance tests; those tests depend on integrated Tasks 01, 04, and 07 so they exercise final authentication and runtime behavior. Use approved D-1–D-7 contracts as test oracles. This task does not change security, clock or output policy.

## Requirements and regression tests
- Permanently execute source-derived fixtures against production evaluator; expand beyond three cases across both models, boundary instants and modifier combinations.
- Exercise production transport against simulator no-apply, silence, malformed, partial, recovery, cancellation and queue-pressure cases.
- Exercise production HTTP handlers and canonical desktop/mobile UI offline, unknown, failed, authenticated/unauthorized, each approved security mode, Preview lifetime/cancellation and clock/model faults.
- Fault-inject persistence/time changes in assembled app; verify stale commands are not replayed.
- Keep fixture provenance tied to exact upstream source. Do not assert undocumented ACK behavior.
- Owner tasks must retain permanent package-level regression tests; this suite supplements rather than replaces them.

## Acceptance criteria
- Deliberately changing a fixture expectation causes failure.
- Playwright browser tests exercise desktop and mobile login, CSRF-protected mutations, offline/unknown status, local channel preferences, Preview cancellation, and verify that unacknowledged output is never shown as confirmed.
- Offline startup, blocked transport, persistence failure, restart/expiry, recovery and no-stale-replay are bounded and reproducible.
- Full test/race suite passes with exact output recorded.
- No physical compatibility claim is made from simulator results.

## Deliverables and blockers
Deliver fixtures, Go consumers, the Playwright browser harness, reproducible commands, and an evidence report. Keep browser dependencies and generated artifacts within docker-controller/tests/browser/**; do not modify production or existing test files.

Complexity: High. Validation: Go integration tests and browser runner if approved/available; simulator only.
