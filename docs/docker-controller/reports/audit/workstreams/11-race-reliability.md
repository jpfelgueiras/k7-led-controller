# Stage 11.1 — Race Reliability Validation

## Result

The two Stage 11 race failures were caused by test fixture timing. No production race, shared-state defect, cancellation defect, or authentication work-budget defect was established. The fixes are limited to test setup in `runtime_test.go` and `consumers_test.go`; the lamp deadline, production authentication, security controls, and behavioral assertions remain unchanged.

The final local full race suite passed on Darwin arm64. On Debian Linux, the baseline app test passed close to its unchanged 12 second read deadline and the baseline consumer login exceeded its 3 second fixture timeout. After the test-only corrections, both affected targeted tests passed five repetitions and two complete uncached Linux full race suites passed on the integrated candidate. The original Stage 11 failures are therefore resolved as test-harness timing failures; this does not change the acceptance gate status.

## Findings and corrections

### App health/assets test

`TestAssembledHTTPHealthStateAndAssetsDuringBlockedLampRead` started the app, which starts a lamp `ReadState` with its existing 12 second deadline, and only then built an authenticated HTTP client. Handler setup and login each perform the production 600,000-round PBKDF2-SHA256 operation. Under the Stage 11 full-suite load, that fixture work consumed enough time for the legitimate lamp probe deadline to expire. The status request then correctly observed `disconnected`, while the test expected `unknown` during a live blocked read. The original Stage 11 log shows the app test failing after about 13.30 seconds; its isolated Linux run passed in 10.75 seconds.

The test now completes authenticated-client setup before `app.Start` begins the bounded probe. The read deadline remains 12 seconds. The blocked-read check, unknown-output expectation, health endpoints, UI assets, and no-command assertions are unchanged. Five local race-instrumented repetitions passed (5.52–5.58 seconds per test).

### Consumer API responsiveness test

`newAuthenticatedConsumerServer` configured a 3 second `http.Client.Timeout` for fixture login. Login runs the same 600,000-round verifier after admission through the production bounded work budget. A client timeout cannot interrupt a verifier already running; `httptest.Server.Close` waits for that request to finish. This explains why the Stage 11 Linux targeted run took 9.838 seconds despite failing at the 3 second login timeout, and the full-suite failure took 11.95 seconds. It does not show that the blocked-transport API requests were slow.

The helper now gives only its login request a separate, bounded 20 second context, then resets the returned client's timeout to 3 seconds. The allowance is about 8.7 times the slowest measured login verifier duration (2.28 seconds under the local full race suite). Stage 11's 11.95 second failing run also shows that the 3 second timeout was reached while the verifier continued running and the test waited for server shutdown. The subsequent blocked-transport requests still have the 3 second client timeout, retain the explicit 1 second responsiveness assertion, and retain all connection, acknowledgement-certainty, and output-certainty assertions. No password hashing parameters, work-budget limits, authentication checks, or production source files changed.

Inspection of `internal/api/security.go` confirmed that password verification is reached only after source, origin, content-type, request-size, and credential checks and successful `TryStart` admission. The work budget remains synchronized, caps in-flight checks at two, allows a burst of ten with refill at 30 per minute, and rejects overload without a waiting queue. No change was made to this behavior.

## Timing evidence

During investigation, temporary timing-only `t.Logf` instrumentation measured the authentication setup, then was removed before final verification:

- Five targeted consumer race repetitions measured bootstrap and login PBKDF2 at about 2.24 seconds each on Darwin arm64.
- With the complete race suite running, app authentication setup took 4.52 seconds; consumer bootstrap and login took 2.38 and 2.28 seconds.
- Five targeted app race repetitions measured app authentication setup at 4.45–4.47 seconds before `app.Start`.

The Linux failure logs remain unchanged under `evidence/stage11-20261212/`. The timing measurements and final local test output are under `evidence/stage11-1/race/`.

## Verification

Platform: Darwin arm64, Go 1.27.5. See `evidence/stage11-1/race/platform.txt`.

All commands below ran from `docker-controller/` with `-count=1` or `-count=5` to avoid cached test results:

