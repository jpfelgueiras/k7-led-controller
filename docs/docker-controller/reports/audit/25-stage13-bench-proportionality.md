# Stage 13 — Gate A bench protocol proportionality review

**Purpose:** Evaluate the existing protocol requirements for a privately operated, single-lamp, supervised, isolated home bench. This is a proposal only. It does not remove a requirement, alter a gate, authorize hardware contact or claim that command values predict optical output.

The owner later asked for incremental checks that can leave the K7 installed. See `31-stage13-layered-physical-validation-proposal.md`. This original assessment remains applicable to isolated fault testing and does not authorize removal or physical contact.

## Scope and known resources

Owner reports a Noopsyche K7 Pro V4, SSID `K7_Pro54538`, presently installed above an 85L stocked reef. Two TMC Reef iON 30 lights are available as possible temporary replacements. The assumed bench operator is the owner, with timestamped application logs and video, direct visual observation, and an immediately accessible physical power cutoff. No calibrated optical meter or separate physical observer is assumed. The serial, hardware revision, firmware, physical channel map and replacement coverage remain unconfirmed.

This assessment assumes the lamp is removed from the stocked aquarium only after the owner has independently confirmed suitable replacement lighting is installed and operating. No test light may illuminate livestock. A TMC model being available does not establish that its spectrum/intensity/coverage are adequate for this reef.

## Proportionality findings

| Requirement | Assessment for this bench | Recommendation | Formal status |
|---|---|---|---|
| Calibrated optical meter | A meter is not necessary to protect livestock if the K7 is physically isolated from every aquarium and only bounded low-output steps are used. It is necessary for defensible irradiance/optical-ceiling claims and can quantify visible-channel response. It still may not fully characterize spectral/UV output without an appropriate instrument. | For an initial low-output behavior check, make a calibrated meter optional only if the owner accepts that output evidence is qualitative and makes no absolute irradiance, UV-dose, or livestock-safety claim. Retain the meter for quantitative output characterization and any future stocked-tank consideration. | The current gate text requires independent output measurement. The owner must explicitly approve any protocol/criterion change; until then the meter requirement stands. |
| Independent physical observer | A second person provides an independent real-time stop/check, but may be disproportionate for a short isolated test if the owner is attentive, has a direct line of sight, performs only one action at a time, and has an independent physical cutoff within immediate reach. Logs/video support later review but do not replace attention during active output. | Permit the owner to act as the sole operator/observer for this bounded bench, with direct visual observation, no simultaneous UI operation while checking light, a camera recording, and a hard power cutoff the operator can reach without crossing the lamp beam. A remote recovery contact may be named but is not a substitute for the cutoff. | The current protocol and gate checklist require an independent observer. Removing that requirement needs explicit owner approval and a written protocol amendment. |
| Numerical optical ceilings | An optical number cannot be verified without a suitable instrument and known geometry. Controller channel values (0–100) are not irradiance units, may not map linearly to output, and do not bound UV exposure in a way that can be observed visually. | Keep numeric limits, but distinguish operational command limits from optical ceilings. Use owner/OEM-approved per-channel controller caps; test one visible channel at a time, keep master brightness at neutral 100, UV at 0, and limit each active exposure to at most 10 seconds. Treat these numbers only as raw controller command caps, never as measured or proven-safe optical values. Do not select or execute the per-channel caps until the owner approves them and model-specific evidence is reviewed. | This is weaker quantitative evidence than the current optical-ceiling requirement. It cannot satisfy a numeric optical ceiling if the gate still requires one. Explicit owner approval is required; no cap is inferred safe by this report. |
| UV channel | UV cannot be judged by direct vision; visible darkness is not evidence that UV is off or safe. | Keep the UV channel at protocol value 0 for this initial bench unless an OEM-supported limit and suitable measurement method are available and separately approved. No UV output test is included in the proposed single-operator variant. | Current physical channel verification remains incomplete for UV; record this as an open Gate A objective/limitation unless measured under an approved method. |
| Emergency contact roster | A commercial-style contact roster is excessive for a short, owner-operated home bench. Electrical/fire hazards still exist even with no livestock. | Replace a roster of multiple contacts with: named operator, precise independent power cutoff, local electrical/fire stop procedure, reachable recovery contact if the operator is not the owner, and emergency services instructions. Keep the lamp on a dry, ventilated, nonflammable bench using the OEM supply. | The current authorization worksheet still asks for named contacts. Owner must approve simplification; the actual cutoff/recovery fields remain mandatory. |
| 85L reef replacement lighting | Removal creates a separate husbandry hazard if replacement coverage is inadequate. Availability alone is not proof. | Before any future removal, owner confirms both TMC units are installed, functioning, positioned and adequate for this particular reef's maintenance window. Otherwise the K7 stays over the stocked reef and bench work waits. | Gate A test remains no-go until livestock isolation and replacement status are confirmed. |

## Proposed protocol amendment for explicit approval

For a one-time initial K7 Pro V4 bench check only:

1. Keep the stocked reef physically separate. Install and confirm replacement reef lights before K7 removal; if the owner cannot confirm coverage, do not remove the K7.
2. Use one operator who is also the visual observer. Keep the operator's attention on the lamp during each active command. Log and video-record the session with timestamps; perform no concurrent configuration or troubleshooting while output is active.
3. Keep a direct, hard-wired power cutoff reachable. The cutoff must disconnect lamp power independently of the controller, UI, Wi-Fi and Docker host.
4. Operate one channel at a time. Use only a numeric cap for the raw controller channel command that the owner sets after reviewing the exact V4 documentation. Keep master brightness at 100; hold UV at zero. No optical safety claim follows from these raw values.
5. Limit each output exposure to 10 seconds, one attempt per channel, and stop on any unexpected flash, brightness, channel, color, heat, noise or status. Do not retry an uncertain command. Use the independent cutoff immediately if control state is unclear.
6. Preserve current formal requirements for measured optical limits if they are needed for Gate A closure. If no suitable meter can be obtained, record measured output/UV semantics as open rather than inferring them from visible appearance or video.
7. Keep the existing 120-minute maximum session as a hard stop, but plan a substantially shorter energized period. The session timer does not extend any per-command exposure limit.
8. Simplify emergency contacts to the operator, exact cutoff, electrical/fire stop procedure and a reachable recovery contact where necessary. Keep phone access available.

These are recommended changes to the protocol only. They are not adopted. The formal Gate A criterion continues to require the currently stated independent measurement/observer until the owner explicitly approves an amendment. Even after an amendment, the test may only establish the bounded behavior actually observed; it cannot establish full feature parity, quantitative irradiance, UV safety or livestock suitability.

## Decisions requested

1. Approve, decline or modify sole-operator/direct-observation in place of a separate physical observer for the isolated low-output test.
2. Approve, decline or modify making a calibrated optical meter optional for the limited qualitative behavior test; if declined, the optical parts remain deferred until a meter is available.
3. Decide whether owner-approved command-value caps with UV held at zero may be used for a limited test, while retaining optical ceilings as an unclosed criterion. Provide the values only after the V4 mapping is confirmed.
4. Approve, decline or modify simplification of the emergency-contact roster.
5. Confirm the TMC replacement units can safely maintain the reef before K7 removal.

Until these decisions, `19-stage13-gate-a-bench-protocol.md` retains its existing measurement, observer and numerical optical-limit requirements. No physical lamp access is authorized by this assessment.
