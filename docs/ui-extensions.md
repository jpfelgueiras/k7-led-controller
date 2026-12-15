# Shared UI extension contract

The canonical desktop and mobile pages expose `window.K7UIExtensions`, loaded
from `/static/ui-extensions.js`. Platform code may register one API version 1
extension before the page initializer runs. With no registered extension, hook
calls return `undefined` and the existing shared UI continues using its native
API paths.

Hooks currently used by the pages are `initialize()`,
`request({method, url, body})`, `preview(channels)`, `cancelPreview()`,
`deviceChange({device, previous, label})`, `capabilitiesLoaded(platformInfo)`,
`capabilityUI(platformInfo)`, `readDevice(state)`, `nativeFirst()`,
`refreshControllerStatus()`, `refreshTimedMode(kind)`, and
`timedModeStatus(kind, status)`. An extension may return
`{handled:true, value}` from `request` to take ownership of a request; otherwise
the shared UI uses its same-origin JSON request. A `true` result from
`nativeFirst()` or `timedModeStatus()` indicates that the extension handled
that platform-specific behavior. Layouts expose
`data-k7-ui-slot="header"`, `data-k7-ui-slot="controller-settings"`, and
`data-k7-ui-slot="preview-controls"` for
platform-owned controls. These slots and the hook registry are platform-neutral;
Docker endpoints, authentication, operational status, output policy, preview
leases, and physical schedule actions live under `docker-controller/web/`.

Docker builds assemble canonical HTML with the Docker-owned JS and CSS at the
explicit `K7-UI-EXTENSION-SLOT` marker. The assembler validates the contract and
required hooks before copying assets. Generated HTML is build output and is not
committed or synchronized to Android, ESP32, or PC Bridge. `tools/sync_shared_ui.py`
continues to copy only canonical shared assets to those platforms.
