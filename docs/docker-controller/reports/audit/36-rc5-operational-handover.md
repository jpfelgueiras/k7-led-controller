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

The original Maintenance test restored intensity using Hand (`0x1005`) and
the later read showed Manual/zero. This session independently confirmed that
Hand changed Auto to Manual and replaced the manual registers.

After a supervised short lamp power cycle with all controllers stopped and
Wi-Fi disconnected, the owner observed the lamp resume its schedule. A
read-only RC5 comparison verified Auto, all 24 rows and all six original
manual values. This establishes recovery for the tested outage duration.

ESP32 and PC Bridge both encode Change Mode as `AA A5 10 04 [mode] BB`,
with `00` for Manual and `01` for Auto. The payload is only one byte.
On this K7 Pro IV a single Auto frame following Hand left the lamp in Manual
at 2% white. The first READ_ALL timed out. A later successful physical read
showed unchanged rows and unchanged post-Hand manual registers, and the owner
confirmed the test intensity held. This does not establish an applied mode
change or the lamp clock's internal behavior.

One 2% white Preview (`0x1006`) briefly changed visible output while Auto, all
24 rows and all six manual registers stayed intact in the immediate and later
physical reads. The owner observed scheduled lighting resume with no Hand
restore. After the failed mode-only transition, one separately authorized
ALL_SET restored the original Auto configuration at 10:00:07 UTC. A separate
READ_ALL matched all rows and manual registers, and the owner confirmed
scheduled lighting returned. RC5 runtime remains unchanged.

### Proposed native-first behavior

Default new native-first configurations to Auto. Keep explicit Manual and
existing controller-managed configurations intact. Let the lamp own its
published baseline. Avoid routine Hand output, ALL_SET and clock sync in
native operation. Treat Preview as a temporary overlay while Auto is active
and verify its duration across a native schedule tick before using it for
Feed or Maintenance. Keep timed overrides that require sustained Hand
disabled by default in native-first mode.

A future verified mode-only restore should serialize overrides with a durable
record of the prior intended mode and expiry. On cancellation, expiry,
restart or reconnect, read the lamp first, restore only the intended state
if needed, then physically verify mode and the complete configuration.
Preserve explicit Manual and its values. Expose unresolved recovery as such.
Do not replay stale overrides or infer restoration from TCP transmission.
The observed mode-only failure blocks that restore path on this lamp. A
controller, host or link failure during Hand can strand the lamp in Manual
even if graceful restoration works on another firmware version.

| Effect | Native-first treatment |
| --- | --- |
| Base schedule, presets and profiles, fixed schedule shift and static brightness scaling | Publish a reviewed 24-row schedule when explicitly requested. Channel visibility is display-only. |
| Preview, Feed and Maintenance | Temporary overlays. Preview preserved Auto in the focused trial. Feed and Maintenance should stay off by default until their required timing can be achieved without surrendering Auto. |
| Siesta, acclimation and seasonal shift | Schedule transformations in principle. A single reviewed snapshot can approximate them within the row and interpolation limits. Automatic changes across days or sharp in-day edges still need controller logic or new publishes. Keep them off by default in native-first mode. |
| Smooth Ramp and Lunar | The current behavior depends on ongoing controller evaluations and Hand output. Keep them opt-in for controller-managed operation. |

Check native interpolation and clock phase across schedule boundaries and DST
before treating a transformed schedule as equivalent. The controller
evaluates in local time and ALL_SET carries UTC. Avoid recurring persistent
writes to emulate changing effects.

## RC6 Preview investigation

Preview is `AA A5 10 06 [six channel bytes] BB`. The ESP32, PC Bridge and
Android implementations send brightness values without duration or cancel
fields. The ESP32 closes its per-operation TCP connection and states that
a native schedule tick can supersede Preview. That interaction was not
isolated in this physical trial.

The supervised single 2% white Preview returned to scheduled lighting
without cancellation after immediate TCP close. The owner estimated three
to ten seconds. Two frames spaced 2.17 seconds apart showed no obvious
extension. In a separate trial, the lamp returned to its schedule after
Wi-Fi was disconnected about 0.11 seconds after dispatch. Complete
readback after each trial or reassociation matched Auto, all 24 rows and all
six manual registers. These observations establish brief autonomous return
on the tested unit. The exact timeout, renewability and storage behavior
remain unknown. No configuration change was observed. RC6 keeps temporary
effects under the explicitly enabled managed policy.

The owner previously saw a possible gradual change while the lamp was in
Auto and Wi-Fi was disconnected. That does not resolve interpolation
versus hourly steps. A fixed-exposure observation through several samples
between unequal rows and across their boundary can distinguish them without
sending commands. Smooth Ramp remains opt-in until its benefit relative to
the native renderer can be measured.

## Future work

After operational stability, prioritize Temperature Adaptive Lighting and
Home Assistant integration through MQTT. Other candidates are DLI monitoring
and planning, PAR calibration and mapping, Spectrum Lock, Advanced
Acclimation, lighting analytics, a configurable Smooth Ramp interval, and
improved configuration backup and restoration.

## RC6 AMD64 validation

RC6 source is `07769f2949dac4f04552c5cac5dd2e9349fed45b`.
The AMD64 manifest is
`sha256:7ada73880b52b1bd3f73165201019c6f81e37406f7182650d9a20a8803cb1272`.
The OCI archive SHA-256 is
`85b13bb2eb19e93328335f0827286335e28ccd7c718afd7abd9aaeaa426b94c6`.
SBOM and provenance were verified against that manifest. Native Linux
`make check`, the Go race suite, all 18 browser cases and the isolated image
smoke test passed. Trivy 0.77.0 reported zero vulnerabilities and secrets
with the 13 December 13:00 UTC database.

With owner approval, RC6 replaced the running RC5 instance on VM 111
behind the existing time-limited READ_ALL-only relay. Native was selected
offline on a copy of the RC5 data. Authenticated readback confirmed Auto,
all 24 rows and all six manual values. The startup capture contained two
outbound READ_ALL requests and no writes. RC5 and its original data remain
available for rollback. The physical integration remains supervised.
