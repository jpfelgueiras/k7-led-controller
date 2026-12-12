# Stage 11.1 Workstream 13: OCI image scanning

## Scope and disposition

This workstream repairs the repository `image-scan` workflow for the multi-architecture OCI archive produced by `make image-oci`. It does not change the controller image, dependencies, application, or vulnerability policy. Both `linux/amd64` and `linux/arm64` remain subject to the existing HIGH/CRITICAL threshold. Findings are not ignored or filtered out of the Trivy reports.

The scanner accepts the OCI archive by safely extracting it into a temporary OCI layout, then supplies that layout to Trivy with an explicit platform for each scan. This addresses the Stage 11 failure: Trivy 0.77.0 rejected the archive tar as a Docker archive and then attempted to read `index.json` as a child of the tar file path.

Reinspection of the retained Stage 11 reports found an evidence gap: both the AMD64 report and purported ARM64 report have the same Trivy image ID, `sha256:dad6bec57e6fbd1a532d109d120a5d496203d8f6a73e7e19c00f3f1c33551fbf`; both report `ImageConfig.os=linux` and `ImageConfig.architecture=amd64`, with the same layer DiffIDs and vulnerability results. The historical ARM64 report is therefore a duplicate AMD64 scan, not ARM64 evidence. The Stage 11 report's 57 HIGH and zero CRITICAL count is valid evidence for its AMD64 scan only; no ARM64 finding count is claimed here.

Each new report includes a `ControllerScan` object with the requested platform, Trivy-resolved OS/architecture and image ID, and the OCI manifest and image-config digests selected from the OCI index. Before scanning, the workflow verifies the manifest and config blob contents against their SHA-256 descriptors and checks that the index platform matches the image config. It then requires Trivy's `ImageID` to equal the selected config digest, its resolved OS/architecture to match the request, and the two platforms' image IDs and manifest digests to differ. This workstream did not rescan real images locally because this worktree has neither Trivy installed nor the Stage 11 OCI archive. The coordinator is responsible for exact-OCI Linux verification and rescanning the final integrated images.

## Supported commands

Run the build and scan as separate commands from the repository root:

```sh
make image-oci
make image-scan
```

`make image-oci` still requires a clean source tree and writes the default archive to `docker-controller/build/k7-controller.oci`. `make image-scan` consumes that existing archive; it does not rebuild or publish an image. Trivy must be installed and able to update its vulnerability database. The default report directory is `docker-controller/build/image-scan/`.

The supported Make overrides are:

```sh
make image-oci IMAGE_ARCHES=linux/amd64,linux/arm64 IMAGE_ARCHIVE=/path/to/controller.oci
make image-scan IMAGE_ARCHIVE=/path/to/controller.oci IMAGE_SCAN_DIR=/path/to/reports TRIVY=/path/to/trivy
```

Use the same `IMAGE_ARCHIVE` value for both commands. The archive must be a root OCI image layout tar containing both required platform descriptors. `TRIVY` is an executable path or command name, not a string of executable plus flags.

The scan command updates the vulnerability DB once using `trivy image --download-db-only`, records `trivy --version` output after that update, and passes `--skip-db-update` to both platform scans. Both platforms therefore use the same local vulnerability DB snapshot. Each scan requests JSON output and uses `--exit-code 0`, allowing both reports to be produced even when findings exceed policy. The script counts HIGH and CRITICAL vulnerabilities from the complete reports and applies the policy itself.

For callers that need the scan script's exact numeric status rather than GNU Make's generic nonzero exit, invoke it directly:

```sh
python3 docker-controller/scripts/image_scan.py --archive /path/to/controller.oci --output-dir /path/to/reports --trivy trivy
```

## Outputs and exit status

The default output directory contains:

| File | Contents |
| --- | --- |
| `amd64.json` | Complete Trivy JSON report for `linux/amd64`, extended with `ControllerScan` platform and image identity metadata |
| `arm64.json` | Complete Trivy JSON report for `linux/arm64`, extended with `ControllerScan` platform and image identity metadata |
| `metadata.json` | Archive and index SHA-256, Trivy and vulnerability DB versions/update metadata, per-platform OCI manifest and config digests and resolved image identity, scan commands, finding counts/status, report SHA-256 values, and overall disposition |

