# Stage 11.2 — Container Security Remediation and Residual Risk

**Status: Stage 11.2 COMPLETE for the approved RC3 candidate and defined non-hardware validation scope.** The exact AMD64 and ARM64 Distroless Static Debian 13 images passed the unchanged Trivy HIGH/CRITICAL policy with scanner-visible Debian package inventories and zero findings at every severity. The browser, hardened packaged runtime, HTTPS/authentication, persistence, trusted-proxy, clock-test and simulator-only network validation now have recorded results. The exact RC3 image identities and all prior candidate evidence are preserved.

Acceptance gates A–E remain **NO-GO**. C-35 remains **partial**; physical lamp Wi-Fi, protocol acknowledgement semantics, and physical lamp behavior remain unverified. Stage 12 is **GO to begin the independent re-audit** under the prepared execution plan, but no audit has been started. This status grants no gate, hardware, publication, or production approval.

## 1. Scope and candidate disposition

This report resumes the approved Stage 11.2 security assessment and records the owner-approved Distroless prototype.

| Candidate | Source | Exact scan outcome | Disposition |
| --- | --- | --- | --- |
| Debian-derived data-only scratch, 11.2.0-rc1 | b036d68a44b82cc9b8ef64493f23b9ae013677f3 | Trivy reported OS family “none”; it did not scan Debian packages from the embedded SPDX or .deb inputs. | Preserved as evidence, not accepted as scanner coverage. |
| Debian essential package closure, 11.2.0-rc2 | 8e9f19a5663c2548c912301b48dd53540e8a5c17 | Exact AMD64 and ARM64 images were recognized as Debian 13.8 with 62 OS packages. Each had 38 HIGH, 51 MEDIUM, 56 LOW, 9 UNKNOWN, and 0 CRITICAL findings. The unchanged policy failed. | Preserved; not accepted. No findings were suppressed. |
| Distroless Static Debian 13, 11.2.0-rc3 | e801e7317f529deeb7a394838575a44f3ba3fa4f | Exact AMD64 and ARM64 images were recognized as Debian 13.8 with six OS packages and two Go package records. Trivy found zero vulnerabilities at every severity on both platforms. | Owner-approved selected runtime; scan policy passes. Packaged runtime, browser, and simulator-only network validation completed with the limitations in Sections 5–7. |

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

The exact scan confirms vulnerability coverage for the six OS packages recognized in these images and the two Go records. It does not prove that no future or unlisted vulnerability exists. A future database update may change findings and must be applied before re-audit. A focused native AMD64 RC3 run explicitly set `TZ=Europe/Lisbon`; successful startup exercised the production `time.LoadLocation` path against the exact image's scanner-visible `tzdata` and `tzdata-legacy`. Both AMD64 and ARM64 SPDX 2.3 attestations list `usr/share/zoneinfo/Europe/Lisbon`. The unchanged Go suite covers deterministic DST calculations, but no packaged test crossed a DST boundary. The AMD64 packaged scenarios also exercised TLS, authentication, sessions, CSRF, persistence, healthchecks, and lamp-offline readiness; clock and network limits are recorded below.

## 5. Completed validation results and limits

Validation used the existing Debian VM `k7dev@192.168.1.82` (`k7-controller`, Debian 13.8, kernel `6.12.121+deb13-amd64`, Docker 29.10.2), the verified bundle repository and clean detached validation worktree. The candidate runtime source remained `e801e7317f529deeb7a394838575a44f3ba3fa4f`; no source changes were made during remote validation. The exact artifact identities are in Section 2; selected raw logs and their manifests are indexed in `evidence/stage11-2-final/linux-runtime/README.md`.

### Browser regression

- Linux Chromium passed all 12 desktop/mobile cases in each of two runs (24 successful case executions total).
- An earlier sign-in run timed out waiting for “Log out.” The timeout did not reproduce in the later two full runs. Its cause is unknown; no test timeout or acceptance criterion was changed.
- The QEMU ARM64 runtime login, a distinct check, exceeded the five-second harness deadline but succeeded within the 30-second diagnostic bound. Treat that as emulation/startup latency evidence, not proof of native ARM64 performance.

### Packaged runtime and security controls

