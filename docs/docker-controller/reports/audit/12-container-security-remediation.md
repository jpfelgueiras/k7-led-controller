# Stage 11.2 — Container Security Remediation and Residual Risk

**Disposition: NO-GO.** The owner approved a Debian-derived minimal runtime. The data-only runtime produced no credible OS-package scan result, so it was preserved but not accepted. The replacement candidate retains a genuine Debian package database and full package payloads. Trivy sees those packages, and the unchanged policy fails: each architecture has 38 HIGH and 0 CRITICAL findings. No findings were suppressed and no policy was changed. Do not start Stage 12 independent re-audit until the owner resolves the HIGH findings.

## 1. Scope and preserved evidence

This work resumes from the approved Option 1 selection. The data-only candidate remains committed at `b036d68a44b82cc9b8ef64493f23b9ae013677f3`; its evidence is retained under `evidence/stage11-2-final/image-scan/`. Its exact-image Trivy result was OS family `none` with Go-binary results only. Trivy also recognized the embedded SPDX as a document but reported OS family `none` and no package findings. Scans of the `.deb` files likewise did not provide package vulnerability results. These zero-result scans are **not** counted as zero OS vulnerabilities or as policy acceptance.

The current candidate is source commit `8e9f19a5663c2548c912301b48dd53540e8a5c17`, built as `11.2.0-rc2` for `linux/amd64` and `linux/arm64` from Debian snapshot `20261212T000000Z`. It uses pinned `mmdebstrap` 1.5.7-1+deb13u1, `arch-test` 0.22-1, and direct roots `ca-certificates=20250419+deb13u1`, `dpkg=1.22.22`, and `tzdata=2026f-0+deb13u1`. A `custom` bootstrap attempt failed because the target lacked dpkg before mmdebstrap's essential-package installation. The tested implementation therefore uses the authentic `essential` package variant; it copies the complete configured root filesystem, package payloads and genuine dpkg status database. It does not fabricate package records or selectively delete dpkg metadata.

Stage 11.1 reports and evidence remain unchanged. The earlier origin tracking-ref investigation also remains unresolved: the local reflog records `origin/feature/docker-controller` changing from `01e2b935b5dcbd821efad8665cd416e6726d7145` to `8daee57846960dc84d6e6a4dd614b0ad30976c6b` at `2026-12-12 20:18:35 +0000` with message `update by push`. Local HEAD history shows the merge at 19:48 and later documentation commits, but no process/actor attribution. The local tracking ref at the initial Stage 11.2 checkpoint was `b49bab9858b244ab5c5b470cae22231829c54087`; no fetch, push, force-push, remote revert or repository-setting change was performed here. No agent execution records or host audit/process logs are available, so authorization remains indeterminate; external Git-provider/credential logs are required for attribution.

## 2. Exact candidate identities and evidence

The OCI archive is 99,145,728 bytes with SHA-256 `4c5b7a1ff9330c2dd4af4a645fdd588b264ff488b38f0f12fa286d8fefbab160`. Its `index.json` SHA-256 is `26ff2c78f3e00c7721e77d88445bcbf38016e6369b89e01592cd95bd2018ded7`; the nested image-index digest is `sha256:577583f5391ff62f4499c9024936846e1b6db1a3691258af275c3b22a0b13b8c`.

| Platform | Manifest digest | Config/image digest |
| --- | --- | --- |
| AMD64 | `sha256:fea56cb038c65d1e48c288e53627383dc4817768220fd9cf1690ed60414d8e23` | `sha256:dc26ea03140492aa521ed63853235f0c95a78c01f4781840a438137fbdb1e93a` |
| ARM64 | `sha256:f4820c7eb697ceecd1b5e39d598f79b77d11afc7d68eea80200e5f59e4e72dd9` | `sha256:2ebb43d5257f4c6904d101a7992d96b8a5783bb7a8d5645b9d8f4a6ef15c0f57` |

The build emitted per-platform SPDX 2.3 and SLSA provenance attestations (BuildKit/Syft v1.13.0). Each SPDX inventory contains 68 package records and 3,825 file records. The attestations and their raw hashes are retained in `evidence/stage11-2-final/essential-image-scan/attestations/`. The Trivy reports, wrapper metadata and package inventories are retained beside them. Attestation SHA-256 values:

