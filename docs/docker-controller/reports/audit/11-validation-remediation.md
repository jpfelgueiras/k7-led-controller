# Stage 11.1 — Validation Remediation and Execution Report

**Recommendation: NO-GO for Stage 12 independent re-audit.** Stage 12 was not performed. Gates A–E remain closed. The final candidate passes its requested software, race, browser, image-build, exact-image identity, container, clock, and simulator-only virtual-network checks. Both final images have 46 HIGH findings and fail the current vulnerability policy. Physical lamp behavior remains unverified.

## Candidates and provenance

- Historical Stage 11 runtime candidate: `71bffdc4400a2fd7060f97be1631d573218cc884`.
- Final Stage 11.1 runtime and validation-tools candidate: `8daee57846960dc84d6e6a4dd614b0ad30976c6b` on `feature/docker-controller`.
- Stage 11 documentation/evidence commit: `a019e71ce12cc713bc2e3b28d5f1bd416c535615`.
- Workstream commits: race reliability `581e1b79a48fed7174b69ff9c562a319f56f053f`; image security `0c19a9dd1ae8bfe18d203716375194583f533a41`; image scanning `74bec3a661f99fd63853ff29e7ca0565eb17b108`; nested-index handling `74aa2afa7a0d6fa95bea8801c6f294242add5a3e`; platform isolation `367b3f669246e9e10a6873c58f6577f4a27d90ac`.
- Runtime distribution remains the approved Debian 13.8 base. The Go builder is pinned to Go 1.27.5. No production architecture or lamp protocol command was changed in the Stage 11.1 scanner workstreams.
- The original Stage 11 report remains historical evidence and has not been rewritten. No image was published, no release was created, and no independent re-audit was performed. The validation coordinator did not push. The local remote-tracking reflog records `origin/feature/docker-controller` updated by push at 2026-12-12 20:18 UTC from `01e2b935b5dcbd821efad8665cd416e6726d7145` to `8daee57846960dc84d6e6a4dd614b0ad30976c6b`; the actor/source is unknown.

## Infrastructure and safety boundary

The owner reported two Proxmox migrations and completed Wi-Fi passthrough. Read-only inspection confirmed Debian 13.8, standard kernel `6.12.121+deb13-amd64`, Docker `29.10.2`, 4 vCPUs, synchronized chrony, and successful `git fsck --full`. Management stayed on `eth0` at `192.168.1.240/24`, default gateway `192.168.1.1`. RTL8821CE `[10ec:c821]` is bound to `rtw_8821ce`; `wlp1s0` remained disconnected. The owner reported that AP `K7_Pro54538` was visible. The validation agent did not scan, associate, probe, or transmit to the AP or lamp. Evidence for the infrastructure transitions is in the execution register and `evidence/stage11-1/post-passthrough-recheck.log`.

All app and network validation used a loopback or namespace simulator. Temporary veth, namespace, relay, container, and nftables state was removed after each run. SSH stayed on management Ethernet, the management route remained intact, and no Proxmox host networking or clock was changed. Production containers received no added capabilities.

## Final source, race and browser results

| Check | Result | Evidence / qualification |
| --- | --- | --- |
| `umask 077; GOMAXPROCS=4 make check` | **PASS** | Go vet, Go tests, all 30 packaging tests, and controller build passed on `8daee`. Binary revision matched candidate. |
| `GOMAXPROCS=4 go test -count=1 ./...` | **PASS** | Fresh uncached Linux unit suite; all packages passed. |
| `GOMAXPROCS=4 go test -race -count=1 ./...` | **PASS** | Fresh uncached Linux full race suite; all packages passed. |
| Corrected app and consumer race tests, count 5 each | **PASS** | Both targets passed five repetitions on final candidate. Original Stage 11 failures were harness ordering/deadline issues; production code, PBKDF2 work factor, authentication budget, and one-second responsiveness assertions were unchanged. |
| Linux Chromium Playwright | **PASS, 12/12** | Final candidate, desktop/mobile cases. Includes local schedule editing, authentication, offline output, Preview cancellation, pending output, and logout. |
| Interrupted post-migration race command | **Not counted** | The pre-migration run ended after only `cmd/k7-controller` passed, with no reported failure. A first retry used the wrong working directory and stopped before running tests. The corrected uncached run passed; see execution register. |

## Image build, identity, SBOM, provenance and vulnerability scans

