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
- Before decommissioning VM 114, its retained RC3 OCI archive was copied
  outside the VM and matched the original SHA-256. Prior validation evidence
  is retained in the Stage 13 reports. With owner approval, VM 114 was shut
  down and deleted. The VM configuration, disk, cloud-init volume and
  snapshot were verified absent. RC4 and RC5 remained live on VM 111.

## Supervised physical validation

On 14 December, the owner confirmed white, blue, green, violet on the
UV-labelled slot, cyan and red in wire order. Each used a single 2% channel
and returned visually to off. White was confirmed with Preview and the other
slots with bounded Hand pulses and a guarded zero restore. The first cyan
Hand attempt timed out, followed by a confirmed zero restoration and one
successful supervised retry. Visual colour does not measure wavelength.

RC5 wrote a 1% red test value to the 02:00 row in Manual with zero manual
values, then restored the original schedule in Auto with all six manual
registers at 50. Both single-attempt ALL_SET frames carried fresh UTC fields
at 08:43:39 and 08:43:51 UTC respectively. Independent physical reads verified
all 24 rows, mode and manual values after each write. READ_ALL does not report
the lamp clock, and the control replies do not establish acknowledgement.

With the write relay stopped, the physical Wi-Fi link was disconnected.
RC5 stayed ready and the authenticated lamp read returned 503. RC5 reported
the lamp disconnected on its regular probe, and Ethernet retained the
management default route. The previous RC4 supervisor left its nftables guard
in place when route withdrawal lagged. RC5's cleanup verified disconnection,
route withdrawal and management routing before clearing that guard. The
read-only supervisor then associated again and RC5 restarted against its
persisted data. Authenticated physical readback again matched Auto, all 24
rows and the six manual values. This exercises the combined controller restart
and physical reassociation with output blocked.

With RC4 and both RC5 instances stopped from 08:46:34 UTC, the read-only
Wi-Fi guard remained active. A passive 08:47–09:02 capture across the 09:00
schedule point recorded no outbound lamp TCP traffic. The three inbound
packets had no payload and were TCP connection closes. The owner had
observed the lamp remain lit after Wi-Fi was disconnected, with a possible
gradual brightness change.

## Native Auto fallback

The pre-Maintenance READ_ALL reported Auto with six manual registers at 50.
The later read reported Manual with six zero registers and the same 24 rows.
Maintenance entry and expiry each sent Hand (`0x1005`). Neither sent the
ESP32's separate Change Mode to Auto (`0x1004`, payload `01`). The owner
observed intensity restoration at expiry. The later Manual read confirms that
the original Auto baseline was absent afterward. There is no immediate
post-command mode read to identify which Hand frame caused the change.

RC5 sends Preview (`0x1006`) for the lease itself and reconciles the output
with Hand at expiry or cancellation. Feed, Maintenance and scheduled effects
also use Hand to apply desired output. The native schedule can remain stored
while the lamp runs in Manual. A stopped controller, lost link or host power
failure can therefore leave the lamp holding its last output. A graceful
return to native Auto may be possible using the ESP32's Change Mode frame,
which carries only the mode byte. Its effect and retention on this lamp still
need separately authorized testing and physical readback. Native Auto with a transient Preview could preserve fallback during
an outage if the lamp preserves Auto and resumes its own schedule. Verify that
behavior before relying on it, including native schedule ticks, Wi-Fi loss
and loss of controller power. Longer effects must account for native schedule
ticks replacing a Preview. A final mode change can only help when the link
and controller survive long enough to send it. Also verify the native
schedule against the lamp clock across timezone and DST changes, since the
controller evaluates schedules in local time and ALL_SET carries UTC.

## Future work

After operational stability, prioritize Temperature Adaptive Lighting and
Home Assistant integration through MQTT. Other candidates are DLI monitoring
and planning, PAR calibration and mapping, Spectrum Lock, Advanced
Acclimation, lighting analytics, a configurable Smooth Ramp interval, and
improved configuration backup and restoration.
