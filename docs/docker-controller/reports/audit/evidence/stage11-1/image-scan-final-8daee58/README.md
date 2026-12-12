# Final exact-image scan evidence — candidate `8daee578`

## Image identity and scan result

The final integrated multi-architecture OCI archive was built from candidate `8daee57846960dc84d6e6a4dd614b0ad30976c6b` on the Debian Linux validation guest. Archive SHA-256: `4bffad13a933c3463dae7e86d51f22bf9c409e589c54aa7a66ac35c31a6ebf64`. Buildx manifest-list digest: `sha256:55617ad8072d37c49735b0a029a4e9a5cbdc798d2d9660718c049cec71dc281e`. OCI `index.json` SHA-256: `6d3f5ca98ef951a4abda46df83f9ab279bbe3bc717a21347ad59dc873770231d`.

| Platform | OCI manifest digest | Config digest / Trivy image ID | Trivy result |
| --- | --- | --- | --- |
| Linux AMD64 | `sha256:4034189d12357b075ec4c1d2f17c8c8309d2adb35acb68861807a2ae67dd8674` | `sha256:8400334c82687cb02bb8c6dd3c5032b77f58a034ac5eaad0f094edb0a67a327d` | 46 HIGH, 58 MEDIUM, 68 LOW, 16 UNKNOWN, 0 CRITICAL |
| Linux ARM64 | `sha256:2609638d4058b7539edcf563ccd3cb1792d0aa183a27d06b594159d7f86a0308` | `sha256:0d9b7bea119b23c210d79da6eb61753d9534d8e13ec28d486e923587aaeb1070` | 46 HIGH, 58 MEDIUM, 68 LOW, 16 UNKNOWN, 0 CRITICAL |

Trivy `0.77.0` used vulnerability DB v2 updated `2026-12-12 13:08:19 UTC`. Both exact platform scans completed and passed archive, config, OS, architecture, and image-identity checks. The workflow status is `policy_failed` because HIGH findings exceed policy; GNU Make reports recipe `Error 1`. This is not a scanner execution failure. The 46 HIGH records on each platform deduplicate to 11 CVEs: `CVE-2025-69720`, `CVE-2026-119373`, `CVE-2026-119374`, `CVE-2026-119379`, `CVE-2026-16742`, `CVE-2026-54369`, `CVE-2026-76642`, `CVE-2026-78408`, `CVE-2026-78409`, `CVE-2026-78410`, and `CVE-2026-9538`. Trivy lists no fixed versions for these HIGH records. No findings were suppressed and no risk acceptance is recorded.

## Files and hashes

| File | SHA-256 | Description |
| --- | --- | --- |
| `amd64.json` | `f9acaa6860e45346ced9945a1b6e409d998579b1416d126f065e2f73191680e2` | Complete AMD64 Trivy JSON report with verified `ControllerScan` metadata. |
| `arm64.json` | `86b2a9e42d9c3eeab71986f0d712275537c42cd18c927b62b20d2f041f62033a` | Complete ARM64 Trivy JSON report with verified `ControllerScan` metadata. |
| `metadata.json` | `bda47a2791ba5746b060cfd1542983a9cf59504e287d1c2b4e768805afe00150` | Archive/index hashes, scanner and DB versions, selected descriptors, report hashes, and `policy_failed` disposition. |
| `attestations/amd64-sbom.in-toto.json` | `0929f721098b1b7d6eeec0859d8e8f5346dc9f4c9b8ed779dfc24c6cbd36d471` | BuildKit SPDX SBOM payload, digest-verified from the OCI attestation. |
| `attestations/amd64-provenance.in-toto.json` | `2c51557e614e421de9d367a8fb5e5f552d9aa13f89833c31f1e8144e98738ab7` | BuildKit SLSA provenance payload, digest-verified from the OCI attestation. |
| `attestations/arm64-sbom.in-toto.json` | `8e43e6e16ef561fd13e92b0a0307d04ae309d2a08cbabe69970d3057613fe759` | BuildKit SPDX SBOM payload, digest-verified from the OCI attestation. |
| `attestations/arm64-provenance.in-toto.json` | `6e12f5dd11de48ff7b3f62919411bafbd134338a41686e33a381ce637b88fb76` | BuildKit SLSA provenance payload, digest-verified from the OCI attestation. |

The OCI archive itself is retained on the validation VM and is not committed to this source repository. `../image-oci-final-8daee58.log`, `../image-scan-final-8daee58.log`, `../image-scan-results-final-8daee58.log`, and `../oci-attestation-inventory-final-8daee58.log` contain the build, scan, count, and OCI attestation inventory records. AMD64 and QEMU-emulated ARM64 container checks confirmed the loaded image configs and layers correspond to these scanned identities.

The final image has 46 HIGH findings on each platform. This evidence does not authorize deployment or change Gates A–E; all remain NO-GO pending risk disposition, fixes where available, and independent review.
