# Audit Remediation 05 — Persistence and Data Directory

## Objective and findings
Resolve C-04 and C-12; implement protected credential/session state storage for C-01 and define persistence failure behavior consumed by C-13.

## Owned paths
- docker-controller/internal/persistence/**
- docker-controller/internal/config/**
- Package-local tests only.
- Implement the approved contracts.AuthStateStore adapter/storage in persistence; Task 01 owns authentication policy/middleware.
Do not edit internal/app, API, shared UI, Docker files or existing app tests.

## Dependencies and decisions
D-1 and D-6 are approved; follow docs/docker-controller/decisions/audit-remediation/D-1-api-security.md and docs/docker-controller/decisions/audit-remediation/D-6-data-directory.md. Coordinate credential/session storage with Task 01, durability with Task 03 and snapshot quotas with Task 04. Never silently chown or chmod user data.

## Requirements and regression tests
- Check DATA_DIR owner, permissions, path type, symlink policy, writability and required durability guarantees; fail closed by default. Permit only the approved explicit owner-mismatch override, never an integrity bypass.
- Persist only the password verifier and session key from SecuritySnapshot in a separate protected schema/file with 0600 permissions, atomic replacement and migration; never accept plaintext credentials.
- Preserve UID/GID 10001 behavior and document user-namespace/NAS cases.
- Surface directory open/sync failures after atomic rename where supported; document filesystem limits.
- Keep snapshot validation, migration and old-state preservation on failures.
- Inject file sync, rename, directory open/sync and disk-full failures for controller and auth-state files; assert no false durable-success result and preserve prior credentials/session state.
- Test unsafe mode/owner, symlink, read-only mount, valid ownership, migration, prior-snapshot retention, auth-state permissions and credential/session restart recovery.

## Acceptance criteria
- No persistence failure is reported as durable success.
- Unsafe DATA_DIR policy is enforced without silently changing mode/owner.
- Previous valid snapshot remains recoverable on failed writes.
- Native Linux confirms documented UID/GID and directory behavior.
- Focused tests, vet and race checks pass.

## Deliverables and blockers
Deliver code, fault tests and operator-facing error semantics. Stop if a filesystem cannot meet the contract or host UID mapping is unclear.

Complexity: Medium. Validation: fault-injected tests and native Linux filesystem checks; no hardware.