| Evidence | SHA-256 |
| --- | --- |
| AMD64 Trivy JSON | `bc59d9ef6c0a4c8343953e800e0e00a91492b289e45468513125022192c589ee` |
| ARM64 Trivy JSON | `c70644558e3c5b197a18b71a6748e1dc8a9436bf2f4845aa834992f47efdf1f0` |
| Scan metadata | `879034feced898fec2280d344ad1355d22cd76eff64eea172376f6dafb041566` |
| AMD64 62-package inventory | `7228b273c7042e6c0b72e66906ac9cb9566cbcec419c1597f809a74f1681d22e` |
| ARM64 62-package inventory | `c7b7b8dd86571ef27cd1700aad3b259f2e20c5db58de8a3e4075a5d941ae6302` |
| AMD64 SPDX attestation | `b6441e6d2fb568f242f8002dc43f22db7099b6d155cf89b0a70a29dcf3b8c9dd` |
| AMD64 provenance attestation | `fad1ab0dd31c3f7add2e6c3841fae73757cb2d52d23e26f8109538bc4dd6dd01` |
| ARM64 SPDX attestation | `63773d3e080c50c36c85b180ba1e8e50f81897eff4e3349b5ee5908236126ba2` |
| ARM64 provenance attestation | `fb51572c4ed908d6c9e48ea4fa17675ad1cd59d3107113ef5827c06d110d4ed1` |

Trivy 0.77.0 scanned the exact platform manifests on the existing Debian 13 VM. The DB was v2, last updated `2026-12-12 13:08:19 UTC`; scans ran at approximately 23:13 UTC. The scanner identified Debian 13.8 and 62 OS packages on each platform, plus two Go package records and zero Go vulnerabilities. Both reports failed the existing HIGH/CRITICAL policy.

The VM's Docker 29.10.2 image inspection reported candidate platform sizes of 171,165,473 bytes AMD64 and 46,991,638 bytes ARM64. Stage 11.1 inspection reported 167,722,547 and 200,122,635 bytes respectively. The Stage 11.2 OCI archive size is 99,145,728 bytes. Because the candidate was imported as a multi-architecture OCI index and the ARM64 inspection size differs substantially from the earlier single-platform image measurement, these per-platform `Size` values are recorded as reported but are not used to claim a like-for-like size reduction. The committed data-only `11.2.0-rc1` archive was 7,750,656 bytes; it is not an accepted replacement.

## 3. Vulnerability findings and package-level disposition

Each exact platform scan found **38 HIGH, 51 MEDIUM, 56 LOW, 9 UNKNOWN, 0 CRITICAL**. The 38 HIGH records reduce to 11 CVEs across 15 unique Debian binary packages. Every HIGH record had an empty `FixedVersion` in Trivy's report. The packages are from the pinned Debian 13 snapshot and include direct roots and their essential/transitive Debian dependencies; none of the HIGH packages is a direct runtime root. Versions below were identical on AMD64 and ARM64.

