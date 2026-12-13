# Stage 13 — Controlled Gate A Physical Bench Protocol

**State:** Draft operating procedure. It is not approval to connect, power or communicate with a lamp. Stage 13 planning performed no physical contact. Gate A remains NO-GO until its entry criteria pass and the owner separately authorizes a completed, test-specific version of this protocol.

**Owner resource update:** The intended lamp is a Noopsyche K7 Pro V4, owner-reported SSID `K7_Pro54538`, presently installed over an 85L stocked reef. Two TMC Reef iON 30 lights are available as possible temporary replacements. The assumed operator is the owner, with timestamped application logs/video, direct visual observation and an immediately accessible physical cutoff; no calibrated optical meter or separate observer is assumed. The proportionality assessment in `25-stage13-bench-proportionality.md` proposes alternatives, but these have **not** been approved. The current protocol's measurement/observer requirements and acceptance criteria remain unchanged until the owner explicitly decides otherwise. Exact serial, revision, firmware, physical channel map and replacement coverage remain unconfirmed. No lamp inspection or connection is authorized.

## 1. Purpose, boundary and time limit

Characterize one supported K7 lamp and firmware using the unchanged RC3 controller on an isolated bench with no stocked aquarium or livestock. Measure the physical output, command/response behavior and recovery for a bounded set of operations. This is not a production, public release, unattended operation or compatibility claim for untested lamps.

**Maximum session:** 120 minutes from lamp energization, including setup under power, measurement, recovery and restoration. The owner and observer must also approve a lower optical exposure ceiling and maximum energized/output duration for every active step. If safe values cannot be established from the selected model's documentation and observer's measurement plan, do not energize the lamp. Do not extend the session or exposure limits to complete a missed schedule transition; reschedule instead.

## 2. Mandatory filled-in authorization sheet

Before a future run, attach a signed sheet containing every item below. A blank, ambiguous or changed field blocks the run. Signatures do not carry to a different candidate, lamp, firmware, host, command set, duration or location.

| Field | Required value before authorization |
|---|---|
| RC3 source candidate | `e801e7317f529deeb7a394838575a44f3ba3fa4f` (must match) |
| OCI archive SHA-256 | `3a5983154121ffe50b6b757d08d5fc41a47b6993cdbb1ff83e9d23ad19378b63` (must match) |
| Target platform manifest/config | Select AMD64 or ARM64 and copy exact digests from Stage 12 evidence |
| Host/guest OS, kernel, architecture, Docker version | Exact versions and whether physical Wi-Fi uses host-managed USB passthrough |
| Lamp identity | K7 Mini or Pro, serial, hardware revision, firmware/app version, channel mapping, OEM power supply |
| Location and isolation | Named non-stocked bench, physical separation from every aquarium, electrical outlet and direct lamp AP path |
| Operator / independent observer | Names and contact; observer has no simultaneous controller operation role |
| Independent power cutoff | Exact breaker/plug and person physically controlling it |
| Optical instrument | Type, serial, calibration date, measurement geometry, sample rate and range |
| Per-channel and total output ceilings | Numeric values justified for this specific lamp and measuring geometry |
| Output exposure windows | Maximum duration for each manual, scheduled, loss/recovery, restart and power-cycle stage |
| Approved configuration and schedule | Complete 24 rows, channel/master values, local timezone, active hour, inactive rows, all modifier states |
| Approved operation budget | Maximum count/timeout per command category; no undocumented commands or persistent lamp writes |
| Original-state recovery | Known original lamp configuration, OEM procedure, independent restore check and tested power isolation steps |
| Controller persistent-data backup | Backup location/hash and restore operator; no secrets in evidence logs |
| Gate A entry evidence | C-35 disposition/result, reviewed software/simulator evidence, open-finding disposition and criteria check |
| Abort contacts and post-test state | Named owner contact, stop/recovery decision-maker and exact final safe state |
| Written owner authorization | Date/time window and specific approval for this exact bench/test sheet |

## 3. Gate A entry prerequisites

These are preconditions to physical connection. Meeting them only makes a specific test eligible for separate authorization.

