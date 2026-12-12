# Workstream 12 — Stage 11.1 image security

- **Branch:** `validation/image-security`
- **Baseline:** `a019e71ce12cc713bc2e3b28d5f1bd416c535615`
- **Disposition:** Supported Debian/Go corrections are integrated and the exact AMD64/ARM64 images were rebuilt and scanned. The 46-HIGH policy failure remains an owner risk decision/release blocker. Gates A–E remain **NO-GO**.
- **Scope:** `docker-controller/Dockerfile`, this report, and evidence under `evidence/stage11-1/security/`. No application, Compose, Makefile, scan-script, packaging-test, or shared-contract files were changed.

## Stage 11 finding reconciliation

I independently decompressed and compared both retained Stage 11 Trivy JSON files. Each file contains 57 HIGH and zero CRITICAL findings: 53 Debian package records across 15 Debian CVEs, plus four Go standard-library CVEs. Deduplicating across the two report files by result type, CVE, package name, and installed version yields 57 records and 19 CVEs, not 114 distinct findings. Separate package records for the same CVE are retained.

The reports named `trivy-amd64.json.gz` and `trivy-arm64.json.gz` have **identical metadata and identical results**. Both identify Debian 13.8, image architecture `amd64`, image ID `sha256:dad6bec57e6fbd1a532d109d120a5d496203d8f6a73e7e19c00f3f1c33551fbf`, and AMD64 package PURLs. Therefore only the AMD64-named report is valid evidence of an AMD64 scan; the ARM64-named file does not establish an ARM64 scan. The Stage 11 statement that both architectures had the same findings is not independently supported by these JSON artifacts. This historical evidence gap is resolved for final candidate `8daee`: the exact AMD64 and ARM64 images were scanned with distinct verified manifest/config identities; see the final integrated results below.

All 53 OS-package records map to the Debian base layer `sha256:40748add9f4f6f944f334cbfc286590d6e93f60fb06f6ee7ffa1b894080ad861` (DiffID `sha256:54ae9782e24f4abba5eebc5cc388f983b590abb011b69f20e0e592240bb7a698`). The four Go findings map to the copied executable layer `sha256:ac681a88b6e9d8699b1c50a84764bf22daed1de2c5a72b9e152c624338b5598d` (DiffID `sha256:24fca879d18168cd0f52dcacc281229bc19da78d97281562f68bc2c351122c5e`). The full deduplicated CVE, package, installed/fixed version, target and layer mapping is in [original-findings.csv](../evidence/stage11-1/security/original-findings.csv); report hashes and the platform discrepancy are in [trivy-reconciliation.md](../evidence/stage11-1/security/trivy-reconciliation.md).

## Supported corrections

The current `debian:13.8-slim` registry tag still resolves to the already pinned index digest `sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0`, created 2026-11-23. There is no newer digest for this approved Debian 13.8 runtime, so I kept the runtime base pin unchanged.

Debian's official `trixie-security` package indexes currently offer fixes for the two OpenSSL CVEs, the zstd CVE and the glibc CVE on both AMD64 and ARM64. The Dockerfile now upgrades only the affected installed binary packages to those exact versions and cleans apt metadata afterward:

| Packages | Installed in Stage 11 | Debian 13 security version | Baseline records addressed |
| --- | --- | --- | ---: |
| `libssl3t64`, `openssl-provider-legacy` | `3.5.9-1~deb13u1` | `3.5.10-1~deb13u1` | 4 (two CVEs × two packages) |
| `libzstd1` | `1.5.7+dfsg-1` | `1.5.7+dfsg-1+deb13u1` | 1 |
| `libc-bin`, `libc6` | `2.41-12+deb13u5` | `2.41-12+deb13u6` | 2 |

These versions were found in the official Debian `trixie-security` AMD64 and ARM64 `Packages.xz` indexes. Index URLs, hashes and versions are recorded in [debian-security-package-evidence.md](../evidence/stage11-1/security/debian-security-package-evidence.md); Debian Tracker release status for all 15 baseline CVEs is in [debian-advisory-status.csv](../evidence/stage11-1/security/debian-advisory-status.csv). The exact versions installed successfully on both target architectures during the final clean Linux OCI build.

