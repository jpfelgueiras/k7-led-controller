# Audit Remediation 05 — Persistence and Data Directory

**Baseline:** `6fcdf7a5fe0655e27bc55f92e6c891fe53c2a7af`
**Branch:** `remediation/persistence-policy`
**Scope:** D-1 auth-state storage and D-6 data-directory/persistence behavior only.

## Changes

- `Config.PrepareDataDir` now requires an absolute clean path whose final DATA_DIR entry is not a symlink, creates missing directories using the requested `0750` mode, and verifies that the final path is a directory, is not group/other writable, belongs to effective UID unless the explicit override is enabled, and passes a create/write/file-sync/close/remove/directory-sync probe. Ancestor aliases such as macOS `/var` remain usable; the final DATA_DIR entry itself is checked with `Lstat`. It does not repair ownership or permissions.
- `DATA_DIR_ALLOW_FOREIGN_OWNER` is parsed as a strict boolean. Its override changes only the owner-mismatch decision; path, mode, writability and sync checks still run. The controller's configured default remains `/data`; container UID/GID remains 10001.
- Controller snapshot loads and saves reject symlink/non-regular files, non-0600 modes and files not owned by the effective UID. Saves now share an atomic replacement helper with auth state.
- `AuthStateStore` implements the approved interface and writes a versioned file containing only `schema_version`, `password_hash` and `session_key`. It validates the exact self-describing `$pbkdf2-sha256$600000$<unpadded-base64url-16-byte-salt>$<unpadded-base64url-32-byte-derived-key>` envelope and a 32-byte session key. It never accepts a password field, hashes a password, or persists `UpdatedAt`. Unknown/future versions fail closed.
- Atomic saves sync staged data before rename, open and sync the directory, and retain a staged copy of any prior file until the new name is synced. Open, file write/sync/close, rename, and directory sync errors are returned.

## Rename followed by directory-sync failure

Rename makes the candidate visible before its directory entry is confirmed durable. A directory-sync error therefore returns an error and is never represented as a successful durable save. If an old file existed, the writer attempts to rename its synced rollback copy over the candidate and sync the directory again. If no old file existed, it attempts to remove the candidate and sync the directory. When rollback succeeds, the previous visible state is recoverable and the save still returns an error. When rollback or its sync fails, the error explicitly reports uncertainty: the current visible file may be the previous or new state, and power-loss recovery is filesystem-dependent. The code cannot promise recovery after the filesystem has reported a failed sync; it does not claim otherwise. A staged rollback artifact may remain after a crash and is not read as controller state.

## Migration and failure behavior

The existing pre-versioned controller snapshot migration remains read-only on load and is persisted only by a later successful save. Future or malformed controller schemas are rejected without replacing the file. The auth-state file is newly introduced at schema 1; there is no prior auth file format to migrate. Malformed auth data and unknown schema versions are rejected. Failed staging leaves the original untouched; failed post-rename sync invokes the rollback path above. Callers must propagate returned errors and must not report mutation success. Application readiness mapping for persistence failures remains owned by Task 03/04 and is not changed here (C-13 application-level closure remains pending integration).

## Deployment and filesystem limits

Initialize a host bind mount for the image's runtime identity before startup, for example:

```sh
sudo install -d -o 10001 -g 10001 -m 0750 /srv/k7-controller/data
```

For rootless Docker or user namespaces, map container UID/GID 10001 to the intended host identity. A NAS or filesystem that cannot provide a writable directory and successful file plus directory sync is rejected. The owner override is not a substitute for mapping or write access. Directory fsync and rename guarantees vary by filesystem, mount options, virtualized storage and hardware; a successful syscall cannot prove that a device honors flushes through power loss. Symlink checks and ordinary path operations also cannot eliminate hostile concurrent path replacement by a privileged host actor. The application does not attempt `chmod`/`chown` or enable storage-specific workarounds.

## Verification

Permanent package tests cover correct and foreign ownership (foreign-owner mutation runs only when test privileges allow it), group/other writable modes, symlinks, override restrictions, file mode, restart round trip, plaintext/malformed/future auth state, legacy controller migration, malformed/future snapshots, file write/ENOSPC, file sync, rename, directory open/sync, post-rename rollback and rollback failure. These tests use injected filesystem failures for deterministic error paths. A read-only mount and native Linux filesystem behavior require a Linux validation environment; this worktree ran on macOS and does not claim Linux evidence.

The directory/file sync probe is a startup capability check, not a proof of physical power-loss durability. C-13's app-level readiness and diagnostics assertions remain outside Task 05 ownership.
