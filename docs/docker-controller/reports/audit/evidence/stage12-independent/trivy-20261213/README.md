# Stage 12 exact image rescan

This is the Stage 12 current-database rescan of the already approved Stage 11.2 RC3 OCI archive. The archive remained on the Debian validation VM and was not rebuilt or changed.

- Archive: `/home/k7dev/k7-validation-evidence/stage11-2-distroless-df139e2-20261213T0924Z/k7-controller.oci`
- Archive SHA-256: `3a5983154121ffe50b6b757d08d5fc41a47b6993cdbb1ff83e9d23ad19378b63`
- VM: `k7-controller` (`192.168.1.82`), repository at the approved runtime source `e801e7317f529deeb7a394838575a44f3ba3fa4f`
- Scanner: Trivy 0.77.0, DB v2 updated `2026-12-13 13:00:50 UTC`
- Scan interval: `2026-12-13T16:32:56Z`–`16:33:04Z`
- Policy: any HIGH or CRITICAL finding fails

Both reports identify Debian 13.8, six OS package records and two Go records, with zero findings at every severity and successful scanner exit. Resolved identities match the committed RC3 evidence: AMD64 manifest/config `2f484f4147c046c5a4fde697aaab2aa5a900d963b31944e260a31cb4383414b9` / `f507ddf085bcf6035231ab19ee58c2e566f9c965cd217a3e7f2eef9b1cbf46bf`; ARM64 manifest/config `a96b8f8cbd7bbfd37e1637bea7d6ae1f8e859dbc433e83bcb663595f44f71d02` / `075d8185d533b6db25054614bef64d385897afab90377f09494d28a677d29b02`.

`metadata.json` records the exact scan commands, database timestamp, image IDs and report hashes. `SHA256SUMS` covers the two reports and metadata; `SHA256SUMS.sidecar` records the root manifest hash. The VM-side source outputs remain under `/tmp/k7-stage12-trivy-20261213/` for the current VM session.
