# Stage 11.2 — Container Security Remediation and Residual Risk

**Status: SECURITY POLICY PASS; FINAL RUNTIME VALIDATION INCOMPLETE.** The owner approved a Distroless Static Debian 13 prototype. Trivy 0.77.0 scanned both exact platform images, identified their Debian package inventory, and reported zero vulnerabilities at every severity. This resolves the scanner-visibility issue of the preserved data-only image and meets the current HIGH/CRITICAL scan policy for this candidate. Mandatory packaged-runtime validation did not complete: the Debian VM Docker API became intermittently unresponsive and SSH later timed out. A full-access remote Codex validation session remains active; do not interrupt it. Stage 12 independent re-audit has not started, and acceptance gates A–E remain NO-GO pending complete validation and independent review.

## 1. Scope and candidate disposition

This report resumes the approved Stage 11.2 security assessment and records the owner-approved Distroless prototype.

| Candidate | Source | Exact scan outcome | Disposition |
| --- | --- | --- | --- |
| Debian-derived data-only scratch, 11.2.0-rc1 | b036d68a44b82cc9b8ef64493f23b9ae013677f3 | Trivy reported OS family “none”; it did not scan Debian packages from the embedded SPDX or .deb inputs. | Preserved as evidence, not accepted as scanner coverage. |
| Debian essential package closure, 11.2.0-rc2 | 8e9f19a5663c2548c912301b48dd53540e8a5c17 | Exact AMD64 and ARM64 images were recognized as Debian 13.8 with 62 OS packages. Each had 38 HIGH, 51 MEDIUM, 56 LOW, 9 UNKNOWN, and 0 CRITICAL findings. The unchanged policy failed. | Preserved; not accepted. No findings were suppressed. |
| Distroless Static Debian 13, 11.2.0-rc3 | e801e7317f529deeb7a394838575a44f3ba3fa4f | Exact AMD64 and ARM64 images were recognized as Debian 13.8 with six OS packages and two Go package records. Trivy found zero vulnerabilities at every severity on both platforms. | Owner-approved prototype; scan policy passes. Packaged runtime, browser, clock, and network validation is incomplete. |

No Debian unstable packages, custom security patches, scanner suppressions, or weakened policies were used. The pinned Distroless base is the official multi-architecture image gcr.io/distroless/static-debian13:nonroot at index digest sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5. Its AMD64 manifest is sha256:89e00a7e78df216bcbf495e7f43135f03ddbd3e98024a4104731872d6c8cf3c6; its ARM64/v8 manifest is sha256:1bc76f0b74a48a40fc9856f2d412d6dded9c796c5bd36d7a3f4381f24b5f6bd3.

The controller remains a statically compiled CGO-disabled Go application. The prototype retains the application binary, shared UI and preset assets, license notices, UID/GID 10001, and /data volume. It uses no shell or package manager in the final image. The existing Compose controls remain read-only root filesystem, all capabilities dropped, no-new-privileges, persistent /data, and an exec-form healthcheck. No application Go or shared UI code changed for this prototype.

## 2. Exact image identities and evidence

The multi-architecture OCI archive is approximately 9.4 MB with SHA-256 3a5983154121ffe50b6b757d08d5fc41a47b6993cdbb1ff83e9d23ad19378b63. The raw OCI index.json SHA-256 is ab626f7ae3e0608a9deb70d7d717d6ec96a44ea3ee1ee8ec1775f7fcdeefebd9. Its nested platform index digest is sha256:11901e8c4c7510b19d9643c3ae218103a2c657eab1ccfccd5ee219b67ef1f795.

| Platform | Manifest digest | Config/image digest |
| --- | --- | --- |
| AMD64 | sha256:2f484f4147c046c5a4fde697aaab2aa5a900d963b31944e260a31cb4383414b9 | sha256:f507ddf085bcf6035231ab19ee58c2e566f9c965cd217a3e7f2eef9b1cbf46bf |
| ARM64 | sha256:a96b8f8cbd7bbfd37e1637bea7d6ae1f8e859dbc433e83bcb663595f44f71d02 | sha256:075d8185d533b6db25054614bef64d385897afab90377f09494d28a677d29b02 |

The build was version 11.2.0-rc3, source revision e801e7317f529deeb7a394838575a44f3ba3fa4f, and source date 2026-12-12T23:34:53Z. BuildKit 0.35.1 emitted per-platform SPDX 2.3 and SLSA provenance attestations. Syft 1.57.2 recorded nine package entries and 946 file entries per platform. The SPDX subjects were checked against the exact platform manifest digests. Provenance records the source revision, build definition, version, and source date. Raw indexes, attestations, README, hashes, and exact Trivy reports are committed under reports/audit/evidence/stage11-2-final/.

