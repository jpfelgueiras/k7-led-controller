# Release risk assessment

| Risk | Current control | Remaining limitation |
| --- | --- | --- |
| Managed output sticks after lost connectivity | Explicit managed opt-in, serialized commands, state reporting and reconciliation on recovery | Lamp may hold last manual output; no offline stop or Auto guarantee |
| Wrong or partial schedule | Strict model-specific validation, incomplete read rejection, backup review and guarded publication | Protocol ACK semantics and firmware interpretation remain unverified |
| Accidental Auto restoration or clock update | Reviewed target/physical digests, generation checks, explicit UTC clock-write confirmation, readback required | One supervised physical restoration run; readback is not ACK proof |
| Backup resumes stale physical output | Import is settings-only, requires native-first idle state, never publishes | Manual review and explicit later publication are required |
| Invalid host clock | Linux clock-state inspection and deterministic injected tests; time-dependent output withheld | Actual hardware clock behavior not fully validated |
| Weak web boundary | TLS/authentication, signed sessions, CSRF/origin checks, proxy CIDR validation and firewall guidance | Password changes require offline credential reset; proxy config remains operator responsibility |
| Unsafe persistent storage | UID/mode/path/durability checks, atomic writes and no silent chmod/chown | Host filesystem and storage failure behavior vary |
| Container compromise or network exposure | Non-root Distroless image, read-only root, dropped caps, no Docker socket, exact bind | Host networking shares the host network namespace; firewall is required |
| Unknown lamp/firmware compatibility | Simulator and limited supervised evidence recorded separately | Only one K7 Pro IV has recent supervised evidence; no universal compatibility claim |
| Effects fail to stop safely | Timers/leases, command ownership and explicit status | Feed, Lunar, Smooth Ramp and several other effects lack physical verification; connectivity remains required |
