# Docker controller browser acceptance

Run from a checkout with the integrated controller, shared UI and preset files.
The tests require Go (see `docker-controller/go.mod`), Node.js 20 or later, npm,
a POSIX shell and Chromium's system libraries. The test-only dependency and
browser downloads stay under this directory. The controller image needs neither.

```sh
cd docker-controller/tests/browser
npm ci --ignore-scripts --no-audit --no-fund
npm run browser:install
npm test
```

To select one emulated layout, use `npm test -- --project=desktop` or
`npm test -- --project=mobile`. To isolate a model, append `--grep k7mini`
or `--grep k7pro`. The two projects run sequentially without retries.

The harness builds the real Go executable and starts a fresh process for each
test. It binds HTTP to an ephemeral port on 127.0.0.1 with explicit
`SECURITY_MODE=insecure-development`, a random bootstrap password in a temporary
0600 file and isolated temporary data. Both lamp addresses are 127.0.0.1.
The harness checks that TCP port 1 refuses connections before starting the
controller. Keep this port closed throughout the run. No deployment environment
or live controller credentials are needed. Teardown sends SIGTERM and checks
for a clean exit.

A successful Preview reply and a sent-but-unacknowledged status are the only
browser fixtures. The tests label them explicitly. Cancellation goes to the real
offline controller. See the [evidence report](../../../docs/docker-controller/implementation/audit-remediation/06-browser-acceptance.md)
for the scope of these checks and their limitations.
