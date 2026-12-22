# Native Auto Smooth Ramp: offline feasibility

Decision for [#10](https://github.com/jpfelgueiras/k7-led-controller/issues/10): **do not enable schedule writes for ramping**. A controller can calculate a temporary row, but there is no evidence that the lamp will apply it at the intended brightness or tolerate the write rate. The production allowance for this experiment is zero. Existing managed Smooth Ramp still uses Manual output.

## What the simulator demonstrates

Run `go test -count=1 -v ./internal/automation -run NativeRamp` from `docker-controller/`. The [test-only model](../../../docker-controller/internal/automation/native_ramp_test.go) uses the existing channel interpolation function. It has no transport, API, scheduler or access to a lamp. A proposed write is an in-memory schedule, not evidence that a firmware update is atomic.

- Start with a verified Auto baseline, physical manual registers and exactly 24 hourly rows. Use lamp time, assumed known in the simulation. Reject other timestamps rather than assuming row index equals hour. The simulation covers the unmodified schedule only, not shifted schedules, channel limits, scaling or concurrent effects.
- On a fresh observation, build from the original, replacing only the current row's channel values. This restores any earlier temporary row in the same proposed frame, including at midnight. Skip identical frames. A changed row at rollover can require a write even when brightness does not change.
- Keep original, last verified schedule, pending candidate and attempt count separate. The restart test serializes this journal before resolving an interrupted attempt. Accept a matching pending result, skip missed ticks and recalculate now. Pause on stale data, mode/model/register mismatch, partial changes, external edits or an unresolved write. Explicit stop can recognize an already restored original. Require a matching observation before clearing a pending restore.
- The synthetic budget counts attempts, not successes, and reserves a final restore. It is not a hardware endurance rating. A failed final write, crash or outage may prevent restoration. JSON round-trip tests are not durable storage or power-loss tests.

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

Do not equate frames with flash erase cycles. Determine storage medium, persistence, endurance, erase granularity, wear levelling and interrupted-write behavior from vendor or separately verified evidence. A successful readback or a short power cycle cannot establish endurance. A production budget must account for other writers, reserve recovery capacity, persist across restarts and resist clock changes.

## Conditions for reconsideration

1. Obtain separate authorization for an isolated bench with independent light measurement and a recovery plan. Record model, firmware, controller revision, clock basis and starting configuration. No tests on an in-service aquarium are authorized here.
2. Compare native interpolation with immediate, delayed and latched application. Verify mode, all timestamps, manual registers, clock drift, timezone and daylight-saving transitions. The controller schedules in local time but writes UTC; do not assume these hours coincide.
3. Measure output before reconnecting through the next row, sunset, lights-out and next-day recurrence. Separate process loss, network outage and interrupted writes. Coordinate with [#16](https://github.com/jpfelgueiras/k7-led-controller/issues/16). [TCP success and readback](https://github.com/jpfelgueiras/k7-led-controller/issues/6) are not optical evidence.
4. Before integration, require a durable write-ahead journal, serialized fresh read/compare/write/verify, explicit conflict handling, protection against importing temporary rows, and a tested write budget. A read cannot exclude an external edit between read and write. Resolve that race or require exclusive control. Never fall back to Manual. Expose observed Auto, temporary row, pending recovery and conflicts in both UIs.

Until then, use the [managed output recovery procedure](../managed-output-recovery.md). This experiment changes neither shutdown behavior nor the safety classification.
