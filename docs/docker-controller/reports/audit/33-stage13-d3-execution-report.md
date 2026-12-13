# Stage 13 D3 — Nonzero schedule recovery

## Result

**PASS for the bounded simulator recovery criterion.** The exact retained RC3 image evaluated a nonzero Siesta transition while its simulator link was down for 60 seconds. On reconnection it read current simulator state and attempted the current value 10. The simulator sent no acknowledgement, so no successful lamp output or ACK is claimed.

## Test identity and isolation

- Source candidate: e801e7317f529deeb7a394838575a44f3ba3fa4f.
- Retained OCI archive SHA-256: 3a5983154121ffe50b6b757d08d5fc41a47b6993cdbb1ff83e9d23ad19378b63.
- AMD64 manifest/config: 2f484f4147c046c5a4fde697aaab2aa5a900d963b31944e260a31cb4383414b9 / f507ddf085bcf6035231ab19ee58c2e566f9c965cd217a3e7f2eef9b1cbf46bf.
- The image was loaded from the retained archive in disposable VM 114; RC3 source and image were not modified or rebuilt.
- VM 114 used only its isolated simulator interface, no default route, no forwarding, and no physical Wi-Fi or passthrough. The simulator network was guest-local.

## Fixture

The validated K7 Pro snapshot used the unchanged RC3 domain model k7pro, a known 24-row schedule, and Europe/Lisbon time. Its white channel base was 20. Siesta started at 20:27 for 30 minutes at 50 percent reduction, changing the expected effective output from [20,0,0,0,0,0] to [10,0,0,0,0,0]. The fixture is included as controller-fixture.json with its checksum.

## Clock baseline

The host time was read-only checked against the guest immediately before baseline establishment. The guest initially reported TIME_ERROR/STA_UNSYNC, with maxerror and esterror at 16,000,000 microseconds. The approved one-shot guest helper set only ADJ_MAXERROR=0 and cleared only STA_UNSYNC; the kernel reported a valid state with no wall-clock delta. For the formal D3 run, the separate approved keeper set only maxerror to zero every ten seconds and stopped itself after its 120-second limit. It did not write status bits, wall time, frequency, or offset. esterror remained 16,000,000 microseconds. This is a synthetic laboratory state and not evidence of genuine NTP synchronization.

One bounded keeper invocation ran during setup from 20:22:47Z to 20:24:48Z and self-terminated. A second invocation for the formal D3 run began at 20:26:25Z and self-terminated at 20:28:25Z. Each invocation was limited to 120 seconds; the formal outage fit within the second window.

## Outage and observations

The schedule boundary was 20:27 Europe/Lisbon. The runner began taking the simulator veth down at 20:26:51.136Z and confirmed it down at 20:26:51.143Z. It began restoring the link at 20:27:51.148Z and confirmed it up at 20:27:51.155Z. The interface therefore remained down for about 60.012 seconds. The start was about nine seconds before the boundary rather than the nominal 30 seconds; the full outage still included the nonzero transition.

During the outage, RC3 evaluated desired output [10,0,0,0,0,0]. One set_manual attempt timed out while disconnected. Output remained unknown. The simulator could not receive commands while its link was down. Controller logs show bounded read retries with increasing delays, not a retry storm.

After link restoration, RC3 first read the simulator state, then issued one set_manual attempt with payload [10,0,0,0,0,0]. It did not replay the earlier value 20 and did not send a zero/off value. The simulator log contains no persistent schedule command 0x1007. The authenticated status after recovery reported the model match, valid clock, connected simulator, desired and last-attempted output 10, acknowledgements_verified=false, and output.unknown=true.

The simulator intentionally sends no write acknowledgement. Its record of the command is evidence of receipt by the mock only, not lamp acknowledgement or physical output.

## Scope and limitations

The result covers schedule calculation and network recovery with the exact RC3 image against the simulator. It does not establish physical Wi-Fi behavior, K7 Pro V4 firmware behavior, lamp acknowledgement semantics, emitted light, or hardware recovery. D1’s raw authenticated API JSON and later kernel sample were lost during the preceding power outage; D1’s recovered journal and simulator evidence remain separately documented. The D3 post-recovery API JSON was captured and retained here.

Systemd logged that the unit key ConditionPathIsRegular was unknown and ignored. The helper binary and permissions were independently verified before launch, and the D3 run completed under its explicit bounded helper and isolation controls.

## Evidence

Sanitized D3 records and the exact fixture are in evidence/stage13-focused/d3-execution/. SHA256SUMS and its sidecar authenticate the directory contents. Raw captures remain outside the repository in a restricted persistent directory; their source hashes are included in the evidence README.
