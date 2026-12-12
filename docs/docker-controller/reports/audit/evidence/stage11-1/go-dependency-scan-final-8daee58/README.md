# Go dependency vulnerability scan — candidate `8daee578`

Source candidate: `8daee57846960dc84d6e6a4dd614b0ad30976c6b`. The scans ran from `docker-controller/` on Debian 13.8 AMD64 using Go `1.27.5`, with the module files unchanged.

| Tool | Version / database | Result |
| --- | --- | --- |
| `govulncheck` | `v1.11.0`; `vuln.go.dev` database updated `2026-12-11 21:51:05 UTC` | Exit 0; 201 JSON stream objects parsed; zero findings. |
| Trivy filesystem scan | `0.77.0`; vulnerability DB v2 updated `2026-12-12 13:08:19 UTC` | Exit 0; scanned `go.mod`; zero vulnerabilities. |

| File | SHA-256 |
| --- | --- |
| `govulncheck.json` | `321cf01a7d3ffa4cf72c33c1cedb88bb086066474b9feff0a8523998cb0439ca` |
| `govulncheck.stderr` | `e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855` (empty) |
| `trivy-fs.json` | `099f1c3cb731b7d0f70fe2a0dede1807b5b803a340a961191e83b1cbb1c26a1a` |

The Go dependency scanners found no Go module or standard-library vulnerabilities in this candidate. This result is separate from the exact container-image scans, which found unresolved Debian package vulnerabilities; see [`../image-scan-final-8daee58/README.md`](../image-scan-final-8daee58/README.md). These scans do not change the image policy failure or any acceptance gate.
