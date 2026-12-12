# Stage 11.1 image-security evidence

This directory contains independent reconciliation and supporting evidence for workstream 12. It does not replace the exact-image Linux Buildx builds or Trivy scans pending integration.

- `original-findings.csv`: 57 distinct CVE/package/version records deduplicated across both Stage 11 compressed JSON files; package records for the same CVE remain separate.
- `trivy-reconciliation.json` and `trivy-reconciliation.md`: finding counts, report metadata, result identity comparison, and the AMD64-vs-ARM64 report caveat.
- `trivy-amd64-sha256.txt`, `trivy-arm64-sha256.txt`: compressed and decompressed source hashes.
- `debian-advisory-status.csv`: Debian Security Tracker status for every Debian CVE in the baseline.
- `debian-tracker-excerpts.md`: source table rows for the Debian tracker summary.
- `debian-security-package-evidence.md`: current fixed package versions and hashes of official trixie-security package indexes for AMD64 and ARM64.
- `go-advisory-status.csv`: Go vuln IDs and fixed versions from retained Trivy results / Go vulnerability database.
- `runtime-applicability.csv`: per-CVE runtime attack preconditions. Findings remain reported; nothing is suppressed.
- `stage11-debian-package-inventory.csv`: all 78 Debian packages reported installed in the AMD64 baseline scan.
- `perl-module-filelist-check.md`: Debian package file-list evidence for `Archive/Tar.pm` attribution.
- `registry-reference-evidence.md`: current runtime/build image digests and local engine limitation.

Sources: Stage 11 reports under `../stage11-20261212/`; Debian Security Tracker URLs in `debian-advisory-status.csv`; Go vuln database URLs in `go-advisory-status.csv`; Debian package index URLs and content hashes in `debian-security-package-evidence.md`.
