# Release notes: v0.1.0-rc.1

[v0.1.0-rc.1](https://github.com/jpfelgueiras/k7-led-controller/releases/tag/v0.1.0-rc.1) is the first public prerelease. The Linux AMD64 and ARM64 container is `ghcr.io/jpfelgueiras/k7-led-controller:v0.1.0-rc.1`, with multi-platform digest `sha256:2d679c30763102483f3d255758811c0b5d08af93f0e6e9c8d84e25c0d67a71fb`. See the [operator guide](../../docker-controller/README.md#build-and-start) for image selection and startup.

## Included

- Standalone Go Linux service for K7 Mini and K7 Pro schedules and lamp control.
- Canonical shared desktop/mobile UI served locally by the controller.
- Native-first operation with explicit managed output and guarded Auto restoration.
- Deterministic schedule/effect calculations, persistent settings, profile import/export and simulator-backed tests.
- Authenticated API, standalone HTTPS and trusted-proxy modes.
- Docker Compose deployment with non-root static runtime, read-only root and persistent data.

## Upgrade and configuration notes

Set a specific HTTP_HOST; there is no wildcard bind. Initialize DATA_PATH for UID/GID 10001. Compose mounts SECRETS_PATH read-only. Back up the full data directory before upgrade and retain the image digest for rollback. Supported schema migrations are automatic and atomic.

Backup import restores configuration into native-first idle state only. It does not apply the schedule to the lamp or resume Manual output, timed effects, Smooth Ramp, Lunar or saved consent. Review and explicitly publish a schedule after comparing it with the physical lamp.

## Release checklist

- [x] Controller checks, Go race suite, browser acceptance, PC Bridge checks, shared UI synchronization and preset generation checks passed for the integration candidate.
- [x] AMD64 and ARM64 OCI images built with SBOM and provenance; Trivy vulnerability and secret scans passed for both architectures.
- [x] Independent release review completed; the review found no confirmed merge-blocking implementation defect and identified remaining release gates.
- [x] Isolated Docker Desktop LinuxKit host-network simulator rehearsal passed clean install, authentication, persistent profile/auth state, stop/start, configuration-preserving image upgrade, cold data backup/restore rollback, and loopback source binding. HTTP_HOST, K7_HOST and K7_BIND_IP were all 127.0.0.1; no physical route was used. Existing simulator-only Linux veth evidence covers simulated route selection, link loss/recovery and firewall fallback.
- [ ] Native Debian/Ubuntu Ethernet/Wi-Fi route qualification remains unverified; this rehearsal does not establish physical Wi-Fi or lamp compatibility.
- [ ] Supervised physical validation of the exact candidate completed under separate authorization. See [the procedure](supervised-physical-validation.md). These notes do not authorize lamp deployment or writes.
- [x] Public prerelease and multi-platform image published. The release page records the image digest.

A checked item records a completed software check only. It does not establish physical compatibility, ACK semantics, or unattended safety.

## Known limitations

No stable release is available. The published GHCR image is a prerelease. Physical evidence is limited to supervised runs on one K7 Pro IV. ACK semantics, other lamp revisions and firmware, long-duration unattended recovery, Feed, Acclimation, Lunar activation, Smooth Ramp and physical Wi-Fi recovery remain unverified. Managed output depends on continuous controller connectivity and may leave the lamp holding its last Manual value after disconnection or shutdown. Graceful shutdown does not automatically restore Auto; power loss and unexpected termination cannot run cleanup code. Read [known limitations](known-limitations.md), [security](security.md), and the [supervised validation procedure](supervised-physical-validation.md).
