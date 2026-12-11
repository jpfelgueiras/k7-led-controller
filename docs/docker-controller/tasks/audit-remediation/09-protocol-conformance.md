# Audit Remediation 09 — Cross-Client Protocol Conformance

## Objective and findings
Resolve protocol drift risk C-21 without rewriting either production client.

## Owned paths
- New shared vectors under docs/docker-controller/protocol-vectors/**
- New tests in docker-controller/internal/transport/** test files only
- New tests in pc-bridge/internal/k7tcp/** test files only
Do not edit production codecs, firmware, Android, existing tests or runtime contracts.

## Dependencies and decisions
May run in parallel with Tasks 01, 02 and 05 from the new approved baseline. Vectors must be source-backed and separate known framing from unverified physical semantics. Do not extract a shared codec; that remains a separate future architecture decision.

## Requirements and tests
- Define identical encode/decode vectors for framing, time fields, complete schedule, partial count and malformed inputs.
- Require both Go clients to consume the same expected byte vectors without asserting undocumented ACK semantics.
- Record intentionally retained differences in timeout, retry and strictness.

## Acceptance criteria
- Both clients pass shared deterministic vectors.
- Deliberate command-byte or UTC changes fail tests in both modules.
- No physical capture is represented as verified unless model/firmware and evidence are recorded.
- No codec extraction or production behavior change is made.

## Deliverables and blockers
Deliver vectors, two test additions, a differences table and exact test output. If tests cannot share vectors without widening unsupported package boundaries, report the smallest alternative; do not refactor.

Complexity: Low/medium. Validation: Go unit tests in both modules; no hardware.
