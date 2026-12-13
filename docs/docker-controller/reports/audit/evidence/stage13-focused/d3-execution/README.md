# D3 nonzero recovery evidence

This directory contains sanitized records from the exact-RC3 D3 simulator test. The complete raw records remain outside the repository in a mode-0700 directory with mode-0600 files. The raw directory location is intentionally not published. Raw source SHA-256 values are listed below to preserve provenance.

## Test

The exact retained RC3 AMD64 image was run in isolated disposable VM 114 with a simulator-only guest network. The K7 Pro schedule had a nonzero white base of 20 and a Siesta reduction to 10 at 20:27 Europe/Lisbon. The simulator veth was down for 60.012 seconds, spanning that transition. The start was approximately nine seconds before the boundary rather than the nominal 30 seconds; the transition occurred while disconnected.

During the outage, the controller calculated and attempted current value 10, and the connection timed out. After recovery, it read state, then attempted current value 10. It did not replay 20 or command zero/off. There was no persistent schedule command. The simulator did not ACK. Post-recovery API status was valid/connected, model-matched, output unknown, and acknowledgements unverified.

The approved synthetic clock baseline was established without changing wall time. The formal maxerror-only helper changed no status, frequency, offset or wall time, and stopped at its 120-second limit. This does not claim NTP synchronization.

## Files

- controller-fixture.json — exact fixture used for the formal 20:27 run.
- outage-runner.log — actual veth down/up timestamps.
- simulator-protocol.jsonl — mock requests and responses, including post-recovery current value.
- controller.log — command attempts, timeouts, backoff and reconnection.
- during-outage-status.json and after-recovery-status.json — authenticated status observations.
- during-outage-kernel.txt, after-recovery-kernel.jsonl, and baseline-helper-journal.txt — clock state.
- maxerror-keeper.log — bounded maxerror-only service record.
- prebaseline-status.json, prebaseline-kernel.jsonl, preoutage-status.json, preoutage-kernel.txt, and clock-bracket-before-baseline.txt — preflight and baseline evidence.
- during-outage-network.txt and after-recovery-network.txt — isolated simulator link state.
- baseline-final-journal.txt — final helper service journal.

## Raw source hashes

The following raw captures were hashed in the restricted evidence directory before sanitization:

| Raw file | SHA-256 |
|---|---|
| outage-runner-output.txt | d328cf25b4a76e6baad080cd65e568ba26631283696e233d9e9ecdbd4df8c169 |
| simulator-final.txt | e9404719f60f640c85acb35185c780b0367c422cc38f5046dc101bfbb049d611 |
| controller-final.txt | e29ac6feeba9367c17470673c3f67d06adf213c0d10b9d7f78784256926e8a95 |
| duringstatus.txt | e3ed0e28bcadcd597328fcf255db374a7351387d1f9e08263ae9a40a32cfcf44 |
| postoutage-status-immediate.json | dbee4ec7b32d8cbbf91d4ed11954e226ef2feec4e7c713b76c792db6028a6508 |
| keeper-final.txt | 7f89335173b6342d5d8ba4310dc29c661aa70a2d48aa3fa01e25d57c032cf9a1 |

The sanitized file checksums and this README are covered by SHA256SUMS and SHA256SUMS.sidecar.
