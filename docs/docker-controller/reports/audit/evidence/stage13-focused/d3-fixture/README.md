# D3 nonzero transition fixture

This file is the sanitized, credential-free controller snapshot prepared for
the authorized D3 simulator recovery run. It is not a D3 execution result.

- Model: `k7pro` (`domain.ModelPro` in the unchanged RC3 source).
- Timezone: `Europe/Lisbon`.
- Base schedule: all 24 points use white channel 20; all other channels are 0.
- Siesta: starts at 20:25 local, lasts 30 minutes and applies 50% reduction.
- Expected desired output: `[20,0,0,0,0,0]` at 20:24:30 and
  `[10,0,0,0,0,0]` at 20:25:30.
- Outage: simulator veth down from 20:24:30 through 20:25:30, preserving a
  full 60-second outage across the nonzero scheduled transition.

The unmodified RC3 `domain.Snapshot.Validate()` accepted this fixture. A
temporary source-level evaluator invocation of the unchanged RC3 automation
engine returned the expected outputs above and `NextEvaluationAt=20:25` for
the pre-transition sample. The temporary checker was removed immediately;
the production controller source and image were not changed or rebuilt.

The simulator does not send write acknowledgements. D3 pass criteria remain
those in `24-stage13-nonzero-simulator-preparation.md`: first recovered
nonzero output is the current value 10, with no stale value 20, zero/off
output, persistent schedule write, false ACK claim or retry storm.

`SHA256SUMS` verifies this fixture and README; its sidecar pins that manifest.