`make image-oci` succeeded from the clean final candidate for AMD64 and ARM64, with BuildKit SBOM and provenance attestations. Archive SHA-256: `4bffad13a933c3463dae7e86d51f22bf9c409e589c54aa7a66ac35c31a6ebf64`. Buildx manifest-list digest: `sha256:55617ad8072d37c49735b0a029a4e9a5cbdc798d2d9660718c049cec71dc281e`; OCI `index.json` SHA-256: `6d3f5ca98ef951a4abda46df83f9ab279bbe3bc717a21347ad59dc873770231d`.

| Platform | Manifest digest | Config/image ID |
| --- | --- | --- |
| AMD64 | `sha256:4034189d12357b075ec4c1d2f17c8c8309d2adb35acb68861807a2ae67dd8674` | `sha256:8400334c82687cb02bb8c6dd3c5032b77f58a034ac5eaad0f094edb0a67a327d` |
| ARM64 | `sha256:2609638d4058b7539edcf563ccd3cb1792d0aa183a27d06b594159d7f86a0308` | `sha256:0d9b7bea119b23c210d79da6eb61753d9534d8e13ec28d486e923587aaeb1070` |

Docker-loaded images were compared to the scanned config digest, all ten layer DiffIDs, and revision label. The AMD64 native image and QEMU-emulated ARM64 image matched the exact final scanned identities. Both images include BuildKit SPDX SBOM and SLSA provenance attestations; payload hashes are recorded in `evidence/stage11-1/image-scan-final-8daee58/README.md`.

Trivy `0.77.0`, vulnerability DB v2 updated `2026-12-12 13:08:19 UTC`, completed both exact platform scans with distinct identity verification. Each report contains 46 HIGH, 58 MEDIUM, 68 LOW, 16 UNKNOWN, and zero CRITICAL findings. The script classified the result as `policy_failed`; GNU Make returned `Error 1`. This is a vulnerability-policy failure, not a scanner execution failure. The 46 HIGH package/CVE records deduplicate to these 11 CVEs:

- `CVE-2025-69720`
- `CVE-2026-119373`, `CVE-2026-119374`, `CVE-2026-119379`
- `CVE-2026-16742`, `CVE-2026-54369`, `CVE-2026-76642`
- `CVE-2026-78408`, `CVE-2026-78409`, `CVE-2026-78410`
- `CVE-2026-9538`

Affected packages are ncurses (`6.5+20250216-2`), SQLite (`3.46.1-7+deb13u2`), systemd/udev (`257.13-1~deb13u1`), ACL (`2.3.2-2+b1`), util-linux components (`2.41.5-0+deb13u1`; `login` `1:4.16.0-2+really2.41.5-0+deb13u1`), and Perl base (`5.40.1-6+deb13u1`). Trivy listed no fixed version for these HIGH records. No findings were suppressed. Debian 13.8 remains pinned; the five supported package upgrades and Go 1.27.5 toolchain fixes remain in place. No distribution change or package removal was made. These residual HIGH findings require supported fixes or explicit owner risk disposition before deployment/release.

Go dependency scans ran on candidate `8daee`: govulncheck `v1.11.0` with Go 1.27.5 parsed 201 streamed JSON objects and found zero findings; Trivy filesystem scan of `go.mod` found zero vulnerabilities. Both tools exited 0. Machine reports and hashes are in `evidence/stage11-1/go-dependency-scan-final-8daee58/`.

## Scanner defect reconciliation

The historical Stage 11 ARM64-named report was actually AMD64 (C-37). The first Stage 11.1 archive scan stopped before Trivy because Buildx placed platform manifests under a nested index (C-38). After recursive nested-index handling, Trivy returned AMD64 when asked for ARM64 from the same multi-platform layout (C-39). Each failure was fail-closed and produced no false clean ARM64 result.

Workstream 14 added bounded, digest/size-verified nested OCI traversal. Workstream 15 builds a separate verified single-platform OCI layout per requested platform and checks manifest, config, layers, OS/architecture and image ID. Synthetic tests reproduce the failures. The final exact scans now verify distinct AMD64/ARM64 identities. C-37/C-38/C-39 are corrected for current-candidate evidence; preserve the historical failed reports and metadata. The remaining scanner policy result is not clean: both images fail due HIGH findings.

## Container and application acceptance

The final AMD64 native and ARM64 QEMU-emulated images ran with host networking, UID/GID `10001:10001`, read-only root, `CapDrop=ALL`, zero effective capabilities, no-new-privileges, default seccomp, private `/data`, and Compose-equivalent healthcheck. The ARM64 build was emulated, not native ARM hardware.

