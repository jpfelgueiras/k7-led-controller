# Proposed release notes: v0.1.0-rc.1

Draft for review only. This is not a published release and no tag or image has been created. The recommended release tag is docker-v0.1.0-rc.1; after separate approval the gated workflow would publish ghcr.io/<owner>/k7-led-controller:v0.1.0-rc.1.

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
- [x] Isolated ARM64 Compose smoke passed liveness, local readiness, persistent auth state, and SIGTERM restart checks with no lamp network.
- [ ] Independent release review and risk disposition completed.
- [ ] Native Linux host-network deployment, upgrade and rollback rehearsed on a non-production instance.
- [ ] Physical lamp validation and the planned unattended observation window approved and completed for the exact release candidate. No such testing is authorized by this draft.
- [ ] Release approval, immutable image digest review and gated publication completed.

A checked item records a completed software check only. It does not establish physical compatibility, ACK semantics, or unattended safety.

## Known limitations

No stable release or GHCR image is available. Physical evidence is limited to supervised runs on one K7 Pro IV. ACK semantics, other lamp revisions and firmware, long-duration unattended recovery, Feed, Acclimation, Lunar activation, Smooth Ramp and physical Wi-Fi recovery remain unverified. Managed output depends on continuous controller connectivity and may leave the lamp holding its last Manual value after disconnection. Read [known limitations](known-limitations.md) and [security](security.md).
