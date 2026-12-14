# Data, backups, upgrades and rollback

Use the repository root, `dc` function and protected deployment directory from the [operator guide](../../docker-controller/README.md). These commands assume rootful Linux Docker without UID remapping, `DATA_PATH=$DEPLOY/data` as an absolute value in the env file, and one writer per data directory. Rehearse using an unused loopback port or the private simulator. Keep the prior image, configuration and cold backup until the replacement passes acceptance. Run the command blocks in order in a dedicated Bash session with `set -euo pipefail`. Stop on any failure, including a failed checksum, identity or path check.

## Data ownership and volumes

The persistent bind mount holds `controller.json` (created after the first configuration save) and `auth.json` (administrator verifier and session key). Give a fresh real directory to container UID/GID 10001, mode 0750. Data files must be regular files owned by the effective UID, mode 0600. Protect parent directories and reject symlinks. Check from Linux with `namei -l "$DEPLOY/data"` and `sudo find "$DEPLOY/data" -maxdepth 1 -printf '%y %U:%G %m %p\n'`. Verify the host source path before Docker resolves the bind mount. The application cannot detect a host-side symlink once Docker has resolved it. Keep the mount writable on a filesystem that supports temp-file write, file sync, same-directory replacement and directory sync. If the mount is missing, correct the mount before launch to avoid bootstrapping unintended empty state.

For rootless Docker or userns-remap, 10001 inside the container may map to a different host UID/GID. Inspect the daemon's user namespace settings and the UID and GID maps of a process in the same container namespace via `/proc/PID/uid_map` and `gid_map` on the host. For a mapping row `inside_start outside_start length`, the outside ID for an in-range 10001 is `outside_start + 10001 - inside_start`; account for any nested namespace mappings. Initialize a **fresh** mount and secret files for the mapped IDs, then verify the actual process can traverse, read, write and sync. Preserve numeric IDs on restore or explicitly map a restored copy for the destination host. Never recursively change an existing shared volume as a deployment step.

Default `DATA_DIR_ALLOW_FOREIGN_OWNER=false` passes through Compose in the integrated candidate. An explicit true permits only a foreign directory owner. The process must still be able to write/replace/sync and files still need their private mode and correct owner. A symlink visible at the data-directory path, unsafe writable bits, read-only filesystem, invalid file or durability failure remains fatal. Prefer correctly mapped storage. Check overrides in rendered Compose and require an explicit startup warning for any enabled override under D-6.

## Cold backup

An authenticated `GET /api/backup` exports a schema 1 lighting configuration (`k7controller_backup`). Restore accepts that kind or `k7_pc_bridge_backup` schema 1 for the configured model. Restore that JSON only through authenticated `POST /api/backup` with same-origin JSON and the session CSRF token, or use the UI import/export. Keep a cold backup before an import. An export omits the private authentication store, deployment secrets and exact disk snapshot. Treat exports as private. The request size limit is 1 MiB, so larger exports require cold recovery. Check a fresh login, all 24 rows, model, profiles and modifiers after restore.

For disaster recovery, use access-controlled encrypted storage. Set `BACKUP_PARENT` to a protected filesystem outside the data mount. For a running service, identify the installed image and **stop the writer**. Before copying, check that the mounted path shown by Docker matches the intended data directory.

```sh
umask 077
bk=$(mktemp -d "$BACKUP_PARENT/k7.XXXXXX")
cid=$(dc ps -q k7-controller)
mounted=$(docker inspect --format '{{range .Mounts}}{{if eq .Destination "/data"}}{{.Source}}{{end}}{{end}}' "$cid")
test "$mounted" = "$(realpath "$DEPLOY/data")"
old_image=$(docker inspect --format '{{.Image}}' "$cid")
docker image inspect --format '{{.Id}} {{index .Config.Labels "org.opencontainers.image.revision"}}' "$old_image" > "$bk/image-id"
dc stop k7-controller
test "$(docker inspect -f '{{.State.Running}}' "$cid")" = false
sudo tar --numeric-owner -C "$DEPLOY/data" -cpf - . > "$bk/data.tar"
cp -p "$DEPLOY/controller.env" "$bk/controller.env"
docker image save "$old_image" > "$bk/image.tar"
(cd "$bk" && sha256sum data.tar image.tar controller.env image-id > SHA256SUMS && sha256sum -c SHA256SUMS)
```

Escrow certificate chain, private key, CA trust and administrator recovery credentials separately. Keep the matching Compose definition or immutable source revision and startup/firewall/proxy settings. Protect checksums with the backup and retain a second verified copy. Session signing material in a restored auth store can make previously issued, unexpired sessions valid again. Restrict access during recovery. On every restored instance, sign in and log out to rotate the session key, then verify a fresh login. If the credential or backup is compromised, re-provision access as described in [troubleshooting](troubleshooting.md).

## Restore, migration and cutover

