# Managed output failure and recovery

**Decision for [#5](https://github.com/jpfelgueiras/k7-led-controller/issues/5): keep managed output supervised.** A controller can recover after a fault without protecting the aquarium during the fault. If the lamp is powered but the controller cannot reach it, assume the last Manual brightness could persist through sunset. No maximum exposure time has been established.

For operation without a present operator, prefer a verified lamp-native Auto schedule over effects that require continuous commands. Selecting native policy, restarting the service and seeing a healthy container are not evidence of physical Auto.

## What happens during a fault

| Failure | Controller behavior from code and offline tests | What remains unknown at the lamp |
|---|---|---|
| Planned stop or SIGTERM | Shutdown invalidates the local Preview lease and stops processing. It does not initiate a schedule or clock write. | Neither Manual nor Preview is guaranteed to end on socket close. |
| Process crash or host power loss, lamp still powered | No cleanup can run. A restart can load persisted managed policy and its original native target. An expired timed mode is not replayed with a trusted clock. | Whether output changes at all before recovery, including at the next schedule boundary. |
| Wi-Fi loss with controller running | A failed probe marks connectivity lost and invalidates Preview. Fallback and synchronization are unknown. After a successful read, eligible managed operation reconciles current demand, not missed commands. | Time to reconnect, actual brightness during the gap and whether firmware resumes Auto. Reconciliation may send Manual output, not Auto. |
| Link loss after a restore write | Without exact readback the restore remains pending. Restart does not authorize another write. A fresh explicit attempt can verify an already matching lamp without rewriting it. | Whether the first write took effect. Transport success is not confirmation. |
| Lamp also loses power | No service action can maintain lighting while the lamp is unpowered. After power returns, read the lamp again. | Boot mode, clock retention, stored schedule and actual output after simultaneous outages. |

### Operator response

1. Before planned downtime, stop managed effects while connected. For an unexpected outage, inspect actual lighting immediately and use the site's independent lighting contingency if necessary. Do not wait for a software timer to protect the tank.
2. With connectivity restored, check clock trust, model, physical mode and the complete schedule. Review external edits rather than overwriting them. A saved managed policy can resume; do not assume restart defaults to native.
3. Stop active overrides and select native operation. If the baseline is missing or conflicts with the saved schedule, resolve that discrepancy first. A pending restore blocks managed output, not the lamp's previous physical output.
4. Review the current lamp state and original target. Explicitly confirm guarded restoration including the UTC clock write. A fresh matching read skips the write; otherwise the controller attempts at most one full configuration write per confirmation. Verify Auto, every schedule row and all manual registers. If uncertain, re-read before deciding whether to confirm again.
5. Check the actual light and its next scheduled transition. Matching configuration is not optical verification. Do not use a mode-only toggle as a substitute for verified restoration.

## Evidence and limits

- **Controller implementation:** [runtime](../../docker-controller/internal/app/app.go), [output policy](../../docker-controller/internal/app/operation.go) and [guarded restoration](../../docker-controller/internal/app/native_restore.go). Preview is an in-memory controller lease (10 seconds by default, maximum 30). A new request replaces the lease; stale cancellation cannot cancel the replacement. Expiry permits local reconciliation. Neither renewal nor cancellation proves a firmware timer was set or reset. Feed and Maintenance depend on controller timing; Smooth Ramp has no natural expiry.
- **Protocol and app research:** [Android 2.0.3 findings](https://github.com/jpfelgueiras/k7-led-controller/issues/8#issuecomment-7968906628) distinguish Preview from Manual and full schedule writes. One demonstration screen sends a disable command after four minutes **from the app**. This is not a lamp watchdog. No bounded firmware override or autonomous Manual fallback was established. [#6](https://github.com/jpfelgueiras/k7-led-controller/issues/6) tracks acknowledgement evidence.
- **Offline tests:** The TCP simulator disconnects mid-response and later observes a controller output attempt. Fake lamps exercise stale Preview rejection after reconnect, expiry at startup, and failed readback followed by restart from a file-backed pending snapshot. These are not physical Wi-Fi failures, power cuts or measurements of light. Run from `docker-controller/`:

  ```sh
  go test -count=1 ./internal/app -run 'Test(AuditProductionTransportReconcilesAfterReconnect|PreviewDisconnect|ExpiredTimedModeStartup|UnverifiedRestore|NativeRestore)'
  ```

- **Prior supervised observations — one K7 Pro IV, firmware unidentified:** [Existing evidence](known-limitations.md#evidence-classes) includes one guarded Auto restoration with matching readback, brief Preview, Maintenance expiry and a short power cycle/reconnect. Preview reportedly reverted after seconds; duration and renewal were not qualified. Mode-only restoration was unreliable. None establishes a bound after loss of the controller. No new physical trial was performed.
- **Other hardware and community reports:** No independently verified community fallback result was available in the reviewed material. Mini, other Pro revisions and other firmware remain unqualified. Track each separately in [#2](https://github.com/jpfelgueiras/k7-led-controller/issues/2).

## What would justify unattended use?

The [experimental native Auto ramp](decisions/native-auto-smooth-ramp.md) edits the schedule instead of using managed Manual output. Its recovery record and shutdown handling apply only to that separate opt-in mode.

If a hard limit on excess illumination is required, protection must work **without the controller, its host power or its Wi-Fi**. A demonstrated lamp-side timeout that returns to the correct schedule could meet that need. Otherwise an independent, separately validated safeguard is necessary. A container restart policy, alarm or shutdown hook alone cannot enforce the limit. Repeated schedule writes proposed in [#10](https://github.com/jpfelgueiras/k7-led-controller/issues/10) are not a proven fallback.

Before changing this decision, define acceptable intensity, maximum exposure duration and safe recovery behavior for the installation. Require separately authorized, supervised bench evidence with an independent light measurement and a recovery plan; the [existing physical procedure](supervised-physical-validation.md) does not authorize outage trials.

For each exact model and firmware, record the starting mode, clock, schedule, controller version and measured output. Compare loss of process, host power, Wi-Fi and lamp power separately, including across lights-out. Distinguish single Preview expiry from renewal, cancellation and loss immediately after renewal. Observe **before reconnecting** to separate autonomous fallback from controller action. Repeat at different schedule boundaries and verify bounded output, clock, schedule integrity and recovery after reconnect. Record failures and timing ranges, not just successful readbacks. Unknown firmware or unmeasured scenarios remain unqualified.