The script clears reports from a prior run before starting, writes each report atomically, and records partial results in metadata if a later architecture fails. It validates the archive structure and required platform entries before invoking Trivy. The vulnerability DB version and its Trivy version output are retained as metadata so a scan can be associated with the scanner and database snapshot used.

The Python script returns these statuses:

| Script exit code | Meaning |
| --- | --- |
| `0` | Both platforms scanned; no HIGH or CRITICAL vulnerability was found |
| `1` | Both platform scans completed, and at least one HIGH or CRITICAL finding exceeded policy |
| `2` | Input validation, DB update, scanner execution, JSON report, or output error; this is not a policy result |

Script exit `1` retains both reports and marks `metadata.json` as `policy_failed`. Script exit `2` marks metadata as `input_error` or `scanner_error` and includes the failed stage and bounded scanner stderr where available. GNU Make itself returns `2` for either failed recipe; its diagnostic reports the underlying recipe status (`Error 1` for policy and `Error 2` for execution/input errors), while the metadata provides the durable classification.

## Regression coverage and verification

`docker-controller/packaging_test.py` now runs the scan workflow against a local fake Trivy executable and a small generated OCI archive. It covers the below-threshold success case, policy-threshold failure with both architecture reports retained, scanner execution failure with a distinct script exit code and partial-result metadata, and GNU Make's distinct `Error 1` versus `Error 2` diagnostics. It asserts the reports identify `amd64` and `arm64` separately with different image IDs and manifest digests, and rejects a fake ARM64 scan that resolves to AMD64. These tests do not require Docker, a network connection, a Trivy installation, or aquarium hardware.

The final local `make packaging-test` run executed 21 tests: all five image-scan workflow tests passed, two Dockerfile contract assertions failed because this isolated worktree still has the old builder and no runtime security-upgrade `RUN`, and one Docker-daemon-dependent test skipped because the daemon did not answer within five seconds. The command therefore returned exit 2. The two contract tests were also run directly against image-security commit `0c19a9dd1ae8bfe18d203716375194583f533a41`; both passed there. Full output and SHA-256 values are retained in [the workstream evidence directory](../evidence/stage11-1/image-scan/README.md). Local testing cannot prove that the installed Trivy version accepts the exact Buildx OCI archive layout. The coordinator must verify `make image-scan` on Linux using the archive from `make image-oci`, then scan the final integrated image and retain the real scanner and vulnerability DB metadata.

This branch's packaging tests also assert the coordinated image-security contract: the pinned Go 1.27.5 builder digest and a single runtime `RUN` containing only the five approved version-pinned Debian security upgrades followed by apt cache cleanup. Dockerfile ownership belongs to the image-security workstream, so this branch leaves that file unchanged. The coordinated Dockerfile change is in image-security commit `0c19a9dd1ae8bfe18d203716375194583f533a41`; the coordinator should rerun the full packaging suite after integration.

## Limitations at the initial workstream commit (superseded below)

- Scanning requires Trivy and a usable vulnerability DB update; an unavailable DB source is classified as scanner execution failure, not as a clean image.
- The workflow reads the Buildx archive's root OCI index and requires direct `linux/amd64` and `linux/arm64` descriptors. It does not support a nested-index archive or a single-platform archive.
- At this workstream commit, no new vulnerability result was available. The final integrated scans below supersede this checkpoint and provide exact-image results for both platforms.
- This workstream does not authorize or perform physical lamp testing, image publication, or release approval.

## Final integrated candidate result

The coordinator rebuilt and scanned exact candidate `8daee57846960dc84d6e6a4dd614b0ad30976c6b` after workstreams 14 and 15 were integrated. The final OCI archive SHA-256 is `4bffad13a933c3463dae7e86d51f22bf9c409e589c54aa7a66ac35c31a6ebf64`; Trivy 0.77.0 / DB v2 updated `2026-12-12 13:08:19 UTC`. Both exact platform reports were produced with distinct verified manifest/config identities. Each reports 46 HIGH, 58 MEDIUM, 68 LOW, 16 UNKNOWN and zero CRITICAL. `make image-scan` returned Make `Error 1` because policy was exceeded; script metadata marks `policy_failed`, not `scanner_error`. The earlier nested-index input failure and ARM64 platform-selection failure are separately recorded as C-38 and C-39; both corrections are exercised by scanner workflow tests and exact final scans. The 46 HIGH findings remain a release blocker. Full machine reports and evidence are in `../evidence/stage11-1/image-scan-final-8daee58/`.