- Offline liveness/readiness stayed healthy with the simulator unavailable. Unauthenticated protected API calls returned 401; authenticated status and state worked. All 24 schedule rows were present.
- AMD64 standalone HTTPS/authentication and trusted-proxy authentication passed. Trusted-proxy login required the documented forwarded HTTPS, host, and client-address headers; initial incomplete harness requests returned 403 and were not treated as product defects.
- AMD64 persisted the configured K7Pro model, schedule, and master brightness across restart; health and authenticated reads passed after restart.
- The source-supported simulator binds loopback and answers read-all `0x1008`; it does not invent ACK semantics. Output status kept `acknowledged=false`, `actual_known=false`, and `unknown=true`. No physical brightness was inferred.
- ARM64 health, auth, state, read-only clock status, hardening, and restart health passed. An initial harness assertion expected empty `CapAdd` as `[]` rather than Docker's `null`; corrected inspection passed. A final authenticated post-restart API read confirmed persisted model `k7pro`, loopback host, master brightness 77, and all 24 schedule rows. Output remained unknown, unacknowledged, and without an actual-output claim.

## Clock validation — C-35 partial

On standard kernel `6.12.121+deb13-amd64`, a bounded guest-only probe produced actual `STA_UNSYNC`; an unprivileged query read `state=5 status=0x40` while the final AMD64 production container was running. Five authenticated controller status samples reported invalid clock. Output reported `clock_valid=false`, `target=null`, `unknown=true`, `acknowledged=false`, and `actual_known=false`. Simulator counts remained at eight read-all requests and eight manual-output attempts throughout the invalid interval. The probe restored `status=0x0`; chrony remained synchronized. The packaged app returned to valid status and reconciled current desired output without an unnecessary write. No clock time, Proxmox host clock, or container capabilities were changed.

The guest kernel masked attempted `STA_CLOCKERR` (`0x1000`) changes and the probe restored the original status. Injected application-provider tests cover clock-error and query-error classification/suppression/recovery. Thus actual synchronized/`STA_UNSYNC` transitions are validated through the packaged non-root container; actual kernel error/query failure states remain unavailable. C-35 is partial. C-22 lamp clock semantics remain unknown.

A genuine kernel `STA_CLOCKERR` or provider query failure cannot be produced safely on the active guest with the available clock controls; the kernel masks the status write. Further validation requires a separate snapshot-backed Debian 13 KVM guest on standard kernel `6.12.121+deb13-amd64`, console and rollback access, and a test-only kernel/clocksource fault-injection mechanism capable of exposing `STA_CLOCKERR` or an `adjtimex` read error. The guest must have no Wi-Fi/lamp passthrough or production data; the production container remains without clock capabilities, and the Proxmox host clock is untouched. No such VM has been provisioned. Owner approval to provision it is pending; do not begin that work without approval.

## Native Linux virtual networking — C-23 scope

A simulator-only topology used host `k7lab0` / namespace `sim0` on `198.18.47.0/30`, with `k7-sim` having no default route and the source-supported loopback simulator behind a relay. The controller used host networking as UID 10001, bound its source to `198.18.47.1`, and targeted only simulator `198.18.47.2:8266`. A dedicated nftables table permitted only that TCP destination over `k7lab0`, dropped route fallback for the simulator subnet, blocked `192.168.4.1:8266`, and contained other non-loopback UID 10001 egress.

Route lookup selected `k7lab0`; management gateway traffic stayed on `eth0`. Taking `k7lab0` down left readiness healthy, retained the latest setting, and added no simulator write. Restoring the link reconnected the controller and sent current desired output after bounded retry. Removing only the connected route selected `eth0`; nftables dropped two simulator-destination packets and the simulator write count remained unchanged. Restoring the route and issuing supported `GET /api/lamp/read` reconciled 24 rows. The current target matched the last attempt; output remained unknown/unacknowledged and no stale or redundant write was replayed. The real-lamp-address drop counter remained zero. Cleanup removed the container, namespace, veth, relay, simulator and dedicated nftables table; `eth0` management routing was intact and `wlp1s0` remained disconnected.

C-23's simulator-only virtual-routing scope is validated. It does not establish physical Wi-Fi routing, USB behavior, lamp association or lamp compatibility. No association, lamp AP probe or lamp command occurred.

