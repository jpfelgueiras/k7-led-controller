# D-7 — UI Preferences, Status and Capabilities

**Status:** Approved by project owner, 2026-12-11. **Scope:** shared-UI behavior is implemented and 12 desktop/mobile Playwright cases pass; Preview success remains mocked and full browser/API/hardware parity is not claimed.

## Decision

Channel caps and visibility remain UI-local preferences. Desktop and mobile offer consistent controls, and the UI applies caps/visibility exactly once before schedule push. The backend validates submitted values and never reapplies caps or silently remaps channels. The existing `ControllerConfig.ChannelLimits` and `ChannelVisibility` fields are compatibility-only legacy data and are not an active preference source. Preferences are not represented as persisted server configuration, profiles or backups unless a future decision changes that contract.

Expose output status and schedule-warning capabilities independently of log access. Unsupported capabilities are false/unavailable. UI must distinguish lamp connection, desired output, attempted output, acknowledged-if-proven, and actual unknown. Unacknowledged writes are not presented as confirmed. Preserve shared UI compatibility for ESP32 and PC Bridge through platform-specific capability responses and additive behavior.

## Consequences and compatibility

Local preferences can differ by browser/device; this preserves the current client-side model and avoids backend double application. Mobile behavior becomes more consistent. Truthful status can show unknown rather than reassuring “OK”.

## Acceptance evidence

Browser tests on desktop/mobile and Mini/Pro cover caps/visibility applied once, exact pushed schedule, local persistence semantics, capability independence from logs, unavailable functions, disconnected/unknown/failed/connected-unacknowledged states, warnings and upstream-platform regressions.
