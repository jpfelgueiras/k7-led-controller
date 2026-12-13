# Stage 13 — K7 Pro V4 bench preparation checklist

**State:** Preparation only; no lamp inspection or contact is authorized. Owner-supplied facts are labeled as such. Fill unknowns from existing records or OEM documentation when convenient; they do not block the approved D1/D3 software-only work.

## Known facts

| Field | Current record | Source / confidence |
|---|---|---|
| Intended lamp family | Noopsyche K7 Pro V4 | Owner-supplied; not independently verified |
| Reported SSID | `K7_Pro54538` | Owner-supplied; do not treat suffix as serial number or confirmed model identity |
| Current location | Installed over an 85L stocked reef | Owner-supplied; no physical action performed |
| Possible replacement lighting | Two TMC Reef iON 30 lights available; owner says they can cover this reef and will confirm before any K7 removal | Owner-supplied; not independently verified; no lights moved |
| Operator/resources | Owner as single operator; timestamped application logs/video, direct visual observation and immediately accessible physical power cutoff | Owner-supplied plan; not a physical observation yet |
| Calibrated meter / second observer | Neither assumed available | Owner-supplied |
| Generic RC3 channel array order | White, royal blue, green, UV, cyan, red | `docker-controller/internal/domain/model.go` enum; order of software/protocol fields only |
| Generic RC3 UI labels | White, Royal Blue, Green, UV, Cyan, Red | `shared-ui/` channel UI and app source; not proof of V4 emitter positions |
| Generic limits | Channel byte values are 0–100; master brightness uses app/domain validation | RC3 source; not measured optical output |
| Protocol IDs | `0x1003` sync time; `0x1004` mode; `0x1005` hand luminance; `0x1006` preview; `0x1007` persistent schedule; `0x1008` read all | `arduino/src/K7Lamp.cpp`, `docker-controller/internal/transport/protocol.go`; ACK/output behavior remains unverified on this lamp |

## Obtainable without connecting to the lamp

- **Generic software behavior:** channel array ordering, model enum (`pro`), supported ranges, command framing/IDs and UI labels are available in upstream source. They describe the controller contract only.
- The SSID prefix `K7_Pro` selects the generic Pro family in upstream setup code. Its suffix is not validated as a serial number or V4 identifier. RC3 READ_ALL returns a generic model name plus state/schedule; the protocol does not expose a lamp serial, hardware revision, lamp firmware version or V4 physical emitter map.
- The upstream ESP32 API field named `firmware` reports `K7_FIRMWARE_VERSION` for the ESP32 controller build, not the Noo-Psyche lamp firmware. No lamp-firmware query path was found in the Go protocol, shared UI or Android bridge. Use an existing OEM-app screenshot/export only if already available; do not connect merely to retrieve it.
- **V4 model-specific facts:** exact hardware revision, marketed firmware range, supply rating, documented reset/power behavior, channel/emitter map, and OEM-safe operation limits may be available from the box/label, purchase record, archived manual, official OEM support page or existing screenshots. Record document title/revision and source URL/date; do not infer missing values.
- **Previously visible app data:** if the owner already has saved screenshots/export/logs showing firmware, model, named profile or schedule, they can be transcribed without reconnecting. Opening an app session that contacts the lamp is not permitted until a separate hardware authorization.
- **Identity:** serial is normally available from the lamp/product label or purchase record; the SSID suffix must not be used as a substitute.
- **Original/reset state:** an OEM manual may document a reset and power-recovery procedure, but it does not prove how this firmware behaves. The proprietary lamp's physical ACK meaning, retained state after power loss, and reboot output can only be established during separately authorized physical testing.

## Pending fields before a test-specific protocol can be finalized

| Item | Required record | State |
|---|---|---|
| Serial or local device identifier | Exact identifier or masked serial sufficient to distinguish the lamp; do not publish full serial unnecessarily | Pending owner records |
| Hardware revision | OEM/label terminology and document/photo reference | Pending owner records |
| Firmware | Exact version from already available records/app screenshot; no connection to retrieve it | Pending owner records |
| V4 channel map | OEM physical/emitter labels mapped to RC3 indices 0–5; mark uncertainty and UV | Generic software order known; physical mapping pending OEM evidence/physical validation |
| Power supply | Model, voltage/current/polarity and OEM approval | Pending label/manual |
| Reset and power recovery | OEM steps, expected start mode/output, whether reset is destructive | Documentation can guide procedure; actual behavior pending physical validation |
| Existing lamp state | Known schedule/manual state and reversible restore method | Pending archived record and later authorized observation |
| Replacement reef coverage | Owner confirmation that both TMC lights are installed, functioning and adequate for this reef before K7 removal | Pending; nothing moved |
| Bench location | Dry, ventilated, nonflammable site physically isolated from all livestock and aquarium light spill | Pending |
| Hard cutoff | Exact outlet/switch/plug, independent of controller/network, within operator reach | Owner reports accessible; precise location/rating pending |
| Numeric command caps and exposure | Owner-approved per-channel command values, maximum 5-second preview and 30-second aggregate under proposed limited variant, UV 0 | Pending owner decision; proposed raw command values are not optical limits and are not assumed safe |
| Evidence handling | Timestamped app logs and camera placement/time source; capture commands and operator view without exposing credentials | Planned; no recording yet |

## Safety stop

Until model records and any protocol amendments are approved, the existing meter, observer and optical-ceiling prerequisites remain for applicable physical testing. The proposed A0 read-only and A1 bounded installed phases are described in `31-stage13-layered-physical-validation-proposal.md`; neither is authorized yet. No AP scan, pairing, connection, command or lamp state change has occurred. D1/D3 are approved but currently blocked because guest 114's read-only kernel status is TIME_ERROR/STA_UNSYNC; see report 28 and decision D17.
