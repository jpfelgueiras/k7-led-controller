# Linux controller operator guide

The controller serves the shared desktop and mobile UI, stores configuration locally and runs independently of the browser. At Stage 11.1 final candidate `8daee57846960dc84d6e6a4dd614b0ad30976c6b`, source, race, browser, exact-image, container, clock-suppression, and simulator-only Linux virtual-network checks passed. Both architecture scans still report 46 HIGH findings and fail the security policy; all acceptance gates remain NO-GO. Use an isolated simulator only. The Linux executable uses the host’s clock discipline to gate automated lighting. The [clock checks](../docs/docker-controller/troubleshooting.md#clock-trust-and-recovery-on-native-linux) are mandatory before evaluating automation. A connected socket or successful write gives no assurance of physical output. [Acceptance gates](../docs/docker-controller/reports/audit/06-acceptance-gates.md)

## Prepare a Linux host

Use Debian or Ubuntu with Docker Engine, Compose v2.23 or newer, Buildx, Git and Make. The image targets linux/amd64 and linux/arm64. Use a reserved Ethernet IP for the UI and a host firewall. Stage 11.1 uses a simulator-only Linux namespace/veth path; the passed-through RTL8821CE adapter is disconnected and is not part of this test. Docker Desktop evidence covers its VM only. [Network setup and native validation](../docs/docker-controller/networking.md)

Work from the repository root in a clean checkout. Use a separate, private deployment directory and a fresh Bash session. Stop on any failed command. These Linux commands assume a rootful daemon without UID remapping and new paths. For existing data or rootless/user-namespace mounts, see the storage runbook first.

```sh
umask 077
DEPLOY=$(mktemp -d "$HOME/k7-deploy.XXXXXX") || exit 1
export DEPLOY
install -m 0600 docker-controller/.env.example "$DEPLOY/controller.env"
sudo install -d -o 10001 -g 10001 -m 0750 "$DEPLOY/data" "$DEPLOY/secrets"
```

Set absolute host paths for `DATA_PATH` and `SECRETS_PATH` in the env file. Replace `HTTP_HOST` with the assigned management Ethernet IP. For the Stage 11.1 veth rehearsal, set `K7_HOST=198.18.47.2`, `K7_BIND_IP=198.18.47.1` and `K7_PORT=8266` as documented in the isolated namespace procedure. In a separate two-host simulator rehearsal, use only its isolated simulator address and assigned source. For offline-only startup use `K7_HOST=127.0.0.1`, an unused port and an empty `K7_BIND_IP`. Check the rendered destination before launch. The controller initiates reads automatically. The Wi-Fi adapter remains disconnected; do not associate with the visible physical lamp AP or send it commands. The example's default lamp address is reserved for a separately authorized deployment.

### Standalone HTTPS and first sign-in

Use `SECURITY_MODE=standalone`. Have the local CA issue a server certificate containing the exact `HTTP_HOST` IP in its subject alternative names, plus the LAN DNS name if clients use one. Use the PEM server certificate followed by its issuing chain, and the matching PEM private key. The liveness probe verifies the configured IP against the mounted certificate bundle. Install the CA in administrator clients' trust stores. Keep the CA signing key offline. From the repository root, set `CERT` and `KEY` to protected source paths, and install the files.

```sh
sudo install -m 0444 "$CERT" "$DEPLOY/secrets/tls.crt"
sudo install -m 0400 -o 10001 -g 10001 "$KEY" "$DEPLOY/secrets/tls.key"
```

Generate a unique administrator password in a password manager. Disable shell tracing and session recording. From **Bash**, enter it without echo. The following provisions a new bootstrap file. Use the recovery procedure before replacing existing credentials.

```bash
sudo -v
read -r -s -p 'New administrator password: ' admin_secret
echo
printf '%s\n' "$admin_secret" | sudo install -m 0400 -o 10001 -g 10001 /dev/stdin "$DEPLOY/secrets/admin-password"
unset admin_secret
```

Keep the container paths from the example (`/run/secrets/tls.crt`, `/run/secrets/tls.key`, `/run/secrets/admin-password`). The bootstrap file accepts 1–1024 bytes with one optional final newline. The service persists a salted password verifier and session key in `/data/auth.json`. After signing in successfully and taking a protected backup, remove the disposable bootstrap file from the mount. Retain the password in the password manager. An existing valid auth store takes precedence on restart. [Credential and certificate recovery](../docs/docker-controller/troubleshooting.md)

### Trusted reverse proxy

Use `SECURITY_MODE=trusted-proxy`, empty `TLS_CERT_FILE=` and `TLS_KEY_FILE=`, the same bootstrap procedure, and narrowly scoped `TRUSTED_PROXY_CIDRS`. Prefer a local proxy with `HTTP_HOST=127.0.0.1` and `TRUSTED_PROXY_CIDRS=127.0.0.1/32`. The external listener terminates trusted HTTPS on the Ethernet address. For a remote proxy, allow only its backend source and local health probe on the host firewall, include the backend bind IP as a host prefix for the probe, and protect the private proxy-to-backend hop. Anyone with access to that plaintext hop can observe session credentials.

Configure the proxy's exact external virtual host. Overwrite client forwarding headers, set one `X-Forwarded-Proto: https`, one `X-Forwarded-Host` equal to the allowed external host (including its non-default port), and one `X-Forwarded-For` derived from the connection peer. Discard client-supplied identity headers. Preserve the browser's Origin and cookies. Application login and CSRF validation still apply. Verify a login from the external HTTPS URL and a denied direct backend connection from a non-proxy client. [Host firewall checks](../docs/docker-controller/networking.md)

### Loopback-only development

For disposable local tests, explicitly set `SECURITY_MODE=insecure-development`, `HTTP_HOST=127.0.0.1`, empty TLS paths and a bootstrap file. Use a separate private data directory, an unused loopback simulator port and no proxy, tunnel or external port mapping. Log in over loopback HTTP. Check for the startup warning and security mode in authenticated status. Standalone and proxy configuration failures require correction before restart.

## Build and scan a multi-architecture archive

Run from a clean checkout on a Linux host with Docker Buildx and Trivy available. `image-oci` refuses a dirty Git tree, builds `linux/amd64,linux/arm64`, and attaches BuildKit SBOM/provenance metadata. It writes the OCI archive to `docker-controller/build/k7-controller.oci`; `image-scan` recursively validates nested OCI indexes, platform/config identities, and Trivy image identities before producing per-platform JSON and metadata under `docker-controller/build/image-scan/`. On final Stage 11.1 candidate `8daee57846960dc84d6e6a4dd614b0ad30976c6b`, both exact platform scans completed with distinct image identities. Each returned 46 HIGH, 58 MEDIUM, 68 LOW, 16 UNKNOWN and zero CRITICAL findings, so the existing HIGH/CRITICAL policy failed. Do not deploy the candidate as production-approved; obtain supported fixes or explicit owner risk disposition and independent review first. See the [validation report](../docs/docker-controller/reports/audit/11-validation-remediation.md) for digests and evidence.

```sh
umask 077
make check
make image-oci
make image-scan
sha256sum docker-controller/build/k7-controller.oci
```

Review `metadata.json`, both platform reports, manifest/config digests, scanner version, vulnerability database version, SBOM and provenance before accepting the build. Script status 1 means the HIGH/CRITICAL policy threshold failed; status 2 means archive/input/scanner/output failure. GNU Make may return status 2 for either recipe failure, so read the script status in the metadata and the printed diagnostic. Do not suppress findings to obtain a passing scan. `IMAGE_ARCHIVE`, `IMAGE_SCAN_DIR`, and `TRIVY` may be overridden for isolated review; the default run must scan both platforms. This local workflow does not publish an image. The Stage 11 scan evidence is historical and does not replace a scan of the current candidate. [Validation remediation report](../docs/docker-controller/reports/audit/11-validation-remediation.md)

## Build and start

Run from the root of the clean candidate checkout. Shell settings override the env file, so clear conflicting overrides first. Compose interpolates build identity even for commands that use an existing local image. Keep the same shell (or re-export the values from the same checkout) for the commands in these runbooks.

```sh
export SOURCE_REVISION="$(git rev-parse --verify HEAD)"
export SOURCE_DATE_EPOCH="$(git log -1 --format=%ct)"
export SOURCE_DATE="$(git log -1 --format=%cI)"
export COMPOSE_ENV_FILES="$DEPLOY/controller.env"
dc() { docker compose --env-file "$DEPLOY/controller.env" -f docker-controller/docker-compose.yml "$@"; }
dc config --quiet
dc config | grep -E 'source:|HTTP_HOST:|HTTP_PORT:|K7_HOST:|K7_BIND_IP:|K7_PORT:|SECURITY_MODE:|DATA_DIR_ALLOW_FOREIGN_OWNER:'
```

Confirm that the paths, simulated destination and listener are correct. Stop on an unexpected value. The Make target uses `COMPOSE_ENV_FILES` and requires a clean Git tree.

```sh
make compose-build
dc up -d --no-build --pull never --wait --wait-timeout 90
dc ps
dc exec -T k7-controller /usr/local/bin/k7-controller --version
dc exec -T k7-controller /usr/local/bin/k7-controller healthcheck
```

The service runs as UID/GID 10001 with a read-only root filesystem, a writable external `/data`, read-only secret mount and host networking. It logs to stdout/stderr. Docker restarts it after an unexpected exit or host reboot when the daemon is enabled and the service has not been explicitly stopped. `dc stop` allows 20 seconds for graceful shutdown. UI assets and presets are bundled for offline use. Prepare and retain the image before disconnecting Internet access.

Browse to the configured HTTPS origin (loopback HTTP for development). Sign in, open `/api/controller/status` in another tab on that origin and verify the model, clock, lamp connection, desired and last attempted output. Health checks are independent of lamp availability. `/health/live` reports process liveness, `/health/ready` reports local initialization and persistence, and authenticated `/api/controller/status` gives diagnostics. For standalone HTTPS, set `CA` to the trusted public CA file and `ORIGIN` to the exact HTTPS origin without a trailing slash. Check for ready and HTTP 401 respectively.

```sh
curl --noproxy '*' --cacert "$CA" --max-time 5 --fail "$ORIGIN/health/ready"
curl --noproxy '*' --cacert "$CA" --max-time 5 -sS -o /dev/null -w '%{http_code}\n' "$ORIGIN/api/controller/status"
```

A healthy container alone cannot establish that lighting automation is delivering output.

## Configuration reference

| Variable | Operator setting |
|---|---|
| HTTP_HOST, HTTP_PORT | Required assigned unicast IP and port (default 8080). Bind errors stop startup. |
| K7_HOST, K7_PORT, K7_BIND_IP | Peer unicast IP literal (default 192.168.4.1, override for rehearsal), port (default 8266), optional assigned source. DNS names are unsupported. |
| K7_CONNECT_TIMEOUT, K7_RESPONSE_TIMEOUT | Default 500ms for dial and 5s for the entire state response. Positive Go durations up to 1m. |
| TZ, LOG_LEVEL | IANA schedule timezone (default Europe/Lisbon). Log level debug, info, warn or error. |
| SECURITY_MODE, TRUSTED_PROXY_CIDRS | Standalone by default. Configure trusted peers only for proxy mode. |
| TLS_CERT_FILE, TLS_KEY_FILE, ADMIN_PASSWORD_FILE | Paths in the container. Store only paths in configuration. |
| DATA_DIR, DATA_PATH, SECRETS_PATH | Container data mount /data, host data directory, host secret directory. |
| DATA_DIR_ALLOW_FOREIGN_OWNER | Compose passes this option through with default false. It applies only to directory ownership. |

[Backup, upgrade and rollback](../docs/docker-controller/backup-and-recovery.md) · [Troubleshooting](../docs/docker-controller/troubleshooting.md) · [Task 08 evidence](../docs/docker-controller/reports/08-native-linux-and-operator-evidence.md) · [Runtime contracts](../docs/docker-controller/interface-contracts.md)

### Physical lamp schedule

**Save to Controller** stores the schedule for Docker automation. **Read lamp
schedule** downloads what the lamp currently reports alongside the saved
controller schedule and compares all 24 rows, mode, and manual values.

**Write saved schedule to lamp** is an explicit storage operation. It checks
the reviewed controller and lamp revisions, requires a valid host clock and
matching models, and sends a single ALL_SET containing the current UTC time
of day. This can change lighting immediately. The UI then reads the lamp again
and downloads the result. A transport send is unacknowledged. If the operation
fails or its outcome is uncertain, read the lamp before retrying.

Before a supervised write, keep both the controller backup and the physical
readback. Restore the original physical rows, mode, and manual values using
a newly authorized write with the current UTC clock. Keep the lamp's previous
clock values out of the restoration. The controller can reconcile transient
lighting independently of the lamp's stored schedule.

### Native lamp control

New installations default to native lamp control. The controller reads the
lamp and can save schedule edits locally. It leaves the lamp's physical
mode and output alone at startup and after reconnection. Publish a reviewed
schedule explicitly to change the lamp configuration. Publication sends all
24 rows, manual values, the selected mode and fresh UTC clock fields.
A separate read verifies the configuration. The lamp clock and physical
light output are unavailable through that read.

Existing configurations retain controller-managed output. The output control
selector allows an explicit switch. In managed operation, the lamp can hold
the last Hand value if the controller or Wi-Fi fails. Select native control
and verify the physical mode before relying on native scheduling. If the
lamp is in Manual, switching controller policy alone leaves it in Manual.
The mode-only Auto command did not restore Auto on the tested K7 Pro IV.

Base schedules, presets and explicit schedule edits are suitable for native
publication. Bake static scaling or schedule optimization into the reviewed
rows when needed. Preview, Feed and Maintenance require managed output in
RC6. Smooth Ramp and Lunar require continuous controller operation. A fixed
Siesta can be approximated in native rows if the boundaries fit, while
Acclimation and Seasonal Shift change over days or seasons. Keep their live
automation disabled for native operation. Publishing regularly to emulate
these effects would repeatedly rewrite lamp storage and clock fields.