1. The exact RC3 archive and target platform identities have been independently verified. Do not rebuild, retag as a new candidate or substitute a local image.
2. The exact-candidate C-35 Gate A criterion has passed, or the owner has explicitly approved a written risk disposition for its remaining limitation. Injected clock tests or the earlier Stage 11.1 binary alone do not satisfy exact-RC3 evidence.
3. There is no unresolved high-severity software safety finding and no open output-affecting issue that could make the specified command sequence unsafe.
4. The required RC3 unit/race/integration/UI software results and simulator-only Linux routing results remain traceable. Where an applicable simulator test is missing, complete that before hardware testing. The zero-output network-recovery result does not prove nonzero reconciliation; the owner must decide if a passing nonzero simulator run is required before this bench.
5. The selected model/firmware is within the intended support scope. A known original program and an OEM-supported restore method are documented; the operator can verify restoration without relying on the controller.
6. This protocol's model-specific values, measurement method, schedule, command budget, safe limits, abort values, manual cutoff and rollback fields are complete and independently reviewed.
7. The lamp is physically disconnected from any stocked aquarium. The observer is at the independent cutoff, the operator at the controller, and the bench is clear of water and conductive/combustible hazards.
8. The specific, separate written owner authorization is present. This Stage 13 planning instruction is not that authorization.

## 4. Network and physical isolation

- Use a host-managed Ethernet interface for the authorized LAN management endpoint and a dedicated host-managed Wi-Fi interface connected directly to the selected K7 AP. Record interface names and addresses for this run; do not hardcode a generic `eth0`/`wlan0` assumption.
- Keep Ethernet as the default route. Confirm the lamp AP route selects the Wi-Fi interface and configured source address. Confirm the AP does not replace Ethernet default route or DNS.
- Do not bridge Ethernet and lamp Wi-Fi. Do not enable forwarding or NAT. Use a host firewall policy that blocks unintended fallback from the lamp subnet to the home LAN/Internet. Verify both positive lamp-route selection and negative fallback before lamp communication.
- The controller web listener binds only the selected management LAN address with the approved HTTPS/authentication mode. No Internet-facing port forward or wildcard listener is permitted.
- Keep the lamp's wireless network isolated from every stocked aquarium and unrelated device. Do not attach Wi-Fi passthrough, forwarding, or other host networking unless named and approved in the filled sheet.
- Verify routes, firewall and local management access immediately before lamp power. If the route is ambiguous, conflicting, or changed during the test, stop.

## 5. Exact artifact verification and preflight

1. Verify the archive hash and exact platform identities from the Stage 12 evidence. Record the full immutable image ID, manifest digest, config digest and platform. Check that the running controller is that image and that the approved Compose/runtime settings show UID/GID 10001, read-only root, dropped capabilities, no-new-privileges and persistent `/data`.
2. Verify Stage 12 checksum manifests/sidecars, supported-image evidence and host preflight. Do not install tools, rebuild, pull a replacement image or rely on a mutable tag as identity evidence.
3. Inspect the host route/default route, source selection, firewall, TLS endpoint, authentication, NTP/clock validity and lamp AP subnet conflict. Do not alter host clock or shared networking during the run.
4. Back up the controller data directory and record its owner, mode and path. Confirm exact restoration steps. Do not silently chmod/chown it.
5. Start the controller while the lamp is disconnected. Verify local liveness/readiness, authenticated status, automation running, clock valid, model/settings known and desired output. Lamp unavailability must not cause invalid output to be presented as acknowledged.
6. Identify the lamp visually and by its OEM read-only information. Compare the full channel/model mapping to the approved sheet. A mismatch or incomplete schedule is an immediate stop.
7. Record the lamp's current safe state using OEM-supported read-only controls if available. Preserve the known original configuration. Do not send an undocumented probe or persistent schedule write.
8. The observer checks optical-meter operation, geometry, sample rate, ceiling alarms, power cutoff and camera/log clocks. The observer announces readiness; the operator does not proceed without it.

## 6. Safe initial output and command scope

1. Begin with the controller schedule and manual override set to the approved zero-output state. Confirm measured output is at or below the agreed baseline and the UI/API distinguishes desired, acknowledged and unknown state truthfully.
2. Disable all optional modes and modifiers for baseline: Feed, Maintenance, Siesta, Acclimation, Seasonal Shift, Lunar, Smooth Ramp and any preview. Do not use any command outside the approved UI/API operations listed in the signed sheet.
3. Do not set master or channel values to 100% as a convenience. For each active test, use only the lowest nonzero value in the owner/observer-approved table. Unused model channels remain zero. Enforce both per-channel and measured-total optical ceilings.
4. Prefer transient brightness commands. Do not persist a schedule to the lamp's internal storage unless that exact write is documented upstream, necessary for an objective, listed in the signed command budget and separately approved. Controller-side schedule persistence is allowed only as listed in the sheet and after its backup is verified.
5. Send one operation at a time through the controller's existing serialized path. Record raw request and response and wait for measured output before proceeding. A TCP write, drain or repeated response is not proof of lamp application. Never manually retry an uncertain operation; stop, preserve evidence and ask the owner/observer.