| Command | Result |
| --- | --- |
| `go test -count=1 ./internal/app ./tests/consumers` | Passed; app 16.599s, consumers 0.521s |
| `go test -race -count=5 -v ./internal/app -run '^TestAssembledHTTPHealthStateAndAssetsDuringBlockedLampRead$'` | Passed all 5 repetitions |
| `go test -race -count=5 -v ./tests/consumers -run '^TestProductionAPIStaysResponsiveWhileRealTransportIsBlocked$'` | Passed all 5 repetitions |
| `go test -race -count=1 ./...` | Passed all packages; app 20.890s, consumers 5.910s, wall time 21.44s |

The corresponding output is saved in `evidence/stage11-1/race/final-affected-unit.log`, `final-app-targeted-race-count5.log`, `final-consumer-targeted-race-count5.log`, and `final-full-race.log`. Timing-only investigation runs are also preserved there. No race detector reports occurred.

## Linux validation and residual risks

On a clean `a019e71` baseline under Debian 13.8 AMD64, Go 1.27.5, `umask 077`, and `GOMAXPROCS=4`, the coordinator reran both targets with `go test -count=1 -race -v`. The app target passed in 10.76 seconds (package total 11.776 seconds), close to the test's unchanged 12 second lamp-read deadline. The consumer target failed as reported at the 3 second login timeout; the process ended at 9.771 seconds after server shutdown waited for the verifier. These rerun logs are `evidence/stage11-1/race-linux/baseline-app-targeted.log` and `baseline-consumer-targeted.log`. They corroborate the app test's fixture timing sensitivity and the consumer timeout diagnosis.

After correction, both focused Linux targets passed five repetitions on `dd83d42` (the same Go test changes are present unchanged in candidate `5f14baa`):

| Command | Result |
| --- | --- |
| `GOMAXPROCS=4 go test -count=5 -race -v ./internal/app -run '^TestAssembledHTTPHealthStateAndAssetsDuringBlockedLampRead$'` | Passed 5/5; package 55.584s |
| `GOMAXPROCS=4 go test -count=5 -race -v ./tests/consumers -run '^TestProductionAPIStaysResponsiveWhileRealTransportIsBlocked$'` | Passed 5/5; package 50.720s |
| `GOMAXPROCS=4 go test -race -count=1 ./...` | Passed all packages twice on candidate `5f14baa`; one run before migration and one resumed after migration |

The full-suite logs are in `evidence/stage11-1/go-race-linux-pass1.log` and `go-race-linux-pass2-resumed.log`. Before migration, the second run's partial log showed only an early `cmd/k7-controller` package pass and no reported test failure. After migration, a first coordinator retry used the repository root instead of `docker-controller/` and failed before test execution; that command error is preserved in `go-race-linux-pass2-wrong-directory.log`. The corrected run passed. Repository/process checks after migration found no orphan test process. This workstream did not contact a lamp or connect to Wi-Fi.

## Final integrated candidate result

The same test-only correction is present unchanged in final candidate `8daee57846960dc84d6e6a4dd614b0ad30976c6b`. On that candidate, `make check`, a fresh uncached unit suite, a fresh uncached full Linux race suite, and five repetitions of each corrected regression passed. The final full race output is in `../evidence/stage11-1/go-race-final-8daee58.log`; the focused repetitions are recorded in `../evidence/stage11-1/race-regression-final-8daee58.log` and `../evidence/stage11-1/race-linux/`. No race-detector finding or production-code change was reported. This verifies the correction on the final source candidate; it does not change any hardware or security gate.

Gates A–E remain NO-GO. This workstream resolves the race-test harness timing failures only. The final candidate separately passed simulator-only veth routing and packaged `STA_UNSYNC` suppression/recovery; residual blockers include the 46-HIGH image policy result, actual kernel clock-error/query-error states, physical Wi-Fi/lamp behavior, and full ESP32 parity. The 20 second allowance is specific to the consumer test fixture; if a future runtime or platform makes its setup exceed that bound, the test should report the setup failure without weakening its post-login responsiveness assertions.