The builder now uses `golang:1.27.5-bookworm@sha256:d4287285014a0f2664e06158c254c19ac707abbdc2120e66cf6a5b6b6d29ed8f`. This multi-architecture digest is Go 1.27.5; its AMD64 and ARM64 manifests are recorded in [registry-reference-evidence.md](../evidence/stage11-1/security/registry-reference-evidence.md). Go 1.27.5 is beyond the Trivy-reported fixed versions for all four stdlib CVEs. `go.mod` remains at `go 1.22`: it declares the module's language compatibility, while the digest-pinned builder selects the actual compiler and standard library.

No distro, architecture, process model, data layout or security mode changed. The Dockerfile still builds with `CGO_ENABLED=0`; the runtime remains Debian 13.8, UID/GID 10001, `/data` persistence, and the same TLS, CA and timezone support. Compose still supplies read-only root, zero capabilities, no-new-privileges and default seccomp. No `CAP_SYS_TIME` or other capability was added; the Stage 11 read-only `adjtimex` behavior is unaffected by these package/toolchain changes. No lamp or physical hardware was contacted.

## Runtime applicability and residual preconditions

No finding was suppressed. The full per-CVE assessment is in [runtime-applicability.csv](../evidence/stage11-1/security/runtime-applicability.csv). Sources checked include the `CGO_ENABLED=0` build in `docker-controller/Dockerfile`, custom static-file handling in `docker-controller/internal/api/server.go`, and TLS setup in `docker-controller/cmd/k7-controller/main.go`. Most Debian records require a package utility, local privileged operation or native library path the current controller does not use: the app is a CGO-disabled Go process, persists JSON rather than SQLite, and does not invoke shell/mount/Perl utilities. The scanned Debian inventory in [stage11-debian-package-inventory.csv](../evidence/stage11-1/security/stage11-debian-package-inventory.csv) contains `perl-base` but not `perl-modules-5.40`, `libarchive-tar-perl`, `systemd`, or `systemd-homed`; [the package file-list check](../evidence/stage11-1/security/perl-module-filelist-check.md) shows `Archive/Tar.pm` in `perl-modules-5.40`. The final exact-image scan confirms the Perl record is present in `perl-base`, but the behavior described by the advisory still appears unrelated to the controller's current code path. It remains unsuppressed and requires follow-up as the base image/advisory evolves.

The Go findings had different exposure paths in the Stage 11 image. The final image uses Go 1.27.5, and both `govulncheck` and Trivy's Go module scan completed with zero Go findings. The Stage 11 static asset handler used `fs.FS` plus `io.Copy`, not `http.FileServer`, `ServeContent` or `ServeFile`, so the HTTP Range path appeared unreachable. The TLS/HTTP2 and ECH exposure questions were addressed by the toolchain update and final scan; the x509 finding was limited by current wiring to a locally configured certificate used by the local healthcheck client, and the server does not request client certificates.

The remaining 11 Debian CVEs are still marked vulnerable in Debian trixie or trixie-security: ncurses, three SQLite issues, systemd-homed, ACL, four util-linux issues, and Perl Archive::Tar. The exact current Debian tracker status and any fixes only available outside trixie are recorded in the evidence CSV. I did not take unstable/forky packages or remove base packages to force a lower scan count.

## Counts and gate effect

| Measure | Stage 11 report artifacts | Expected from the listed baseline after these corrections | Verified after correction |
| --- | ---: | ---: | ---: |
| AMD64 HIGH | 57 | 46 listed findings remain | 46 measured on final exact image |
| AMD64 CRITICAL | 0 | 0 in the baseline set | 0 measured on final exact image |
| ARM64 HIGH | 57 in the file named ARM64, but its metadata is AMD64 | Unknown; the ARM64 baseline report is invalid as architecture evidence | 46 measured on final exact image |
| ARM64 CRITICAL | 0 in the file named ARM64, but its metadata is AMD64 | Unknown | 0 measured on final exact image |

