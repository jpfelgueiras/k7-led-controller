# Workstream 12 — Stage 11.1 image security

- **Branch:** `validation/image-security`
- **Baseline:** `a019e71ce12cc713bc2e3b28d5f1bd416c535615`
- **Disposition:** targeted, supported corrections prepared; exact Linux images and post-correction scans are pending integration. Gates A–E remain **NO-GO**.
- **Scope:** `docker-controller/Dockerfile`, this report, and evidence under `evidence/stage11-1/security/`. No application, Compose, Makefile, scan-script, packaging-test, or shared-contract files were changed.

## Stage 11 finding reconciliation

I independently decompressed and compared both retained Stage 11 Trivy JSON files. Each file contains 57 HIGH and zero CRITICAL findings: 53 Debian package records across 15 Debian CVEs, plus four Go standard-library CVEs. Deduplicating across the two report files by result type, CVE, package name, and installed version yields 57 records and 19 CVEs, not 114 distinct findings. Separate package records for the same CVE are retained.

The reports named `trivy-amd64.json.gz` and `trivy-arm64.json.gz` have **identical metadata and identical results**. Both identify Debian 13.8, image architecture `amd64`, image ID `sha256:dad6bec57e6fbd1a532d109d120a5d496203d8f6a73e7e19c00f3f1c33551fbf`, and AMD64 package PURLs. Therefore only the AMD64-named report is valid evidence of an AMD64 scan; the ARM64-named file does not establish an ARM64 scan. The Stage 11 statement that both architectures had the same findings is not independently supported by these JSON artifacts. ARM64 vulnerability status remains unknown until an image with ARM64 metadata is scanned.

All 53 OS-package records map to the Debian base layer `sha256:40748add9f4f6f944f334cbfc286590d6e93f60fb06f6ee7ffa1b894080ad861` (DiffID `sha256:54ae9782e24f4abba5eebc5cc388f983b590abb011b69f20e0e592240bb7a698`). The four Go findings map to the copied executable layer `sha256:ac681a88b6e9d8699b1c50a84764bf22daed1de2c5a72b9e152c624338b5598d` (DiffID `sha256:24fca879d18168cd0f52dcacc281229bc19da78d97281562f68bc2c351122c5e`). The full deduplicated CVE, package, installed/fixed version, target and layer mapping is in [original-findings.csv](../evidence/stage11-1/security/original-findings.csv); report hashes and the platform discrepancy are in [trivy-reconciliation.md](../evidence/stage11-1/security/trivy-reconciliation.md).

## Supported corrections

The current `debian:13.8-slim` registry tag still resolves to the already pinned index digest `sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0`, created 2026-11-23. There is no newer digest for this approved Debian 13.8 runtime, so I kept the runtime base pin unchanged.

Debian's official `trixie-security` package indexes currently offer fixes for the two OpenSSL CVEs, the zstd CVE and the glibc CVE on both AMD64 and ARM64. The Dockerfile now upgrades only the affected installed binary packages to those exact versions and cleans apt metadata afterward:

| Packages | Installed in Stage 11 | Debian 13 security version | Baseline records addressed |
| --- | --- | --- | ---: |
| `libssl3t64`, `openssl-provider-legacy` | `3.5.9-1~deb13u1` | `3.5.10-1~deb13u1` | 4 (two CVEs × two packages) |
| `libzstd1` | `1.5.7+dfsg-1` | `1.5.7+dfsg-1+deb13u1` | 1 |
| `libc-bin`, `libc6` | `2.41-12+deb13u5` | `2.41-12+deb13u6` | 2 |

These versions were found in the official Debian `trixie-security` AMD64 and ARM64 `Packages.xz` indexes. Index URLs, hashes and versions are recorded in [debian-security-package-evidence.md](../evidence/stage11-1/security/debian-security-package-evidence.md); Debian Tracker release status for all 15 baseline CVEs is in [debian-advisory-status.csv](../evidence/stage11-1/security/debian-advisory-status.csv). The Docker build will fail if the exact fixed versions are not available. The final image build must still confirm apt's repository configuration and dependency resolution on Linux.

The builder now uses `golang:1.27.5-bookworm@sha256:d4287285014a0f2664e06158c254c19ac707abbdc2120e66cf6a5b6b6d29ed8f`. This multi-architecture digest is Go 1.27.5; its AMD64 and ARM64 manifests are recorded in [registry-reference-evidence.md](../evidence/stage11-1/security/registry-reference-evidence.md). Go 1.27.5 is beyond the Trivy-reported fixed versions for all four stdlib CVEs. `go.mod` remains at `go 1.22`: it declares the module's language compatibility, while the digest-pinned builder selects the actual compiler and standard library.

No distro, architecture, process model, data layout or security mode changed. The Dockerfile still builds with `CGO_ENABLED=0`; the runtime remains Debian 13.8, UID/GID 10001, `/data` persistence, and the same TLS, CA and timezone support. Compose still supplies read-only root, zero capabilities, no-new-privileges and default seccomp. No `CAP_SYS_TIME` or other capability was added; the Stage 11 read-only `adjtimex` behavior is unaffected by these package/toolchain changes. No lamp or physical hardware was contacted.

## Runtime applicability and residual preconditions

