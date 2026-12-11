# Audit Remediation 08 — Native Linux and Operator Evidence

## Objective and findings
Close evidence/documentation C-22, C-23, C-26, C-27 and C-28.

## Owned paths
- docs/docker-controller/networking.md and troubleshooting.md
- Canonical Docker README after locating its exact path
- New backup/upgrade/rollback runbooks under docs/docker-controller/
- New validation reports under docs/docker-controller/reports/
Do not edit production source, tests, Docker files or contact a lamp.

## Dependencies and decisions
D-1 and D-6 are approved. Native Linux evidence must also verify the host clock-validation signal in online and offline operation and document when the app fails closed. Native Linux evidence depends on Tasks 01–07 being integrated. C-22 remains hardware-dependent and cannot be closed here. Prepare, but do not execute, a controlled bench protocol; Gate A remains NO-GO pending independent GO and separate authorization.

## Requirements and acceptance tests
- On native Debian/Ubuntu, verify Ethernet default route, dedicated lamp Wi-Fi source binding, HTTP bind, firewall scope, subnet conflict handling and recovery using the simulator only.
- Record host, adapter, kernel, commands, observed results and limitations. Do not substitute Docker Desktop evidence.
- Correct stale README statements and test commands.
- Write and test backup, migration, rollback and corrupt-data recovery using disposable snapshots.
- Prepare an isolated bench protocol with preconditions, safe schedule, observer, abort criteria and rollback; mark authorization required.

## Acceptance criteria
- Native Linux routing/source/firewall checks pass repeatedly with simulator and no lamp contact.
- Docs provide verified commands, expected output and recovery steps.
- Backup/restore/rollback succeeds on disposable data; failures preserve prior valid state.
- No physical behavior or unattended safety is claimed.

## Deliverables and blockers
Deliver report, operator docs and an unexecuted bench protocol. If native Linux environment is unavailable, keep C-23 open and Gates A–D NO-GO. Do not contact a lamp.

Complexity: Medium. Validation: native Linux required; hardware remains prohibited.
