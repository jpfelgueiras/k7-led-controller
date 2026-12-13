# Stage 13 — Decisions and Authorizations Required from the Owner

**Current scope:** Focused Gate A readiness software work is complete: D1/D14 and D3/D14 passed their approved simulator-only criteria on the exact retained RC3 image. D1’s raw API/kernel captures lost in the outage remain disclosed; D3 evidence is checksummed. VM 114 was restored to `baseline-isolated`. D15 physical testing and D16 gate decision remain pending; no physical contact, risk acceptance, criterion change, gate advancement, rebuild, or image publication occurred.

## D1 — Exact-candidate C-35 validation

**Approved and executed; core `STA_UNSYNC` criterion passed.** The exact retained RC3 image ran in isolated VM 114 with no clock capability. The synthetic D17 baseline set only `ADJ_MAXERROR=0`, then cleared only `STA_UNSYNC`; wall time, frequency, offset and other status bits were unchanged. The C-35 helper then held actual `STA_UNSYNC` for eight seconds; no output-changing command arrived during the hold, status restoration succeeded, and RC3 attempted one current nonzero output within one application tick. See report 32 and checksummed recovered journals/protocol records. The raw authenticated API JSON and later kernel sample were lost during a power outage and are disclosed as an evidence limitation. `STA_CLOCKERR` and query-error kernel cases remain unverified. No risk disposition is approved.

## D2 — Failure disposition

**Approved.** If C-35 fails, preserve evidence and perform read-only diagnosis only. Further injection, retries, risk acceptance or acceptance-criterion changes require separate owner authorization. Gate A remains NO-GO while unresolved.

## D3 — Nonzero simulator recovery

**Approved, still pending execution.** Use exact RC3 in the disposable validation environment and a clean snapshot separate from C-35. Verify known nonzero output, loss of only the simulator-facing link for the unchanged full 60 seconds, unknown/unavailable status during loss, and bounded current-state reconciliation after recovery with no stale replay or false ACK. The mock intentionally does not acknowledge write attempts. Restore and verify `baseline-isolated`, then use the separately approved maxerror-only keeper for the required duration. Preserve the existing controller VM and physical Wi-Fi configuration.

## D4–D9 — Deferred validation and policy decisions

| ID | Topic | Current decision | Dependency / gate impact |
|---|---|---|---|
| D4 | Packaged IANA timezone and DST boundary | **Deferred.** No guest clock/time injection. | Later time-behavior/release evidence; not a current Gate A entry blocker. |
| D5 | ARM64 QEMU startup latency | **Deferred.** Keep prior >5s / ≤30s evidence as a limitation; do not change the threshold. | Later support/release evidence; not Gate A. |
| D6 | Empty named-volume permissions | **Deferred.** Keep recorded 0755 empty-volume deviation and documented initialization path. | Later packaging/deployment evidence; not Gate A unless a bench data path fails validation. |
| D7 | Historical browser timeout | **Deferred.** Preserve unexplained timeout; no targeted reproduction now. | Later UI/release evidence unless it affects an authorized stop/recovery workflow. |
| D8 | SLSA dependency coverage policy | **Deferred.** Preserve the incomplete `resolvedDependencies` limitation; no rebuild or policy acceptance. | Gate D/release decision. Any rebuild requires a new explicit authorization. |
| D9 | Git tracking-reference attribution | **Deferred.** No provider log request now. | Repository governance/release decision; not Gate A. |

The only parity activity now permitted is source-level review of the safety controls used by the proposed Gate A operation. That focused review is complete and recorded in `27-stage13-safety-controls-source-review.md`. Comprehensive ESP32 feature-parity analysis and implementation remain deferred; all open rows retain their Gate E/release impact.

## D10–D13 — Physical bench preparation

These are preparation decisions only; they do not authorize lamp association or commands.

| ID | Topic | Known / outstanding |
|---|---|---|
| D10 | Lamp identity | Owner identifies Noopsyche K7 Pro V4, SSID `K7_Pro54538`; exact serial/device ID, board revision, firmware and OEM-supported physical channel map remain to be confirmed. |
| D11 | Safe output bounds and observation method | Owner resource profile: one operator, timestamped application logs/video, direct visual observation and accessible physical power cutoff; no calibrated optical meter or separate observer assumed. Proposal 31 classifies A0 read-only and a tightly bounded A1 as potentially in-place, while materially uncertain tests remain isolated. Numeric per-channel command caps, exposure limits and allowed test sequence remain unapproved. Current formal meter/observer/optical-limit criteria remain until explicitly amended. |
| D12 | Bench/recovery readiness | The K7 is currently above a stocked 85L reef. Two TMC Reef iON 30 fixtures are available as possible replacements, but adequacy/coverage must be confirmed by the owner before K7 removal. Bench location, physical isolation, cutoff details, OEM reset/power procedure and rollback record remain to be completed. |
| D13 | Final protocol review | A model-specific protocol must be completed and independently reviewed against confirmed device details and whichever observation safeguards the owner approves. No physical action until D15. |