- Native AMD64 and QEMU ARM64 containers ran as UID/GID 10001:10001 with a read-only root filesystem, all capabilities dropped, and no-new-privileges. Docker inspection and the executable healthcheck path were checked; the Distroless image was invoked directly without assuming a shell or OS utility.
- AMD64 standalone HTTPS, certificate/host validation, authentication, sessions, CSRF, controller status, lamp-offline readiness/liveness, healthcheck, graceful shutdown, and persisted configuration/schedule across container restart passed.
- The focused packaged timezone probe explicitly set the supported `TZ=Europe/Lisbon` variable and RC3 started successfully through production `time.LoadLocation`. Both platform SPDX attestations list `usr/share/zoneinfo/Europe/Lisbon`. The uncached Go suite covers timezone/DST calculations; no packaged DST boundary transition was induced.
- QEMU ARM64 HTTPS/status and authenticated login passed after a bounded startup wait. This is emulated ARM64 evidence; native ARM64 hardware was not available.
- A loopback trusted reverse proxy passed liveness checks while application authentication remained enabled. Unauthenticated and forged-identity requests returned 401; authentication and CSRF checks passed. The first temporary Go proxy helper had a harness defect (both `Director` and `Rewrite` configured); the corrected helper passed, without source changes.
- A newly created empty Docker named volume appeared mode 0755 after first-mount copy-up; persistent files were mode 0600. A preinitialized nonempty volume retained directory mode 0750 and files 0600. The observed 0755 directory was not group/other-writable; the test did not require a silent chmod/chown. Initialize volumes to UID/GID 10001 and mode 0750 as documented when that exact directory mode is desired.

### Supplemental timezone and startup probe

- The corrected one-shot probe used the exact native AMD64 RC3 manifest `sha256:2f484f4147c046c5a4fde697aaab2aa5a900d963b31944e260a31cb4383414b9` on Debian 13. It set `TZ=Europe/Lisbon`, bound the insecure-development HTTP server and lamp simulator address to loopback, used `/data` owned by UID/GID 10001 with mode 0750, and supplied a generated, temporary bootstrap secret as a read-only mode-0600 file owned by UID/GID 10001. The secret value was never logged and the file was removed after the run.
- The process ran as UID/GID 10001 with read-only root, all capabilities dropped, and no-new-privileges. The first liveness request arrived during startup and got connection refused; the second returned HTTP 200. Readiness returned HTTP 200 and `/usr/local/bin/k7-controller healthcheck` exited successfully. The process remained running with exit code 0 until the test stopped and removed its own container. This establishes that RC3 contains usable IANA timezone data and the supported timezone setting loads in the packaged application.
- Two preceding attempts were harness defects, not application defects. Attempt 1 omitted the required `ADMIN_PASSWORD_FILE`; the application failed closed with “administrator bootstrap secret is required for initial setup” and exited 1, as designed. Attempt 2 created a temporary secret but the harness performed a host-side `stat` as UID 1000 against a mode-0700 directory owned by UID 10001; it stopped before creating a container. The unused generated secret was removed without recording its value. The corrected third attempt passed. Selected failure logs are retained alongside the successful probe.
- Deterministic DST and schedule tests passed in the unchanged uncached Go suite. No live clock change, image rebuild, production code change, or packaged DST-boundary transition was performed. Packaged DST boundary behavior remains a limitation for independent Stage 12 review.

### Clock and network recovery

- Focused deterministic clock fault tests passed. Host `adjtimex` was queried read-only and returned synchronized status; the clock was not changed. The exact RC3 binary was not subjected to a genuine kernel clock fault.
- The documented simulator-only veth test passed route/source selection, management-network coexistence, interface/link loss and recovery, fallback-route blocking, final simulator reads, and cleanup. The exercised reconciliation schedule was zero-valued; recovery with a nonzero output was not demonstrated.
- The physical Wi-Fi interface and AP were not used; no physical lamp communication or command occurred. `wlp1s0` remained disconnected after cleanup.

### Reused evidence and infrastructure limits

No implementation or image inputs changed after the successful exact RC3 build and scans. The already-passing `make check`, uncached unit/race suites, packaging suite, exact-image scans, SPDX SBOM, and SLSA provenance therefore remain applicable to the same candidate; they were not redundantly rerun. The Stage 11.1 actual `STA_UNSYNC` event remains supporting evidence for its own candidate/kernel, not exact RC3 packaged clock-fault validation.

The VM address change followed a reboot: the known SSH host key matched the prior address, the boot journal recorded poweroff/reboot, and the initiating actor was not established. The prior SSH break coincided with that reboot; `.240` is historical and `.82` is current. Docker 29.10.2 responded during the final run and no daemon restart occurred. Earlier journal entries showed closed-stream and stopped-container healthcheck/exec errors; they may explain the reported Docker API slowness, but the cause was not conclusively established and the behavior did not recur. No Docker cache, image, volume, host setting, or infrastructure was removed or changed.

## 6. C-35 clock residual risk

C-35 remains **partial**. The RC3 packaged run passed deterministic clock tests and its host-clock query was read-only, but no genuine kernel clock invalidation was induced against RC3. Stage 11.1 evidence on the same Debian kernel observed a real packaged `STA_UNSYNC` transition, withheld time-dependent output without inventing an off command, and reconciled current desired output after recovery; it applies to that earlier binary and is supporting evidence only. The kernel masked attempts to set `STA_CLOCKERR`; genuine kernel-level `STA_CLOCKERR` and `adjtimex` query-failure transitions remain unverified. Injected test conditions are not kernel-level evidence. No clock capability, production bypass, or test-only runtime hook was added.

