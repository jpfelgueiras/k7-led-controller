# Stage 11.1 Workstream 14: nested OCI index scanning

## Scope and disposition

This workstream repairs the image scanner's archive discovery for Buildx OCI layouts whose root index points to a nested OCI index. It does not change the controller image, dependencies, Dockerfile, image build, vulnerability policy, or production application. Both `linux/amd64` and `linux/arm64` remain required scan targets, and the existing HIGH/CRITICAL policy remains unchanged.

The failure was reproduced before the scanner change with a generated nested OCI archive: `image_scan.py` exited as `input_error` because the root index appeared to be missing both required platforms. The scanner previously inspected platform descriptors only in root `index.json`. Coordinator-provided inspection of the original Buildx archive (SHA-256 `3cd37fa68c4065a5bf42f45613f98a6fb4ed0b4134e589a6c43833635649f3a8`) found that the root descriptor references nested index `sha256:d60dd923d6b427b771b0afc2d3021c647fcb854cc78a0d3e3199da2a60cc40b2` (size 1611). That nested index contains AMD64 and ARM64 image descriptors plus two BuildKit `unknown/unknown` attestation descriptors. The archive was not present in this isolated worktree, so those original-archive values are recorded from the coordinator's inspection and were not independently re-hashed here.

The scanner now recursively follows OCI image indexes and Docker manifest lists, verifies nested index, image manifest, image config, and attestation blob SHA-256 digests and sizes, and checks each required descriptor's OS and architecture against its image config. It recognizes BuildKit attestations only when their annotation identifies `attestation-manifest` and the platform is exactly `unknown/unknown`; it validates their blobs before skipping them. It rejects malformed required descriptors, duplicate platform entries, missing required platforms, a shared manifest identity across the two platforms, nested index cycles, nesting deeper than 16 levels, and more than 50,000 descriptors. It passes the extracted OCI layout unchanged to Trivy; it does not rewrite or normalize the root index.

Changes are limited to the scanner, scanner workflow tests, this workstream report, and evidence in the corresponding Stage 11.1 evidence directory. No real Trivy scan was performed because the source OCI archive and Trivy execution environment were not available in this worktree.

## Source changes

- `docker-controller/scripts/image_scan.py:27-40` defines accepted OCI and Docker index/manifest media types and bounds index traversal.
- `docker-controller/scripts/image_scan.py:61-76` validates each referenced blob's SHA-256 digest and descriptor size.
- `docker-controller/scripts/image_scan.py:137-282` recursively traverses nested indexes, checks descriptors and manifest/config platform identity, skips validated BuildKit attestations, and requires distinct AMD64 and ARM64 manifest identities.
- `docker-controller/packaging_test.py:691-749` teaches the fake Trivy executable to resolve requested platforms through nested indexes.
- `docker-controller/packaging_test.py:766-873` generates direct and nested OCI fixtures, including BuildKit attestations and malformed descriptor variants.
- `docker-controller/packaging_test.py:1002-1073` tests nested scanning, attestation handling, digest and size validation, missing and duplicate platforms, config/platform mismatch, and depth limits.

## Verification

The nested-index regression was first added and run against the old scanner. It failed with exit code 2 and the expected `input_error` message that the root OCI index was missing `linux/amd64` and `linux/arm64`. After the implementation, the targeted scanner workflow suite passed all 12 tests. This suite includes existing policy-failure, scanner-execution-failure, Make diagnostic classification, and resolved-platform rejection coverage in addition to the new nested-index cases.

```sh
python3 -m py_compile docker-controller/scripts/image_scan.py docker-controller/packaging_test.py
python3 docker-controller/packaging_test.py ImageScanWorkflowTests
git diff --check
```

Captured test output and evidence limits are recorded in [the evidence README](../evidence/stage11-1/image-scan-nested-index/README.md). These are local synthetic archive tests using a fake Trivy executable. They prove scanner discovery and validation behavior for the tested OCI structures; they do not prove compatibility with the original archive, a real Trivy scan, or a clean vulnerability result. The coordinator should run the scanner against the exact Buildx archive after integrating this change and retain the scanner/database metadata and both platform reports.

## Limitations

- The coordinator-provided original OCI archive was unavailable in this worktree. Its archive and nested-index digests were not independently recomputed here.
- No real Trivy binary or vulnerability database update was used. Synthetic passing tests are not vulnerability evidence.
- The root-index digest is seeded into the recursive traversal's ancestor set, and nesting and descriptor-count limits prevent unbounded recursion and traversal. A self-referential content-addressed index cycle cannot be readily constructed while also satisfying SHA-256 verification; the cycle guard is implemented as defense in depth.
- This workstream does not authorize or perform physical lamp testing, image publication, release approval, or a Stage 12 audit.

## Coordinator integration result

Workstream 14 was integrated at `01e2b935b5dcbd821efad8665cd416e6726d7145`. On final candidate `8daee57846960dc84d6e6a4dd614b0ad30976c6b`, the recursively validating scanner successfully traversed the Buildx nested OCI index and completed exact AMD64 and ARM64 scans after the platform-isolation correction. This resolves C-38 for current-candidate scanner input handling. The prior `input_error` archive remains historical evidence and had no vulnerability result. The final scans fail the configured policy with 46 HIGH findings per platform; they are not scanner errors. See `../evidence/stage11-1/image-scan-final-8daee58/` and the main Stage 11.1 report.
