# D3 nonzero transition fixture

This sanitized `k7pro` snapshot is the executed D3 fixture and is retained as
the concise input reference. It contains no credentials.

- Timezone: `Europe/Lisbon`.
- Base schedule: all 24 points use white channel 20; all other channels are 0.
- Siesta: starts at 20:27 local, lasts 30 minutes and applies 50% reduction.
- Expected desired output: `[20,0,0,0,0,0]` before 20:27 and
  `[10,0,0,0,0,0]` after the transition.
- The full 60-second simulator-veth outage crossed the transition. It began
  about nine seconds before the boundary rather than the nominal 30 seconds;
  the transition occurred while disconnected.

The exact run records, API observations and simulator/controller logs are in
`../d3-execution/`; see report 33. Simulator write receipts are not ACKs.
