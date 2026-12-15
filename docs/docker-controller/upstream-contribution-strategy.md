# Upstream contribution strategy

## Current status

The production-integration branch is prepared for review against the fork's `master` branch. It has not been submitted to the original upstream repository. No upstream branch or pull request has been created.

## Proposed sequence

1. Complete review of the fork pull request, including the security, compatibility, packaging, and release limitations documented here.
2. Offer the PC Bridge `net.JoinHostPort` correction as a small independent upstream contribution with its IPv4 and IPv6 tests.
3. Discuss the standalone Linux controller with upstream maintainers as an isolated fourth platform. Keep its automation engine, runtime configuration, packaging, and API boundaries separate from ESP32, Android, PC Bridge, and canonical shared UI behavior.
4. Submit focused upstream changes only after maintainers agree on scope and review evidence. Keep Docker packaging and Linux-specific behavior optional to existing platforms.

## Preconditions for an upstream controller proposal

- Preserve upstream protocol behavior, licensing, and all existing platform workflows.
- Keep shared UI changes synchronized and covered across desktop, mobile, ESP32, Android, and PC Bridge.
- Present the feature-parity matrix with its tested, inherited, unverified, and not-applicable distinctions.
- Obtain maintainer review of lamp acknowledgement uncertainty, controller-managed connectivity risks, and the Linux networking model.
- Validate any hardware claims against the exact lamp models and firmware tested. Do not claim universal compatibility or unattended safety.

The fork's draft release does not authorize an upstream merge, image publication, tag, or physical lamp test.