| CVE / severity | Affected package(s) and installed version | Fixed version reported | Runtime relevance, removability and recommended handling |
| --- | --- | --- | --- |
| CVE-2025-69720 / HIGH | `libtinfo6`, `ncurses-base`, `ncurses-bin` `6.5+20250216-2` | None | Terminal database and ncurses components are not used by the static Go controller. They are present in Debian's essential closure. The controller does not invoke a shell or terminal utility in its normal operation; exposure is reduced by UID 10001, zero capabilities, read-only root and no-new-privileges. No safe smaller package closure was produced. Keep visible; update from Debian when fixed or pursue an owner-approved runtime design change. |
| CVE-2026-119373 / HIGH | `libsqlite3-0` `3.46.1-7+deb13u2` | None | The app uses JSON persistence and has no SQLite or CGO calls. The library remains in the selected Debian closure. No tested package-level removal is available. |
| CVE-2026-119374 / HIGH | `libsqlite3-0` `3.46.1-7+deb13u2` | None | Same package assessment as CVE-2026-119373; SQLite database/index processing is not part of controller behavior. Keep reported pending a Debian fix or approved closure redesign. |
| CVE-2026-119379 / HIGH | `libsqlite3-0` `3.46.1-7+deb13u2` | None | Same package assessment as CVE-2026-119373; no SQLite path exists in the app. Keep reported pending a Debian fix or approved closure redesign. |
| CVE-2026-16742 / HIGH | `libsystemd0`, `libudev1` `257.13-1~deb13u1` | None | The app does not use systemd/udev APIs or run systemd-homed. These libraries are package-closure contents, not application dependencies. This reduces likely reachability but does not clear a HIGH finding. |
| CVE-2026-54369 / HIGH | `libacl1` `2.3.2-2+b1` | None | The controller does not call ACL APIs; the package is present through the Debian base closure. Zero capabilities and non-root execution reduce privileged paths. No tested safe removal from the authentic closure. |
| CVE-2026-76642 / HIGH | `bsdutils`, `libblkid1`, `liblastlog2-2`, `libmount1`, `libsmartcols1`, `libuuid1`, `util-linux` `1:2.41.5-0+deb13u1` | None | The app does not invoke util-linux tools. Mount/namespace utilities are not part of its command flow; the container has zero capabilities and no-new-privileges. Their files remain in the image, so findings stay visible and unresolved. |
| CVE-2026-78408 / HIGH | Same seven util-linux packages and versions as CVE-2026-76642 | None | Same package and reachability assessment as CVE-2026-76642. No safe removal was demonstrated within this authentic closure. |
| CVE-2026-78409 / HIGH | Same seven util-linux packages and versions as CVE-2026-76642 | None | Same package assessment. Do not use the Stage 11.1 kernel observation as general mitigation; host kernels vary. Keep visible and unresolved. |
| CVE-2026-78410 / HIGH | Same seven util-linux packages and versions as CVE-2026-76642 | None | Same package assessment. Container hardening lowers likely exploitability but does not satisfy the scanner policy. |
| CVE-2026-9538 / HIGH | `perl-base` `5.40.1-6+deb13u1` | None | Trivy maps this Perl `Archive::Tar` finding to perl-base. Prior file-list evidence placed `Archive/Tar.pm` in the absent `perl-modules-5.40` package, so applicability is uncertain; `perl-base` itself is present. Keep the finding visible pending Debian clarification or a fixed version. |

The affected components are not needed by the controller's Go code, which is CGO-disabled, uses JSON persistence and Go TLS, and has no `os/exec` path. However, the selected Debian essential closure includes their complete package payloads. Reachability analysis and container hardening are not accepted as a disposition for these HIGHs. The exact JSON remains the authority for package mapping; full 62-package inventories are in `runtime-packages-amd64.txt` and `runtime-packages-arm64.txt`.

A read-only follow-up checked Debian's Security Tracker at **2026-12-12 23:23:50 UTC**. The remote check used authenticated Codex CLI 0.177.4 in an ephemeral read-only `exec`; it changed no source, Docker resource, network setting, clock or Git ref. I independently fetched and parsed the same official Debian CVE pages from the Mac at **2026-12-12 23:26:03 UTC** and confirmed the `trixie` statuses and `unstable` fix rows. The tracker still marks all listed issues vulnerable in `trixie`; no fixed version for Debian 13 was published on the pages checked. It lists fixes in `unstable`: ncurses `6.6+20251231-1`; SQLite `3.54.1-1`; systemd `261.2-1`; ACL `2.4.0-1`; util-linux `2.42.3-1` for CVE-2026-76642, CVE-2026-78409 and CVE-2026-78410, and `2.42.4-1` for CVE-2026-78408; Perl `5.42.3-1`. The tracker marks CVE-2025-69720 and CVE-2026-16742 `<no-dsa>` as minor issues while still listing trixie as vulnerable. Unstable fixes are not Debian 13 fixes and are not an approved runtime update. The full CVE-to-tracker mapping and official source links are in `debian-tracker-review.md` (SHA-256 `6671000c31930bffd6ee4e1b29559376abb05b2cd55edad5de4b290d18b44d10`).

## 4. Runtime options and recommendation

The exact-image scans of the complete Debian closure demonstrate scanner visibility: Trivy detects Debian 13.8 and all 62 OS packages from the genuine dpkg database. This is stronger evidence than the data-only scratch approach, but it does not meet the security acceptance threshold. The tested `mmdebstrap --variant=custom` path could not bootstrap because the target lacked a dpkg executable at the point it configured essential packages. The completed implementation therefore retains a larger essential closure than intended.

