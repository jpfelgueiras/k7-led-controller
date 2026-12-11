# D-1 — API Security and Trust Boundary

**Status:** Approved by project owner, 2026-12-11. **Scope:** remediation baseline; no behavior is implemented by this record.

## Decision

All state-changing operations require built-in authentication and authorization. Default standalone mode uses built-in HTTPS, secure sessions, CSRF tokens and Origin validation. Authentication remains enabled in trusted-proxy mode. Forwarded metadata is trusted only when the immediate peer is in an explicitly configured proxy CIDR; identity headers supplied by clients are never trusted. Documentation must prevent direct untrusted access to the backend.

Insecure development mode is opt-in, visibly reported, loopback-only, and intended for isolated tests. It is never a fallback for missing TLS or credentials. No external identity provider is required. Future machine-to-machine authentication remains possible but MQTT/Home Assistant integrations are out of scope.

The contract uses SECURITY_MODE=standalone by default; standalone requires TLS certificate/key files and an initial administrator secret file. trusted-proxy requires TRUSTED_PROXY_CIDRS and an administrator secret; proxy TLS does not disable application authentication. insecure-development requires loopback HTTP_HOST and emits a prominent startup/runtime warning. Missing or invalid security configuration fails closed. Passwords are stored only as salted hashes; session signing material and security state use DATA_DIR protections, mode 0600 where files are used. Sessions are Secure, HttpOnly and SameSite; mutation requests require CSRF and same-origin validation. Health probes disclose no credentials and follow the selected transport security mode.

## Consequences and compatibility

This raises API/config/UI complexity and requires first-run credential setup and recovery documentation. It reduces unauthorized lighting changes and LAN credential exposure. The lamp protocol and ESP32/PC Bridge authentication behavior remain unchanged; shared UI login behavior is capability/platform scoped so existing clients do not acquire Docker-only requirements.

## Acceptance evidence

Test every mutation unauthenticated and authenticated; CSRF/hostile Origin, content type, session expiry/rotation, credential redaction, invalid TLS, proxy CIDR and forged forwarding/identity headers; ensure no unauthenticated fallback and healthcheck behavior in each mode. Verify desktop/mobile login and session recovery. Validate direct backend exposure documentation.
