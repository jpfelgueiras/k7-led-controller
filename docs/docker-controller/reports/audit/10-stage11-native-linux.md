# Stage 11 — Native Linux and Container Acceptance Results

- **Run date:** 2026-12-12
- **Approved branch:** feature/docker-controller
- **Runtime candidate:** 71bffdc4400a2fd7060f97be1631d573218cc884
- **Stage 10 documentation commit:** df077b22a1a8c3503e30d204a81200b2bec0bf42
- **Disposition:** Native Linux and container validation is substantially complete for the available VM. Gates A–E remain **NO-GO**.

This report records results from the dedicated Debian VM and the exact multi-architecture OCI archive built from the approved runtime candidate. It does not claim physical lamp behavior, protocol ACKs, full ESP32 parity, release readiness, or a passing vulnerability threshold. No lamp, lamp AP, aquarium, USB Wi-Fi adapter, or physical lamp route was used. No image was published or pushed.

## Baseline and transfer

The local source was clean on feature/docker-controller at df077b22a1a8c3503e30d204a81200b2bec0bf42; the runtime candidate is its ancestor. Both commits were present in the private 40-ref Git bundle. The bundle was verified locally and on the VM and transferred to ~/k7-led-controller/ without touching the existing ~/k7-controller/ infrastructure directory. The VM repository was checked out detached at the exact runtime candidate and remained clean during validation; generated image, browser and build artifacts are ignored files.

The native host identified itself as Debian 13.8, kernel 6.12.121+deb13-cloud-amd64, Linux AMD64, 4 vCPU and 8 GiB. Versions observed during the run were Go 1.27.5, Docker Engine 29.10.2, Compose 5.8.1, Buildx v0.39.1, and Trivy 0.77.0.

The repository root Makefile and Compose file were used. No application source, tests, Dockerfile, Compose file, Makefile, contracts or existing operator instructions were changed on the VM or locally for this stage.

## Software and browser validation

| Command | Result |
| --- | --- |
| umask 077; make check | Passed on Debian AMD64. Formatting, vet, Go tests, binary build and all 16 packaging tests passed, including the BuildKit context materialization test. |
| umask 077; make test-race | Failed. The full race run reported TestAssembledHTTPHealthStateAndAssetsDuringBlockedLampRead in internal/app and TestProductionAPIStaysResponsiveWhileRealTransportIsBlocked in tests/consumers. The app test passed when rerun alone. The consumer test still failed at login setup: its 3-second HTTP timeout expired while awaiting headers during the 600,000-round PBKDF2 login. This is an unresolved race-test result, not a pass. |
| go -C docker-controller test -count=1 -run 'TestClockStatusRequiresSaneAndSynchronizedHostClock\|TestReadKernelClockStatusIsAvailableWithoutClockWriteAccess' ./cmd/k7-controller | Passed. This exercises the Linux read-only kernel query and unit cases for synchronized, STA_UNSYNC, STA_CLOCKERR, unavailable-query and invalid wall-time classification. |
| npm ci --ignore-scripts --no-audit --no-fund; npm run browser:install; npm test from docker-controller/tests/browser | Passed all 12 Linux Chromium desktop/mobile cases. Playwright and its pinned test browser were installed under ignored test-only directories. |
| Initial default-umask make check | Failed because the VM user's umask 0002 made Go test temporary DATA_DIRs mode 0775; the application correctly rejects group/other-writable storage. The same check passed with umask 077. This remains a test-fixture sensitivity to the caller's umask. |

The race failures prevent a claim that the complete native Linux race suite passed. Detailed output is retained in [the evidence directory](evidence/stage11-20261212/README.md).

## OCI build and exact image identifiers

The VM ran:

    make image-oci VERSION=stage11-71bffdc4 IMAGE_ARCHES=linux/amd64,linux/arm64

Buildx completed the multi-platform build, generated SBOM and provenance attestations, and wrote docker-controller/build/k7-controller.oci. The archive contains AMD64, ARM64, and their attestation manifests.