## 7. Test sequence

Each step has a fixed time and command budget in the signed sheet. Missing its window means stop and reschedule; do not speed up, increase output or repeat a command to catch up.

### A. Baseline identity and channel mapping

1. Read lamp state/configuration using only documented upstream commands. Record raw frames/responses, selected model, firmware, schedule/config completeness and supported channels.
2. Compare each value with the preserved OEM baseline and signed model map. Stop before any write if the model, schedule, channel count or returned state is incomplete or inconsistent.
3. Under the approved low-output cap, activate one approved channel at a time only if the signed command list explicitly allows it. Measure the expected physical emitter/channel and turn it back to baseline using the approved transient command. Record that output becomes unknown if an ACK is absent; do not label it successful.

### B. Manual low-output preview

1. Issue one approved lowest-nonzero manual/preview operation for the selected channel set.
2. Record command start, exact bytes, response bytes, controller status, first measured optical change, maximum measured output and end time. The observer states whether physical output matches the approved table.
3. End the preview using its approved cancel/expiry path. Confirm the controller returns to the expected schedule output; no synthetic off command may be sent solely because clock/status is unknown.
4. Any command/measurement discrepancy, unexplained output, failure to cancel, or ambiguous state above the ceiling triggers immediate abort.

### C. Schedule execution

1. Configure the approved 24-row test schedule in the controller's persistent profile: all rows zero except the one named local-time row at the approved lowest-nonzero values; modifiers disabled. Record the before/after controller backup and schedule hash. Do not write a lamp-resident schedule unless separately authorized.
2. Select a session time whose next schedule boundary occurs within the remaining 120-minute session. Use the actual valid wall clock and configured IANA timezone; do not step or fake the clock.
3. Before the boundary, confirm desired zero output and measured baseline. At the boundary, record the effective schedule, desired output, one serialized command/response and optical measurements. At the next approved boundary, return to zero and verify the measured state.
4. If the boundary cannot be reached in the approved window or a timezone/model value is uncertain, stop and reschedule. No manual time change may be used.

### D. Network interruption and nonzero recovery

1. Start only with the approved nonzero schedule output, observer at the cutoff and host route/firewall snapshots saved. No other operation may overlap.
2. Disconnect the lamp-facing Wi-Fi link using the method named in the signed sheet for a bounded duration (default maximum 60 seconds). Leave lamp power on. Do not remove Ethernet or change the home-network route.
3. Record controller connection status, desired output, last acknowledged output/unknown state and every attempted transmission. Confirm retries remain bounded and no output is falsely reported as acknowledged.
4. Restore the same Wi-Fi association and source route. Observe the first recovered communication and physical output. The controller must calculate the current nonzero desired output and reconcile it within the signed bound without replaying stale missed values.
5. Do not repeat this outage. Any unexpected output, duplicate storm, stale replay, or uncertain physical state is an abort.

### E. Controller restart and persistence

1. Keep the lamp powered, on the approved nonzero state and connected. Save current authenticated API status and the controller data backup/hash.
2. Gracefully stop and restart only the exact RC3 controller container once. Do not delete/recreate the persistent data directory or change the image.
3. Verify the saved schedule/profile/settings and active configuration survived. Observe startup health separately from lamp status. After reconnect, verify one current-state reconciliation and measured output within bounds; do not infer success solely from process health or TCP drain.
4. If persistence changed, restart loops, command replay, or output is unexplained, stop and use the abort procedure.

### F. Lamp power-cycle observation (separate sub-authorization)

Power cycling is included as a Gate A exit objective only when the signed sheet separately approves the exact cycle. Before approval, document expected OEM behavior and safe retained output from manufacturer documentation or prior verified records. If lamp behavior is unknown, defer this step and leave Gate A incomplete; do not discover it on a stocked aquarium.

