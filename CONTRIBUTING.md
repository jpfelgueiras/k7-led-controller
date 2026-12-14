# Contributing

Thanks for helping improve this community project. Changes should preserve the upstream ESP32, PC Bridge, Android and shared UI behavior unless the change is intentionally platform-specific and tested across the affected implementations.

## Before opening a pull request

- Explain the behavior or defect being addressed and the platforms affected.
- Keep changes focused. Reuse existing protocol and automation behavior where possible.
- Do not add credentials, private network details, machine-specific paths, customer data or unredacted logs.
- Preserve the upstream MIT license and copyright notices.
- Do not send undocumented or experimental commands to a physical aquarium lamp. Physical validation must be arranged separately; simulator results must not be described as hardware verification.

## Validation

For Linux controller changes, run from the repository root:

```sh
make check
make test-race
python3 tools/sync_shared_ui.py --check
python3 tools/generate_pc_bridge_presets.py --check
```

For shared UI changes, regenerate platform copies with `python3 tools/sync_shared_ui.py`, then run its check again. Run desktop and mobile browser acceptance tests using the procedure in `docker-controller/tests/browser/README.md`.

For PC Bridge changes, run the checks documented by its module and ensure the generated-input check passes. The existing ESP32 and PC Bridge workflows continue to validate their platform builds.

Multi-architecture OCI builds and image scans require Docker Buildx and Trivy. Use `make image-oci` and `make image-scan` on a clean source tree. Review each architecture and scanner finding; a successful scan is not itself a security exception or release approval.

## Pull requests

Open a pull request against the repository default branch. Include a short purpose, affected components, compatibility impact, validation performed, known limits and any migration or rollback notes. Distinguish simulator tests, inherited behavior and physical evidence. Never claim a lamp model or firmware is verified beyond the exact physical test performed.

For Docker-controller work, upstream submissions are a separate step from this fork's release. Follow the [upstream contribution strategy](docs/docker-controller/upstream-contribution-strategy.md).
