# K7 Controller for Home Assistant

Monitor one NooPsyche K7 Mini or Pro per [Docker controller](../../docs/docker-controller/interface-contracts.md). Home Assistant talks only to the controller. No bridge, MQTT broker or other integration is required.

## Install

1. Copy the entire `custom_components/k7_controller` directory into `<config>/custom_components/` on Home Assistant. The manifest should be at `<config>/custom_components/k7_controller/manifest.json`. Restart Home Assistant.
2. Open **Settings → Devices & services → Add integration → K7 Controller**.
3. Enter the controller HTTPS origin (for example `https://reef.example.org:8443`) and controller password. Use a certificate trusted by Home Assistant that matches the hostname. Paths, embedded credentials, HTTP and redirects are unsupported. For a trusted proxy, preserve the public HTTPS host and port in the controller's forwarded headers.
4. Open the new device. Monitoring starts immediately. Keep the **Set master brightness** number disabled for read-only operation.

Use one consistent URL. The normalized origin identifies the entry and device because this API has no permanent lamp ID. Aliases can create separate entries. The device model comes from the controller configuration. Reload the entry after changing model or upgrading controller capabilities.

Home Assistant stores the password in the config entry. Protect its storage and backups. Session cookies and CSRF tokens stay in memory. An expired session renews on a read. If login fails, use Home Assistant's reauthentication prompt to update the password.

## What the entities mean

A shared 30-second poll reads `/api/controller/status`, `/api/master` and, when supported by `/api/capabilities`, `/api/ramp/status`. Each request has a six-second timeout and a 64 KiB response limit. The whole poll has an 18-second deadline. A failed poll makes the entities unavailable until a successful read.

- **Lamp connectivity** stays visible when the controller is reachable. Off means disconnected or connection unknown. **Last successful communication** shows the last reported exchange and remains unknown until one occurs.
- **Automation running** reports the controller's running flag with a `current_mode` attribute.
- **Configured master brightness** reports the stored setting. Successful communication or configuration changes cannot establish physical light output or firmware acknowledgement.
- **Native ramp** tracks the experimental native Auto session, including restoration. Its attributes include `stopping` and, when reported, `attempts`, `temporary_hour` and `pending_hour` (UTC hours 0–23). Controllers without `native_auto` omit these ramp entities.
- **Native ramp recovery pending** can briefly turn on during verification. **Native ramp conflict** signals a conflict requiring review. Inspect the controller UI before taking action. Only the controller handles lamp reconnection, reconciliation and guarded restoration. Home Assistant never publishes schedules, starts or stops ramps, selects Manual mode or replays missed commands.

## Optional dashboard control

In **Settings → Devices & services → Entities**, show disabled entities, open **Set master brightness** for your device and enable it in its settings. Once loaded, add the number to an Entities dashboard card. Enabling it allows dashboard users and automations with control access to change the persisted setting. This may affect managed output immediately or on later reconciliation, even if the lamp was disconnected when you edited it.

Enter a whole percentage from 0 to 200. Each accepted submission sends one authenticated, same-origin `POST /api/master` with the session CSRF token. Both brightness entities use controller reads. If the controller rejects a setting, check its operating state. If the result is uncertain, check the controller and wait for fresh data before deciding whether to submit again. Writes are never automatically retried.

## Example alert

Paste this into a new automation's YAML editor and replace the example Mini entity IDs with yours. Remove the last two triggers if native ramp reporting is unavailable. The persistent notification appears inside Home Assistant. Check the aquarium directly during outages because the lamp may retain its previous output.

```yaml
alias: K7 aquarium communication and recovery
triggers:
  - trigger: state
    entity_id: binary_sensor.k7_mini_lamp_connectivity
    to: "off"
    for: "00:02:00"
    id: Lamp communication lost
  - trigger: state
    entity_id: binary_sensor.k7_mini_lamp_connectivity
    to: unavailable
    for: "00:02:00"
    id: Controller status unavailable
  - trigger: state
    entity_id: binary_sensor.k7_mini_native_ramp_recovery_pending
    to: "on"
    for: "00:02:00"
    id: Native ramp recovery still pending
  - trigger: state
    entity_id: binary_sensor.k7_mini_native_ramp_conflict
    to: "on"
    id: Native ramp conflict
actions:
  - action: persistent_notification.create
    data:
      title: K7 aquarium
      message: "{{ trigger.id }}. Check the lamp and controller."
mode: queued
```

## Local tests

From the repository root with uv and Python 3.13, run

```sh
cd integrations/home-assistant
uv venv --python 3.13
uv pip install -r requirements-test.txt
.venv/bin/python -m pytest -q
```

The suite uses Home Assistant Core 2026.2.3 through the pinned pytest plugin and a loopback HTTPS simulator with an ephemeral test CA. It exercises setup, duplicate prevention, TLS and authentication failures, session renewal, reauthentication, reload, shared polling, disconnects, recovery, native ramp alerts, malformed responses and opt-in writes including a lost response. No controller, VM or lamp is required.
