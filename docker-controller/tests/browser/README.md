# Docker controller browser acceptance

Run with Go, Node.js 20 or later, npm, POSIX shell and Chromium's system libraries. Browser test dependencies and downloads remain in this directory; the controller image does not include them.

```sh
cd docker-controller/tests/browser
npm ci --ignore-scripts --no-audit --no-fund
npm run browser:install
npm test
```

To select one emulated layout, run npm test -- --project=desktop or npm test -- --project=mobile. To isolate one model, append --grep k7mini or --grep k7pro. The desktop and mobile projects run sequentially without retries.

The harness builds the Go executable and starts a fresh process for each test. It binds HTTP to an ephemeral loopback port with explicit insecure-development mode, a random bootstrap password in a temporary 0600 file and isolated temporary data. Lamp addresses point to loopback port 1; the harness verifies that this port refuses connections. No deployment credentials are used. Teardown sends SIGTERM and requires a clean exit.

A successful Preview reply and a sent-but-unacknowledged status are the only browser fixtures. The tests label them clearly. Cancellation goes to the offline controller. These checks do not establish physical lamp behavior. See [known limitations](../../../docs/docker-controller/known-limitations.md).