Restore only a trusted cold archive with verified checksums into a **new empty directory**. Retain the original intact. The following GNU tar steps preserve numeric ownership and permit side-by-side validation without copying over the active volume.

```sh
(cd "$bk" && sha256sum -c SHA256SUMS)
candidate=$(mktemp -d "$DEPLOY/restore.XXXXXX")
sudo tar --numeric-owner --same-owner -C "$candidate" -xpf "$bk/data.tar"
sudo find "$candidate" -maxdepth 1 -printf '%y %U:%G %m %p\n'
```

A snapshot taken before the first schedule/settings save may legitimately lack controller.json. Compare to the manifest in `tar -tf "$bk/data.tar"` and confirm this was intended. Copy `$bk/controller.env` to a new `$DEPLOY/trial.env` with `DATA_PATH` set to the absolute candidate path and `K7_HOST=127.0.0.1`, `K7_PORT=1`, `K7_BIND_IP=`. Keep security controls and use a distinct project and available listener port during staged validation. For standalone mode the certificate must cover the selected local bind address. Ensure exported shell variables cannot override the selected file. Resolve absolute source paths and compare the rendered values to the intended deployment before each `up`. Render, inspect and start only this candidate. Build or load the intended trial image as `k7-controller:local` and record its image ID before launch. Use Bash from the repository root.

```sh
trial() { docker compose -p k7-restore --env-file "$DEPLOY/trial.env" -f docker-controller/docker-compose.yml "$@"; }
trial config --quiet
trial config | grep -E 'source:|HTTP_HOST:|HTTP_PORT:|K7_HOST:|K7_PORT:|image:'
trial up -d --no-build --pull never --wait --wait-timeout 90
docker inspect --format '{{.Image}}' "$(trial ps -q k7-controller)"
trial exec -T k7-controller /usr/local/bin/k7-controller healthcheck
```

Sign in with the expected credential, fetch readiness and authenticated status and compare the model, schedule, profiles, master, modifiers and timed state with the pre-upgrade record. Verify desired/attempted/unknown output, and absence of unexpected profile changes. Persist one reviewed disposable setting on the **trial**, run `trial restart` and check it survives. End with `trial stop`. The current schema is 1. An unversioned/zero legacy snapshot is validated on load and migrated on the next save. A newer schema, malformed JSON or invalid model-specific configuration must stop startup. Preserve the failing copy and logs. Hand editing the schema number loses evidence.

For an upgrade, build or load the exact candidate from its clean source, retain its image ID and verify embedded version. Promote a separately restored pre-upgrade copy (without trial-only edits) with reviewed env, same security settings and selected approved simulator. Stop the old project before starting the replacement on its original port. Compare readiness, sign-in, persistent config, clock, model and output status. Record IDs, paths, times and errors. Keep the original data path offline for rollback.

## Rollback or corrupt-data recovery

Stop the failed container before inspecting the volume. Keep its stopped container and volume or an intact copy. Preserve the first failure log and checksums; do not rebootstrap because a corrupt or unsupported file exists. Verify the archive checksums, restore a fresh copy as above and use the exact pre-upgrade image plus matching env/Compose definition. An older image must not write a newer snapshot.

Load the saved image if needed, verify the recorded ID, tag it locally and select the tag with a small local override. Keep the failed image under its own ID. Use a fresh `$DEPLOY/rollback.env` targeting a new verified restore path and isolated peer. Supply the previous revision's Compose file if it differs.

```sh
docker image load -i "$bk/image.tar"
old_image=$(cut -d' ' -f1 "$bk/image-id")
test "$(docker image inspect "$old_image" --format '{{.Id}}')" = "$old_image"
docker image tag "$old_image" "k7-controller:rollback-${old_image#sha256:}"
cat > "$DEPLOY/rollback.yml" <<YAML
services:
  k7-controller:
    image: k7-controller:rollback-${old_image#sha256:}
YAML
rollback() { docker compose -p k7-rollback --env-file "$DEPLOY/rollback.env" -f docker-controller/docker-compose.yml -f "$DEPLOY/rollback.yml" "$@"; }
rollback config --quiet
rollback config | grep -E 'image:|source:|HTTP_HOST:|K7_HOST:|K7_PORT:'
rollback up -d --no-build --pull never --wait --wait-timeout 90
test "$(docker inspect --format '{{.Image}}' "$(rollback ps -q k7-controller)")" = "$old_image"
rollback exec -T k7-controller /usr/local/bin/k7-controller healthcheck
```

Confirm the image ID matches the recorded value, sign in and compare the configuration to the pre-upgrade record. A failed trial with an intact old directory can use that untouched directory after stopping every other writer. Restore service only after the local checks pass. Stop and investigate if time, model, schedule or ownership differs. If no valid backup exists, retain the evidence and keep automation stopped pending operator reconstruction and verification.
