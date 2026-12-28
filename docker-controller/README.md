# Linux Docker controller

Standalone Go controller for Noo-Psyche K7 Mini and K7 Pro lamps. It runs without a browser session, serves the canonical shared interface on the management LAN and talks to the lamp over host-managed Wi-Fi. This is an unofficial community project, not endorsed by Noo-Psyche.

## Release status

[v0.1.0-rc.1](https://github.com/jpfelgueiras/k7-led-controller/releases/tag/v0.1.0-rc.1) is the first public prerelease. The GHCR image supports Linux AMD64 and ARM64. It is not a stable release. Supervised physical evidence exists for one K7 Pro IV lamp and selected operations only. This pre-release is not an unattended aquarium safety system; read the [known limitations](../docs/docker-controller/known-limitations.md).

## Host requirements

- Linux AMD64 or ARM64, Docker Engine and Compose v2.
- Ethernet on the management LAN and separate host-managed Wi-Fi associated with the lamp AP.
- Trusted system clock and valid IANA timezone.
- Specific LAN address for HTTP_HOST and an HTTPS certificate covering it, or a separately secured trusted proxy.
- Persistent local filesystem supporting file and directory fsync.

The container uses Linux host networking. The host manages Wi-Fi, routing and IP assignment. The lamp Wi-Fi link must not install a default route or home DNS. The controller does not bridge, forward or NAT between interfaces. The web server binds only to the exact HTTP_HOST and HTTP_PORT.

## Prepare a deployment

1. Check out a reviewed source commit or approved release tag.
2. Copy docker-controller/.env.example to docker-controller/.env.
3. Set HTTP_HOST, HTTP_PORT, TZ, and absolute host paths in DATA_PATH and SECRETS_PATH.
4. Initialize DATA_PATH for UID/GID 10001:10001 with mode 0750. Never loosen permissions to pass validation.
5. Put TLS certificate and private key in SECRETS_PATH. The key must be readable by UID 10001 and mode 0400 or 0600; the certificate must cover HTTP_HOST.
6. Generate and save the bootstrap password in your password manager, then write it to the mounted secrets file. The bootstrap file is read only when /data/auth.json has no authentication state.

Example directory and TLS setup:

```sh
sudo install -d -o 10001 -g 10001 -m 0750 /srv/k7-controller/data
sudo install -d -o 10001 -g 10001 -m 0750 /srv/k7-controller/secrets
sudo install -o 10001 -g 10001 -m 0400 controller.crt /srv/k7-controller/secrets/tls.crt
sudo install -o 10001 -g 10001 -m 0400 controller.key /srv/k7-controller/secrets/tls.key
```

To create the bootstrap file without echoing the value or placing it in shell history, disable shell tracing, paste the password from your password manager at the hidden prompt, then clear the variable:

```sh
umask 077
set +x
read -r -s -p "Password manager value: " ADMIN_PASSWORD
printf '\n'
printf '%s' "$ADMIN_PASSWORD" | sudo tee /srv/k7-controller/secrets/admin-password >/dev/null
unset ADMIN_PASSWORD
sudo chown 10001:10001 /srv/k7-controller/secrets/admin-password
sudo chmod 0400 /srv/k7-controller/secrets/admin-password
```

Set DATA_PATH and SECRETS_PATH in .env to these paths. Keep .env, private keys, password files and backups out of source control and untrusted storage.

## Build and start

To use the published image, set `K7_IMAGE=ghcr.io/jpfelgueiras/k7-led-controller:v0.1.0-rc.1` in `docker-controller/.env`. For an immutable reference, use `K7_IMAGE=ghcr.io/jpfelgueiras/k7-led-controller@sha256:2d679c30763102483f3d255758811c0b5d08af93f0e6e9c8d84e25c0d67a71fb` instead. Then run from `docker-controller/`:

```sh
docker compose pull
docker compose up -d
```

For a local build instead, build from a reviewed clean tree before starting the runtime Compose file:

```sh
make compose-build VERSION=v0.1.0-rc.1
docker compose --project-directory docker-controller -f docker-controller/docker-compose.yml up -d
docker compose --project-directory docker-controller -f docker-controller/docker-compose.yml ps
docker compose --project-directory docker-controller -f docker-controller/docker-compose.yml logs --tail=100 k7-controller
```

The build-only overlay is docker-controller/docker-compose.build.yml. Routine start, stop, logs and health commands use docker-controller/docker-compose.yml and do not need build metadata.

The proposed same-source OCI artifact guarantees and comparison procedure are documented in [OCI reproducibility](../docs/docker-controller/oci-reproducibility.md). They remain a proposal pending maintainer agreement; the current build has not been shown to meet every layer's guarantee.

Open the configured HTTPS address and log in with the bootstrap password. GET /health/live and GET /health/ready are local liveness/readiness checks. Authenticated GET /api/controller/status reports lamp, output, clock, model and automation status. Lamp disconnection does not fail local liveness or readiness.

## Operating modes

New controller data uses native-first operation. The service reads and stores lamp state but does not silently take output control, force Auto or publish schedules. Controller-managed output is an explicit choice and is required for continuous automation and managed effects. Enabling managed output requires a fresh physical read matching the saved Auto schedule. Returning to native Auto requires a guarded restore after reviewing saved and physical state and confirming the lamp clock operation.

After editing the lamp in the official app, leave it in Auto. The chart uses the controller's saved schedule. Under **Lamp output control**, **Read lamp schedule** downloads a comparison. Choose **Import lamp schedule to controller** to review changed hours and replace the controller copy. This clears the preset and day shift and keeps manual channel preferences. It leaves the lamp unchanged. **Write saved schedule to lamp** goes in the opposite direction and can overwrite the official app's changes. Once the schedules match, select **Controller-managed output** before enabling **Smooth Ramp**.

Use **Interval** beside **Smooth Ramp** to choose 2 (default), 5, 10 or 15 minutes between normal updates. The setting persists across restarts and backup export/import. Changing it does not enable the ramp or take control of the lamp. The standard controller-managed ramp uses live Manual levels. Hour boundaries, effect transitions and reconnections can trigger earlier updates.

### Reef location and seasonal daylight

Open **Reef location & daylight** beside Seasonal Shift on desktop or mobile. Choose a representative site or enter latitude (−90 to 90), longitude (−180 to 180, east positive) and an IANA zone such as `Australia/Brisbane`. The location and alignment are shared with astronomical Lunar. Saving a location alone leaves daylight off. Both settings travel in controller backups. Older backups leave reef daylight off.

**Aquarium time** aligns solar noon to your chosen local time (default 14:30). For the same calendar date at the reef, all solar and lunar events move by the same elapsed offset. **Real time** follows the actual instants, so a Great Barrier Reef sunrise may fall on the previous evening in Lisbon. The controller applies your manual schedule shift to the daytime curve afterwards. Set it to zero for unshifted solar events. The controller uses local NOAA solar equations with a standard 90.833° zenith and IANA zone rules. Terrain and weather can change observed times.

1. Save a schedule with a lit period and at least two consecutive zero points. The longest continuous dark gap separates days. Its two edges define the original day, including ramps.
2. Set the maximum change in total day length (default ±120 minutes). Zero keeps the original length centred around solar noon. **Preview 12 months** shows the 21st of each month in aquarium time. An asterisk marks a limited day. The chart outside the preview continues to show the original schedule.
3. Review the relative dose. A 12-hour curve stretched to 13 hours gives about 108% of its original channel-hours. Compensation scales all channels together by 12/13 in this example. Shorter days keep the saved peaks and show a dagger when compensation cannot reach 100%. This estimate excludes rounding, master brightness, other effects and hardware response. It is not a calibrated PAR or DLI measurement.
4. Turn off fixed **Seasonal Shift** before enabling reef daylight. Save settings and use **Controller-managed output** for live operation. Disabling daylight restores the original curve with the other effects still applied. Keeping the location allows Lunar to continue independently.

The controller recomputes the plan on each evaluation. Managed Auto checks each minute. Smooth Ramp uses its selected interval. Acclimation scales the adapted curve, Siesta keeps its aquarium window plus manual shift, and Lunar checks the adapted levels. With no sunrise or sunset, or no usable dark gap, the original schedule applies and automation reports a warning. A missing solar pair shows dashes in the preview. With an untrusted clock only a labelled 2024 reference preview is available. Daylight activation and scheduled output are blocked. The lamp can retain its last output.

Reef settings never publish a native schedule or set the lamp clock. Experimental native Auto ramp requires reef daylight off. Saving or restoring these settings does not grant permission to write a schedule. The native fallback remains the separately verified lamp schedule.

For API clients, read `GET /api/reef/status` and submit both complete `reef` and `daylight` objects to `POST /api/reef/preview` (read-only) or `POST /api/reef/config` (save). Use the supplied site names or `custom`, alignment `local` or `realtime`, solar noon in minutes from midnight and a daylight limit of 0–1440 minutes. The shared Go helper `automation.ReefTime(config.Reef, aquariumTime)` takes an instant in the aquarium zone and returns the mapped reef instant independently of daylight activation.

### Experimental native Auto ramp

For schedule-based ramping, leave **Lamp output control** on **Native**. First finish any pending Auto restoration. Check that the saved schedule matches physical Auto, uses 24 whole-hour rows interpreted as UTC, and has no shift. Set master to 100% and disable other effects. Choose the interval, select **Start native Auto ramp** under Smooth Ramp and review the confirmation. This is independent of the standard ramp and off by default.

The controller assumes the lamp uses each row as a step and applies edits immediately. Each changed tick writes the **entire** schedule, physical manual registers, Auto mode and UTC clock. Keep other writers closed. Monitor the temporary hour and recovery status. A temporary row may recur the next day after an outage. No physical output or autonomous recovery guarantee is implied.

Use **Stop & restore Auto** before changing settings, importing schedules, upgrading or rolling back. Check the original schedule and actual output. If paused, compare **Read lamp schedule** with the original schedule, resolve unexpected changes on the lamp, then stop again. Do not discard the controller data or import an unverified temporary row. See [native ramp recovery](../docs/docker-controller/decisions/native-auto-smooth-ramp.md).

Preview, Feed, Maintenance, Siesta, Acclimation, Seasonal Shift, Lunar and Smooth Ramp have different firmware and connectivity behavior. Managed effects require the live lamp link. Stop effects and verify physical readback before disconnecting or upgrading. If connectivity fails, the lamp can retain its last manual output and a timed stop or Auto restoration may not happen.

### Stop, restart and power loss

The standard controller-managed mode does not automatically restore native Auto when it receives SIGTERM. Docker `stop`, a controlled container restart, or a host reboot during controller-managed operation may leave the lamp holding its last commanded output. Explicit Manual output is not overwritten during shutdown. Only the separately authorized experimental native ramp attempts a bounded original-schedule restore on clean shutdown.

Before a planned stop, restart, or host shutdown, stop managed effects, use the guarded native restoration flow while the controller and lamp are connected, and verify the full physical readback before stopping the service. Do not treat Docker shutdown or a successful health check as proof that the lamp returned to Auto.

Unexpected process termination and power loss cannot run cleanup code. A lamp-network failure can prevent a guarded restore; uncertain writes are not retried automatically. The lamp's behavior in these cases depends on firmware and has not been established across models. These limits apply even when Docker itself restarts the container.

## Reverse proxy

Standalone mode serves HTTPS and requires application login. Trusted-proxy mode also retains application login. Configure only immediate proxy peer CIDRs; make the proxy overwrite forwarded host/scheme/client headers and firewall the backend so only configured proxy peers can reach it. Prefer loopback HTTP_HOST for a same-host proxy. Do not trust forwarding headers from arbitrary LAN clients.

Insecure-development mode is loopback-only HTTP, retains authentication and is visibly reported. Do not use it for LAN deployments.

## Backup, upgrades and checks

Before upgrade, stop the container and make a protected cold copy of /data, image identity and configuration. Keep a pre-upgrade copy until the new version has passed local health, login and configuration checks. Older binaries must not be started against newer data.

A UI backup import restores schedules, profiles and effect configuration into native-first local state. It does not publish to the lamp or resume saved manual output, active effects, timed modes or consent. Review and explicitly publish the imported schedule after comparing it with the lamp. The auth database and deployment secrets are not included.

Run make check and make test-race for Go, packaging and race checks. Browser tests are documented in tests/browser/README.md. Multi-architecture OCI builds and scans are separate release checks. Temperature Adaptive Lighting, DLI, MQTT and Home Assistant are outside this release scope.

See the [architecture](../docs/docker-controller/architecture.md), [networking](../docs/docker-controller/networking.md), [feature parity](../docs/docker-controller/feature-parity.md), [backup and recovery](../docs/docker-controller/backup-and-recovery.md), [security](../docs/docker-controller/security.md), [troubleshooting](../docs/docker-controller/troubleshooting.md) and [protocol acknowledgement evidence](../docs/docker-controller/protocol-acknowledgement-evidence.md).
