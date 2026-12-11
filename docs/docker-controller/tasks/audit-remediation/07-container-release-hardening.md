# Audit Remediation 07 — Container and Release Hardening

## Objective and findings
Resolve C-05, C-25, C-29, C-30 and C-31.

## Owned paths
- docker-controller/Dockerfile
- docker-controller/docker-compose.yml and .env.example
- root .dockerignore and Makefile
- cmd/k7-controller/main.go only after Task 01 finalizes server behavior
- New packaging tests in docker-controller/packaging_test.py
Do not edit application packages, shared UI, operator docs or existing package tests.

## Dependencies and decisions
D-1 and D-6 are approved; use their ADRs as configuration and filesystem requirements. Complete runtime packaging after Tasks 01/05 and app changes stabilize. Validate read-only root and capability dropping rather than assuming compatibility.

## Requirements and regression tests
- Pin maintained builder/runtime image digests and scan exact multi-arch images; record SBOM and expiring exceptions.
- Inject reproducible version/source revision and add OCI source/revision labels.
- Filter tests/fixtures from BuildKit context while retaining application and canonical UI/preset inputs.
- Include LICENSE and applicable notices in runtime image.
- Enable read-only root, bounded tmpfs and drop unnecessary capabilities if application tests pass.
- Configure a 5-second header timeout, 15-second request/body-read timeout, 60-second idle timeout and 1 MiB maximum header bytes; test slow-body cancellation and overload behavior.
- Package standalone HTTPS as the default, explicit authenticated trusted-proxy mode, and visibly insecure loopback-only development mode; never fall back between modes.
- Initialize DATA_DIR ownership/mode for UID/GID 10001 without silently changing existing paths.
- Preserve non-root UID/GID, host networking, required HTTP bind, /data, shutdown and health contract.
- Test context manifest, AMD64/ARM64 builds, exact-image scan, image metadata/license, hardened runtime, health, persistence and SIGTERM.

## Acceptance criteria
- No mutable base tags; exact digests and scan evidence recorded.
- Binary/image identify the same source revision.
- Tests, fixtures and secrets are absent from runtime and unnecessary build context.
- Notices are present. Hardened images start and pass tests on both architectures.

## Deliverables and blockers
Deliver packaging changes, tests, SBOM/scan artifacts and exact image digests. If no maintained base passes policy or hardening breaks required behavior, stop; do not publish.

Complexity: Medium/high. Validation: BuildKit, scanner and Docker runtime on AMD64/ARM64; no lamp.
