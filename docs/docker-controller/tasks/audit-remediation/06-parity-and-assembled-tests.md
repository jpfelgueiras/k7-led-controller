# Audit Remediation 06 — Parity Corpus and Assembled Acceptance Tests

## Objective and findings
Close evidence gaps C-20 and C-24 and add consumer regressions for every confirmed defect.

## Owned paths
- New files under docker-controller/tests/audit/**
- New browser harness files under docker-controller/tests/browser/**
- New fixtures under docker-controller/testdata/audit/**
Do not edit production source, existing tests or package-local tests owned by other tasks.

## Dependencies and decisions
Fixture preparation may proceed in parallel, with source references. Production consumer tests depend on Tasks 01–05. Browser tests depend on Tasks 01 and 04. Use approved D-1–D-7 contracts as test oracles. This task does not change security, clock or output policy.

## Requirements and regression tests
- Permanently execute source-derived fixtures against production evaluator; expand beyond three cases across both models, boundary instants and modifier combinations.
- Exercise production transport against simulator no-apply, silence, malformed, partial, recovery, cancellation and queue-pressure cases.
- Exercise production HTTP handlers and canonical desktop/mobile UI offline, unknown, failed, authenticated/unauthorized, each approved security mode, Preview lifetime/cancellation and clock/model faults.
- Fault-inject persistence/time changes in assembled app; verify stale commands are not replayed.
- Keep fixture provenance tied to exact upstream source. Do not assert undocumented ACK behavior.
- Owner tasks must retain permanent package-level regression tests; this suite supplements rather than replaces them.

## Acceptance criteria
- Deliberately changing a fixture expectation causes failure.
- Browser tests display unknown status and never show unacknowledged output as confirmed.
- Offline startup, blocked transport, persistence failure, restart/expiry, recovery and no-stale-replay are bounded and reproducible.
- Full test/race suite passes with exact output recorded.
- No physical compatibility claim is made from simulator results.

## Deliverables and blockers
Deliver fixtures, tests, reproducible commands and evidence report. If browser automation needs an unapproved framework, propose options and stop before adding it.

Complexity: High. Validation: Go integration tests and browser runner if approved/available; simulator only.
