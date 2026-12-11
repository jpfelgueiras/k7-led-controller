# Audit Remediation Task 01 — API Security

## Scope and implementation

Implemented the D-1 API security boundary in `docker-controller/internal/api/`.
`api.NewWithError` requires an explicit security mode, protected auth state, and
the corresponding transport settings; the compatibility constructor `api.New`
returns a closed-failure handler when that configuration is absent or invalid.
Health probes remain available according to mode. Every `/api` route, including
read-only API routes, requires a valid session. The public session handshake is
`POST /auth/login`; authenticated clients can retrieve their CSRF token from
`GET /auth/csrf` and revoke sessions with `POST /auth/logout`. Mutations require
one same-origin `Origin` and one matching `X-CSRF-Token`; JSON request routes
require `application/json`. Route methods and payloads remain unchanged for
authenticated clients.

Standalone mode requires configured HTTPS and rejects cleartext requests. It
uses the `__Host-k7_session` Secure, HttpOnly, SameSite=Lax cookie. Trusted-proxy
mode requires external TLS, explicit CIDRs, and an immediate peer in those
CIDRs before forwarded scheme, host, or client-address metadata is considered;
application authentication remains required, and identity headers never grant
access. Local health checks are permitted in trusted-proxy mode; remote health
checks must come from a configured proxy confirming HTTPS. Insecure development
requires an explicit loopback bind and rejects non-loopback requests, including
health requests. Its `INSECURE DEVELOPMENT MODE` warning is returned in
`/api/controller/status` while authentication remains enabled.

Initial authentication state consumes `contracts.AuthStateStore`. The bootstrap
secret is hashed and discarded; the persisted verifier is exactly
`$pbkdf2-sha256$600000$<unpadded-base64url-salt>$<unpadded-base64url-derived-key>`,
using a random 16-byte salt, 32-byte derived key, and constant-time verification.
No plaintext password is persisted or logged. Sessions are HMAC-signed with a
32-byte key stored in the auth state, expire after 12 hours, and carry a random
CSRF token. Logout persists a replacement signing key before clearing the
cookie, revoking copied sessions across process restarts. Auth responses use
`Cache-Control: no-store`; login errors are generic.

Protected API/auth handlers use a nonblocking 32-slot semaphore and return 503
with `Retry-After: 1` when saturated. Request bodies are capped at 1 MiB, with
oversize input returning 413, including chunked requests. Login attempts use a
per-source token bucket with burst 5 and refill 10/minute; it recovers without
permanent lockout. Trusted-proxy client source selection is based only on
forwarded addresses supplied by the configured immediate proxy.

## Findings closed

- **C-01 — missing API authentication/CSRF boundary:** closed in the API
  handler. Unconfigured security fails closed, every `/api` route is protected,
  and all mutation routes are tested unauthenticated and with an authenticated
  session.
- **C-02 — unbounded API concurrency and request size:** closed at the API
  layer with a 32-handler cap and 1 MiB body cap. Overload is rejected before
  service invocation, and health remains responsive during saturation.

## Verification

- `gofmt -w docker-controller/internal/api/*.go` — completed.
- `go -C docker-controller test -count=1 ./internal/api` — passed.
- `go -C docker-controller test -race -count=1 ./internal/api` — passed.
- `go -C docker-controller test -race -count=10 -run 'TestConcurrentHandlerLimitBoundsServiceCallsAndLeavesHealthResponsive|TestRequestCancellationReleasesConcurrencySlot|TestSlowRequestBodyCancellationReleasesHandlerSlot' ./internal/api` — passed.
- `go -C docker-controller vet ./...` — passed.
- `go -C docker-controller build ./...` — passed.
- `git diff --check` — passed.
- `go -C docker-controller test -count=1 ./...` — API and other independent
  packages passed, but the full module run failed in the command, app, and
  consumer packages because `app.Handler()` does not yet pass security options.
  The affected tests are `TestProcessOfflineStartupPersistentScheduleAndGracefulRestart`,
  `TestAssembledHTTPHealthStateAndAssetsDuringBlockedLampRead`, and
  `TestProductionAPIStaysResponsiveWhileRealTransportIsBlocked`; API requests
  receive the intentional 503 `API security unavailable` until the application
  and runtime configuration are wired.
- `go -C docker-controller test -race -count=1 ./...` — the API race suite and
  other independent packages passed; the same three downstream integration
  tests failed for the missing app/runtime wiring above. No API race was
  reported.

The API tests cover the PBKDF2 known vector and verifier format; bootstrap and
auth-store errors; all mutation routes; read authentication; CSRF, Origin,
content type and duplicate cookies; session expiry, rotation, logout and
restart revocation; rate limiting and refill; proxy CIDRs and forged forwarding
or identity headers; all security modes and health behavior; malformed,
exact-limit, oversized and chunked input; concurrency saturation; cancellation;
slow-body cancellation; bounded service calls; and health responsiveness.

## Remaining integration and limitations

- **Task 03/07 dependency:** wire `SecurityOptions` from validated runtime
  configuration and persistent `AuthStateStore`, configure HTTPS or trusted
  proxy mode, and make the executable fail startup when security configuration
  is invalid. Until then, the current assembled application deliberately returns
  503 for `/api/*` rather than exposing unauthenticated API behavior.
- **Task 07 dependency:** the 15-second body-read deadline and Docker Compose /
  `k7-controller healthcheck` integration are HTTP-server/runtime wiring, not
  enforceable by this handler package. They remain open and must be verified
  with the selected transport mode.
- **UI/recovery dependency:** the API exposes a password-based session
  handshake, but desktop/mobile login UX, first-run secret delivery, and
  credential recovery documentation remain unverified and require the owning
  integration work. Existing platform UI behavior was not changed.
- No physical lamp communication or hardware behavior was tested.
