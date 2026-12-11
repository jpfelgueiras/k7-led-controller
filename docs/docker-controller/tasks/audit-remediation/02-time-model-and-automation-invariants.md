# Audit Remediation 02 — Time, Model, and Automation Invariants

## Objective and findings
Resolve automation/domain portions of C-06, C-07, C-14, C-16 and C-19. C-07 API error propagation and C-19 status response belong to Task 04.

## Owned paths
- docker-controller/internal/domain/**
- docker-controller/internal/automation/**
- Package-local tests only.
Do not edit internal/app, API, shared UI, config, persistence, packaging or upstream code.

## Dependencies and decisions
Requires explicit approval of D-2 and D-3 in reports/audit/05-remediation-plan.md. Share warning and seasonal calculation contracts with Task 04 first.

## Requirements and regression tests
- A nonsensical clock must not yield normal full-intensity acclimation output. Implement the approved fail-closed evaluator result without inventing lamp output.
- Enforce K7 Mini unused-channel zero invariants in domain validation and evaluator inputs; retain all six Pro channels.
- Schedule Manual-mode automatic Lunar eligibility checks at minute boundaries before activation, preserving stopped overrides and approved precedence.
- Implement deterministic ESP32-derived schedule warning calculations, or an explicit unavailable result if source cannot define a rule.
- Expose the same seasonal shift calculation used by output evaluation.
- Keep evaluation pure: explicit time/timezone, no I/O or environment reads.
- Test invalid/newly-valid clock transitions; Mini unused schedule/manual channels; Pro six-channel acceptance; Lunar entry/exit/stopped override in Manual; warning and no-warning cases; Seasonal day/leap-year boundaries; deterministic combined modifiers.

## Acceptance criteria
- Invalid time never returns a usable full-intensity acclimation output.
- Invalid Mini data fails before persistence/API success through the coordinated adapter.
- Manual automatic Lunar is reevaluated within one minute at eligibility boundaries.
- Warnings and Seasonal values match source-derived expectations or are explicitly unavailable.
- Focused tests, vet and race tests pass with provenance for fixtures.

## Deliverables and blockers
Deliver package code, permanent package tests and updated parity evidence. Coordinate typed clock/model/status results with Tasks 03/04. Stop if preserving an approved behavior requires an unapproved deviation.

Complexity: Medium. Validation: deterministic Go tests; no physical hardware.
