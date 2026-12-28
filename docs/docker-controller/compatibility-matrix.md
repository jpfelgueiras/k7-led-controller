# K7 compatibility and validation matrix

This matrix describes the evidence currently recorded in this repository for the Linux Docker controller. A software model being recognized or a simulator test passing does not establish compatibility with every lamp revision or firmware. Physical observations are limited to the exact unit and operations listed below.

## Evidence labels

- **Software support** means the controller has model-specific code or exposes the model in its configuration. It is not a hardware qualification.
- **Simulator coverage** means automated tests exercise source-derived protocol and controller behavior against fakes or a loopback simulator. Simulator responses are not hardware captures.
- **Community reported** means a traceable report describes a physical lamp and operation. Reviewed community presets are preset data, not compatibility reports.
- **Physically verified** means a supervised physical observation is documented. Readback is configuration evidence; it does not establish an acknowledgement contract or measured optical output.

## Model and environment matrix

| Lamp model / revision | Firmware | Controller version in evidence | Host and Wi-Fi adapter | Software support | Simulator coverage | Community reported compatibility | Physical validation |
| --- | --- | --- | --- | --- | --- | --- | --- |
| K7 Mini; hardware revision not recorded | Unknown | Not identified for physical use | Unknown | Linux Docker controller has a K7 Mini model and channel mapping. | Model selection, channel layout, and model-tagged parity data are tested. The transport loopback simulator's documented model echo is K7Pro-shaped, not a K7 Mini hardware capture. | No traceable compatibility report is recorded here. Community preset files tagged K7 Mini are not device-operation reports. | None recorded. |
| K7 Pro; revision not recorded | Unknown | Not identified for physical use | Unknown | Linux Docker controller has a K7 Pro model and channel mapping. | K7 Pro-shaped state and protocol behavior are exercised by fixtures and simulator tests; these do not establish firmware compatibility. | No traceable compatibility report is recorded here. Community preset files tagged K7 Pro are not device-operation reports. | None recorded for an unspecified Pro revision. |
| One K7 Pro IV unit; exact hardware revision/serial not recorded | Unknown | **RC7** is named in the evidence notes; exact semantic version, image digest, and source revision are not recorded alongside the physical observations. | Host OS, network path, and Wi-Fi adapter are not recorded. | Same K7 Pro model support as above. | Same K7 Pro simulator coverage as above. | No separate community report for this unit is recorded. | Limited supervised observations are documented below. They apply only to this unit and the listed operations. |

## Recorded physical operations

The source for this table is the physical-evidence summary in [known limitations](known-limitations.md#evidence-classes) and the operation-specific notes in [feature parity](feature-parity.md). The repository does not include raw session logs that fill in the missing firmware, host, adapter, exact controller tag, or image digest.

| Operation | Recorded result | Evidence boundary |
| --- | --- | --- |
| Read model, mode, manual values, and schedule | Hardware readback observed on one K7 Pro IV. | No firmware or exact revision recorded. Readback is not proof of optical output or protocol ACK. |
| Schedule read/write | A supervised check is listed for one K7 Pro IV. | No raw read/write transcript or exact controller image identity is recorded here. |
| Guarded restoration to Auto | One supervised RC7 run; saved Auto schedule and six manual values matched later readback and pending state cleared. | This is one observed restoration on one unit. ACK semantics and generalization to other firmware remain unverified. |
| Siesta | One supervised RC7 run with a 25% reduction, followed by disable and guarded restoration. | No optical measurement or broader firmware claim. |
| Preview | A brief supervised check is listed. Preview reportedly reverted after seconds, but duration and renewal were not qualified. | Not a qualified timeout guarantee. |
| Maintenance expiry | An earlier supervised check is listed. | Exact timing and firmware behavior are not recorded. |
| Short power cycle and reconnect | An earlier supervised check is listed. | Does not establish recovery across host, network, Wi-Fi, or lamp power failures, nor unattended behavior. |

No physical validation is recorded for K7 Mini, other K7 Pro revisions, identified firmware versions, Feed, Acclimation, Lunar activation, Smooth Ramp, long-duration operation, unattended recovery, or optical PAR/lux output. Physical Wi-Fi recovery is explicitly unverified. Do not infer a supported firmware range from the simulator or from the model name returned by `READ_ALL`; the current parser does not expose firmware or a complete hardware revision.

## Simulator and software evidence sources

- [`docker-controller/tests/README.md`](../../docker-controller/tests/README.md) explains the loopback simulator, source-derived response offsets, fake support, and limitations. It explicitly says the simulator's model echo is not hardware verified and that ACK meaning is not established.
- [`docs/docker-controller/protocol-acknowledgement-evidence.md`](protocol-acknowledgement-evidence.md) distinguishes transport writes, generic response drains, state readback, and physical application.
- [`docs/docker-controller/feature-parity.md`](feature-parity.md) lists feature-level simulator and physical evidence.
- [`docs/docker-controller/release-notes.md`](release-notes.md) records that native Debian/Ubuntu Ethernet/Wi-Fi route qualification remains unverified; its Docker Desktop rehearsal used loopback and no physical lamp route.

## Recording future evidence

For each physical session, record the exact lamp model and hardware revision (or mark unavailable), firmware (or mark unavailable), controller semantic version and image digest, source revision, host OS/architecture, network path and adapter make/model/driver, operation and limits, starting state, timestamps, readback, observed output or measurement method, operator/supervision, and retained evidence location. Keep community reports, simulator results, and physical observations in separate entries. Do not promote unknown values to verified based on a successful connection or matching register readback.
