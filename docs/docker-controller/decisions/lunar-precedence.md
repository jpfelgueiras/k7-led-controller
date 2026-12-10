# Decision: Lunar Runtime State and Output Precedence

## Status

Approved from ESP32 source review for software modeling. This decision does not claim physical lamp behavior is verified. Source references are from `arduino/src/Effects.cpp` unless stated otherwise.

## Runtime state

The ESP32 stores two independent flags:

- `gLunarActive`: the Lunar task is explicitly active.
- `gLunarStopped`: suppresses automatic scheduling of Lunar.
- `gLunarConfig.enabled`: enables the automatic Lunar schedule.

The Linux `domain.RuntimeState` therefore has independent `LunarActive` and `LunarStopped` fields. Existing snapshots without `lunar_active` decode as false. Starting Lunar sets `LunarActive=true` and clears `LunarStopped`; stopping Lunar sets `LunarActive=false` and `LunarStopped=true`. Starting manually does not mutate `ControllerConfig.Lunar.Enabled`.

Automatic Lunar eligibility is `config.Lunar.Enabled && !runtime.LunarStopped`. Manual activation uses `runtime.LunarActive` even when automatic Lunar is disabled. Both require the current Lunar window, `lunarScheduleAllowsNow()`, and positive moon illumination before an overlay changes channels. Preserve the existing automatic scheduling cadence separately from manual state transitions.

## Source-derived precedence table

| Mode/state | Source path and established behavior | Linux parity rule | Confidence |
| --- | --- | --- | --- |
| Scheduled auto | `lampWorkerTask`, `scheduleFollowerTask`, and `restoreScheduledOutputNow`: interpolate schedule, apply Siesta, apply master brightness, then optionally overlay Lunar. | Preserve this order and automatic/manual Lunar gates. | Source-established; physical output unverified. |
| Manual output, Lunar inactive | `lampWorkerTask` sends `push.manual`; it does not apply Lunar to this ordinary command. | Send manual output as submitted. | Source-established. |
| Manual output, explicit Lunar active | `lunarTask` does not test `gLampAutoMode`; when no Ramp/Feed/Maintenance flag is active, it builds output from `gLastSchedule`, applies Siesta/master/Lunar and sends it. This can replace manual output. | Match the scheduled-base output while the Lunar task is active and eligible, even if manual mode is set. Do not silently protect manual output from this source-visible path. | Source-established; physical behavior unverified. |
| Smooth Ramp | `rampTask` runs on a 120-second cadence and calculates schedule-derived output, then Siesta/master, then Lunar if eligible. The separate Lunar task suppresses its send during Ramp. `startLunar()` sets active but does not spawn its task while Ramp is active. | Steady-state Ramp output may include a post-master Lunar overlay. | Source-established cadence/order; lamp timing unverified. |
| Feed | Feed profile and intensity are scaled by master brightness. `lunarTask` and `rampTask` suppress ongoing output while Feed is active. `startFeed()` stops Maintenance by changing its flag. | Feed owns steady-state output and suppresses ongoing Lunar/Ramp output. Feed and Maintenance are mutually exclusive in requested state. | Source-established steady state; transition races unresolved. |
| Maintenance | Model-specific maintenance profile, then master brightness. Lamp worker prioritizes Maintenance; `lunarTask` and `rampTask` suppress ongoing output while it is active. `startMaintenance()` stops Feed by changing its flag. | Maintenance owns steady-state output and suppresses ongoing Lunar/Ramp output. | Source-established steady state; transition races unresolved. |
| Explicit Lunar start/stop calls during another mode | `/api/lunar/start` calls `lunarApplyNow()` without a Ramp/Feed/Maintenance guard. `/api/lunar/stop` calls `lunarRestoreNow()`, which sends schedule + Siesta + master without checking auto/manual or timed-mode flags and without Lunar. | Preserve state transitions, but serialize Linux application commands. Do not claim the ESP32 transient race outcome is deterministic. | Source calls established; observed lamp result unverified. |
| Feed/Maintenance expiry or stop | Their tasks clear active flags and call `restoreScheduledOutputNow()` unless the other timed mode is active. Stop functions only clear a flag; they do not join the task. Lunar and ramp tasks may resume on later ticks. | Recompute current output after a mode transition; never queue stale task outputs. Document that Linux serialization makes transition timing more deterministic than the ESP32 implementation. | Source steady state established; transient interleaving unresolved. |

`applyLunarOverlay()` runs after master brightness. It raises channel 1 (Royal Blue) to at least moon intensity for both models, and channel 4 (Cyan) to at least 70% of that intensity for Pro. It does not dim channels. `lunarWindowActiveNow()` and `lunarScheduleAllowsNow()` gate scheduled and task output; the API start helper also checks those gates and positive illumination.

## Unresolved ambiguity and verification

ESP32 FreeRTOS tasks, the lamp worker, and HTTP handlers can each send transient commands. `stopFeed()`/`stopMaintenance()` only clear flags; a task already in progress can still perform its restoration path. Explicit Lunar start may issue a command while a higher-priority steady-state mode is active, and Lunar stop may send a schedule restore while another mode is active. Source does not define a deterministic winner for every interleaving. The Linux app must serialize state transitions and reconcile the latest state; it must not claim byte-for-byte timing parity for these source races.

The exact physical output, lamp mode persistence, and timing for these paths require approved hardware validation on named K7 Mini and K7 Pro models/firmware. No physical test is authorized or implied by this decision.