| Artifact | Identifier |
| --- | --- |
| Source revision | 71bffdc4400a2fd7060f97be1631d573218cc884 |
| OCI reference | k7-controller:stage11-71bffdc4 |
| OCI archive size | 70,880,768 bytes (about 67.6 MiB) |
| OCI archive SHA-256 | 92ade80a9ef04d4c6e3e9eb675aeea9807006bd19659a84c49dc5bc6df7d44b9 |
| OCI root index / Docker load image ID | sha256:ca6148c42774e5f5e574a42e2893fdaab20f28f7ebeafd8156e93b3d677ce6d3 |
| Linux AMD64 manifest | sha256:6f2b5bd79ea8f7896d849aca0230fb6d3ec6bdc0fdba0fdde72e96de7a15be6a |
| Linux ARM64 manifest | sha256:7c40beab98f97013388c52f0d54ea449831c22904c8b335b0d6690b485df83ad |

The initial Docker load selected linux/amd64, whose image configuration and runtime UID were 10001:10001. The ARM64 manifest was then loaded with docker image load --platform linux/arm64 --input docker-controller/build/k7-controller.oci. It ran successfully under the VM's configured QEMU/binfmt emulation; inside the container uname -m returned aarch64. This is Linux ARM64 userspace under emulation on an AMD64 host, not native ARM hardware validation.

## Image vulnerability scan

make image-scan exited 2 before scanning because the Makefile passes the OCI tar to Trivy as an image archive. Trivy 0.77.0 rejected it: it searched for Docker manifest.json, then treated the tar path as an OCI layout directory and could not find index.json beneath that path. The exact archive was extracted without changing its OCI contents to /tmp/k7-stage11-oci-layout; Trivy then scanned that layout separately with --platform linux/amd64 and --platform linux/arm64, using the repository's HIGH,CRITICAL threshold and exit code 1.

Each architecture produced **57 HIGH findings and zero CRITICAL findings**: 53 Debian 13.8 OS-package findings and four Go standard-library findings. Both platform reports contained the same set of findings:

- Debian OS-package CVEs: CVE-2025-69720, CVE-2026-107494, CVE-2026-119373, CVE-2026-119374, CVE-2026-119379, CVE-2026-124709, CVE-2026-124851, CVE-2026-136270, CVE-2026-16742, CVE-2026-54369, CVE-2026-76642, CVE-2026-78408, CVE-2026-78409, CVE-2026-78410, and CVE-2026-9538.
- Go standard-library CVEs: CVE-2026-111943, CVE-2026-78667, CVE-2026-78669, and CVE-2026-97031. Trivy reports fixes in later Go patch releases.

The exact per-platform Trivy JSON is retained as [AMD64](evidence/stage11-20261212/trivy-amd64.json.gz) and [ARM64](evidence/stage11-20261212/trivy-arm64.json.gz). These results fail the configured HIGH/CRITICAL release threshold. Gate D remains NO-GO. The image-scan Make target also needs a scanner input path that accepts the produced OCI archive; no production or packaging files were changed to work around it.

## Container runtime, security modes and health

The built image was run with the repository's Compose hardening: host networking; non-root 10001:10001; read-only root filesystem; all capabilities dropped; no-new-privileges; default seccomp filter; a bounded /tmp tmpfs; persistent /data; read-only secret mount; and the executable liveness healthcheck. No privileged mode or CAP_SYS_TIME was added. Docker inspection and /proc/1/status showed UID/GID 10001, CapEff=0, NoNewPrivs=1, and Seccomp=2. A root-filesystem write was rejected. /data was the only read-write bind; secret mounts were read-only.

| Mode / architecture | Container ID | Listener and result |
| --- | --- | --- |
| Standalone HTTPS, AMD64 | 62527c3d9a6f6daaf2f6188ca8b77c48c5f7b7f9057b9bad17d1b022d1ecae7f | Bound specifically to 192.168.1.240:18080; healthy; valid TLS certificate used by the local client. |
| Trusted proxy, AMD64 | 0dd4bf3b4218c3330cffd3a80551024cb10ebd0b4f26d465252a52f08c30d302 | Bound to loopback 127.0.0.1:18081; healthy; authenticated requests passed with the required canonical forwarded headers and trusted-peer address. |
| Insecure development, AMD64 | 93c49c42a3ff33bb6facdeb9e427516639e23784cde433eb51e9d9bdceedfc52 | Bound to loopback 127.0.0.1:18082; healthy; startup emitted the explicit insecure-HTTP warning while application authentication remained enabled. |
| Standalone HTTPS, ARM64 under QEMU | a872648a05e2d675b29f753cce02d40da2b6909503e2f0e53778a34e942c8e01 | Healthy on the same persistent state; authenticated status and output APIs worked. |
| Cold-restored ARM64 under QEMU | 1f2259ca6e2e400e9b0ae9457d5777b508fb9600c4986a19cc93045dce020bd1 | Healthy from restored data on k7-controller:stage11-71bffdc4; saved login and master value 43 survived restore. |