The final exact-image scans confirmed 46 HIGH package records on both architectures. The same 11 HIGH CVEs are present across both architectures, and Trivy lists no fixed versions for those records. The configured HIGH/CRITICAL threshold therefore remains unsatisfied and Gate D remains NO-GO. Any exception requires explicit owner risk acceptance; none is recorded. Resolving the Debian set may require future Debian fixes or a separately approved runtime-distribution change; no such change was made here.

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
| Exact AMD64 / ARM64 Linux build and scan | Passed on `8daee`; exact identities, policy results, and DB metadata are retained under `../evidence/stage11-1/image-scan-final-8daee58/`. |

The exact local commands and outcomes are recorded in [local-checks.md](../evidence/stage11-1/security/local-checks.md). The corrected image scanner is integrated and the final exact platform scans are recorded below. No native Wi-Fi/source/firewall, unsynchronized clock, hardware or lamp evidence is inferred from this workstream.

## Integration requirements — completed

1. Packaging assertions for the Go 1.27.5 builder and five reviewed Debian upgrades pass in the integrated 30-test packaging suite.
2. The exact multi-architecture OCI image built on Debian Linux; target-architecture apt package installs succeeded for AMD64 and ARM64.
3. Exact manifests were scanned independently after recursive index handling and per-platform layout isolation. Image architecture and config identity matched, and SBOM/provenance plus DB metadata were retained.
4. Final counts were reconciled: 46 HIGH findings on both platforms. This measured threshold failure keeps Gate D NO-GO and requires supported fixes or explicit owner disposition.

## Final integrated candidate scan results

Coordinator evidence from final candidate `8daee57846960dc84d6e6a4dd614b0ad30976c6b` supersedes the earlier expected-count table above. The exact multi-platform archive was scanned with Trivy 0.77.0 and vulnerability DB v2 updated `2026-12-12 13:08:19 UTC`; platform identities were verified against distinct OCI manifest/config digests. Both AMD64 and ARM64 have 46 HIGH, 58 MEDIUM, 68 LOW, 16 UNKNOWN and zero CRITICAL findings. The configured policy fails on HIGH findings; this is a measured policy result, not a scanner execution error.

The 46 HIGH records on each platform deduplicate to 11 CVEs: `CVE-2025-69720`, `CVE-2026-119373`, `CVE-2026-119374`, `CVE-2026-119379`, `CVE-2026-16742`, `CVE-2026-54369`, `CVE-2026-76642`, `CVE-2026-78408`, `CVE-2026-78409`, `CVE-2026-78410`, and `CVE-2026-9538`. Affected installed package families/versions include ncurses `6.5+20250216-2`, SQLite `3.46.1-7+deb13u2`, systemd/udev `257.13-1~deb13u1`, ACL `2.3.2-2+b1`, util-linux `2.41.5-0+deb13u1` (including login `1:4.16.0-2+really2.41.5-0+deb13u1`), and perl-base `5.40.1-6+deb13u1`. Trivy lists no fixed versions for these HIGH records. No findings were suppressed. No extra package was removed because residual findings are in Debian base/essential utility packages; the existing runtime-applicability review remains in `runtime-applicability.csv`. Do not infer low applicability as remediation or risk acceptance.

The final image has archive SHA-256 `4bffad13a933c3463dae7e86d51f22bf9c409e589c54aa7a66ac35c31a6ebf64`; AMD64 manifest/config `sha256:4034189d12357b075ec4c1d2f17c8c8309d2adb35acb68861807a2ae67dd8674` / `sha256:8400334c82687cb02bb8c6dd3c5032b77f58a034ac5eaad0f094edb0a67a327d`; ARM64 manifest/config `sha256:2609638d4058b7539edcf563ccd3cb1792d0aa183a27d06b594159d7f86a0308` / `sha256:0d9b7bea119b23c210d79da6eb61753d9534d8e13ec28d486e923587aaeb1070`. Per-platform reports, metadata, SBOM, provenance and hashes are in `evidence/stage11-1/image-scan-final-8daee58/`. Final Go scans found no Go vulnerabilities. The original Stage 11 ARM64-named report remains invalid historical evidence (C-37); C-37/C-38/C-39 scanner defects are corrected for current exact-image evidence. The 46 HIGH findings still require supported fixes or explicit owner risk disposition before release.
