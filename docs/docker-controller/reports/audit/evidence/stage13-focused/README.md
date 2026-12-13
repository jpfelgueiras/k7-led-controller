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
D1 then passed on recovered exact-RC3 journals and simulator protocol records:
the kernel `STA_UNSYNC` transition suppressed output-changing commands, and
the controller attempted the current nonzero schedule within one tick after
restoration. See `d1-execution/` and report 32. The raw authenticated API
status JSON and post-test kernel read were lost in temporary storage during a
power outage; this limitation is recorded and those files are not claimed as
checksummed evidence. D3's full 60-second nonzero recovery scenario remains
unrun. VM 114 must be rolled back to `baseline-isolated`, then reverified,
before D3. The RC3 artifact remains unchanged and was not rebuilt.

## D3 transition fixture

The D3 fixture was adjusted without changing RC3: its constant nonzero base
output is 20, and an enabled Siesta modifier starts at 20:25 Europe/Lisbon,
reducing the expected output to 10 for 30 minutes. The unchanged RC3 domain
validator accepted the fixture, and a temporary invocation of the unchanged
automation evaluator returned 20 before the transition and 10 after it, with
the next evaluation scheduled at 20:25. The 60-second outage remains
20:24:30–20:25:30. This is a prepared input, not a D3 pass; the full recovery
scenario remains pending. See `d3-fixture/`.

The root `SHA256SUMS` covers this README, the nested evidence directories and
their checksum manifests. `SHA256SUMS.sidecar` pins the root manifest. These
checksums establish evidence integrity only.