### D11 proportionality choices awaiting explicit approval

1. **Keep the current requirements:** calibrated optical meter, independent physical observer and numerical optical ceilings. This gives stronger quantitative and human cross-check evidence but may require sourcing unavailable resources.
2. **Approve a constrained home-bench alternative:** one attentive operator with continuous direct observation, timestamped video/logs, an immediately accessible physical cutoff, one channel/command at a time, low numeric controller-command caps, short bounded exposures, and explicit abort/recovery. Keep UV at zero unless OEM limits or suitable measurement exist. This supports only qualitative visible-output and command/recovery observations; it cannot establish irradiance, UV dose, or livestock safety. Numeric command caps are not optical ceilings and do not weaken any broader acceptance criterion.
3. **Defer physical bench work** until the current measurement/observer requirements can be met.

The proportionality review recommends option 2 for the initial isolated, non-stocked, supervised behavior check, with option 3 if a safe low-output procedure cannot be completed. This is a recommendation only; the existing protocol criteria remain unchanged until the owner explicitly chooses an option. No stocked aquarium may be exposed under any option.

## D14 — Bounded software-validation authorization

**Approved with conditions; D1 and D3 passed their simulator-only criteria.** D1/C-35 and D3/nonzero simulator recovery are authorized only in disposable VM 114 after isolation/snapshot verification. D17's synthetic one-shot maxerror/status baseline was used for D1; the bounded maxerror-only keeper is approved for D3. No shared VM, Proxmox, existing controller VM or physical Wi-Fi changes were made. The guest must be restored to `baseline-isolated` and reverified before D3.

## D15 — Separate physical Gate A authorization

**Pending / not granted.** The owner proposes considering A0 read-only Wi-Fi interrogation and backup, then A1 bounded supervised low-output behavior, with isolated testing reserved for materially risky scenarios. Proposal 31 assesses proportionality but does not amend Gate A or authorize physical contact. D15 requires the owner's explicit approval of the staged criteria, safeguard substitutions, confirmed model details, reviewed numeric command limits, location, commands, duration, abort conditions and recovery method. D1/D3 approval does not imply D15.

## D16 — Post-test gate decision

**Pending.** After all permitted evidence is collected and reviewed, the owner separately decides whether Gate A criteria are met, whether further work is needed, or whether the result remains NO-GO. No test result or document automatically advances a gate or authorizes Gate B–E, stocked-aquarium use, unattended operation, deployment, release, publication or push.

## Guest preflight result

VM 114 was provisioned and isolation/artifact checks passed. D1 ran and passed its `STA_UNSYNC` suppression/recovery case on retained exact-RC3 records. A power outage interrupted the session; VM 114 is back in isolation, has an unsynchronized kernel clock, and must be rolled back to `baseline-isolated` before D3. The raw authenticated status JSON and post-test kernel sample were lost; their absence is disclosed in report 32.

## D17 — Valid kernel-clock starting state for D1/D3

**Resolved for the authorized synthetic laboratory baseline.** Linux 6.12 source review found `NTP_PHASE_LIMIT=16000000` microseconds and maxerror growth of 500 microseconds per second; a status-only clear left maxerror saturated and `STA_UNSYNC` returned. A one-shot `ADJ_MAXERROR=0` plus one `STA_UNSYNC` clear was authorized and used for D1, without changing wall time, frequency, offset or other flags. D3's separate helper writes only `ADJ_MAXERROR=0` every ten seconds for at most 120 seconds, in a transient private-network `CAP_SYS_TIME` unit. It must not clear status or adjust any other clock field. D3 subsequently passed after the verified snapshot restoration; VM 114 has now been restored to the same clean snapshot again.

Options considered before the owner authorized the synthetic guest-only procedure (retained for traceability; not current pending choices):

