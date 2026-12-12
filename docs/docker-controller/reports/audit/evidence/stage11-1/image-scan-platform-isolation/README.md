# Workstream 15 evidence: Trivy platform isolation

## Scope

Evidence was collected in isolated worktree `validation/image-scan-platform-isolation` at baseline `01e2b935b5dcbd821efad8665cd416e6726d7145`. The exact OCI archive was not opened or modified. Tests use generated archives and the fake Trivy executable in `docker-controller/packaging_test.py`.

## Results

- Before the scanner change, `test_trivy_that_ignores_platform_still_scans_each_isolated_image` failed with the same resolution defect reported for the real archive: `scanner_error at verify:linux/arm64: Trivy resolved linux/amd64 for requested linux/arm64`. Captured output is in [`pre-fix-reproduction.log`](pre-fix-reproduction.log).
- After the scanner change, all 14 scanner workflow tests passed. Full output is in [`image-scan-workflow-tests.log`](image-scan-workflow-tests.log).
- Python compilation passed as part of the command used to capture the post-fix suite.
- `git diff --check` passed with no whitespace errors.

The new fixture contains two nested platform manifests, BuildKit attestation descriptors, and distinct architecture-specific layer blobs. Fake Trivy ignores `--platform`, selects the first runnable descriptor in each input, and checks that every selected layer blob is available. The passing result demonstrates that each invocation receives a single-platform OCI layout. It does not substitute for a real Trivy scan.

SHA-256 checksums for the scanner, tests, report, and captured logs are in [`source-and-evidence-hashes.txt`](source-and-evidence-hashes.txt).

## Real archive boundary

The coordinator reported that archive SHA-256 `efd740eb699ffd756a48385554ca4aef0e8a4c74af539ca8e56d4f6dac5dbd82` produced an AMD64 scan, then an ARM64 verification failure because Trivy resolved AMD64. No ARM64 vulnerability result was produced. Those are coordinator-provided runtime observations and were not reproduced against that archive in this worktree. Exact archive compatibility, real Trivy completion, vulnerability counts, and the final scan disposition remain coordinator verification items.
