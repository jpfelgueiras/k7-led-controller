# RC7 prioritized managed-effects validation

Status: RC7 `rc7-d819fba` is deployed on VM 111 using a separate RC6 data copy.
RC6 is stopped and its image, Compose configuration, and original data remain
available for rollback. The supervised Siesta run and guarded restoration
passed. Seasonal calculation was verified without a lamp write. Lunar and
Smooth Ramp physical checks remain pending suitable schedule windows.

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
  not report instantaneous effective channel output. No PAR meter or locked-
  exposure camera is available. The owner can confirm visible activation and
  safe qualitative behavior directly. Record commanded channel values and
  timing separately from the visual observation. Optical output, PAR, and lux
  remain unmeasured and must not be inferred from commands or READ_ALL.
- Interpolation by the lamp firmware is still unverified. ESP32 software
  interpolates between adjacent hourly rows; that does not establish how the
  lamp renders its own Auto schedule.

## Native Auto interpolation observation

When practical, passively observe an existing low-light interval whose
adjacent schedule rows differ. Keep native policy and physical Auto unchanged;
do not edit the schedule or sync the lamp clock. The owner may note whether the
visible transition appears gradual or step-like from ten minutes before to ten
minutes after the row boundary. Human observation is qualitative and may be
inconclusive. Do not delay effect validation if no suitable interval is
available; lamp-firmware interpolation remains unverified.

## Supervised effect runs

Test only Lunar Mode, Siesta, Seasonal Shift, and Smooth Ramp in this round.
Before each run, read the physical schedule and record native policy, Auto,
model, all 24 rows, schedule digest, and six manual registers. Require
matches_saved=true. Save effect settings. The owner records visible behavior;
controller status and PCAP record commanded channel values and timing. Optical
output, PAR, and lux remain unmeasured. Enabling managed policy may send a
schedule-derived Manual value before the effect command; review and authorize
that expected value. Do not overlap effects.

| Effect | Conservative activation and lifecycle | Functional checks |
| --- | --- | --- |
| Lunar Mode | At night, save settings and cap intensity at 2%. Enable for at most two minutes, then stop explicitly; do not rely on natural expiry. | Record active state, configured cap, commanded channels, start/stop times, owner visual observation, and physical mode. Restore saved settings and verify native Auto and the original rows/registers. |
| Siesta | Save settings. Start a two-minute window at the current Europe/Lisbon time with a 25% reduction; disable after 30 seconds. | Record the calculated commanded channels from status, timing, visible behavior, and physical mode. Do not describe the 25% command as a measured optical reduction. Restore settings and verify native Auto and the original configuration. |
| Seasonal Shift | First run the existing deterministic calculation tests. For a physical run, enable with a maximum shift of 15 minutes only when the current calculation produces a nonzero, conservative output at an existing transition; disable after at most two minutes. | Record the calculated shift, commanded channels, clock/timezone, timing, and visible behavior. The existing physical schedule endpoint publishes saved base rows, not seasonally shifted rows; do not write a modified schedule. If the current date/time produces no safe distinguishable output, keep this effect calculation-verified only. |
| Smooth Ramp | Use an existing transition whose stored channels are at or below 10% and whose adjacent rows differ by no more than 10 percentage points per channel. Start for at most four minutes, then stop explicitly. | Capture commanded progression and the two-minute cadence, owner visual observation, and cessation of managed commands after stop. Verify physical Auto and the original configuration before ending. |

After each effect is stopped or disabled, return policy to native and invoke
the guarded restoration action. A fresh READ_ALL must verify Auto, model, all
24 original rows, and all six manual values. If an ALL_SET is required, send at
most one per explicit attempt with fresh UTC; verify it with another READ_ALL.
A failed or uncertain readback leaves restoration pending and must not trigger
automatic retries. Keep PCAP running to distinguish reads, expected effect
commands, and the one possible restoration ALL_SET. Stop immediately for an
unexpected schedule write, clock-sync command, out-of-bound output, disconnect,
changed baseline, or unknown physical state.

## Physical Auto restoration gate

Changing controller policy from controller-managed to native is **not**
physical restoration. RC6, the deployed baseline, only saves the local policy;
`schedulePush()` returns without sending when policy is native. The operation
status reports `requires_explicit_publication` when physical mode differs.
RC7 source adds an explicit guarded restoration action, but it has not yet been
deployed or hardware-tested.

The RC5 evidence on this K7 Pro IV shows that mode-only `SetMode(Auto)`
(`0x1004`) failed after Hand and left the lamp in Manual. A separately
authorized ALL_SET restored Auto, the original 24 rows, and all six original
manual values. RC6 must use that evidence-based restoration path; upstream
support for SetMode alone is not proof of lamp behavior.