In all modes, /health/live and /health/ready returned HTTP 200 while the lamp endpoint was deliberately set to the refused loopback address 127.0.0.1:1. The authenticated controller status reported clock validity and lamp disconnection separately. Output status remained acknowledged=false, actual_known=false, and last_write_ok=false; no simulator or container response was treated as lamp output or ACK evidence.

Standalone requests verified unauthenticated controller status, preset access, and a protected mutation return HTTP 401; authenticated login and reads succeeded. Trusted-proxy checks used the required X-Forwarded-For, X-Forwarded-Proto, X-Forwarded-Host, and HTTPS Origin headers from loopback. There was no actual reverse-proxy container, so this is application trust-header validation, not proxy-network isolation evidence.

The first standalone instance used configured model k7mini, served eight built-in presets and 24 local community presets. The shared pages, mobile page, favicon, icon, Bootstrap CSS, Chart.js and drag-data plugin all returned HTTP 200 from local paths. The page markup had no external script, stylesheet, image or media references; it contained a public community-profile navigation link which is only followed after a user click. The served favicon path is /static/favicon.png; an initial probe of the unrelated /favicon.ico path returned 404.

## Authentication, storage, restart and shutdown

- The standalone service authenticated over TLS, set its session cookie and CSRF token, and served protected API routes.
- The bootstrap password file was removed after first login. The replacement AMD64 container became healthy, accepted the saved password, and retained auth.json with the same SHA-256. A fresh instance with an empty secret mount and no persisted auth state exited nonzero with ADMIN_PASSWORD_FILE is not readable; it did not start unauthenticated.
- The persisted state changed master brightness to 43. Cold backup and restore used tar --numeric-owner --same-owner; the local VM backup SHA-256 was e300fc519f8e0fd929c50167df6ba44c46d9b8d123f0a6c9d6178aeb172e2405. Restored /data was mode 0750, owned by 10001:10001; auth.json and controller.json were each mode 0600, same owner. Auth state did not contain the plaintext test password. The restored ARM64 container logged in and read master 43.
- The cold backup is stored only on the VM at /home/k7dev/k7-stage11-evidence-20261212/standalone-data-cold.tar. The infrastructure's external backup destination was unavailable, so this is not an external backup.
- Graceful stops used the configured 20-second Compose grace period. AMD64, ARM64, proxy, insecure-development and restored application containers all exited with code 0 and OOMKilled=false. No K7 application container remains running; the Buildx BuildKit builder container remains active as the configured image builder.

## Native Linux clock and networking evidence

The host reported NTPSynchronized=yes; Chrony reported stratum 3 and leap status Normal. The adjtimex command-line utility was absent, so a temporary read-only Go helper invoked syscall.Adjtimex with modes zero (no clock adjustment). It returned state=0, status=0x0, STA_UNSYNC=false, and STA_CLOCKERR=false. While the exact image ran non-root with the default seccomp profile, the application returned clock.validity=valid. The successful syscall without CAP_SYS_TIME demonstrates that the packaged default profile permits the required read-only query on this synchronized host.

This validates only the synchronized state. No host clock or NTP service was disabled or changed. Runtime STA_UNSYNC, STA_CLOCKERR, query-error, and subsequent recovery transitions inside the package remain pending; repository unit tests cover their classification and fail-closed behavior.

The VM exposed lo, management eth0 at 192.168.1.240/24, and Docker bridges; it had no Wi-Fi interface or USB adapter. The default route was via 192.168.1.1 on eth0. ip route get 127.0.0.1 selected loopback. The configured lamp destination stayed 127.0.0.1:1 and connection attempts were refused locally. The k7-simulator Docker network was an empty internal bridge at 172.19.0.0/16. Read-only nft output showed Docker's forward-chain default drop and internal-bridge isolation; no host firewall or route was changed.

