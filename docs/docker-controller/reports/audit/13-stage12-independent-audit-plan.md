# Stage 12 — Independent Re-audit Execution Plan

**Readiness: GO to begin the independent re-audit. Execution has not started.** Stage 11.2 candidate validation is complete. Gates A–E remain **NO-GO**; this plan grants no gate, hardware, release, or production approval.

## Audit target and boundary

- Source/runtime candidate: `e801e7317f529deeb7a394838575a44f3ba3fa4f`, branch `stage11-2-distroless-prototype`.
- Documentation baseline: the commit containing this plan and the final Stage 11.2 report. The auditor records its exact SHA at audit start.
- Exact multiarch OCI archive: SHA-256 `3a5983154121ffe50b6b757d08d5fc41a47b6993cdbb1ff83e9d23ad19378b63`; platform manifests/configs are indexed in `evidence/stage11-2-final/README.md` and `linux-runtime/README.md`.
- Runtime: pinned `gcr.io/distroless/static-debian13:nonroot` base index `sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5`.
- Audit does not connect to the physical lamp AP, send lamp commands, change infrastructure, publish images, push Git, or change acceptance gates.

## Required independent work

1. Verify the source/bundle history, candidate commit, OCI archive and platform identities against the committed SHA-256 manifests and provenance.
2. Review the Stage 11.2 report and evidence index. Confirm Trivy 0.77.0's exact-platform reports identify Debian 13.8, six OS packages and two Go records, with zero findings at every severity under the recorded DB timestamp. Assess scan recency; repeat scanning only if the database/identity or policy requires it.
3. Independently inspect the SBOM and SLSA provenance subjects, source revision, pinned base digest, package visibility, licenses, and architecture mapping.
4. Review the Linux runtime report and selected logs for the two browser passes, hardening, standalone HTTPS, authentication/session/CSRF, offline health/readiness, persistence/restart, trusted proxy, clock and simulator-only veth behavior. Verify the focused exact-image probe with explicit `TZ=Europe/Lisbon` through the packaged `time.LoadLocation` path. Distinguish this configuration/startup evidence and deterministic source-level DST tests from a packaged DST-boundary test, which was not performed, and from Stage 11.1 supporting evidence.
5. Independently assess limitations: browser timeout not reproduced and cause unknown; QEMU login exceeded the 5-second harness threshold but passed within 30 seconds; empty-volume copy-up mode 0755 vs preinitialized 0750; simulator reconciliation used a zero schedule; exact RC3 kernel clock invalidation and a packaged DST-boundary transition not performed; C-35 remains partial; physical lamp semantics, ACK behavior and Wi-Fi remain unverified; unexpected historical Git push attribution remains unresolved.
6. Review the updated risk register and each Gate A–E entry criterion. Make a written recommendation for every gate with evidence citations and residual risks. The auditor recommends; only the owner may change gate decisions.

## Inputs

- `12-container-security-remediation.md` — final Stage 11.2 assessment.
- `evidence/stage11-2-final/README.md` — scan, provenance, and archive index.
- `evidence/stage11-2-final/distroless-image-scan/` — exact AMD64/ARM64 Trivy reports and metadata.
- `evidence/stage11-2-final/distroless-attestations/` — raw OCI indexes and per-platform SBOM/provenance.
- `evidence/stage11-2-final/linux-runtime/README.md` and `SHA256SUMS` — curated Linux validation evidence and local integrity manifest.
- `06-acceptance-gates.md` and `risk-assessment.md` — current decisions and residual risk register.
- `remote-validation-workflow.md` — verified bundle and detached-worktree procedure; active validation VM is `k7dev@192.168.1.82`.

## Output and stop conditions

Produce `14-stage12-independent-re-audit-report.md` with scope, exact commit and image identities, verified evidence, reproducibility/scan freshness assessment, defect classification, risk dispositions, and a separate GO/NO-GO recommendation for each gate. Do not edit the implementation or validation evidence. Stop for owner input if evidence integrity fails, a new High/Critical finding appears, a material image identity differs, or the review requires hardware or infrastructure changes. No gate may be approved by this plan or by the auditor alone.

The Stage 12 audit may begin from this plan; no audit session or hardware validation has been launched automatically.