1. **Keep the current prohibition and defer D1/D3.** Recommended if no trusted sync source is immediately available. No further guest operation occurs. Gate A remains NO-GO and the C-35 gap stays open.
2. **Authorize a guest-114-only trusted synchronization method.** The Proxmox operator must first propose a source and exact path that preserve VM 114's isolation and do not alter the physical host, existing VM 111, controller VM, or physical Wi-Fi. This option explicitly permits only the guest wall-clock adjustment and time-discipline service needed to establish a genuine valid kernel state. It does not authorize direct `adjtimex` status clearing, frequency/offset injection, `STA_CLOCKERR`, a host clock change, or C-35 fault injection until the synchronized state is read back and confirmed. Any new host/network infrastructure still requires separate authorization.
3. **Supply a separately provisioned isolated Debian guest with a genuine synchronized kernel clock and clean snapshot.** Provide its identity, isolation/snapshot evidence and exact retained RC3 archive. No host clock operation or VM 111 change. This still requires the same read-only validity check before D1/D3.
4. **Request a separate C-35 risk-disposition proposal.** This does not pass the current criterion or advance a gate; it would document the unverified state for a later explicit owner decision.

The owner selected the bounded guest-only method described above for D1/D3. This establishes only synthetic kernel validity for laboratory testing, not NTP synchronization or production clock trust. No other clock operation is authorized.

## Current decisions

| Decision | State |
|---|---|
| D1/D14 exact-RC3 C-35 method | Core `STA_UNSYNC` suppression/restoration/current-output criterion passed on recovered, sanitized records; raw API status capture lost; kernel `STA_CLOCKERR`/query-error remain open |
| D2 C-35 failure response | Approved: preserve evidence and read-only diagnosis only |
| D3/D14 nonzero simulator recovery | Approved; passed with a full 60.012-second simulator-veth outage spanning the 20-to-10 Siesta transition; no ACK claimed; snapshot restored |
| D4–D9 | Deferred as listed; focused safety-source review complete |
| D10–D13 physical preparation | Preparation only; device facts and proposed staged criteria outstanding |
| D15 physical lamp test | Not authorized; proposed in-place A0/A1 and isolated-risk classification await explicit owner approval |
| D17 valid kernel-clock starting state | Resolved for D1/D3 only; synthetic ADJ_MAXERROR method used/approved, not NTP synchronization |
| D16 Gate A decision | Pending future evidence review and owner decision |
| Risk acceptance / criterion change | None |
| Gate status | Gates A–E remain NO-GO |
| Artifact status | RC3 preserved; no rebuild, publication or replacement |

## Gate A immediate owner checkpoint

All decisions below are pending. The [A0 procedure and runner contract](31-stage13-layered-physical-validation-proposal.md) describe the proposed controls. Keep the existing bench conditions for all other cases.

| ID | Decision and recommendation | Why | Approval enables | Deferral means | Blocks |
|---|---|---|---|---|---|
| A0-H | Approve the minimum read-only sidecar implementation and isolated verification (2–3 hours). | The existing probe sends the correct literal but lacks physical mode gating, route isolation, interruption cleanup and failure evidence. | Implement and verify the runner against synthetic peers. No lamp access. | Keep the D15-A0 execution decision pending. | A0 |
| D15-A0-S | Approve the A0-only in-place amendment and isolation design. Use one attentive owner with independent cutoff and one allowlisted read. Defer optical/multi-person/isolated-bench requirements and unknown V4 firmware/map for this read. | The known command is a state read while RC3 stays stopped. Remaining immediate risks are wrong target, unintended traffic, and temporary AP/OEM contention. | Review the filled private sheet against the amended A0 criteria. | Existing formal bench conditions remain, so the proposed installed-lamp procedure cannot run. | A0 in place |
| C-35-A0 | Approve the written A0-only disposition. Keep C-35 partial and explicitly revisit it for any RC3-driven physical test. | A0 has no clock-dependent or output-changing path and uses monotonic bounds. | Apply the A0 exception after other entry checks pass. | Current Gate A clock criterion continues to block this proposed A0. | A0 formal entry, separately A2 and later gates |
| D15-A0 | Once A0-H is verified and the other A0 decisions are recorded, separately approve the filled run sheet, one VM 111 association, one read and cleanup during an exact supervised window. | Physical target, SSID/BSSID, credential path if required, source/subnet, pre-test OEM state, cutoff/recovery, reviewed runner revision and run conditions must be pinned. | Execute only the specified A0 window, including temporary VM isolation and cleanup. | No physical association or TCP activity. | A0 execution |

At this checkpoint, authorize **A0-H** first. The owner may record **D15-A0-S** and **C-35-A0** in the same response. Reserve **D15-A0** for the verified runner and completed run sheet. If temporary service inhibition is needed after reviewing startup triggers, include the exact reversible changes in that sheet. D15-A1 and D15-A2 require separate case approvals after their prerequisites are verified. No decision above grants D16 or advances a gate.