## Remaining defects, unknowns and restrictions

- **C-04/image security policy:** 46 HIGH records on both exact images, with no Trivy fix version reported. No suppression or owner acceptance has been recorded.
- **C-35:** actual kernel `STA_CLOCKERR` and syscall/query-error states were unavailable; injected app tests cover classification. No production clock capability is permitted.
- **C-22:** actual lamp output, ACK meaning, output retention, firmware/model semantics, power-loss behavior and lamp-clock effects remain physically unknown.
- **C-23:** veth route/firewall behavior passed; physical Wi-Fi and lamp-network compatibility were not tested.
- **C-20/C-32 and parity:** broad ESP32 feature/model equivalence and some client workflow semantics remain under audit. A browser pass does not establish hardware parity.
- **Independent review:** Stage 12 independent re-audit remains unperformed. This report does not self-approve remediation.
- **Gates:** A–E remain NO-GO. Do not associate with the lamp, send lamp commands, publish images, push, or create a release. Hardware testing requires a separate later authorization after gate entry criteria and independent review.

## Attempt and failure accounting

| Attempt/result | Classification | Final disposition |
| --- | --- | --- |
| Stage 11 full race suite reported the blocked-read state assertion and consumer login deadline; Linux baseline app rerun passed near its 12-second deadline and consumer login exceeded its three-second setup timeout. | Test-harness ordering and deadline failure; no production defect established. | Test-only fixture ordering and bounded login-only setup context integrated. Both targeted Linux race regressions passed five repetitions, and the final full uncached race suite passed. |
| Post-migration race retry started from repository root instead of `docker-controller/`. | Command setup error before tests ran; not a test failure. | Preserved as `evidence/stage11-1/go-race-linux-pass2-wrong-directory.log`; corrected module-directory invocation passed. |
| OCI scan of candidate `5f14baa` stopped before Trivy because the Buildx root index referenced a nested index. | Scanner input defect C-38; no vulnerability result. | Recursive, bounded, digest/size-verified index traversal; final exact scans completed. Failed metadata is preserved under `evidence/stage11-1/image-scan-failed-5f14baa/`. |
| Candidate `01e2` ARM64 scan returned AMD64 identity, and candidate `5f14baa`'s ARM64-named Stage 11 evidence was duplicate AMD64. | Scanner platform-selection defect C-39 and historical evidence defect C-37; neither result was accepted as ARM64. | Per-platform single-manifest OCI layouts and identity checks integrated. Final reports verify distinct AMD64/ARM64 identities. Earlier reports remain preserved under `evidence/stage11-1/image-scan-failed-01e2-platform/` and the Stage 11 historical evidence directory. |
| Early container and veth harness attempts had incomplete secret permissions, omitted healthcheck/model reconciliation, response-parser mistakes, and insufficient wait for the bounded reconnect probe. | Harness setup/assertion issues; temporary network state was removed after each attempt. | Corrected final AMD64/ARM64 container checks, including ARM64 authenticated post-restart persistence, and final veth run passed. Attempt logs are in `evidence/stage11-1/network/` and the container log files. |
| Candidate `01e2` produced an AMD64 scan with 46 HIGH, then failed closed when Trivy returned AMD64 for the ARM64 request. | Scanner identity/execution failure, not a complete multi-platform policy result. | Candidate `8daee` isolated each verified platform and completed both exact scans. Each found 46 HIGH, 58 MEDIUM, 68 LOW, 16 UNKNOWN, 0 CRITICAL; `make image-scan` returned policy `Error 1`. No findings were suppressed. |
| Kernel `STA_CLOCKERR` transition probe on standard Debian kernel did not retain status bit `0x1000`. | Kernel limitation; no actual clock-error state was induced. | Original status restored, chrony synchronized, injected application tests cover error/query classifications. Owner approval is pending for a separate snapshot-backed Debian 13 test guest with console/rollback and a controlled clocksource/kernel fault injector. |

## Stage 12 recommendation

**NO-GO.** Final code/build/scanner/runtime evidence is substantially complete, but both exact architecture images fail the current HIGH/CRITICAL security policy with 46 HIGH findings apiece. C-35 and C-23 retain explicitly bounded limitations, C-22 remains hardware-dependent, and independent review has not happened. Resolve or explicitly disposition residual security risk and commission an independent re-audit before considering any gate change. Preserve all earlier commits, branches, evidence, and historical Stage 11 results.