## 7. Findings, gates, risk disposition, and Stage 12 readiness

| Item | Status and disposition |
| --- | --- |
| Distroless RC3 vulnerability policy | **Pass for the exact scanned identities and recorded Trivy DB.** Both platforms exposed six Debian 13.8 OS packages and two Go records, with zero findings at every severity. No HIGH/CRITICAL was accepted on the owner's behalf. See Section 3 and the exact reports. |
| Data-only RC1 and Debian-closure RC2 | Preserved as historical candidates. RC1 did not establish OS-package scanner visibility. RC2 exposed 38 HIGH per architecture and failed policy; the CVE/package findings and Debian tracker review remain retained. They do not describe the selected RC3 image. |
| Linux Chromium | **Pass: 12/12 cases twice.** The earlier logout wait timeout did not recur; its cause is unknown. |
| Packaged runtime | **Pass with recorded limits.** Hardened AMD64 and QEMU ARM64 checks passed. QEMU login exceeded the five-second harness bound but succeeded within 30 seconds; that is not native ARM64 performance evidence. |
| Packaged timezone / DST | Exact AMD64 RC3 startup with explicit `TZ=Europe/Lisbon` passed through production `time.LoadLocation`; both platform SPDX attestations list `usr/share/zoneinfo/Europe/Lisbon`, Trivy recognizes the timezone packages, and deterministic source-level DST tests passed. No packaged DST boundary was induced. | Timezone data and supported configuration are verified. Independent Stage 12 review must assess the packaged DST-boundary gap before any later gate decision; it is not waived. |
| Authentication / TLS / proxy | **Pass for exercised scenarios.** Standalone HTTPS, certificate/host validation, sessions, CSRF, offline status, and trusted-proxy authentication/forged-identity cases passed. |
| Persistence / data directory | **Pass for exercised restart scenario.** Configuration and schedule persisted across restart. Empty named-volume copy-up produced mode 0755 with 0600 files; initialized 0750 volumes retained 0750. No group/other-writable path was observed. Follow deployment initialization instructions. |
| Network recovery | **Pass for simulator-only veth cases.** Route/source, link loss/recovery, fallback blocking, and cleanup passed; nonzero-schedule reconciliation and physical Wi-Fi remain unverified. |
| C-35 | **Partial.** Deterministic injected coverage passed; no genuine RC3 kernel invalidation or genuine kernel `STA_CLOCKERR`/query failure was demonstrated. |
| Unexpected origin tracking-ref advancement | **Attribution unresolved.** Local reflog records the 2026-12-12 20:18:35 UTC update from `01e2b935b5dcbd821efad8665cd416e6726d7145` to `8daee57846960dc84d6e6a4dd614b0ad30976c6b`, but not its actor or authorization. No remote GitHub operation was performed; external credential/provider audit logs would be needed. |
| Physical lamp Wi-Fi, ACK semantics, and lamp behavior | **Unverified.** No physical AP association or lamp command occurred; these remain owner-controlled hardware questions. |
| Acceptance gates A–E | **NO-GO.** Passing security scans and software/runtime tests does not satisfy all independent gate criteria. Gate A still requires independent review, lamp/ACK evidence where semantics require hardware, a written bench protocol, and separate authorization. |
| Stage 12 independent re-audit | **GO to begin the independent audit only.** A plan is prepared at `13-stage12-independent-audit-plan.md`; no Stage 12 session has started. The auditor recommends; only the owner may change gate decisions. |

No further runtime-architecture iteration is recommended without owner approval. Do not start physical testing, publish images, push Git changes, or deploy from this report.

## 8. Remote Git validation workflow and infrastructure recovery

The Mac is authoritative. The Debian VM now has the persistent repository `~/k7-validation-repo` and verified detached worktrees under `~/k7-validation-worktrees/`, established from complete-history bundles transferred over SSH. The current VM endpoint is `k7dev@192.168.1.82`; `.240` is historical. The final validation used a clean detached documentation worktree based on `c118ee1424313f462799f5cb5bce4142a702cf6d`, with runtime source at `e801e7317f529deeb7a394838575a44f3ba3fa4f`. `git fsck --full --strict` passed and both worktrees were clean after validation. The final evidence manifest and sidecar both verified on the VM; curated transferred artifacts are verified under `evidence/stage11-2-final/linux-runtime/README.md`.

The prior interrupted Codex task ended after a VM reboot and made no source changes; a later authorized full-access session completed the validation. The VM's final Docker status showed no active validation containers, no test veth namespace/link, and the physical Wi-Fi interface still disconnected. The repeatable bundle, checksum, fetch, detached-worktree and Codex-sandbox procedure is documented in `docs/docker-controller/remote-validation-workflow.md`. No GitHub push, force-push, remote revert, image publication, repository-setting change, extra VM, or Proxmox change occurred.
