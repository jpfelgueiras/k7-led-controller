# Task 06 browser acceptance evidence

This supplements the [Go consumer report](06-parity-and-assembled-tests.md).
The owner approved Playwright for permanent desktop and mobile coverage.
The harness and dependency lock live in
[`docker-controller/tests/browser`](../../../../docker-controller/tests/browser/README.md).

## Reproduce

From the repository root with the integrated Preview UI and cancellation API,
run the following commands on a development machine where 127.0.0.1 port 1
refuses TCP connections.

```sh
cd docker-controller/tests/browser
npm ci --ignore-scripts --no-audit --no-fund
npm run browser:install
npm test
```

The test branch starts at `210ce7b40e1823ffe8e845591d158f3720806101`.
That baseline alone predates the coordinator's nested Preview response handling
and boolean cancellation result. The run used an isolated copy of the coordinator's
working sources, including `docker-controller/{cmd,internal,go.mod}`, `shared-ui`,
`community-presets` and `pc-bridge/internal/bridge/presets.json`. Key Git blob
IDs at test time were as follows.

| File | Git blob |
| --- | --- |
| `shared-ui/index.html` | `da232630c5434f6cf800286642585fed1d119bb3` |
| `shared-ui/mobile.html` | `73106b42156f257280b73d5810822dc21374d308` |
| `docker-controller/internal/app/services.go` | `e2c1b5eb1cb679f4d26479a79a5de5d9867cb060` |
| `docker-controller/internal/app/app.go` | `6658374568143192cd024cae954d5f55c855b14e` |
| `docker-controller/internal/contracts/contracts.go` | `fd00420806bed9369515fdd184e630fca4620d54` |
| `docker-controller/cmd/k7-controller/main.go` | `77dc150504e25addb0b60560d87409678050672a` |

## Results

On macOS arm64 with Go 1.27.5, Node 26.13.1, npm 11.20.0 and Playwright
1.66.0, the runner reported **12 passed (18.2s)** with one worker and no retries.
Chromium ran as Google Chrome for Testing 160.0.8195.19 from
`.browsers/chromium_headless_shell-1259/chrome-headless-shell-mac-arm64/chrome-headless-shell`.
Each of the six cases ran on desktop (1440 × 900) and emulated Pixel 7 (412 × 839).

| Case | Evidence |
| --- | --- |
| Mini preferences | Three channels. Lowering the white peak from 46 to 45 and hiding blue leave the original schedule intact. Both settings survive a layout change within the browser profile. A fresh profile retains the original values. The outgoing push and subsequent state match all 24 rows after one scaling pass and blue suppression. |
| Pro preferences | The same assertions cover all six channels with distinct inputs to catch lost or reordered values. |
| Authentication, offline output and Preview | Anonymous access returns 401. Login enables CSRF-protected requests. A missing token returns 403 without changing master brightness. A failed read returns 503 while readiness remains available. Actual output stays unknown with no confirmed indicators. On macOS the clock fault also suppresses percentages. The manual slider requests 10000 ms. Omitted, zero (the Go default), 1 and 30000 ms reach the unavailable check and return 503. Negative and 30001 ms return 400. Logout restores 401. |
| Mocked sent status | With a valid clock and no acknowledgement, the displayed target is 12% while the last sent value was 11%. The indicator remains pending and the title says the output is unverified. |
| Cancel after mocked Preview | A browser route supplies `{"ok":true,"preview":{"generation":73,"expires_at":"2030-01-01T10:00:10Z"}}`. Cancel sends that generation with a CSRF token to the real server. The server has no such lease and returns HTTP 200 with `{"ok":true,"cancelled":false}`. |
| Cancel before mocked Preview | Holding the response until after the button click exercises the stale response path. The UI cancels the late generation with the same real server result. |

As a negative control, changing only the expected Mini peak to 44 in a temporary
copy made `npm test -- --project=desktop --grep k7mini` fail at the outgoing
schedule comparison. The final run restored the expected peak of 45.

## Limits

Every case starts a real process in loopback-only insecure development mode,
using an isolated data directory, temporary bootstrap password and closed
lamp endpoint. The test checks a clean SIGTERM exit. The two mocked response
types above exercise browser rendering and request handling. Real successful
lease creation, expiry, cancellation of an active lease and restoration require
separate controller tests. No physical lamp, acknowledgement, native Linux
clock, TLS/proxy browser session, other platform runtime or container was
verified here. This evidence does not establish full parity or release readiness.
