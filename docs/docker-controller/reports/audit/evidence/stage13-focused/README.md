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

## Current D1/D3 state at this evidence checkpoint

The exact retained RC3 image was loaded and its AMD64 identity verified. The
first controller container attempt exited before application startup because
the original test fixture used unsupported model value `pro`. No simulator
write was received. The fixture was corrected to `k7pro` and accepted by the
unchanged RC3 `domain.Snapshot.Validate()` implementation, then committed.
At this checkpoint, C-35 injection and D3 scheduled-output recovery had not
run. The clean snapshot rollback remains required after validation.

The root `SHA256SUMS` covers this README, the nested evidence directories and
their checksum manifests. `SHA256SUMS.sidecar` pins the root manifest. These
checksums establish evidence integrity only.