These observations verify the available host route and loopback binding only. The dedicated simulator Wi-Fi, second simulator host, route/source selection over that interface, subnet-conflict case, packet capture, and end-to-end firewall allow/deny procedure could not run. C-23 remains open; the management Ethernet route is not a substitute.

## Finding reconciliation and remaining unknowns

The Stage 10 report remains the source of the full C-01–C-36 dispositions. Stage 11 adds these evidence updates:

| Finding | Stage 11 disposition |
| --- | --- |
| C-20 | Still open. Linux browser scenarios passed, but the complete ESP32 feature catalogue and model-by-model parity are not established. |
| C-22 | Still hardware-dependent and open. No lamp was contacted; actual output, ACK meaning and physical clock effects remain unknown. |
| C-23 | Partially observed only on management Ethernet, loopback and Docker's internal bridge. Dedicated Wi-Fi, source-binding and two-host firewall evidence remain open. |
| C-33 | Remains rejected as a false positive; checked-in production-consumed ESP32 golden fixtures exist. C-20 still tracks parity breadth. |
| C-34 | Stage 10 correction remains integrated. Normal checks and process authentication passed; race-instrumented login timing failed the consumer test's 3-second setup deadline and requires follow-up. |
| C-35 | Partially validated: synchronized host, non-root exact image, default seccomp and read-only kernel query all reported valid. Live invalid, query-error and recovery transitions remain open. |
| C-36 | The serialized, trust-gated correction remains source-reviewed and regression-tested. Stage 11 made no physical /api/time effect claim; that remains under C-22. |
| C-25–C-31 release/packaging scope | Exact AMD64 and emulated ARM64 images built and ran with hardened settings; persistence and security modes were exercised. The HIGH/CRITICAL scan threshold fails, and the Makefile's Trivy input is incompatible with its OCI tar. Gate D remains open. |

Physical-lamp unknowns still requiring a separately approved bench include the meaning of command replies/ACKs; whether writes apply or persist; actual Mini/Pro identity and per-channel behavior; time-sync effects and clock ownership; output after disconnect, host/lamp reboot or power loss; Manual, Preview, schedule, master and preset effects; Lunar, Feed, Maintenance, Siesta, Acclimation, Seasonal Shift and ramp effects; and hardware Wi-Fi association, source routing, reconnect and recovery. No simulator result closes these hardware questions.

## Gate disposition

| Gate | Decision | Remaining blocker |
| --- | --- | --- |
| A — isolated bench | **NO-GO** | Full native Linux route/firewall validation, non-root clock invalid/error/recovery evidence, complete race suite, final independent review and written bench protocol remain incomplete. No separate hardware authorization exists. |
| B — supervised aquarium | **NO-GO** | Gate A and lamp-specific supervised evidence are absent. |
| C — unattended deployment | **NO-GO** | Gates A/B, 30-day endurance, native route/recovery proof, clean exact-image security disposition and parity evidence remain absent. |
| D — public release | **NO-GO** | Both architectures exceed the HIGH threshold, the scan target cannot read the produced OCI archive, and release review/authorization remain outstanding. |
| E — full ESP32 parity | **NO-GO** | C-20 breadth and all physical behavior/ACK questions remain open. |

The only remaining native host checks requiring additional infrastructure are the simulator-only two-host Wi-Fi/source/firewall procedure in [the Task 08 networking runbook](../../networking.md) and live C-35 unsynchronized, query-error and recovery observations under the default package profile. Do not change the VM clock, weaken seccomp, grant CAP_SYS_TIME, add privileged mode, modify the management firewall, or contact a lamp to manufacture evidence.

## Evidence index

Build, test, browser, scan and container-log files are retained in [the Stage 11 evidence directory](evidence/stage11-20261212/README.md). It contains compressed full Trivy JSON per architecture, SHA-256 values for every copied evidence file, the exact Make scan failure, the Buildx log, the green make check, both race failure logs and the 12-case Linux browser output. Test passwords, TLS private key, environment files, data files and backup contents are not copied into the repository.
