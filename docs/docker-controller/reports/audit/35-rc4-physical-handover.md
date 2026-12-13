# RC4 physical validation handover

**13 December 2026. A0 and the supervised Maintenance test passed on the installed K7 Pro IV. D16 remains deferred and Gate A remains NO-GO.**

## Baseline and deployment

VM 111 is running the verified RC4 Linux AMD64 image from source `6c9eb4e5400bbeeb809579afbb41586780318306`, manifest `sha256:08e51b1ad21446b689fbc9d75b835cb2f387e64739b50d4ee4752f27e90eef3f`. Authenticated standalone HTTPS remains available for disconnected UI inspection with the temporary session certificate. The lamp endpoint is loopback-only, lamp Wi-Fi is disconnected, and RC3 is stopped. Ethernet routing and DNS match baseline. [RC4 artifact and verification record](../../implementation/01-transport.md#13-rc4-amd64-candidate-evidence)

## Completed physical validation

- **A0 read and backup passed.** One READ_ALL retrieved a complete 24-row schedule, Auto mode, full logical device name and six manual channel values. The checksummed backup preserves the original response.
- **RC4 supervised read passed.** The production transport decoded the physical response through a write-blocked relay. After disconnecting, the session corrected the local model from Mini to Pro and replayed the same bytes over loopback. The resulting state matched A0, and authenticated Chrome displayed the K7 Pro, Auto mode and all 24 rows. RC4's desired nighttime output was zero on all channels. The owner observed the lamp stayed off.
- **Maintenance passed.** This was RC4's first successful end-to-end physical automation workflow. The owner started the one-minute 25% Maintenance mode in the web UI. The API and automation engine produced the expected logical output, the relay forwarded it, and the owner observed the lamp turn on. RC4 expired the timer automatically and sent the all-zero restoration 60.57 seconds after activation. The owner confirmed the lamp returned to off and stayed off.

| Event | Outbound frame | Inbound response |
| --- | --- | --- |
| Maintenance activation, 23:00:36.967 UTC | `AA A5 10 05 19 08 0E 04 0A 01 BB` | `AB AA A5 A1` |
| Automatic restoration, 23:01:37.540 UTC | `AA A5 10 05 00 00 00 00 00 00 BB` | `AB AA A5 A1` |

The activation vector was 25% white, 8% royal blue, 14% green, 4% UV, 10% cyan and 1% red in logical channel order. The capture contained exactly these two application sends and zero kernel capture drops. No persistent schedule, configuration or clock writes occurred. The private checksummed archive retains the pcap, relay and automation logs, owner observations, cleanup record and UI screenshot. This summary omits network and device identifiers, credentials and the backed-up schedule.

## Outstanding issues

- The web UI displayed Maintenance as active with the remaining time unavailable, although automatic expiry worked.
- The initial cleanup check found a remaining Wi-Fi route. The systemd stop hook repeated cleanup and verified disconnection and restoration of the Ethernet baseline.
- Application-level acknowledgement semantics remain unverified. Both replies were captured as unclassified, and RC4 reported actual output as unknown. The owner's observation confirmed the visible effect and restoration.

## Recommended sequence for the next supervised session

1. **Schedule write and readback.** Reuse the A0 backup, take a fresh read, and agree on a bounded schedule change and the OEM restore path. Compare all 24 rows, mode and manual values after a single separately authorized write. `ALL_SET` also carries UTC clock fields and may persist lamp state, so include both effects and any restoration write in the authorization. Read back before deciding whether to restore. A reply alone does not establish persistence.
2. **Automation effects.** During a stable lighting period, validate one reversible effect at a time against the schedule. Capture desired output, transmitted frame, reply and observed effect separately. Check expiry or cancellation against the scheduled output at the time of restoration.
3. **Reconnection.** Supervise one controller-side Wi-Fi interruption spanning a known schedule transition. Observe lamp behavior while disconnected, then verify RC4 reconciles to the current scheduled output without replaying stale output or sending an unexpected command.
4. **Restart recovery.** Restart RC4 under supervision with preserved local data. Verify readiness, state reload, fresh lamp read and current-state reconciliation. Test lamp power loss or longer outages separately if needed for unattended operation.

Use the existing relay and evidence approach wherever applicable, keep the cutoff and OEM recovery available, and obtain explicit authorization before changing physical output or stored state.
