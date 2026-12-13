# Supplemental packaged timezone probe

This focused probe verifies the exact RC3 AMD64 image's IANA data and supported timezone configuration. It does not attempt a live DST transition and does not change the VM clock.

## Candidate and environment

- Runtime source: `e801e7317f529deeb7a394838575a44f3ba3fa4f`.
- Image: `k7-controller:11.2.0-rc3`.
- Exact AMD64 manifest: `sha256:2f484f4147c046c5a4fde697aaab2aa5a900d963b31944e260a31cb4383414b9`.
- VM: `k7dev@192.168.1.82`, `k7-controller`, Debian 13, Docker 29.10.2.
- Runtime configuration set `TZ=Europe/Lisbon`. Production config calls Go's `time.LoadLocation` on the configured value before the controller starts.
- The run used loopback-only insecure-development HTTP and a loopback lamp address, UID/GID 10001, read-only root, all capabilities dropped, no-new-privileges, `/data` owned by 10001 with mode 0750, and a temporary bootstrap-secret file mounted read-only with owner 10001 and mode 0600. The value was not logged and the file was removed after the run.

## Attempts and diagnosis

1. `failed-attempt-1-missing-bootstrap-secret/` records an expected fail-closed startup. The harness omitted `ADMIN_PASSWORD_FILE`; the application exited 1 with `administrator bootstrap secret is required for initial setup`. This is missing harness configuration, not a packaged application defect. The same attempt placed its test data directory inside the evidence directory, so its original host-side `find` checksum command could not traverse that UID-10001 directory. The private raw attempt remains on the VM; only selected non-secret logs are copied here.
2. `failed-attempt-2-host-permission-check/` records a second harness stop before container creation. The generated secret was owned by 10001 with mode 0600 in a mode-0700 directory owned by 10001; the harness then tried to `stat` it as the unprivileged host user and treated that inspection error as a test failure. No application process ran. The unused generated secret was removed without recording its value. Selected non-secret logs are copied here.
3. `success-corrected/` is the clean verification. The exact manifest started under the required hardening. The first liveness request hit the startup window and was refused; the second returned HTTP 200. Readiness returned HTTP 200, the executable healthcheck exited successfully, and the process remained running with exit code 0 until the test stopped and removed its own container. The corrected run's remote `SHA256SUMS` and sidecar both verified before transfer and again after transfer.

The first two failures are preserved as harness findings. They do not indicate a code defect. No production source, image, VM clock, network namespace, host configuration, or physical Wi-Fi/lamp state was changed for this probe.

## Coverage boundary

The exact packaged application successfully loaded `Europe/Lisbon` through the supported `TZ` setting. The AMD64 and ARM64 BuildKit SPDX 2.3 attestations each list `usr/share/zoneinfo/Europe/Lisbon` with SHA-256 `92b07cb24689226bf934308d1f1bd33c306aa4da610c52cd5bce25077960502c`; the exact image's Trivy inventory also recognizes `tzdata` and `tzdata-legacy`. The unchanged uncached Go tests cover deterministic timezone, DST, and schedule calculations. No packaged test crossed a live DST boundary; that limitation remains open for independent Stage 12 assessment. The browser, TLS, authentication, session, CSRF, persistence, trusted-proxy, clock-fault, and simulator-only networking results are indexed in the parent Linux runtime README.

## Evidence integrity

- The complete successful-run manifest is `success-corrected/SHA256SUMS`; its sidecar is `success-corrected/SHA256SUMS.sidecar`. Both verified locally after transfer.
- Selected logs from the failed harness attempts are included under their attempt directories. They are covered by the Stage 11.2 evidence-root `SHA256SUMS`.
- The VM retains each original attempt directory under `~/k7-validation-evidence/`; no remote evidence was removed.
