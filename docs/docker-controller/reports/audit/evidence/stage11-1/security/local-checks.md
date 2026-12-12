# Local checks

Run on macOS ARM64 on 2026-12-12 from the `validation/image-security` worktree.

| Command | Result |
| --- | --- |
| `go version` | `go version go1.27.5 darwin/arm64` |
| `go build -trimpath -buildvcs=false -o /tmp/k7-controller-security-check ./cmd/k7-controller` (from `docker-controller/`) | Exit 0. |
| `go test ./...` (from `docker-controller/`) | Exit 0; `579 passed in 14 packages`. |
| `python3 -m unittest -v packaging_test.ReleasePackagingTests` (from `docker-controller/`) | Exit 1; four tests passed and two failed on assertions fixed to the old Dockerfile (`golang:1.27.1-bookworm` and no runtime-stage `RUN`). The test file was not changed because it is outside this workstream's permitted files. |
| `docker buildx imagetools inspect debian:13.8-slim` | Passed; remote registry inspection returned the already-pinned index digest. |
| `docker buildx imagetools inspect golang:1.27.5-bookworm` | Passed; remote registry inspection returned the selected multi-architecture digest. |
| `docker info --format '{{.ServerVersion}}'` | Timed out after 12 seconds; no local container build or scan was available. |
| `git diff --check` | Passed. |
| Evidence consistency check | Passed: 57 deduplicated finding rows, 15 Debian CVEs, 19 total CVEs; every row has a layer mapping and appears in both source reports. |

These are local source/toolchain checks only. They are not a Linux Docker image build, OCI runtime test or post-correction Trivy scan.
