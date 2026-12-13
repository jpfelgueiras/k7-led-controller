# Stage 11.2 Linux runtime validation evidence

This evidence is for the approved Distroless Static Debian 13 RC3 candidate, source commit `e801e7317f529deeb7a394838575a44f3ba3fa4f`, validated on the existing Debian VM `k7dev@192.168.1.82` (`k7-controller`, Debian 13.8, kernel `6.12.121+deb13-amd64`, Docker 29.10.2). No physical lamp AP or lamp traffic was used.

## Exact artifact

- OCI archive SHA-256: `3a5983154121ffe50b6b757d08d5fc41a47b6993cdbb1ff83e9d23ad19378b63`.
- Raw OCI `index.json` SHA-256: `ab626f7ae3e0608a9deb70d7d717d6ec96a44ea3ee1ee8ec1775f7fcdeefebd9`.
- Nested platform index: `sha256:11901e8c4c7510b19d9643c3ae218103a2c657eab1ccfccd5ee219b67ef1f795`.
- AMD64 manifest/config: `sha256:2f484f4147c046c5a4fde697aaab2aa5a900d963b31944e260a31cb4383414b9` / `sha256:f507ddf085bcf6035231ab19ee58c2e566f9c965cd217a3e7f2eef9b1cbf46bf`.
- ARM64 manifest/config: `sha256:a96b8f8cbd7bbfd37e1637bea7d6ae1f8e859dbc433e83bcb663595f44f71d02` / `sha256:075d8185d533b6db25054614bef64d385897afab90377f09494d28a677d29b02`.
- Pinned official base index: `gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5`.

## Evidence files

- `validation-report.md` — remote Linux validation summary and limitations. SHA-256: `9446f7777c85def120aac62c8d876fd49edd7d5ca4d597b60696d2c6f4254f85`.
- `run-20261213T0935Z/` — selected non-secret command logs, metadata and harness files. `REMOTE-SAFE-SHA256SUMS` covers the report and 138 selected run files (139 files total); all entries matched on transfer.
- `REMOTE-SAFE-SHA256SUMS` — transfer-verification manifest for the curated evidence subset. Its paths are relative to this directory.
- `last-message.md` — Codex task summary created after the VM release manifest and therefore outside that remote manifest; it is covered by the repository-local `SHA256SUMS`.
- `../SHA256SUMS` — evidence-root manifest covering all committed evidence files below this directory; verify it from `stage11-2-final/` with `sha256sum -c SHA256SUMS`.

The VM retained the complete private evidence set at `~/k7-validation-evidence/stage11-2-linux-c118ee1.GACsIr/`. Its final manifest contained 205 entries and its sidecar both verified on the VM. Full manifest SHA-256: `7c6cf416fb778aba8fb95c8d12d20d829111ed6944fa1fea01edc8a6b05adf0e`; sidecar SHA-256: `4494f498e0cab26b2a52606366731f9b054aa71be203422824a663fcefe7ab0d`. Sensitive credentials, token-bearing logs, HTTP header/body captures, and browser traces were not copied into this repository; originals remain in the private VM evidence directory.

## Validation summary

- Linux Chromium: 12/12 desktop and mobile cases passed in each of two runs. An earlier login assertion timeout did not reproduce; its cause is unknown. No test timeout was changed.
- Hardened native AMD64 and QEMU ARM64 packaged smoke/runtime checks completed. Standalone HTTPS, authentication/session/CSRF, offline health/readiness, healthcheck, persistence/restart, and graceful shutdown checks passed on AMD64. ARM64 HTTPS/status and login succeeded after a bounded QEMU startup wait; login exceeded the harness's 5-second threshold but succeeded within the 30-second diagnostic bound.
- Trusted-proxy checks passed with authentication retained; unauthenticated and forged-identity requests returned 401. The temporary proxy helper needed a harness correction; no production source changed.
- A focused native AMD64 run of exact RC3 manifest `sha256:2f484f4147c046c5a4fde697aaab2aa5a900d963b31944e260a31cb4383414b9` explicitly set `TZ=Europe/Lisbon`; startup succeeded through production `time.LoadLocation`, liveness returned 200 after one startup-race refusal, readiness returned 200, and the executable healthcheck succeeded. The unchanged Go suite covers deterministic DST calculations; no packaged DST-boundary transition was induced. See `timezone-probes/README.md` and the per-run manifests.
- Deterministic clock fault tests passed. The host clock was only queried read-only. No genuine RC3 kernel clock fault was injected; C-35 remains partial.
- Simulator-only veth routing, link loss/recovery, fallback-route blocking, and cleanup passed. The reconciliation scenario used a zero-valued schedule; nonzero recovery is unverified. `wlp1s0` remained disconnected, with no physical AP or lamp traffic.
- An empty Docker named volume appeared mode 0755 after Docker's first-mount copy-up; data files were 0600. A preinitialized nonempty volume retained mode 0750 and 0600 files. The directory was not group/other-writable; initialize persistent volumes as documented when exact 0750 is desired.

For current interpretation, see [the Stage 11.2 audit report](../../../12-container-security-remediation.md) and [the Stage 12 independent audit plan](../../../13-stage12-independent-audit-plan.md). The validation report and these logs are evidence, not acceptance-gate approvals.
