# Native Auto Smooth Ramp: experimental operation

[Issue #10](https://github.com/jpfelgueiras/k7-led-controller/issues/10) adds an opt-in Docker mode. It assumes immediate, step-based firmware behavior. It never uses Manual output. The existing managed ramp is unchanged. Choose the interval before starting; the native ramp owns schedule and settings changes until restoration completes.

## Tick and recovery rules

- Capture a fresh matching physical Auto schedule, model, lamp name and manual registers. Keep this original separate from the user's saved manual preferences. The 24-hour schedule must be hourly and unmodified. Use UTC for row selection because the schedule command also sets UTC. The dashboard's local time may differ.
- Calculate all channels from the original schedule, not the previous temporary row. Run on activation, recovery and UTC interval boundaries. Rebuild all rows from the original before replacing the current hour, including across midnight. Skip identical schedules.
- Journal the expected and proposed schedules atomically **before** dispatch. Verify the mode, lamp identity, schedule and registers on fresh readback. A network response alone never clears a pending write. The software ceiling is 720 attempts per UTC day within a session, including failures, with the last attempt reserved for returning to the baseline. This is not a hardware rating.
- On reconnect or unclean restart, re-read before updating. Recognize an applied pending candidate and calculate only the current tick. Never replay a missed tick. A changed schedule, different lamp, changed registers or uncertain write can pause the session. Review the external state and recover the original on the lamp before stopping. Only an explicit stop may reconcile an unapplied candidate against the previous expected state. Never run another writer concurrently: read and write are not a firmware transaction.
- Stop records restoration intent before reading. An already matching original needs no write. Otherwise restore only a recognized temporary configuration, verify the complete readback, then clear the record. Clean shutdown attempts this within 12 seconds. Loss of power cannot execute cleanup. Keep the data directory intact for recovery; a UI backup does not restore a live session.

Run `go test -count=1 -race ./internal/automation ./internal/app -run NativeRamp` from `docker-controller/`. The [planner](../../../docker-controller/internal/automation/native_ramp.go) and [application tests](../../../docker-controller/internal/app/native_ramp_test.go) exercise software behavior only.

## Why the firmware behavior matters

With 22% at 10:00 and 50% at 11:00, the target at 10:30 is 36%. Replacing the 10:00 row with 36% has three possible outcomes:

| Firmware behavior | Predicted 10:30 output |
|---|---|
| Immediately applies the current row as a step | 36% |
| Interpolates the replacement row toward 50% | 43%, not 36% |
| Latches the value only at the hour boundary | May remain at 22% |

These are predictions, not measurements. First test an **unmodified** native ramp: if the firmware already interpolates correctly, prefer no repeated writes. A frozen temporary schedule still contains 50% at 11:00 and later lights-out rows. This does not prove that the lamp follows them. The 36% row can recur at 10:00 the following day. If firmware interpolates, it can also affect the preceding interval on the next cycle.

## Write exposure

The [encoder](../../../docker-controller/internal/transport/protocol.go) sends a 208-byte full configuration frame: five framing bytes, six manual registers, row count, 24 eight-byte rows, mode and three UTC clock bytes. There is no verified single-row command. At two-minute intervals there are 720 opportunities per ordinary 24-hour day before deduplication, excluding extra recovery attempts. Compare each candidate **schedule** with the last known schedule before encoding the changing clock.

The controller cannot guarantee a firmware write is atomic or that readback proves actual light output. Keep this mode supervised.