1. Put the lamp in the approved zero-output state and confirm with the optical meter. Record the controller schedule and lamp's last known state.
2. Observer removes lamp power for the signed duration, then operator restores it using the OEM supply. Keep the controller state unchanged and record the lamp output throughout boot/reassociation.
3. Verify the controller does not claim that the lamp resumed an internal schedule unless measured and acknowledged. Confirm safe current-state reconciliation only after the lamp is available.
4. Any startup flash, unexpected intensity or unknown recovery behavior above the preapproved limit is an immediate abort.

## 8. Monitoring and evidence collection

Capture a UTC event log with local timezone/offset, operator and observer initials; exact image/manifest/config IDs; host route/firewall snapshots; lamp identity; before/after controller backups/hashes; raw documented request/response bytes; timestamps, retries and errors; desired, last-acknowledged and unknown output state; measured per-channel/total optical output and instrument metadata; physical photos/video only if separately approved; step timing; every abort or deviation. Never log passwords, tokens, private keys or unrelated network data. Hash the evidence set and retain the original raw data unchanged.

## 9. Abort, manual override and recovery

Abort immediately for any of the following: unexpected brightness/flash, ceiling breach, wrong/unknown model or channel mapping, incomplete schedule, invalid/unknown clock during a time-dependent test, unapproved command/write/retry, missing or discrepant physical measurement, unclear response interpreted as ACK, repeated/unbounded traffic, failure to suppress output when required, stale output after recovery, unexpected route/forwarding, loss of observer/cutoff, inability to authenticate/stop the controller, persistent-state damage, or failure of rollback.

On abort:

1. Observer uses the independent physical power cutoff immediately if output is above limit or uncertain. Do not wait for an API command.
2. Operator stops the RC3 controller using the approved local Docker control, then isolates the lamp AP path without altering Ethernet/home routing.
3. Keep the lamp de-energized until the observer confirms the bench is safe. Do not try experimental protocol commands or repeated reconnects.
4. Use only the previously verified OEM recovery method with the observer present. Restore the original lamp state/configuration and confirm measured output is at or below the agreed final state.
5. Preserve evidence and report all deviations. Gate A returns to NO-GO; no test continuation that day and no later gate proceeds automatically.

The operator may not substitute a browser button, unverified schedule, repeated command, host clock change or Docker privilege increase for the independent cutoff.

## 10. Post-test restoration

1. Disable the test profile and any active manual/preview mode through the approved operation; verify measured zero/baseline.
2. Restore the original OEM lamp program using the verified documented method. If the procedure required no lamp-persistent changes, verify that the original schedule remains intact.
3. Restore the controller's backed-up schedule/settings only if necessary and approved; verify backup integrity and output remains at the approved final state.
4. Stop the controller, disconnect lamp Wi-Fi and lamp power in the approved order. Confirm Ethernet/home route remains unchanged and no forwarding/firewall exception remains.
5. Operator and observer jointly sign final lamp state, data state, deviations and evidence hash. Leave no unattended lamp/controller state.

## 11. Objective Gate A assessment

**Pass only if** all entry criteria were satisfied before connection; the exact candidate was used; model/channel identity was correct; every authorized command and physical output is accounted for and within the approved limits; schedule execution, nonzero link recovery and restart/persistence matched the approved current-state behavior; no stale replay or unbounded retry occurred; desired/acknowledged/unknown status was truthful; ACK semantics are classified only to the level proven by raw response and physical measurement; every required power-cycle/recovery step passed; original state was restored; evidence is complete, checksummed and independently reviewed; and there are no unresolved high/output-affecting safety findings.

**Fail / incomplete if** any required step is omitted, value exceeds the ceiling, command or response is unexplained, a result relies on assumed lamp behavior, rollback is uncertain, evidence is incomplete, a required objective is deferred, or a safety-relevant state remains unknown. Record **NO-GO** and seek a new owner decision. A Gate A pass is limited to this model, firmware, host/network, command set and procedure; it does not pass Gates B–E or authorize production use.

## 12. Authorization record

This procedure is not active until the filled sheet is attached and separately approved. Required signatures:

- Project owner authorizing the named model/firmware, host, location, command/time/output limits and date window.
- Independent safety reviewer approving the entry evidence and stop conditions.
- Operator accepting the exact sequence and recovery steps.
- Observer accepting the independent measurements and physical cutoff role.

**No signature or authorization is recorded in this planning document.**
