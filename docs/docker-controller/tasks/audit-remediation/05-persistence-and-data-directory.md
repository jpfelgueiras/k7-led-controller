# Audit Remediation 05 — Persistence and Data Directory

## Objective and findings
Resolve C-04 and C-12; define persistence failure behavior consumed by C-13.

## Owned paths
- docker-controller/internal/persistence/**
- docker-controller/internal/config/**
- Package-local tests only.
Do not edit internal/app, API, shared UI, Docker files or existing app tests.

## Dependencies and decisions
Requires approved D-6. Coordinate the durability contract with Task 03 and profile/snapshot quotas with Task 04. Preserve atomic replacement and existing permissions; never silently chmod user data.

## Requirements and regression tests
- Check existing DATA_DIR ownership and unsafe group/other-write permissions; return actionable errors or approved override.
- Preserve UID/GID 10001 behavior and document user-namespace/NAS cases.
- Surface directory open/sync failures after atomic rename where supported; document filesystem limits.
- Keep snapshot validation, migration and old-state preservation on failures.
- Inject file sync, rename, directory open/sync and disk-full failures; assert no false durable-success result.
- Test unsafe mode/owner, symlink, read-only mount, valid ownership, migration and prior-snapshot retention.

## Acceptance criteria
- No persistence failure is reported as durable success.
- Unsafe DATA_DIR policy is enforced without silently changing mode/owner.
- Previous valid snapshot remains recoverable on failed writes.
- Native Linux confirms documented UID/GID and directory behavior.
- Focused tests, vet and race checks pass.

## Deliverables and blockers
Deliver code, fault tests and operator-facing error semantics. Stop if a filesystem cannot meet the contract or host UID mapping is unclear.

Complexity: Medium. Validation: fault-injected tests and native Linux filesystem checks; no hardware.