The current package payloads are complete and their metadata is authentic; removing dpkg records or binaries selectively would misrepresent the image and is prohibited. The direct application needs are the controller binary/assets, CA trust and IANA zone data. The wider package set is imposed by the tested Debian essential bootstrap and its dependency closure. Neither Trivy's 13:08 database nor the later tracker review showed a Debian 13 fixed version for these findings, so refreshing the same pinned snapshot is not presently evidenced as a fix. Re-scan a future Debian 13 snapshot when it contains updated packages.

Recommended next step for owner decision: keep this candidate and the data-only candidate as evidence, retain the policy, and do not accept the remaining HIGHs. Either wait for Debian fixes and rerun exact-image scans, or authorize a new, bounded implementation study of a genuinely smaller Debian package closure that preserves full payloads and package metadata. The previous custom bootstrap failure is the current blocker for that route. Distroless Debian 13 remains an alternative only after explicit owner approval; no runtime architecture switch was made. Do not proceed to Stage 12 until the selected runtime candidate passes the unchanged policy.

## 5. Validation results and limits

Completed for the current source candidate:

- `make check`: formatting, vet, Go tests, all 30 packaging regression tests, and build passed.
- Fresh uncached `go test -count=1 ./...` and `go test -race -count=1 ./...` passed across 15 Go packages; `internal/contracts` has no tests.
- AMD64 and ARM64 OCI builds passed with BuildKit SPDX and SLSA provenance.
- Exact AMD64 and ARM64 scans completed and detected the authentic Debian package database; both failed policy as reported above.
- The OCI was loaded on the existing VM. Docker inspection reported UID/GID `10001:10001` on both platform images.

Not performed after the runtime change: Linux Chromium browser suite, native AMD64 application runtime tests, QEMU ARM64 runtime tests, auth/HTTPS/session/CSRF checks against the image, healthcheck, persistence/restart, packaged adjtimex tests, and simulator-only network/recovery tests. The security policy failure blocks treating the image as a final candidate. Stage 11.1 application/browser and simulated-network evidence applies only where code is unchanged and does not validate this changed package closure. No physical Wi-Fi or lamp activity occurred.

### C-35 clock residual risk

Stage 11.1's packaged non-root container observed a genuine `STA_UNSYNC` transition on kernel `6.12.121+deb13-amd64`, withheld time-dependent output without inventing an off command, then reconciled current desired output after recovery. The kernel masked `STA_CLOCKERR`; that condition and genuine `adjtimex` query failure remain unverified at kernel level. Deterministic injected tests cover `STA_CLOCKERR`, query failure, invalid startup time, clock recovery, suppression and current-state reconciliation without replaying missed transitions. No new packaged clock test was run on this candidate. C-35 remains **partial**; injected conditions are not kernel-level evidence.

## 6. Findings, gates and owner action

| Item | Status |
| --- | --- |
| C-04 / C-25–C-31 container vulnerability policy | **Open, blocking.** 38 HIGH / 0 CRITICAL on each exact platform image. No residual HIGH accepted. |
| Debian-derived runtime implementation | **Implemented but not accepted.** Authentic 62-package closure and dpkg database are scanner-visible; intended smaller closure not achieved. |
| Data-only scratch candidate | **Preserved, not accepted.** Exact-image Trivy did not detect Debian OS packages; zero findings are not a security disposition. |
| C-35 | **Partial.** Genuine `STA_UNSYNC` only; no genuine `STA_CLOCKERR` or query-failure validation. |
| Unexpected origin tracking-ref advancement | **Unresolved attribution.** Reflog records `update by push`, not actor or authorization. No remote action taken. |
| Physical Wi-Fi/lamp and ACK behavior | **Unverified.** No physical AP association or lamp command occurred. |
| Acceptance gates A–E | **NO-GO.** Stage 12 independent re-audit is not ready to begin. |

No image was published. No Git changes were pushed. No additional VM was provisioned and no Proxmox configuration was changed. The Stage 11.1 evidence remains intact. This report does not accept residual vulnerabilities on the owner's behalf; owner approval is required for any further material runtime architecture change or security exception.
