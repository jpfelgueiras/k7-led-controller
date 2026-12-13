# Stage 13 focused validation evidence

This evidence tree records the authorized software work in disposable VM 114.
It does not include physical lamp communication.

## D1 preflight

The D1 preflight verified VM isolation, snapshot identity, route state and the
retained RC3 archive. Two zero-mode kernel queries returned TIME_ERROR/state
5, status `0x40` (`STA_UNSYNC`), with guest NTP disabled. The preflight report
and rollback are preserved in `d1-preflight/`; this is not a D1 pass or a C-35
result.

## D17 baseline investigation

The one-shot status-only baseline briefly returned TIME_OK but reverted to
STA_UNSYNC. Read-only sampling showed 21 consecutive samples with
`maxerror=16000000` and `esterror=16000000` microseconds. The raw sample and
kernel/source analysis are preserved in `d17-baseline/`. The owner approved
the bounded maxerror-only setup used by D1 and D3; the synthetic baseline is
not genuine NTP synchronization.

## Current D1/D3 state

The exact retained RC3 image was loaded and its AMD64 identity verified. An
initial container attempt failed during configuration loading because the
fixture used unsupported model value `pro`. The corrected `k7pro` fixture
was accepted by the unchanged RC3 `domain.Snapshot.Validate()` implementation.
D1 passed on recovered exact-RC3 journals and simulator protocol records: the
kernel `STA_UNSYNC` transition suppressed output-changing commands, status
was restored, and the controller attempted current nonzero output within one
tick. The raw authenticated API status JSON and post-test kernel read were
lost in temporary storage during a power outage; they are not claimed as
checksummed evidence. D3 also passed the full 60-second nonzero recovery
scenario across a Siesta transition. Its outage began about nine seconds
before the boundary rather than the nominal 30 seconds; the full outage and
transition-during-disconnection criteria were met. During the outage the
controller attempted current value 10 and timed out; after recovery it read
state and attempted value 10 again. No stale 20 or zero output followed
recovery. Simulator writes are not ACKs; output remains unknown. VM 114 was
rolled back to `baseline-isolated` and isolation/artifact state reverified.
See `d1-execution/`, `d3-execution/` and reports 32–33. The RC3 artifact
remains unchanged and was not rebuilt.

## D3 transition fixture

The executed D3 fixture used a constant nonzero base output of 20 and an
enabled Siesta modifier starting at 20:27 Europe/Lisbon, reducing the expected
output to 10 for 30 minutes. The 60-second outage crossed that boundary; its
actual start was about nine seconds before the boundary. The unchanged RC3
runtime accepted the fixture. The prepared fixture is in `d3-fixture/`; the
exact executed snapshot and outcome are in `d3-execution/` and report 33.

The root `SHA256SUMS` covers this README, the nested evidence directories and
their checksum manifests. `SHA256SUMS.sidecar` pins the root manifest. These
checksums establish evidence integrity only.
