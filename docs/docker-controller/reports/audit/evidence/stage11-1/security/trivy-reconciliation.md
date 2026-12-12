# Stage 11 Trivy reconciliation

The source files are the compressed JSON reports retained under `../stage11-20261212/`. This reconciliation deduplicates by (result type, CVE, package name, installed version) across both files; it retains distinct package records for the same CVE. Full deduplicated records are in `original-findings.csv`.

- AMD64-named file: 57 HIGH, 0 CRITICAL; {'debian': 53, 'gobinary': 4}; image architecture metadata `amd64`, image ID `sha256:dad6bec57e6fbd1a532d109d120a5d496203d8f6a73e7e19c00f3f1c33551fbf`.
- ARM64-named file: 57 HIGH, 0 CRITICAL; {'debian': 53, 'gobinary': 4}; image architecture metadata `amd64`, image ID `sha256:dad6bec57e6fbd1a532d109d120a5d496203d8f6a73e7e19c00f3f1c33551fbf`.
- Metadata identical: `True`. Results identical: `True`.
- Deduplicated union: 57 records, 15 Debian CVEs and 4 Go CVEs.

Because the ARM64-named report identifies the same AMD64 image ID, AMD64 architecture, package PURLs, and identical results as the AMD64-named report, it is not evidence of an ARM64 scan. The 57 records can be treated as one AMD64 scan result only; true ARM64 results remain unknown pending a correctly platform-identified scan.