The native AMD64 VM image inspection reported size 20,337,560 bytes and UID/GID 10001:10001. The Stage 11.1 AMD64 image inspection reported 167,722,547 bytes using Docker image inspection. The Debian essential closure OCI archive was 99,145,728 bytes; the data-only archive was 7,750,656 bytes. OCI archive sizes and Docker image-inspection sizes are different measurements and are not compared as if equivalent. An exact ARM64 Docker image-inspection size has not yet been recorded.

## 3. Exact-image vulnerability scan

The project image-scan wrapper scanned the exact OCI archive on the existing Debian VM using Trivy 0.77.0. The v2 vulnerability database had update timestamp 2026-12-12 13:08:19 UTC; scans completed around 2026-12-12 23:38:59 UTC. The database update command exited successfully. Both exact-image reports identify Debian 13.8 and include six Debian OS packages plus two Go package records:

- base-files 13.8+deb13u8
- ca-certificates 20250419+deb13u1
- media-types 13.0.0
- netbase 6.5
- tzdata 2026f-0+deb13u1
- tzdata-legacy 2026f-0+deb13u1

AMD64 and ARM64 each report zero CRITICAL, HIGH, MEDIUM, LOW, and UNKNOWN vulnerabilities. No residual HIGH or CRITICAL was accepted on the owner's behalf; none was reported by this scan. This result is limited to the packages and vulnerability data known to that Trivy database at its recorded update time. Re-scan exact final identities with a current database during Stage 12.

| Evidence | SHA-256 |
| --- | --- |
| AMD64 Trivy JSON | 33d7ff4b057bd4845baaf228291dff3199f2aac24faff83f0e5f24d2059c2ed2 |
| ARM64 Trivy JSON | dc29f60dd90ecc98fed8b32c2fec25f9601f724d510b01e9f349a89eba66d9f1 |
| Wrapper metadata | 6faf12e59f365ec291f669df8b98ab70f4bc1ec62c26315876954f9a509729d7 |

The exact image scan, rather than a synthetic package fixture, established scanner visibility. BuildKit's SBOM and the Debian package records detected by Trivy independently show the shipped base packages. No dpkg metadata was fabricated. The earlier data-only SBOM scans remain preserved but are not represented as vulnerability coverage.

## 4. Runtime and alternative assessment

The prototype removes the broad Debian essential closure that retained 38 HIGH findings per platform. Compared with that closure, Distroless Static retains a small authentic Debian package set that the exact-image scanner recognizes, while the application uses the same static Go executable and approved UI/assets. Compared with the data-only scratch candidate, it provides machine-recognized package inventory rather than an OS-family-none scan. It also avoids adding a package manager, shell, or custom-patched system libraries to the runtime.

The exact scan confirms vulnerability coverage for the six OS packages recognized in these images and the two Go records. It does not prove that no future or unlisted vulnerability exists. A future database update may change findings and must be applied before re-audit. The candidate must still demonstrate TLS, timezone/DST, Linux adjtimex, authenticated API behavior, persistence, healthcheck, and recovery in its packaged form.

## 5. Validation results and limits

### Completed

- Distroless packaging regression tests passed all 30 cases.
- Mac make check passed formatting, vet, Go tests, packaging tests, and build.
- Fresh uncached unit and race suites passed across 15 Go packages; the reported run covered 581 tests in each suite. internal/contracts has no tests.
- AMD64 and ARM64 OCI build passed with SPDX SBOM and SLSA provenance.
- Exact AMD64 and ARM64 scans passed the unchanged HIGH/CRITICAL policy and reported no vulnerabilities at any severity.
- The image was loaded on the Debian VM; image inspection reported UID/GID 10001:10001.
- A bounded foreground run of the exact AMD64 image under UID/GID 10001, read-only root, dropped capabilities, and no-new-privileges remained running for 15 seconds and ended only when the timeout removed it. This establishes process survival under those controls, not service readiness or full runtime behavior.
- The repository/workflow preparation is complete as described in Section 8.

### Incomplete or blocked

