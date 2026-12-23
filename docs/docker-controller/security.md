# Security model

## Authentication and browser requests

Standalone mode requires HTTPS and application login. Trusted-proxy mode also requires application login. Insecure-development mode requires loopback HTTP and is visibly reported.

Passwords are stored as PBKDF2-SHA256 verifiers; the bootstrap file is read only when authentication state is absent. Signed sessions expire and use HttpOnly, SameSite=Lax cookies; Secure is enabled outside loopback development. Mutating API requests require same-origin checks and a CSRF token. Login work and request bodies are bounded. Logout rotates the session-signing key and revokes existing sessions.

## Change the administrator password

Sign in and select **Change password** under **Presets** on desktop or **Profiles & Presets** on mobile. Enter the current password, enter a different password twice and select **Save password**. Save the new password in your password manager. Each password must contain 1–1024 UTF-8 bytes.

The controller verifies the current password and atomically replaces the verifier and session-signing key in `/data/auth.json`. All devices must sign in again, including the one that made the change. The bootstrap file stays unchanged. Login and password changes share per-client and global limits. A change reserves two derivations in one work slot. If two changes overlap, the first successful save invalidates the other request.

## Offline recovery

If you forget the password, stop the container and back up the data directory securely. Set a new password-manager value in the bootstrap file, remove only `/data/auth.json`, then restart. This reinitializes authentication without erasing lighting configuration and invalidates existing sessions. Do not remove controller.json. Old backups containing auth.json remain sensitive credentials and must be protected under the same policy.

## Reverse proxies

Forwarded host, scheme and client metadata are trusted only in trusted-proxy mode and only from configured proxy CIDRs. The proxy must overwrite forwarded headers and use HTTPS to clients. Firewall the backend to proxy peers. A proxy configuration error can undermine origin checks or expose the backend; do not allow arbitrary LAN clients to send trusted forwarding headers.

## Files and secrets

The process runs as UID/GID 10001. The data directory must be a real writable directory, not a symlink, and not group/other writable. New directory mode is 0750; persistent files use 0600. Existing ownership and permissions are validated and never silently rewritten. The foreign-owner override bypasses only expected-owner mismatch.

Mount TLS and bootstrap files read-only. Keep passwords, private keys, .env, backups and auth.json out of public source control. The UI export excludes authentication state and TLS secrets, but still contains private configuration.

## Container and network

The image is a static unprivileged Distroless runtime. Compose uses host networking, read-only root, dropped capabilities, no-new-privileges, bounded temporary filesystem and persistent /data. It does not need the Docker socket or privileged mode.

Because host networking bypasses Docker port publishing and bridge isolation, bind a specific LAN address and enforce firewall rules on the host. Keep the lamp AP isolated from the home LAN. Do not expose the service to the public Internet, enable forwarding/NAT, or use router port forwarding.

## Dependencies and vulnerability response

Go runtime dependencies are minimal; browser test tooling is development-only. Review automated dependency and container vulnerability findings for both AMD64 and ARM64 before each release. A scanner result is evidence, not policy approval: review severity, reachability, fix availability and exceptions. Report security issues through a private GitHub Security Advisory for this repository.
