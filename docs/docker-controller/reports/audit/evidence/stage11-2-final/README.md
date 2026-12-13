# Stage 11.2 Final Evidence Index

This directory preserves the Stage 11.2 runtime-selection history and final validation evidence. The final candidate is **Distroless Static Debian 13**, not the earlier data-only or Debian package-closure candidates. No evidence was removed or rewritten when the candidate changed.

## Candidate history

| Candidate | Source commit | Result | Evidence |
| --- | --- | --- | --- |
| Data-only scratch, `11.2.0-rc1` | `b036d68a44b82cc9b8ef64493f23b9ae013677f3` | Exact-image Trivy did not identify an OS package inventory (`OS family: none`); zero output was not accepted as scanner coverage. | [`image-scan/`](image-scan/) |
| Debian essential closure, `11.2.0-rc2` | `8e9f19a5663c2548c912301b48dd53540e8a5c17` | Authentic Debian 13.8 inventory visible; 38 HIGH, 51 MEDIUM, 56 LOW, 9 UNKNOWN, 0 CRITICAL on each architecture. Policy failed. | [`essential-image-scan/`](essential-image-scan/) |
| Distroless Static Debian 13, `11.2.0-rc3` | `e801e7317f529deeb7a394838575a44f3ba3fa4f` | Exact AMD64/ARM64 package inventories visible; zero vulnerabilities at every severity under the recorded Trivy DB. Subsequent packaged Linux validation completed with documented limits. | [`distroless-image-scan/`](distroless-image-scan/), [`distroless-attestations/`](distroless-attestations/), [`linux-runtime/`](linux-runtime/) |

## Exact RC3 identities

- OCI archive SHA-256: `3a5983154121ffe50b6b757d08d5fc41a47b6993cdbb1ff83e9d23ad19378b63`.
- Raw OCI index SHA-256: `ab626f7ae3e0608a9deb70d7d717d6ec96a44ea3ee1ee8ec1775f7fcdeefebd9`.
- Platform index digest: `sha256:11901e8c4c7510b19d9643c3ae218103a2c657eab1ccfccd5ee219b67ef1f795`.
- AMD64 manifest/config: `sha256:2f484f4147c046c5a4fde697aaab2aa5a900d963b31944e260a31cb4383414b9` / `sha256:f507ddf085bcf6035231ab19ee58c2e566f9c965cd217a3e7f2eef9b1cbf46bf`.
- ARM64 manifest/config: `sha256:a96b8f8cbd7bbfd37e1637bea7d6ae1f8e859dbc433e83bcb663595f44f71d02` / `sha256:075d8185d533b6db25054614bef64d385897afab90377f09494d28a677d29b02`.
- Official base: `gcr.io/distroless/static-debian13:nonroot` pinned to `sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5`.

## Final scan evidence

Trivy 0.77.0 scanned the exact AMD64 and ARM64 images against DB v2 updated `2026-12-12 13:08:19 UTC`. Both reports identified Debian 13.8, six OS package records and two Go records; all severity counts were zero. The machine report SHA-256 values are AMD64 `33d7ff4b057bd4845baaf228291dff3199f2aac24faff83f0e5f24d2059c2ed2`, ARM64 `dc29f60dd90ecc98fed8b32c2fec25f9601f724d510b01e9f349a89eba66d9f1`, metadata `6faf12e59f365ec291f669df8b98ab70f4bc1ec62c26315876954f9a509729d7`.

The retained SPDX 2.3 and SLSA provenance statements are in `distroless-attestations/`; their subjects map to the exact platform manifest digests. See that directory’s README for statement hashes, package inventory, source revision, pinned base and build arguments.

## Final runtime validation

The complete Linux browser/runtime, clock, trusted-proxy and simulator-only network results are indexed in [`linux-runtime/README.md`](linux-runtime/README.md). A focused exact-image AMD64 startup with explicit `TZ=Europe/Lisbon` passed through the production `time.LoadLocation` path. Both AMD64 and ARM64 SPDX attestations list `usr/share/zoneinfo/Europe/Lisbon`; source-level deterministic DST tests passed, but no packaged DST-boundary transition was induced. Failed supplemental startup attempts are retained as harness findings, alongside the corrected passing run. The report distinguishes successful packaged behavior from QEMU timing, volume-mode, zero-schedule, physical-hardware and clock-fault limitations. The VM’s full 205-entry manifest and sidecar both verified; the 139-entry curated transfer manifest also verified. The private full manifest remains on the VM. Local `SHA256SUMS` covers all committed evidence files below this directory, excluding `SHA256SUMS` and its sidecar. `SHA256SUMS.sidecar` records the root manifest checksum. Run `sha256sum -c SHA256SUMS` and `sha256sum -c SHA256SUMS.sidecar` from this directory.

The supplemental packaged timezone probe, including preserved harness failures and the corrected exact-image pass, is indexed at [`linux-runtime/timezone-probes/README.md`](linux-runtime/timezone-probes/README.md).

## Decision status

- Stage 11.2: **complete** for the approved RC3 candidate and defined non-hardware validation scope.
- Acceptance gates A–E: **NO-GO**. No gate was approved by this work.
- C-35: **partial**; deterministic injected coverage is not genuine kernel-fault validation.
- Stage 12: **GO to begin independent re-audit** under [`13-stage12-independent-audit-plan.md`](../../13-stage12-independent-audit-plan.md); it has not been started automatically.
- Physical AP/lamp testing, Git pushes, image publication and deployment: **not performed**.
