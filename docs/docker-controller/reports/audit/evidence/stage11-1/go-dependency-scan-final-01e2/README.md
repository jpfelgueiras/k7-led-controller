# Go dependency scan evidence — candidate `01e2b935`

This interim source scan ran on Debian 13.8 AMD64 / Go 1.27.5 at `01e2b935b5dcbd821efad8665cd416e6726d7145`. The later image-scan-platform-isolation workstream changes scanner tooling and tests, not Go modules or application Go source; rerun the scan on the final integrated commit before acceptance.

Commands run from the repository root (the govulncheck executable was installed into `/tmp`, without changing `go.mod` or `go.sum`):

```sh
GOBIN=/tmp/k7-stage11-1-go-vuln-bin go install golang.org/x/vuln/cmd/govulncheck@latest
govulncheck -version
(cd docker-controller && /tmp/k7-stage11-1-go-vuln-bin/govulncheck -json ./... > build/go-dependency-scan/govulncheck.json)
trivy fs --scanners vuln --pkg-types library --format json --exit-code 0 --skip-db-update \
  --output docker-controller/build/go-dependency-scan/trivy-fs.json docker-controller
```

Govulncheck v1.11.0 used Go 1.27.5 and `vuln.go.dev` database updated `2026-12-11 21:51:05 UTC`; it exited 0 with no `finding` records. Trivy v0.77.0 used vulnerability DB v2 updated `2026-12-12 13:08:19.956909782 UTC`; its Go module result contained only the root module and no vulnerabilities. Both tools therefore reported zero Go module or source findings for this candidate.

Machine-readable outputs:

- `govulncheck.json` SHA-256: `321cf01a7d3ffa4cf72c33c1cedb88bb086066474b9feff0a8523998cb0439ca`
- `trivy-fs.json` SHA-256: `248d2f0edd8ba678322ae988ee5eee60090513ff2f163d5d9a4e32f6c5a9d10b`

This source scan does not substitute for the final exact-image scans, which include the compiled Go standard library and Debian packages.
