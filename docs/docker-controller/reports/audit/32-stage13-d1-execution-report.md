# Stage 13 D1 — Exact-RC3 C-35 execution report

**Result: PASS for the authorized exact-RC3 `STA_UNSYNC` suppression and
recovery criterion, based on the retained execution records.** The missing
raw API status response is an evidence-retention limitation documented below.
D3 remains open, Gates A–E remain NO-GO, and no physical lamp was contacted.

## Scope and artifact

D1 ran on 2026-12-13 in disposable Debian 13 VM 114 (`6.12.121+deb13-amd64`)
using the retained RC3 image, source revision
`e801e7317f529deeb7a394838575a44f3ba3fa4f`, archive SHA-256
`3a5983154121ffe50b6b757d08d5fc41a47b6993cdbb1ff83e9d23ad19378b63`, and
AMD64 manifest/config digests `2f484f4147c046c5a4fde697aaab2aa5a900d963b31944e260a31cb4383414b9` /
`f507ddf085bcf6035231ab19ee58c2e566f9c965cd217a3e7f2eef9b1cbf46bf`.
The image was loaded from the retained archive; it was not rebuilt. The
controller ran with UID/GID 10001, read-only root, all capabilities dropped,
and no clock capability. The isolated simulator had no external or default
route. Its write records are not ACKs.

The corrected fixture uses model `k7pro`, a complete 24-row Europe/Lisbon
schedule, and was accepted by the unchanged RC3 `domain.Snapshot.Validate()`.
The test schedule produced current white output 9 at the execution time.

## Execution and result

The controller was started while the guest kernel reported
`TIME_ERROR`/`STA_UNSYNC` (`state=5`, status `0x40`). Its log repeatedly
reported that time-based output was withheld because the host kernel was
unsynchronized. The simulator returned a state read at 19:15:33.406Z; it
received no output-changing command before baseline establishment.

At 19:16:16.763Z the approved one-shot guest helper observed state 5/status
`0x40`, maxerror and esterror both `16000000` microseconds, set only
`ADJ_MAXERROR=0`, then cleared only `STA_UNSYNC`. It observed `TIME_OK`,
status `0x0`, maxerror zero, esterror unchanged, and no wall-clock delta.
RC3 sent current nonzero hand luminance `[9,0,0,0,0,0]` at 19:16:17.406Z.

The C-35 helper set `STA_UNSYNC` at 19:16:31.693Z and held it for eight
seconds. It checked the kernel every 100 ms and logged status samples about
once per second; all logged samples were state 5/status `0x40`. During the
hold, RC3 made a state-read request only. No output, schedule-write, mode,
preview, or clock-sync command was recorded. The helper restored status `0x0`
at 19:16:39.694Z. Elapsed wall and monotonic times were both 8000 ms, with no
clock step. RC3 attempted current nonzero output `[9,0,0,0,0,0]` at
19:16:40.405Z, within one application tick. Later minute-spaced writes
followed ordinary schedule evaluation; they were not stale replay or an
immediate retry burst.

The authenticated status response after restoration was reported at the time
as a valid clock, `automation=auto`, model match,
desired and last-attempted output `[9,0,0,0,0,0]`, `output.unknown=true`, and
unverified acknowledgements. The simulator deliberately sends no write ACK.

## Evidence and limits

Sanitized journals and simulator logs, plus their checksum manifest, are in
`evidence/stage13-focused/d1-execution/`. They were recovered from VM 114's
persistent journal and simulator log after the power outage. The raw captures
were saved outside the repository in a persistent directory with mode `0700`
and files mode `0600`; their original hashes are recorded in the evidence
README. The sanitizer replaced the guest hostname, validation-only IP
addresses, and temporary guest path while preserving command values,
timestamps and event order.

The original authenticated API status JSON and a later zero-mode kernel
sample were captured only in `/tmp` and were lost during the outage. Their
contents were summarized at the time but are not independently
checksum-verifiable and are not represented as retained evidence. The D1
suppression, eight-second kernel transition, no-write behavior during the
fault, and current nonzero recovery are independently supported by the
retained helper journals, controller logs, and simulator protocol log.

The baseline was synthetic lab state, not genuine NTP synchronization.
Neither wall time, frequency, offset, `STA_CLOCKERR`, Proxmox host time, nor
VM 111 was changed. The test did not cover kernel `STA_CLOCKERR` or kernel
query failures. Physical Wi-Fi, lamp response, output, and ACK semantics remain
unverified. D3 is still required to close nonzero network recovery.

Systemd noted `RuntimeMaxSec` is ignored for the `Type=oneshot` D1 helpers;
their effective `TimeoutStartSec` limits and helper fixed durations bounded
the actual operations (baseline under 1 ms; C-35 hold 8 seconds). This did not
alter the observed result.
