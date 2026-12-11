# Docker Controller Risk Assessment

## Stage 8 audit and Stage 9 approved decision status

At audit target ee0e30a95f8031e2a7983aedbea152f9322695e7, three independent audits unanimously recommended **NO-GO for physical hardware testing**. This remains a formal gate failure. Gates A–E remain NO-GO. The project owner approved D-1–D-7; remediation implementation has not started and no hardware communication is authorized. See `reports/audit/04-consolidated-findings.md`, `05-remediation-plan.md`, `06-acceptance-gates.md` and the seven ADRs under `decisions/audit-remediation/`.

Stage 4–7 Go tests, race tests, simulator tests, image builds and Docker Desktop runtime checks are evidence for covered software behavior only. They do not prove lamp output, ACK meaning or native Linux routing.

The authoritative register is reports/audit/04-consolidated-findings.md; prioritized correction and ownership are in reports/audit/05-remediation-plan.md; entry/exit criteria are in reports/audit/06-acceptance-gates.md.

## Highest-priority confirmed risks

| Finding | Current risk | Required control |
|---|---|---|
| C-01 | LAN control API has no authorization or CSRF defense. | Implement approved D-1: authenticated HTTPS standalone, authenticated trusted-proxy mode, and explicit loopback-only insecure development. Do not expose mutations until protected. |
| C-06, C-07 | Invalid time can yield full acclimation output; Mini-invalid channels can be saved before evaluator failure. | Fail closed on untrusted time; validate model invariants before persistence. |
| C-08 through C-10 | Attempted output is treated as a match while actual output remains unknown; stale Lunar/preview writes can race newer state. | One state-aware command owner, bounded reassertion and generation-checked transitions. |
| C-14, C-17 | Manual automatic Lunar can be late; repeated Feed/Maintenance starts extend expiry. | Correct minute deadlines and source-derived idempotent mode behavior. |
| C-02, C-03, C-12, C-13 | HTTP work, profile storage and persistence error handling can exhaust or misreport resources. | Bound work/storage; fault-test atomic durability and truthful readiness/errors. |
| C-18, C-19 | Lamp model mismatch is ignored; Seasonal status is hard-coded zero. | Fail closed on model mismatch; expose calculations from the evaluator. |
| C-22, C-23 | Lamp semantics/ACK and native Linux interface routing are unverified. | Simulator-only native Linux validation before any separately approved isolated bench. |
| C-15, C-16, C-20, C-21, C-24, C-32 | UI may overstate unknown output; warnings, protocol conformance, parity and browser evidence are incomplete. | Truthful desktop/mobile status, source-derived warning/parity tests, shared protocol vectors and browser acceptance. |
| C-05, C-25 through C-31 | Image supply-chain evidence, source identity, license, hardening and operator procedures are incomplete. | Pin and scan exact images; ship metadata/notices; test native Linux procedures and rollback. |

## Hardware-dependent uncertainties

These are not implementation defects merely because evidence is absent. They require a separate approved physical test after Gate A prerequisites pass:

- Whether any control response is an ACK and whether it proves application.
- Output retention after controller, host, Wi-Fi or lamp power loss.
- Auto/Manual mode, Preview/Hand effects, lamp-clock interpretation, command rate limits and ALL_SET persistence/wear.
- Actual Mini/Pro identities, firmware variants, channel mapping and measured output.
- Reconnect behavior, AP addressing/association, response stream variations and Lunar output.
- Safety of any output fallback when the controller is offline or time is invalid.

No stocked-aquarium test is permitted by this assessment. See the acceptance-gates document for staged prerequisites, observers, abort conditions and separate authorization requirements.

## Non-negotiable controls retained

- Never report a TCP write/drain as ACK or known output.
- Preserve the last valid schedule on ErrIncompleteSchedule; never pad or invent data.
- Keep health liveness independent of lamp connectivity.
- Do not use persistent ALL_SET for routine updates.
- Do not expose the service to the Internet; host firewall and a specific bind remain necessary but do not replace authentication.
- No production-readiness or hardware-verified parity claim until evidence supports it.
