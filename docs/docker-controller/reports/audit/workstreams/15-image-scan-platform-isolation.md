# Stage 11.1 Workstream 15: isolate Trivy platform inputs

## Finding

Candidate `01e2b935b5dcbd821efad8665cd416e6726d7145` fixed nested OCI index discovery, but its scanner still passed the same multi-platform OCI layout to two local Trivy invocations and relied on `--platform` to select the image. On the exact archive SHA-256 `efd740eb699ffd756a48385554ca4aef0e8a4c74af539ca8e56d4f6dac5dbd82`, the coordinator observed the AMD64 scan complete, followed by a fail-closed ARM64 verification error: Trivy reported `linux/amd64` for the ARM64 request. The scanner produced no ARM64 vulnerability report. That real-archive observation is provided by the coordinator; the archive was not opened or scanned in this worktree.

The data path explains the failure: `perform_scan()` correctly locates and verifies each platform descriptor, but supplied Trivy the original extracted layout, whose root index still represents both images. Trivy 0.77.0 selected AMD64 for the ARM64 request from that local input. The scanner's existing `resolved_image_identity()` check caught the wrong OS/architecture and config digest, classifying the event as `scanner_error` before the ARM64 report or policy evaluation. The failure was therefore an ambiguous scanner input selection, not a vulnerability-policy failure.

## Change

Before invoking Trivy, the scanner now materializes a separate OCI layout for each required platform. Each generated root `index.json` contains exactly one verified manifest descriptor and its platform. The layout includes that manifest, its config, and all referenced layers; each descriptor size and SHA-256 digest is checked before use. Blob files are hard-linked from the unchanged extracted source layout where possible, with a copy fallback. Each Trivy invocation receives its own per-platform layout and the matching `--platform` value.

The post-scan identity checks remain in place: Trivy's reported OS and architecture must match the request, and its image ID must match the selected OCI config digest. Scanner execution and identity failures continue to return scanner failure status; the HIGH/CRITICAL policy remains a separate completed-scan disposition. No application, Makefile, Dockerfile, image, vulnerability policy, or original archive was modified.

## Regression coverage

The fake Trivy fixture now has a mode that deliberately ignores `--platform` and selects the first runnable platform in its input layout. A generated nested OCI archive with AMD64 and ARM64 images and layer blobs reproduced the failure against the baseline scanner: the second scan resolved AMD64 for ARM64 and exited as `scanner_error`. With per-platform layouts, the same fake mode passes both scans and reports distinct AMD64 and ARM64 config identities. The fixture checks that selected layer blobs are present in each Trivy input. The existing wrong-resolved-platform case remains and still verifies fail-closed identity checking. Additional coverage verifies that a corrupt image layer digest is rejected before scanner execution.

All 14 `ImageScanWorkflowTests` pass, including the new platform-isolation and layer-integrity cases and existing scanner-versus-policy classification tests. The synthetic result establishes the isolation behavior when a scanner ignores its platform selector; it does not establish a real Trivy result for the original archive.

## Source references

- `docker-controller/scripts/image_scan.py:69-97` verifies blob SHA-256 digests and sizes before reads.
- `docker-controller/scripts/image_scan.py:209-220` validates each selected image's layers against their descriptors.
- `docker-controller/scripts/image_scan.py:312-377` creates a one-manifest OCI layout with verified manifest/config/layer blobs.
- `docker-controller/scripts/image_scan.py:492-525` creates separate inputs for each selected platform before the scanner runs.
- `docker-controller/scripts/image_scan.py:561-615` invokes Trivy with the corresponding isolated layout and retains requested-versus-resolved OS, architecture, and image ID checks.
- `docker-controller/packaging_test.py:691-761` implements the fake Trivy's platform-ignoring mode and verifies image-layer blobs exist.
- `docker-controller/packaging_test.py:780-920` generates nested OCI fixtures with architecture-specific layers.
- `docker-controller/packaging_test.py:1056-1067` tests that a Trivy process ignoring `--platform` still scans each isolated target.

## Verification and limits

Commands run:

```sh
python3 -m py_compile docker-controller/scripts/image_scan.py docker-controller/packaging_test.py
python3 docker-controller/packaging_test.py ImageScanWorkflowTests
git diff --check
```

The pre-fix and post-fix synthetic test output is retained in [the evidence directory](../evidence/stage11-1/image-scan-platform-isolation/). No real Trivy invocation or exact-archive scan was run in this worktree because the task prohibits touching the archive and the archive was not present here. The coordinator should rerun the exact archive with the candidate scanner and retain both platform reports and metadata. No image was published and no hardware was contacted.

## Coordinator integration result

Workstream 15 was integrated at candidate `8daee57846960dc84d6e6a4dd614b0ad30976c6b`. The exact final archive scan produced distinct verified AMD64 and ARM64 manifest/config identities and matching Trivy OS/architecture, confirming the isolation correction on the real Buildx output. This resolves C-39 for current-candidate platform identity. Both reports contain 46 HIGH findings and fail policy; neither is an execution error. Final reports and image identities are in `../evidence/stage11-1/image-scan-final-8daee58/`.
