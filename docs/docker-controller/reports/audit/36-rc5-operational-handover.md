# RC5 operational handover

RC5 AMD64 was built from `f0a52697b003ecd9e9924a7d9a93e51ba405b51b`.
The verified manifest is
`sha256:c5847fdbf8226fe7f7cdde985e60b1e9cab78a2c5953fdef73e8db801a116fe9`.
The OCI archive SHA-256 is
`93ffa2f0713e100fc570af7231145d944e20f9c9a2322e4b69a90cce16961794`.
SBOM and provenance were verified against that manifest. Trivy 0.77.0 scanned the
exact AMD64 image with the December 13 13:00 UTC database and found zero
vulnerabilities and secrets. ARM64 qualification is deferred.

- Native Linux `make check`, `make test-race`, all 16 desktop/mobile browser
  cases, all 24 focused Wi-Fi runner tests, and the synthetic systemd watchdog
  scenarios passed. The two-minute Smooth
  Ramp evaluation interval matches the ESP32 and is fixed. The deterministic
  suites cover priority, expiry and restart, clock faults, reconnect
  reconciliation, and interactions between schedule modifiers.
- Standalone HTTPS, Docker and CLI health, and graceful shutdown passed on the
  packaged image. A separate VM 111 instance at HTTPS port 18081 has a private
  copy of RC4 state and points at a closed loopback port. A process SIGTERM
  exercised automatic restart under `unless-stopped`. A Docker restart also
  preserved authenticated access and the complete exported backup. Feed and
  Maintenance each resumed their countdown after a Docker restart without
  resetting and returned to inactive on cancellation. No host reboot or RC5
  physical Wi-Fi failover was exercised. RC4 is retained.
- A fresh physical READ_ALL through the existing write-blocking relay matched
  all 24 backed-up rows. The lamp reported Manual with all six manual values
  zero, where the earlier backup reported Auto. The authenticated RC5 physical
  readback, through the same write-blocking relay, matched all 24 rows, mode,
  and manual values from the new baseline. The temporary RC5 readback instance
  was stopped. The two four-byte Maintenance responses remain unclassified. Physical channel mapping and schedule write
  and restoration require separately supervised execution.
- C-35 is still partial. The native `STA_UNSYNC` evidence and injected
  `STA_CLOCKERR` and query-error tests establish suppression and current-state
  reconciliation in the tested cases. The native kernel would not expose the
  latter faults on demand. A controller that withholds output can leave the
  lamp at its previous level, and the time-discipline status cannot prove
  absolute clock accuracy. These limits are observable during supervision and
  remain material to unattended operation. Gate A remains open and NO-GO.
- VM 114 remains at the disposable isolated baseline without a default route,
  loaded containers, images, or Docker volumes. Its retained RC3 OCI archive
  was copied outside the VM and matched the original SHA-256. Prior validation
  evidence is already retained in the Stage 13 reports. No running controller
  depends on this VM. Permanent decommissioning still requires owner approval.

## Future work

After operational stability, prioritize Temperature Adaptive Lighting and
Home Assistant integration through MQTT. Other candidates are DLI monitoring
and planning, PAR calibration and mapping, Spectrum Lock, Advanced
Acclimation, lighting analytics, a configurable Smooth Ramp interval, and
improved configuration backup and restoration.
