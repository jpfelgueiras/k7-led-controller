# Stage 13 — Decisions and Authorizations Required from the Owner

**Current scope:** Focused Gate A readiness. The owner authorized two bounded software validations only, subject to isolation, snapshot and valid-clock preconditions. VM 114 passed isolation/artifact checks but failed the required clock preflight; it was restored to its clean snapshot. No physical lamp contact, risk acceptance, criterion change, gate advancement, rebuild, publication or push is authorized.

## D1 — Exact-candidate C-35 validation

**Approved, stopped before injection by failed precondition.** VM 114 identity/isolation/snapshot and exact archive hash were verified. The helper's read-only zero-mode query returned state 5/status 0x40 (`TIME_ERROR`/`STA_UNSYNC`) twice; guest NTP was disabled. No helper fault mode, image load or controller execution occurred. The baseline snapshot was restored. D1 prohibits `STA_CLOCKERR`, wall-clock, frequency and offset changes and grants no new controller clock capability. D17 is required before trying any synchronization method or alternative disposition.

## D2 — Failure disposition

**Approved.** If C-35 fails, preserve evidence and perform read-only diagnosis only. Further injection, retries, risk acceptance or acceptance-criterion changes require separate owner authorization. Gate A remains NO-GO while unresolved.

## D3 — Nonzero simulator recovery

**Approved, blocked by valid-clock prerequisite.** Use exact RC3 in the disposable validation environment and a clean snapshot separate from C-35. Verify a known nonzero scheduled output, bounded loss of only the simulator-facing link, unknown/unavailable status during loss, and one bounded current-state write attempt after recovery with no stale command replay or false ACK. The mock intentionally does not acknowledge write attempts. The guest's `STA_UNSYNC` state suppresses time-dependent output, so D3 did not run. Preserve the existing controller VM and physical Wi-Fi configuration.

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

**Approved with conditions; valid-clock check stopped execution.** D1/C-35 and D3/nonzero simulator recovery were authorized only in disposable VM 114 after isolation/snapshot verification. Those checks passed, but the read-only kernel query found `STA_UNSYNC` and no valid synchronized state. No shared VM, Proxmox, existing controller VM or physical Wi-Fi changes were made. D17 is needed before guest synchronization or an alternative disposition.

## D15 — Separate physical Gate A authorization

**Pending / not granted.** The owner proposes considering A0 read-only Wi-Fi interrogation and backup, then A1 bounded supervised low-output behavior, with isolated testing reserved for materially risky scenarios. Proposal 31 assesses proportionality but does not amend Gate A or authorize physical contact. D15 requires the owner's explicit approval of the staged criteria, safeguard substitutions, confirmed model details, reviewed numeric command limits, location, commands, duration, abort conditions and recovery method. D1/D3 approval does not imply D15.

## D16 — Post-test gate decision

**Pending.** After all permitted evidence is collected and reviewed, the owner separately decides whether Gate A criteria are met, whether further work is needed, or whether the result remains NO-GO. No test result or document automatically advances a gate or authorizes Gate B–E, stocked-aquarium use, unattended operation, deployment, release, publication or push.

## Guest preflight result

VM 114 was provisioned and its isolation/snapshot/artifact checks were completed. Read-only kernel queries returned `STA_UNSYNC`; D1/D3 stopped before guest-dependent validation. The owner is retrieving the D10 device details; this does not delay documentation work.

## D17 — Valid kernel-clock starting state for D1/D3

**Decision required before any further guest-dependent validation.** VM 114 was isolated and the exact archive verified, but two read-only kernel queries returned state 5/status 0x40 (`TIME_ERROR`/`STA_UNSYNC`). Guest NTP was disabled and the guest had no default route. The displayed guest time was close to UTC, but does not establish synchronization. Under D1 and the clock preflight, no wall-clock, frequency, offset or status manipulation is authorized; the C-35 transition was not injected and D3 was not started.

Options:

1. **Keep the current prohibition and defer D1/D3.** Recommended if no trusted sync source is immediately available. No further guest operation occurs. Gate A remains NO-GO and the C-35 gap stays open.
2. **Authorize a guest-114-only trusted synchronization method.** The Proxmox operator must first propose a source and exact path that preserve VM 114's isolation and do not alter the physical host, existing VM 111, controller VM, or physical Wi-Fi. This option explicitly permits only the guest wall-clock adjustment and time-discipline service needed to establish a genuine valid kernel state. It does not authorize direct `adjtimex` status clearing, frequency/offset injection, `STA_CLOCKERR`, a host clock change, or C-35 fault injection until the synchronized state is read back and confirmed. Any new host/network infrastructure still requires separate authorization.
3. **Supply a separately provisioned isolated Debian guest with a genuine synchronized kernel clock and clean snapshot.** Provide its identity, isolation/snapshot evidence and exact retained RC3 archive. No host clock operation or VM 111 change. This still requires the same read-only validity check before D1/D3.
4. **Request a separate C-35 risk-disposition proposal.** This does not pass the current criterion or advance a gate; it would document the unverified state for a later explicit owner decision.

The recommendation is option 1 until a genuinely trusted source or guest is available. If option 2 or 3 is selected, verify the proposed boundary and valid `adjtimex` state before any test, then preserve the clean-snapshot/revert requirement. No further clock operation or fault injection is authorized by D17's presentation alone.

## Current decisions

| Decision | State |
|---|---|
| D1/D14 exact-RC3 C-35 method | Approved but stopped at invalid kernel-clock precondition; D17 required before any synchronization or injection |
| D2 C-35 failure response | Approved: preserve evidence and read-only diagnosis only |
| D3/D14 nonzero simulator recovery | Approved but blocked by same invalid clock; not run; D17 required |
| D4–D9 | Deferred as listed; focused safety-source review complete |
| D10–D13 physical preparation | Preparation only; device facts and proposed staged criteria outstanding |
| D15 physical lamp test | Not authorized; proposed in-place A0/A1 and isolated-risk classification await explicit owner approval |
| D17 valid kernel-clock starting state | Pending; no guest synchronization method or risk disposition authorized |
| D16 Gate A decision | Pending future evidence review and owner decision |
| Risk acceptance / criterion change | None |
| Gate status | Gates A–E remain NO-GO |
| Artifact status | RC3 preserved; no rebuild, publication or replacement |
