# Troubleshooting

## The container exits during startup

Check the first startup error in container logs. Configuration errors are fatal; lamp unavailability is not. Confirm HTTP_HOST is a specific unicast address currently assigned to the host, HTTP_PORT is unused, TZ is a valid IANA timezone, and the security mode has required values.

For data directory errors, check DATA_PATH resolves to a real directory owned by UID 10001 by default, not group/other writable, writable by the controller, and supports durable atomic replacement. Do not use the foreign-owner override to bypass permission, symlink, type or durability validation.

## Login or TLS fails

Confirm the certificate covers HTTP_HOST, the key is readable by UID 10001 and mode 0400 or 0600, and both mounted paths exist. In trusted-proxy mode, confirm TRUSTED_PROXY_CIDRS identifies immediate proxy peers, the proxy replaces forwarded headers, and firewall rules block direct access. The bootstrap password is used only if /data/auth.json does not exist.

If the administrator credential must be reset, stop the service, update the protected bootstrap file, and remove only /data/auth.json before restart. Do not remove controller.json. Treat old backups containing auth.json as credentials. This is an offline recovery process because the current UI has no password-change form.

## The lamp is offline

The web UI, liveness and local readiness should remain available. On the host, verify Wi-Fi association, the route to K7_HOST, selected source IP and TCP reachability to K7_PORT. Confirm the lamp network does not install a competing default route or resolver. The process does not configure Wi-Fi or host routes.

Check /api/controller/status for last successful communication, last attempted command, error, connection and output knowledge. A disconnected lamp is not an unhealthy process. Do not repeatedly issue commands to test the connection.

## Output or schedule differs

Compare desired, attempted, acknowledged and unknown output in status. These states are intentionally separate. Lamp readback does not prove command acknowledgment or optical output.

Do not publish an imported schedule automatically. Review all 24 rows and compare with the current lamp before explicit publication. To return to native Auto, complete the guarded restore review and confirm the clock-write action. If restoration is pending or model/schedule differs, stop and investigate instead of retrying blindly.

## Timed effect or Preview did not restore

A controller-managed effect needs a live lamp link for its stop or reconciliation. If disconnected, the lamp may retain its last manual output until connectivity returns; no expiry is guaranteed offline. Restore connectivity, review current physical state, and use guarded recovery rather than assuming an expired timer changed the lamp.

## Host time becomes invalid

The controller withholds time-dependent output while host time is unknown or invalid. Repair time synchronization and confirm the configured timezone before resuming automation. UTC clock-write confirmation during guarded Auto restoration is explicit because it changes lamp clock state.

## Upgrade or migration fails

Stop the new image, preserve logs and the original data path, and restore a verified pre-upgrade copy before using an older binary. Do not edit schema versions or let an older build write newer state. See [backup and recovery](backup-and-recovery.md).
