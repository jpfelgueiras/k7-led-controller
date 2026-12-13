# Stage 13 focused validation — final readiness

**Result:** D1 and D3 software validation completed on the unchanged retained
RC3 image. Gate A and Gates B–E remain **NO-GO**. No lamp hardware was
contacted, and no gate was advanced.

## Candidate and evidence

- Runtime source: `e801e7317f529deeb7a394838575a44f3ba3fa4f`.
- Retained OCI archive SHA-256:
  `3a5983154121ffe50b6b757d08d5fc41a47b6993cdbb1ff83e9d23ad19378b63`.
- AMD64 manifest: `2f484f4147c046c5a4fde697aaab2aa5a900d963b31944e260a31cb4383414b9`.
- Neither runtime source nor image was modified or rebuilt.
- D1 report/evidence: report 32 and `evidence/stage13-focused/d1-execution/`.
- D3 report/evidence: report 33 and `evidence/stage13-focused/d3-execution/`.
- D1 and D3 sanitized evidence manifests/sidecars and the focused evidence
  root were verified. Raw records remain outside the repository in a
  restricted directory; new raw captures were hashed when collected.

## D1 — exact-candidate C-35 `STA_UNSYNC` case

The synthetic baseline helper recorded the original `TIME_ERROR`/`STA_UNSYNC`
state, reset only `maxerror`, then cleared `STA_UNSYNC`; status became valid
without changing wall time. RC3 attempted current nonzero output. The bounded
fault helper held actual kernel `STA_UNSYNC` for eight seconds. During the
fault, the simulator recorded only state reads and no output-changing,
persistent-schedule, mode, preview, or time-sync command. Restoration returned
valid status, and RC3 attempted the current nonzero output within one
application tick. This supports the tested `STA_UNSYNC` suppression and
reconciliation behavior; the simulator does not ACK writes.

The power outage destroyed the temporary raw authenticated API JSON and later
kernel sample. Their previously observed contents are described in the report
but are not checksummed evidence. The recovered journals and simulator log
remain checksummed and support the core test result.

## D3 — nonzero simulator outage and recovery

With exact RC3 and a validated `k7pro` fixture, Siesta changed desired white
output from 20 to 10 at 20:27 Europe/Lisbon. The isolated simulator veth was
down for approximately 60.012 seconds, from 20:26:51.136Z to 20:27:51.148Z.
The outage started about nine seconds before the boundary rather than the
nominal 30 seconds; the full outage and scheduled transition during
disconnection were preserved. During disconnection RC3 attempted current
value 10 and timed out. After recovery it read state, then attempted current
value 10. The captured post-recovery API status showed a valid clock and
matching model, while output remained unknown and acknowledgement unverified.
No stale 20 or zero/off output followed recovery, no persistent schedule write
was observed, and retry backoff remained bounded. These observations establish
controller behavior against the simulator; they do not establish lamp
acknowledgement semantics or physical output.

The approved maxerror-only helper operated for a bounded 120-second window,
setting only `ADJ_MAXERROR=0` every ten seconds. Status remained valid;
`esterror` was unchanged. A systemd warning reported an unknown
`ConditionPathIsRegular` condition, which systemd ignored. Helper identity and
permissions were independently checked; the helper completed within its
configured bound.

## Residual risks and gate status

- C-35 remains partial: kernel-level `STA_CLOCKERR` and `adjtimex` query-error
  behavior were not exercised. D1 covers only `STA_UNSYNC`; the missing raw
  API/kernel captures also limit evidence completeness. No risk disposition
  is approved.
- Physical Wi-Fi association, model-specific V4 channel mapping, lamp output,
  ACK meaning, lamp reset/power behavior, and stocked-aquarium behavior remain
  unverified. No physical contact occurred.
- Planned/In progress/Not analysed ESP32 parity rows remain open. The focused
  source review covered only controls relevant to safe Gate A preparation.
- Packaged DST boundary behavior, ARM64 latency, named-volume permissions,
  full SLSA dependency coverage, historical browser timeout, and Git
  attribution remain open under their existing gate requirements.
- The D3 nine-second timing deviation and ignored systemd condition warning
  are retained in the execution evidence; no acceptance requirement was
  weakened.

VM 114 was shut down, restored to `baseline-isolated`, and restarted. Read-only
verification confirmed its isolated NIC, no default route or forwarding, no
remaining simulator namespace, no Docker images/containers, and the unchanged
retained archive hash. The VM is left at its clean baseline.

Gate A still requires the outstanding C-35 disposition/criteria, completion
and review of a model-specific physical protocol, required device details,
and separate D15 authorization. The proposed proportionality amendments to
the physical protocol have not been approved. Gate D15 physical validation
and D16 gate decision remain pending. D4–D9 and comprehensive parity work stay
deferred. No release, publication, or gate advancement is authorized by this
report.
