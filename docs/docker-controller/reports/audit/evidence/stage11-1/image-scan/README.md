# Stage 11.1 image-scan evidence

## Local regression run

Command: `make packaging-test`

Result: exit 2, 21 tests run, 2 failures and 1 Docker-daemon-dependent skip. All five image-scan workflow tests passed. The two failures are the intentionally coordinated Dockerfile assertions for the Go 1.27.5 builder pin and the approved runtime security upgrade; this isolated branch's Dockerfile is still the older baseline because Dockerfile ownership belongs to the image-security workstream. The coordinator must rerun the suite after integrating that workstream.

The full captured output is in [packaging-test.log](packaging-test.log), SHA-256 `e893121bfc988943dc5453b285fd9a1dc27e9d16f4b2ec96ae8a9f9ece781b93`.

To validate the coordinated assertions without copying the sibling workstream's Dockerfile, the two affected test methods were run with the test module's `DOCKERFILE` reference pointed at the image-security worktree at commit `0c19a9dd1ae8bfe18d203716375194583f533a41`: `test_digest_pinned_multiarch_base_images` and `test_dockerfile_metadata_notices_and_asset_inputs`. Both passed. Output is in [dockerfile-contract-test.log](dockerfile-contract-test.log), SHA-256 `43d683efacc2ac29894fa9e389ffe123b23efd43d6407666770ddc691b1ea4bf`. This targeted check is not a substitute for rerunning the full suite after integration.

## What this evidence does not establish

The scan workflow tests use a fake Trivy executable and generated OCI archive. They verify policy and scanner-error exit classification, platform identity capture, and wrong-architecture rejection, but they are not vulnerability scan results. This worktree had no Trivy installation or Stage 11 OCI archive, so no real image scan was run. Exact Buildx OCI archive compatibility and scans of the final AMD64 and ARM64 images remain for Linux coordinator verification.

The retained Stage 11 reports were rechecked as part of this workstream. The files `trivy-amd64.json.gz` and `trivy-arm64.json.gz` both contain Trivy image ID `sha256:dad6bec57e6fbd1a532d109d120a5d496203d8f6a73e7e19c00f3f1c33551fbf` and identify `linux/amd64`. Their layer DiffIDs and `Results` are identical; the canonical JSON `Results` SHA-256 is `5fa900b360dc928333e4d0fc28790ab84b318125582ce00dd968e5f454581f94` for each. The historical ARM64 report therefore is not ARM64 evidence. Its source report is retained in `docs/docker-controller/reports/audit/evidence/stage11-20261212/`; this workstream does not duplicate it here.
