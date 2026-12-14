# Backup and recovery

## Controller backups

The authenticated UI export creates a schema 1 controller backup containing supported lighting configuration, schedule, profiles and effect settings. It omits TLS material, bootstrap credentials and the separate authentication database. Treat the export as private because it contains user configuration and lamp network settings.

Import accepts the controller format and compatible PC Bridge schema 1 backups for the configured model. Import requires native-first idle operation and a complete valid schedule. It does not change the physical lamp, publish the imported schedule, restore Manual output, resume timed modes or effects, or preserve one-time Ramp consent. It sets the controller to native-first and marks Lunar stopped. The response indicates that schedule publication is still required. Review the model, all 24 schedule rows, profiles and modifiers, then explicitly publish only after comparing against the lamp.

Import is rejected while controller-managed operation, Preview, Manual output, timed modes, Smooth Ramp, Lunar, or guarded restoration is active. Stop managed effects and complete a guarded Auto restoration first. Rejected import leaves persisted state unchanged.

## Cold data backup

The complete persistent directory is required for disaster recovery, including controller configuration and auth.json. Stop the container before copying it. Use encrypted, access-controlled storage and retain the image digest, source revision, Compose file and environment configuration separately. Never archive TLS private keys or the bootstrap password with an untrusted backup.

Example with GNU tar:

```sh
docker compose --project-directory docker-controller -f docker-controller/docker-compose.yml stop
sudo tar --numeric-owner -C /srv/k7-controller/data -cpf k7-data.tar .
sha256sum k7-data.tar
```

Replace the example data path with the actual DATA_PATH. Verify the volume source with docker compose config before copying. Keep a second protected copy and verify its checksum after transfer. After restoring, authenticate, log out to rotate the session-signing key, then log in again.

## Restore and migration

Restore into a new empty directory owned by UID/GID 10001:10001, mode 0750. Preserve numeric ownership when extracting and do not overwrite the original data. Verify checksums and review Compose configuration before starting the restored controller.

Snapshots have a schema version. Supported old snapshots are migrated atomically. A newer schema, malformed file, invalid model-specific configuration, unsafe data directory or failed durable write must stop startup. Do not edit schema numbers manually.

Test recovery using a copy with the lamp endpoint pointed to a simulator or unreachable loopback port and an isolated web listener. Do not conduct restore drills against the active lamp. Confirm login, readiness, configuration, UI and persistence across a restart before any planned cutover.

## Upgrade and rollback

Before upgrade, stop the controller and make a cold backup. Record the current image digest and source revision. Keep the original data path untouched until the new version passes login, local health, model, schedule, profile and output-state checks. For rollback, stop the new image and restore a pre-upgrade data copy before starting an older binary. An older binary must never write data migrated by a newer version.

For a new deployment, initialize the host data directory for UID/GID 10001 with mode 0750; persistent files are private. The application never silently changes existing ownership or permissions.
