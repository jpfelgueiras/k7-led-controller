# Known limitations and evidence

[v0.1.0-rc.1](https://github.com/jpfelgueiras/k7-led-controller/releases/tag/v0.1.0-rc.1) is a published prerelease, not a stable release. Publication does not extend the hardware evidence or change the limitations below.

## Release boundary

This is a pre-release for supervised evaluation, not a safety-certified aquarium controller. No claim is made for every K7 Mini/Pro revision, lamp firmware, Wi-Fi adapter, host or Docker Engine. Temperature Adaptive Lighting, DLI, MQTT and Home Assistant are not included.

## Evidence classes

See the [K7 compatibility and validation matrix](compatibility-matrix.md) for per-model software, simulator, community-report, and physical evidence, including missing firmware, host, adapter, and release identity details.

- **Supervised physical evidence:** one K7 Pro IV unit. RC7 guarded Auto restoration completed one supervised run: saved Auto schedule and six manual values matched later readback and pending state cleared. RC7 Siesta completed one supervised run with a 25% reduction, followed by disable and guarded restoration. Earlier supervised checks included a brief Preview, Maintenance expiry, schedule read/write and a short power cycle/reconnect. This evidence covers only those operations and that unit.
- **Simulator evidence:** protocol framing, timeout/retry behavior, partial and invalid responses, command serialization, schedule reconciliation, persistence, browser flows and failure injection. Linux veth checks validate simulated route choice, interface loss/recovery and firewall behavior only.
- **Inherited behavior:** ESP32-derived schedule/effect calculations, defaults and precedence implemented from upstream source. Inheritance is not physical validation of Linux transport or a particular firmware.
- **Not physically verified:** K7 Mini, other K7 Pro revisions, firmware versions beyond the observed unit, Feed, Acclimation, Lunar activation, Smooth Ramp, long-duration lamp operation and unattended recovery. No optical PAR/lux measurement was made.
- **Unknown protocol behavior:** lamp ACK semantics and whether readback proves a command was applied remain unverified. TCP success is transport evidence only. See the [protocol acknowledgement evidence](protocol-acknowledgement-evidence.md) for the source-by-source assessment.

## Connectivity-dependent operation

See the [managed output failure and recovery assessment](managed-output-recovery.md) for the evidence by failure type, operator actions and requirements for independent fallback.

Native-first operation leaves the lamp in its existing mode and does not force Auto on startup. Physical lamp behavior after host shutdown, Wi-Fi loss or power loss is not established for all firmware.

Controller-managed output requires continuous controller-to-lamp connectivity and a trusted clock. If the link is lost, the lamp may hold the last Manual/Hand brightness. The controller cannot guarantee a Preview expiry, Feed/Maintenance restoration, effect stop, Smooth Ramp completion or return to Auto while disconnected. After recovery it recalculates current state rather than replaying missed commands. Smooth Ramp has no natural expiry.

During controller-managed operation, graceful shutdown does not run guarded Auto restoration. Docker stop/SIGTERM, a controlled container restart or host shutdown may leave the lamp holding its last commanded output. A pending restoration remains visible for explicit review after restart. Explicit Manual output is preserved.

Restoring Auto after managed operation requires a fresh physical read and separate explicit confirmation before writing the current UTC clock and saved schedule. The stored native target alone does not grant that confirmation.

The experimental [Native Auto Smooth Ramp](decisions/native-auto-smooth-ramp.md) attempts to restore the original lamp schedule on graceful shutdown under the consent given at start. Power loss, abrupt termination or a lost connection can leave a temporary hourly value on the lamp. Check recovery status after restart. The controller pauses on conflicting edits or uncertain writes.

UI status or TCP response is not proof of lamp acknowledgment or optical output. Supervise managed operations and verify lamp mode/readback after use.

## Effect status and safer use

- Preview is a short controller lease; earlier observation does not prove a specific firmware timeout.
- Feed and Maintenance have configured timer expiries, but safe restoration depends on a working lamp link.
- Siesta, Acclimation and Seasonal Shift are software calculations; hardware evidence is limited to the cited Siesta run and a Seasonal Shift calculation-only check.
- Lunar is disabled in the native-first UI because upstream task/API precedence is not safe to assume across firmware. Calculations are tested, physical activation is unverified.
- Smooth Ramp calculations are tested, but physical behavior is unverified and it can continue until explicitly stopped. Keep it opt-in and supervise every run.
- Guarded Auto restoration is tested in automation and has one supervised physical run on one unit. It requires fresh matching state and explicit UTC clock-write confirmation. Readback does not establish ACK semantics.

Before enabling managed operation, record the physical schedule and mode. Keep the controller and lamp link available, supervise the lamp, and use guarded restoration before maintenance or upgrade. Stop if mode, schedule or output differs from the reviewed target.