No finding was suppressed. The full per-CVE assessment is in [runtime-applicability.csv](../evidence/stage11-1/security/runtime-applicability.csv). Sources checked include the `CGO_ENABLED=0` build in `docker-controller/Dockerfile`, custom static-file handling in `docker-controller/internal/api/server.go`, and TLS setup in `docker-controller/cmd/k7-controller/main.go`. Most Debian records require a package utility, local privileged operation or native library path the current controller does not use: the app is a CGO-disabled Go process, persists JSON rather than SQLite, and does not invoke shell/mount/Perl utilities. The scanned Debian inventory in [stage11-debian-package-inventory.csv](../evidence/stage11-1/security/stage11-debian-package-inventory.csv) contains `perl-base` but not `perl-modules-5.40`, `libarchive-tar-perl`, `systemd`, or `systemd-homed`; [the package file-list check](../evidence/stage11-1/security/perl-module-filelist-check.md) shows `Archive/Tar.pm` in `perl-modules-5.40`. This makes the Perl finding's current runtime applicability doubtful, but it remains an unsuppressed Trivy finding pending exact-image evidence.

The Go findings have different exposure paths. The current static asset handler uses `fs.FS` plus `io.Copy`, not `http.FileServer`, `ServeContent` or `ServeFile`, so the HTTP Range path appears unreachable. The standalone TLS server can negotiate HTTP/2; a peer able to reach the configured LAN listener could send SETTINGS frames before application authentication, so the HTTP/2 CPU issue is potentially remotely reachable until the toolchain update is scanned. ECH handling with the current server configuration was not exercised; treat the ECH issue as potentially reachable until patched. The x509 finding is limited by current wiring to a locally configured certificate used by the local healthcheck client; the server does not request client certificates.

The remaining 11 Debian CVEs are still marked vulnerable in Debian trixie or trixie-security: ncurses, three SQLite issues, systemd-homed, ACL, four util-linux issues, and Perl Archive::Tar. The exact current Debian tracker status and any fixes only available outside trixie are recorded in the evidence CSV. I did not take unstable/forky packages or remove base packages to force a lower scan count.

## Counts and gate effect

| Measure | Stage 11 report artifacts | Expected from the listed baseline after these corrections | Verified after correction |
| --- | ---: | ---: | ---: |
| AMD64 HIGH | 57 | 46 listed findings remain | No — exact image scan pending |
| AMD64 CRITICAL | 0 | 0 in the baseline set | No — exact image scan pending |
| ARM64 HIGH | 57 in the file named ARM64, but its metadata is AMD64 | Unknown; the ARM64 baseline report is invalid as architecture evidence | No |
| ARM64 CRITICAL | 0 in the file named ARM64, but its metadata is AMD64 | Unknown | No |

The expected AMD64 residual is the 46 original Debian package records with no supported trixie fix. It is a reconciliation of the baseline findings, **not** a post-correction Trivy result; a fresh vulnerability database or new image contents may change the observed count. The configured HIGH/CRITICAL threshold therefore remains unsatisfied and Gate D remains NO-GO. Owner/reviewer disposition is still required for any exception to the threshold. Resolving the unresolved Debian set may require future Debian fixes or a separately approved runtime-distribution change; no such change was made here.

## Validation and blockers

| Check | Result |
| --- | --- |
| `docker buildx imagetools inspect debian:13.8-slim` | Passed; confirmed the current runtime tag has the existing pinned digest. |
| `docker buildx imagetools inspect golang:1.27.5-bookworm` | Passed; confirmed the digest and AMD64/ARM64 manifests. |
| Debian security indexes for AMD64 and ARM64 | Passed; all five exact package versions are present. |
| `go version` | `go version go1.27.5 darwin/arm64`. |
| `go build -trimpath -buildvcs=false -o /tmp/k7-controller-security-check ./cmd/k7-controller` | Passed locally with Go 1.27.5. |
| `go test ./...` | Passed: 579 tests across 14 packages. |
| `python3 -m unittest -v packaging_test.ReleasePackagingTests` | 4 passed, 2 failed because checked-in assertions require Go 1.27.1 and prohibit any runtime-stage `RUN`. Those tests are outside this workstream's allowed edit scope; the parent has assigned their update separately. |
| Local Docker image build / scan | Not run. `docker info` timed out after 12 seconds; registry inspection worked. |
| Exact AMD64 / ARM64 Linux build and scan | Pending integration; must verify apt package installation on both target platforms and obtain scans with correct architecture metadata. |

The exact local commands and outcomes are recorded in [local-checks.md](../evidence/stage11-1/security/local-checks.md). The Stage 11 Makefile Trivy target's OCI archive incompatibility is unchanged and outside this workstream. The exact image should be scanned from a supported input after the packaging/scan workstream integrates its fix. No native Wi-Fi/source/firewall, unsynchronized clock, hardware or lamp evidence is changed by this workstream.

## Integration requirements

1. Update packaging assertions in the packaging workstream for the Go 1.27.5 builder and reviewed Debian security package layer; this branch deliberately leaves `packaging_test.py` untouched.
2. On the Debian Linux validation host, build the exact multi-architecture OCI image. Confirm target-architecture apt package installs work with the available builder/emulation setup.
3. Scan extracted/loaded AMD64 and ARM64 manifests independently. Check their architecture and image IDs before accepting either report; record SBOMs, manifests and scan database versions.
4. Reconcile actual post-correction counts. The baseline expectation is 46 HIGH AMD64 findings; any remaining threshold failure keeps Gate D NO-GO and requires explicit disposition.