RC7 captures a restore target before managed operation only after READ_ALL
confirms physical Auto, model, all rows, and manual values match the saved
native baseline. Switching local policy back to native leaves persisted
`restoration_pending` state. The explicit restore action first reads current
physical state and compares
the reviewed physical digest and saved restore-target digest. If READ_ALL
already shows the exact target in Auto, it clears pending without ALL_SET.
Otherwise it sends one ALL_SET with the saved schedule, saved manual values,
Auto mode, and fresh valid UTC, then performs READ_ALL. Success requires exact
physical Auto, model, 24 rows, and six manual values. A send error still gets a
readback attempt; a failed/mismatched readback keeps pending visible. There is
no automatic retry; any later attempt requires a fresh read and explicit
confirmation. The operation must never report success from local policy or
command transmission alone.

During supervised validation, the owner authorized managed entry, effects,
and guarded restoration. Restoration uses at most one ALL_SET per explicit
attempt, only when fresh READ_ALL shows a mismatch; uncertain outcomes require
a new read and explicit retry.

## RC7 build and automated checks

- Source: d819fbae5ad0cd36d0650dec4c508a1cb9f50910; image version
  rc7-d819fba. Build ran on VM 111's native x86_64 Buildx builder with SBOM
  and provenance enabled.
- AMD64 manifest: sha256:cfaf384cb025d699fcf4adeb65ace2b1680c8eb0b475754cf34155c5080c83e3
- Image config: sha256:5228fdfa620a973f1b15a9d0c640567646f44350c0a11e577c18c1175ccdd188
- OCI index: sha256:9efaf2b3c85ae184dc3de7d8b392a99023911676e32e32ad2d6ac5281852ea1c
- OCI archive SHA-256: 8f4007d98e76c364306e4f5154ae948759d03f7135b8243c194d5385fb4549ad
- make check and make test-race passed. Playwright passed 20/20 desktop and
  mobile cases. Packaging tests had one Buildx/daemon-dependent skip.
- Trivy 0.77 vulnerability scan of the exact AMD64 image found zero
  vulnerabilities. The repository image-scan wrapper requires both amd64 and
  arm64, so it was not used for this AMD64-only qualification. No ARM64
  qualification was performed.
- Isolated local Docker smoke used the AMD64 image under emulation on an ARM64
  Docker Desktop host, network_mode none, UID/GID 10001, read-only root, and
  temporary data/secrets. Docker health was healthy; liveness/readiness and UI
  returned 200; unauthenticated controller status returned 401. K7 target was
  loopback port 1, so physical lamp access was impossible. This is not a native
  VM startup test or physical validation.

## Operational suitability

- Native Auto remains the lamp-owned normal schedule mode.
- Lunar Mode, Siesta, Seasonal Shift, and Smooth Ramp all require controller-
  managed output and a live controller-to-lamp connection. Connectivity loss
  can prevent a timely stop or Auto restoration; supervise every run.
- Smooth Ramp has no natural expiry. Stop it explicitly before requesting
  guarded restoration.
- Seasonal Shift is calculated by the controller and needs trusted host time.
  The existing physical schedule endpoint writes the saved base rows, not a
  seasonally shifted schedule.
- Functional checks will establish command, state, timing, and visible behavior
  only. They will not establish optical intensity or safe behavior during a
  connectivity failure. Do not treat these effects as suitable for unattended
  operation without separate failure-recovery evidence.

RC7 is running healthy with restart policy `unless-stopped`; the existing
Traefik URL returns verified HTTPS readiness. Its data is a separate copy of
RC6's original files. RC6 remains stopped with restart policy `unless-stopped`;
its original data hashes are unchanged. Rollback is to stop RC7 and start RC6
with the existing Compose file, RC6 image, and original data. Never point RC6
at the RC7 data copy. Record the version cutover as an interruption of the
native-first observation period.

## Supervised RC7 results

- Before managed entry, READ_ALL matched the original K7 Pro Auto baseline:
  digest `3d393c46232a53fd1596f45806237328e31f1cbedbb155348aec5f481e242989`,
  24 rows, and manual values `[50,50,50,50,50,50]`.
- Managed entry sent schedule-derived `[15,45,45,35,45,10]`. READ_ALL showed
  Manual mode, unchanged schedule rows, and manual registers matching the
  command. The owner observed no visible difference, as expected for the same
  channel values as native output.
- Siesta ran with a two-minute configured window and 25% reduction. RC7
  commanded `[11,34,34,26,34,8]`; physical readback showed Manual and 24
  unchanged schedule rows. The owner confirmed a visible, expected change.
  Siesta was disabled after the supervised 30-second observation.
- Guarded restoration sent one ALL_SET at `2026-12-14T17:28:59Z`. Subsequent
  READ_ALL verified Auto, all 24 original rows, original manual values, and
  the original digest. `restoration_pending` cleared.
- With native policy selected, enabling Seasonal Shift at maximum 15 minutes
  returned the expected current calculation of `-15` minutes. Its original
  disabled configuration was restored; physical Auto and the baseline digest
  remained unchanged. This was calculation verification only.
- Lunar was not physically activated: the saved schedule does not permit
  lunar output until its low-light rows begin at 21:00 local time. Smooth Ramp
  was not physically activated: the only qualifying transition is 08:00 to
  09:00, outside this supervised window. Do not shift or rewrite the saved
  schedule to manufacture test windows. No optical measurement was made.