- A remote Linux run against an earlier source mirror lacked Git metadata, so its packaging test's Git-ignore check failed. The Linux unit and race suites passed. A dedicated bundle-based Git repository and detached worktree were then created, but the currently active full-access validation session has not yet reported a complete rerun from that worktree.
- The remote Chromium run first lacked Playwright browser binaries. A later run executed but timed out waiting for the authenticated “Log out” button. This result is unresolved and must not be reported as a pass. Stage 11.1 had passed all 12 Linux Chromium cases on unchanged controller/shared-UI code; that evidence is relevant to unchanged code but does not erase the current failed rerun.
- HTTPS endpoints, authentication/session/CSRF, application healthcheck, persistent configuration and schedules across restart, and QEMU ARM64 runtime behavior have not been confirmed against the exact RC3 container.
- The Compose exec-form healthcheck is appropriate for the shell-free Distroless image. A CLI test that attempted shell-style healthcheck syntax is not valid evidence for this image.
- The VM Docker API became intermittently slow and SSH connections to port 22 later timed out. At the last responsive Docker process check no k7s112 task containers were listed; the state after the subsequent active run attempt is unknown. The remote validation session remains active and must not be interrupted. No Docker daemon restart, host configuration change, or cleanup of existing validation directories/evidence was performed.
- A separate, non-authoritative Mac Docker Desktop preflight loaded the exact ARM64 image and confirmed UID/GID 10001:10001 and the executable entrypoint. Its first startup failure was traced to the test secrets-volume directory owner and corrected. The next startup failed the data-directory write probe with ENOSPC. Docker Desktop reported its 7.8 GB VM filesystem at 100% (0 bytes available), with a 6.383 GB build cache. No cache prune was attempted. Only the test container, network, and two test volumes created for this preflight were removed; the exact image remains loaded. This is an environment-blocked supplemental probe, not Linux acceptance evidence.
- Simulator-only veth routing, link recovery, fallback-route blocking, and reconciliation passed on Stage 11.1. Exact RC3 network/recovery validation remains pending.
- The VM host's read-only adjtimex query returned status 0. That is not packaged-controller clock validation.

## 6. C-35 clock residual risk

Stage 11.1's packaged non-root container observed a genuine STA_UNSYNC transition on kernel 6.12.121+deb13-amd64, withheld time-dependent output without inventing an off command, then reconciled current desired output after recovery. The kernel masked STA_CLOCKERR; genuine query-failure validation also remains unavailable at kernel level. Deterministic injected tests cover STA_CLOCKERR, adjtimex query failure, invalid startup time, clock recovery, suppression, and current-state reconciliation without replaying missed transitions. The RC3 packaged clock behavior has not been validated. C-35 remains **partial**; injected conditions are not kernel-level evidence.

## 7. Findings, gates, and Stage 12 readiness

| Item | Status |
| --- | --- |
| Distroless RC3 vulnerability policy | **Pass for the exact scanned identities and recorded Trivy database.** Zero vulnerabilities at every reported severity on both platforms; package visibility confirmed. |
| Distroless packaged runtime | **Incomplete.** HTTPS/authentication, health/readiness, persistence/restart, QEMU ARM64, clock, and exact-image network recovery remain to be verified. |
| Linux Chromium | **Unresolved.** Latest rerun timed out after sign-in; Stage 11.1 passed on unchanged application/UI source. |
| C-35 | **Partial.** Genuine STA_UNSYNC evidence only; RC3 clock behavior and genuine STA_CLOCKERR/query failure remain unverified. |
| Unexpected origin tracking-ref advancement | **Unresolved attribution.** Local reflog records update by push at 2026-12-12 20:18:35 UTC from 01e2b935b5dcbd821efad8665cd416e6726d7145 to 8daee57846960dc84d6e6a4dd614b0ad30976c6b, but not the actor or authorization. No remote Git action was performed; provider/credential audit logs are needed. |
| Physical Wi-Fi/lamp and ACK behavior | **Unverified.** No physical AP association or lamp command occurred. |
| Acceptance gates A–E | **NO-GO.** A scan-policy pass alone does not satisfy the gates. |
| Stage 12 independent re-audit | **Not ready to start.** Finish and review the outstanding exact-runtime and browser validation first. |

The approved scanner-policy objective is met by the Distroless prototype. No further runtime architecture iteration is recommended without owner approval. Complete the remaining RC3 validation, refresh and rerun exact-image scans with the current database, then prepare the evidence bundle for Stage 12 independent audit. Do not start Stage 12 automatically.

No image was published. No GitHub push, force-push, remote revert, or repository-setting change occurred. No additional VM was provisioned and no Proxmox configuration was changed. No physical lamp access or commands occurred.

## 8. Remote Git validation workflow

The Debian VM now has a dedicated repository at ~/k7-validation-repo created from a verified bundle transferred from the authoritative Mac repository. The transferred bundle SHA-256 was 3da4357ce24360eccf1dfbaac5c82e71cd215165482f344d70c734717be33ee4. The bundle was verified on the VM, git fsck --full --strict passed, and the branch checkout and a detached worktree were clean at e801e7317f529deeb7a394838575a44f3ba3fa4f. The detached worktree path is ~/k7-validation-worktrees/stage11-2-distroless-e801e73.

The repeatable bundle, checksum, fetch, detached-worktree, and Codex sandbox procedure is documented in docs/docker-controller/remote-validation-workflow.md. The documentation and exact RC3 scan/attestation files are committed locally. Subsequent commits should be synchronized only after the current active validation finishes; leave existing remote worktrees and evidence intact. The Mac remains authoritative, and the VM repository has no GitHub remote push workflow.
