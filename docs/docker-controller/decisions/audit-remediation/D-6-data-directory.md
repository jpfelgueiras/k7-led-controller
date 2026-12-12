# D-6 — Persistent Data Directory Security

**Status:** Approved by project owner, 2026-12-11. **Scope:** owner/mode/path/durability checks, the explicit owner-only override, and its startup warning are implemented and tested; native filesystem/container evidence remains open.

## Decision

Validate DATA_DIR ownership, permissions, path type, symlink policy and writability at startup. New directories request mode 0750; persistent files use 0600, atomic replacement and required durability checks. Fail closed if owner/mode or filesystem guarantees cannot be established. Never silently chown or chmod existing user data.

Default expected owner is the effective runtime UID (Docker image UID/GID 10001). Reject group/other-writable directories. A narrowly scoped DATA_DIR_ALLOW_FOREIGN_OWNER=false override may permit a foreign owner only when the directory remains non-symlinked, non-group/other-writable, writable by the process, and atomic/durability guarantees pass; startup must prominently report the override. It cannot bypass integrity checks. Document volume initialization and user-namespace mappings.

## Consequences and compatibility

Secure defaults may reject NAS, rootless and user-namespace mounts that do not map ownership as expected. Operators must fix mappings or make the explicit ownership-only override. ESP32 LittleFS is unaffected.

## Acceptance evidence

Native Linux tests cover correct/foreign owner, 0750 and unsafe modes, symlink, read-only mount, user namespace, override restrictions, temp-file sync, rename and directory sync failures, migration, disk-full and prior-snapshot preservation. No permission is changed silently.
