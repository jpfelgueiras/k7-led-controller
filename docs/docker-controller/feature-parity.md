# Feature parity and verification

Status labels describe current Linux implementation evidence. Tested means automated tests exist; it does not imply physical lamp validation. Hardware verified applies only to the exact supervised operation and tested unit noted below. Full ESP32 parity and universal hardware compatibility are not claimed.

| Feature | Linux status | Evidence and limits |
| --- | --- | --- |
| Read lamp model, mode, manual values and complete schedule | Tested | Protocol simulator and transport tests; hardware readback on one K7 Pro IV |
| Incomplete schedule rejection and preservation of last valid state | Tested | Deterministic service and persistence tests |
| Edit 24-hour schedule and explicit publication | Hardware verified | API, browser and simulator coverage; one earlier supervised schedule round-trip on one lamp; readback is not ACK proof |
| Manual brightness | Tested | API, service, protocol simulator and channel-range tests; physical manual-brightness behavior was not isolated from the Preview and timed-mode checks |
| Live Preview lease | Hardware verified | Browser, simulator and one earlier brief supervised Preview on one lamp; exact firmware lease, timeout and storage behavior is unverified |
| Master brightness and channel limits | Tested | Domain validation, parity and API tests |
| Channel visibility | Tested | Canonical shared UI; visibility is separate from electrical channel range |
| Built-in/community presets and named profiles | Tested | Shared UI, local catalogs, backup and profile tests |
| Schedule shift | Tested | Deterministic schedule tests |
| Smooth Ramp | Tested | Calculation and service tests; no physical RC7 activation; no natural expiry, remains opt-in |
| Lunar cycle | Tested | Calculations and transitions tested; physical activation not validated; native-first UI blocks activation |
| Feed | Tested | Simulated timed-mode and expiry tests; no equivalent supervised physical RC7 run |
| Maintenance | Hardware verified | Timed-mode tests and one earlier supervised run on one unit; connectivity loss can delay restoration |
| Siesta | Hardware verified | One supervised RC7 run on one K7 Pro IV; 25% reduction observed, then disabled and guarded restoration read back |
| Acclimation | Tested | Deterministic calculation and persistence tests; no physical validation |
| Seasonal Shift | Tested | Deterministic calculation; RC7 result was calculation-only and schedule stayed unchanged |
| Native Auto and guarded restoration | Hardware verified | One supervised RC7 run on one K7 Pro IV; saved Auto schedule/manual values matched later readback and pending state cleared; ACK semantics remain unverified |
| Effective Today and Right Now | Tested | Deterministic automation/API/browser tests; no optical measurement |
| Schedule validation and backup import/export | Tested | Model-specific unit and API tests; import does not resume live output |
| Persistent settings and migration | Tested | Atomic file-store, migration and restart tests |
| Lamp-offline web UI and health endpoints | Tested | Simulator and browser tests |
| Host network recovery | Tested | Linux simulator/veth validation only; does not establish physical Wi-Fi recovery |

Temperature Adaptive Lighting, DLI, MQTT and Home Assistant are outside current scope. Physical tests cover only one K7 Pro IV and the noted supervised sessions. K7 Mini, other K7 Pro revisions, firmware versions, long-duration continuous use and unattended recovery remain unverified. Readbacks do not prove ACK or instantaneous optical output. See [known limitations](known-limitations.md).
