# RC7 prioritized managed-effects validation

Status: RC6 remains deployed and healthy. RC7 source commit d819fba passes
make check, Go race tests, and 20 desktop/mobile browser cases. The native AMD64
image is built and has passed an isolated startup/health smoke. Physical
validation and deployment await one consolidated owner authorization. No lamp
writes have been issued.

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

Do not deploy RC7 for physical validation until automated verification passes
and the owner authorizes supervised validation. The output-policy transition,
schedule-derived Manual output, each effect command, and any required ALL_SET
restore require separate physical-write authorization. Restoration uses at
most one ALL_SET per explicit attempt, only when fresh READ_ALL shows a
mismatch; uncertain outcomes require a new read and explicit retry.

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

RC6 revision 07769f2 remains running and healthy on VM 111. The RC7 image is
loaded in the VM image store under its separate rc7-d819fba tag; no RC7
container is running there. Keep the existing RC6 Compose file and
/var/lib/k7-controller/data unchanged. If deployment is approved, use a
separate RC7 data copy. Rollback is stopping RC7 and starting RC6 again with
the existing Compose file, RC6 image, and original data; do not point RC6 at
RC7 data. The current native-first observation was not interrupted by the
build or local smoke; record any approved version cutover as an observation
interruption.

Request one consolidated authorization before deploying RC7 on VM 111 or
sending any physical lamp writes. Authorization should cover the managed-entry
schedule-derived output, Lunar, Siesta, Seasonal Shift, Smooth Ramp, and the
single guarded Auto restoration when needed. Until then, RC6 remains active.
