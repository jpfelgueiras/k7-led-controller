# D1 exact-RC3 C-35 execution evidence

**Result: PASS for the exact-RC3 `STA_UNSYNC` suppression and recovery
criterion.** D3 remains open, Gates A–E remain NO-GO, and no physical lamp was
contacted.

These are sanitized copies recovered from VM 114's persistent journal and
simulator log after a power outage. The raw captures are stored outside the
repository at the operator's persistent evidence directory with directory
mode `0700` and file mode `0600`. The raw capture SHA-256 values are listed
below. The sanitizer replaced the guest hostname, validation-only IP
addresses, and temporary guest path; timestamps, states, status bits, payloads
and event order were preserved.

## Artifact and setup

- Runtime source: `e801e7317f529deeb7a394838575a44f3ba3fa4f`.
- OCI archive SHA-256: `3a5983154121ffe50b6b757d08d5fc41a47b6993cdbb1ff83e9d23ad19378b63`.
- AMD64 manifest/config: `2f484f4147c046c5a4fde697aaab2aa5a900d963b31944e260a31cb4383414b9` /
  `f507ddf085bcf6035231ab19ee58c2e566f9c965cd217a3e7f2eef9b1cbf46bf`.
- The controller used the retained archive, UID/GID `10001`, read-only root,
  dropped capabilities, and no `CAP_SYS_TIME`. Simulator networking had no
  default route or external attachment.
- The complete 24-row Europe/Lisbon Pro fixture uses `k7pro` and was accepted
  by unchanged RC3 `domain.Snapshot.Validate()`.

## Observed sequence

At 19:15:33.406Z the simulator returned a state read while the guest kernel
was `TIME_ERROR` / `STA_UNSYNC`; no output-changing command preceded baseline
establishment. At 19:16:16.763Z the approved one-shot guest helper observed
state 5/status `0x40`, `maxerror=esterror=16000000` microseconds, set only
`ADJ_MAXERROR=0`, then cleared only `STA_UNSYNC`. It observed `TIME_OK`,
status `0x0`, maxerror zero, esterror unchanged, and no wall-clock delta.

RC3 sent current nonzero hand luminance `[9,0,0,0,0,0]` at 19:16:17.406Z.
The C-35 helper set `STA_UNSYNC` at 19:16:31.693Z, checked kernel status
every 100 ms while logging approximately once per second, and held it for
exactly eight seconds. All logged samples were state 5/status `0x40`. During
the hold, the simulator received only a read-state request; it received no
lighting, schedule-write, mode, preview, or clock-sync command. The helper
restored status `0x0` at 19:16:39.694Z. Wall and monotonic elapsed times were
both 8000 ms. RC3 attempted current nonzero output `[9,0,0,0,0,0]` at
19:16:40.405Z, within one application tick. Later minute-spaced updates were
ordinary schedule evaluation, not stale replay or an immediate retry burst.

The simulator sends no write acknowledgement. A contemporaneous observation
reported the authenticated controller status response after restoration as
valid clock/model, `automation=auto`, desired and
last-attempted output `[9,0,0,0,0,0]`, `output.unknown=true`, and unverified
acknowledgements. Its raw JSON response was stored only under `/tmp` and was
lost in the outage; it is not represented here as a checksummed file. The
retained systemd and simulator records independently establish the kernel
transition, suppression, restore, and nonzero reconciliation. The status
response remains a transcript-supported observation with a raw-evidence gap.

## Evidence limitations

The synthetic baseline is not genuine NTP synchronization. No wall time,
frequency, offset, `STA_CLOCKERR`, Proxmox host time, or VM 111 time was
changed. This test does not cover kernel `STA_CLOCKERR` or kernel query-error
injection. The post-test zero-mode read that was previously recorded at
19:19:19 was also in temporary storage and did not survive; it is not used as
acceptance evidence. The power outage did not alter the retained helper
journals or simulator log. The VM's post-outage kernel read was unsynchronized
and is not substituted for the missing post-test sample.

Systemd logged that `RuntimeMaxSec` has no effect for the `Type=oneshot`
baseline and C-35 units. Effective `TimeoutStartSec` limits and helper-level
fixed bounds applied; the observed baseline operation was under 1 ms and the
C-35 hold was eight seconds.

## Raw capture hashes

| Recovered raw capture | SHA-256 |
| --- | --- |
| Baseline journal | `ba6de2cd468f9ea2ac1ef572362c1d789becafd41833d62707754b63d0f40075` |
| C-35 journal | `5c87bf9d0d7ffcf0c777f53b7302e92d7dd0cb8df949400f0378ebc6b491f14a` |
| Controller logs | `368f75299b8b20b292b58e2cafd0a4925d8f280b86cf75b5a47bdb47feae85a1` |
| Simulator service journal | `b7f1c71c61ead2437f842c680a8563f45e9cbdd930e09bef1c32274ed36d356e` |
| Simulator protocol log | `5d0ef672317e88a12d1273d5af52b703919babc4149f378f055c4607bf498afa` |

This directory's `SHA256SUMS` and `SHA256SUMS.sidecar` verify the sanitized
files and README; they do not prove the missing API response or post-test
kernel sample.
