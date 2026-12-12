# Workstream 14 evidence: nested OCI index scanner

## Scope

This evidence is from the isolated `validation/image-scan-nested-index` worktree at baseline commit `5f14baaa8b9625936c093d0b8e2e612957f54962`. Verification used generated OCI fixtures and the fake Trivy executable embedded in `docker-controller/packaging_test.py`. It did not use the coordinator's original Buildx archive, a real Trivy binary, a vulnerability database, Docker image publishing, or physical hardware.

## Commands and results

| Command | Result |
| --- | --- |
| `python3 -m py_compile docker-controller/scripts/image_scan.py docker-controller/packaging_test.py` | Passed; the command was chained with the scanner workflow suite below. |
| `python3 docker-controller/packaging_test.py ImageScanWorkflowTests` | Passed, 12 tests; full output is in [`image-scan-workflow-tests.log`](image-scan-workflow-tests.log). |
| `git diff --check` | Passed with no whitespace errors. |

Coverage includes a nested index with two BuildKit attestation descriptors, both platform scans, valid platform/config and distinct image identities, invalid nested-index digest and size, missing and duplicate platform descriptors, platform/config mismatch, depth limit, scanner execution failure, policy failure, Make error classification, and Trivy's resolved-platform validation.

SHA-256 checksums for the scanner, test file, workstream report, and captured test log are in [`source-and-test-hashes.txt`](source-and-test-hashes.txt).

## Original archive evidence boundary

The coordinator supplied the following inspection of the original Buildx OCI archive: archive SHA-256 `3cd37fa68c4065a5bf42f45613f98a6fb4ed0b4134e589a6c43833635649f3a8`; root index descriptor to nested index `sha256:d60dd923d6b427b771b0afc2d3021c647fcb854cc78a0d3e3199da2a60cc40b2`, size 1611; AMD64 manifest/config `sha256:cc31bd444d938eaf48aa0ea8ff6fe8f61f38cb2289cfca51984287bdc53a1e2c` / `sha256:b0799324165115990e7e85c5bc3d4670745faea57c12655d674d959bc4599166`; ARM64 manifest/config `sha256:c64b77500ca780d6b5874f1306f7aef775c534ae6b6ad5f7145654b3b09d2614` / `sha256:51a9cb7313c9f0ad88a88a09a7d5d002665a39e4869e969290b0448d844b78d2`; and two `unknown/unknown` BuildKit attestations. Those values were not re-derived from the archive in this worktree because the archive was absent.

Synthetic scanner tests establish regression coverage only. Exact-archive compatibility, real Trivy completion, vulnerability counts, and the final scan disposition remain coordinator verification items.
