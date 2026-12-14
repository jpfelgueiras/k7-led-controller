# RC6 managed-effects validation plan

Status: procedure prepared; no physical writes issued. Validation is intended
to run one effect at a time under direct supervision.

## Existing evidence and limits

- The RC5 handover records one supervised 2% white Preview. The tested lamp
  returned to its schedule after the TCP connection closed; the owner observed
  a roughly 3–10 second return. Readback afterward matched Auto, all 24 rows,
  and all six manual registers. Exact timeout, renewal, and storage behavior
  remain unknown. See `36-rc5-operational-handover.md`.
- RC6 native-first startup and reboot readbacks match the original Auto
  schedule, digest `3d393c46232a53fd1596f45806237328e31f1cbedbb155348aec5f481e242989`,
  and six manual registers. See reports 37 and 38.
- RC6 `READ_STATE` returns mode, schedule, and manual-register values; it does
  not report instantaneous effective channel output. Use a fixed-position PAR
  meter for quantitative output, or a camera with exposure and white balance
  locked for qualitative comparison. Application status and register readback
  alone do not prove physical light output.
- Interpolation by the lamp firmware is still unverified. ESP32 software
  interpolates between adjacent hourly rows; that does not establish how the
  lamp renders its own Auto schedule.

## Native Auto interpolation observation

Do this first, with native policy and physical Auto unchanged. Select an
existing adjacent-hour pair with visibly different channel values. Prefer a
low-light interval; do not edit or republish the schedule. Record output at a
fixed sensor position and fixed ambient conditions every five minutes from at
least ten minutes before through ten minutes after the row boundary. Include
several samples between the two row times. A continuous change between the
row values supports interpolation; a stable level followed by a boundary
change supports a step. No clear trend is inconclusive. Do not sync the lamp
clock as part of this observation; clock-write behavior remains unverified.

## Supervised effect runs

Before each run, take a read-only physical schedule read and record the
controller policy, physical mode, schedule digest, and six manual registers.
Require native Auto, 24 rows, and `matches_saved=true` before starting. Save
the current effect settings for restoration. Do not overlap effects. Record
physical output with the same sensor/camera and take a fresh read-only state
read after activation, cancellation or expiry, and restoration. Enabling
controller-managed policy first performs a read-only baseline check. Its next
automation evaluation may send schedule-derived Manual output before the
effect-specific command; treat that as a physical write and include it in the
authorization. The expected schedule-derived value must be reviewed before
changing policy.

| Effect | Conservative activation and lifecycle | Physical checks |
| --- | --- | --- |
| Preview | Reuse the previously tested 2% white value. Use a 5-second lease. Run once and cancel after 2 seconds; in a separate run allow the lease to expire. | Record measured output and mode during and after each run. Auto return is expected from prior RC5 evidence but must be read back; RC6 managed reconciliation may send its scheduled output afterward. |
| Feed | `duration=1` minute, `intensity=2`. Run once and cancel after 10 seconds; in a separate run allow the one-minute expiry. | Expect Manual while active. Record output, mode, and manual registers after cancellation/expiry; managed schedule output may still leave the lamp in Manual. |
| Maintenance | `duration=1` minute, `intensity=2`. Run once and cancel after 10 seconds; in a separate run allow the one-minute expiry. | Expect Manual while active. Record output, mode, and manual registers after cancellation/expiry; managed schedule output may still leave the lamp in Manual. |
| Siesta | Save current settings. Set a two-minute window starting at the current Europe/Lisbon minute and a 25% reduction. Run once and disable after 15 seconds; in a separate run allow the window to expire. Restore the saved settings. | Confirm measured output only decreases from the current schedule; record mode/registers and verify rows are unchanged. The managed output may put the lamp in Manual. Intensity is the percent reduction. |
| Smooth Ramp | No natural expiry exists; it remains active until stopped. Only test across an existing low-light schedule transition whose stored channel values are all at or below 10%. Activate for up to four minutes across that transition, then stop. If no such interval exists, defer this effect until a safe bound is agreed. | Expect Manual while active. Sample output at two-minute intervals and on stop; record mode/registers. Ramp reevaluates on a two-minute cadence and sends managed output. |

For timed effects, cancellation and natural expiry are separate runs. Stop
immediately if output exceeds the planned bound, physical state is unknown,
the lamp disconnects, a schedule digest changes, or any unrelated command is
observed. Do not proceed to another effect until the previous effect is
inactive and its saved settings are restored.

## Physical Auto restoration gate

Changing RC6 policy from controller-managed to native is **not** physical
restoration. Current code rejects a policy change while managed effects are
active, then only saves the local policy; `schedulePush()` returns without
sending when policy is native. The operation status reports
`requires_explicit_publication` when the physical mode differs.

The RC5 evidence on this K7 Pro IV shows that mode-only `SetMode(Auto)`
(`0x1004`) failed after Hand and left the lamp in Manual. A separately
authorized ALL_SET restored Auto, the original 24 rows, and all six original
manual values. RC6 must use that evidence-based restoration path; upstream
support for SetMode alone is not proof of lamp behavior.

RC6 captures a restore target only after READ_ALL confirms that physical Auto,
model, all rows, and manual values match the saved native baseline. Switching
local policy back to native leaves a persisted `restoration_pending` state.
The explicit restore action first reads current physical state and compares
the reviewed physical digest and saved restore-target digest. If READ_ALL
already shows the exact target in Auto, it clears pending without ALL_SET.
Otherwise it sends one ALL_SET with the saved schedule, saved manual values,
Auto mode, and fresh valid UTC, then performs READ_ALL. Success requires exact
physical Auto, model, 24 rows, and six manual values. A send error still gets a
readback attempt; a failed/mismatched readback keeps pending visible. There is
no automatic retry; any later attempt requires a fresh read and explicit
confirmation. The operation must never report success from local policy or
command transmission alone.

No physical effect test should start until the implementation is reviewed and
the output-policy transition, each effect command, and any managed
reconciliation are separately authorized. Restoring to native also requires
separate write authorization for the verified ALL_SET unless the readback
already matches the target.

## Operational suitability

- Native Auto remains the normal, lamp-owned schedule mode and does not depend
  on an open browser or controller-managed effect loop.
- Preview is a candidate for brief normal use after an RC6 supervised run.
  Prior lamp evidence shows autonomous return within seconds, but the exact
  timeout is unknown; use the controller only while connected and keep the
  preview short.
- Feed and Maintenance expiry/restoration depend on the controller and lamp
  connection. Keep them supervised; do not rely on the lamp to end them if
  the controller or Wi-Fi is unavailable.
- Siesta is a controller-calculated schedule overlay and depends on the
  controller being available at its time boundaries.
- Smooth Ramp continuously uses controller-managed output, has no natural
  expiry, and depends on the controller and lamp connection until stopped.
  Treat it as supervised only until failure and physical restoration behavior
  are validated.

Physical activation, cancellation, expiry, and Auto-restoration writes require
separate owner authorization before the first command. The source restoration
operation is implemented but not deployed or hardware-tested. `go build ./...`
passes; no physical lamp write or effect test has been performed.
