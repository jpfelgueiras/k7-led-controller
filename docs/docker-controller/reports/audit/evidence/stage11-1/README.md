# Stage 11.1 evidence index

## Candidate and scope

Final runtime and validation-tools candidate: `8daee57846960dc84d6e6a4dd614b0ad30976c6b`. The earlier candidates `5f14baa` and `01e2b935` are retained as intermediate checkpoints. `../../10-stage11-native-linux.md` and `../stage11-20261212/` preserve original Stage 11 evidence. None of these records authorizes lamp communication.

The final candidate passed `make check`, uncached Go unit and race suites, five repetitions of both corrected race tests, and all 12 Linux Chromium Playwright cases. It built the exact AMD64/ARM64 OCI archive and completed both exact scans. Each platform has 46 HIGH, 58 MEDIUM, 68 LOW, 16 UNKNOWN, and zero CRITICAL findings. The scanner completed; the HIGH policy failed. Go dependency scans returned zero findings.

## Evidence groups

| Path | Contents |
| --- | --- |
| `make-check-final-8daee58.log`, `go-unit-final-8daee58.log`, `go-race-final-8daee58.log`, `race-regression-final-8daee58.log` | Final `make check`, fresh uncached unit/race suites, and five repetitions of both corrected race tests. Earlier race logs include baseline failures, the interrupted pre-migration run with no observed failure, corrected reruns, and the wrong-directory command error (not a test failure). |
| `browser-final-8daee58.log` | All 12 desktop/mobile Linux Chromium cases. `browser-final-01e2.log` is an earlier integrated run. |
| `image-oci-final-8daee58.log`, `image-scan-final-8daee58.log`, `image-scan-results-final-8daee58.log`, `oci-attestation-inventory-final-8daee58.log` | Final reproducible OCI build, scan command/result, exact vulnerability counts, and BuildKit SPDX SBOM/SLSA provenance inventory. The OCI archive remains on the VM and was not committed. |
| `image-scan-final-8daee58/` | Exact AMD64 and ARM64 JSON reports, machine metadata, digest-verified SBOM/provenance payloads, and a per-platform summary. |
| `image-scan-failed-5f14baa/`, `image-scan-failed-01e2-platform/` | Earlier fail-closed scanner evidence: nested-index `input_error` before Trivy, then AMD64 resolution for an ARM64 request. Neither is a clean ARM64 result. |
| `image-scan/`, `image-scan-nested-index/`, `image-scan-platform-isolation/` | Synthetic scanner regressions, pre-fix reproduction, original workstream packaging tests, and checksums for commits 74aa2afa and 367b3f66. |
| `go-dependency-scan-final-8daee58/` | Final `govulncheck` JSON stream and Trivy Go module report; both report zero Go findings. `go-dependency-scan-final-01e2/` is the earlier checkpoint. |
| `container-runtime-final-8daee58.log`, `container-arm64-final-8daee58.log`, `container-arm64-persistence-final-8daee58.log`, `container-clock-transition-final-8daee58.log` | Exact-image offline/container hardening, restart and persistence, QEMU ARM64 authenticated post-restart persistence, and final packaged status during actual guest `STA_UNSYNC` suppression/recovery. The AMD64 runtime log also records standalone HTTPS and trusted-proxy validation. An ARM64 inspect-format attempt is retained to explain the corrected `CapAdd=null` expectation. |
| `clock-linux/` | Read-only/injected provider tests, standard-kernel baseline, guest-only `STA_UNSYNC` transition/restoration, rejected `STA_CLOCKERR` readback, and the temporary bounded helper source. |
| `network/` | Native Linux simulator-only veth preflight, successful route/link recovery and fallback-drop run, cleanup evidence, and earlier harness/setup failures. The final run kept `eth0` management routing intact and `wlp1s0` disconnected. |
| `race-linux/`, `race/` | Original failing Linux race evidence, targeted baseline/fixed repetitions, and exact command/log checksums. |
| `post-passthrough-recheck.log`, `wifi-adapter-inspection.log` | Git/Docker/clock/process/network preflight and PCI driver state. The owner reported AP visibility; the validation agent did not associate or send traffic. |

The audit report explains any failed command or harness attempt and distinguishes test failures, policy failures, scanner failures, and setup errors. A failed command that ran no test is not counted as a test failure. The real lamp AP remained disconnected throughout the agent’s work; no lamp IP or port was probed.

## Integrity

`SHA256SUMS.txt` lists SHA-256 for every regular file in this directory tree except this top-level README and the manifest itself. Verify entries by running `shasum -a 256 -c SHA256SUMS.txt` from this directory. Regenerate after changing evidence:

Captured `.log` and `.txt` output is kept byte-for-byte, including alignment spaces. The local `.gitattributes` rule for this evidence directory prevents those captured spaces from being mistaken for accidental whitespace in review; the checksum manifest detects any content change.

```sh
python3 - <<'PY'
from pathlib import Path
import hashlib
root = Path('.')
manifest = root / 'SHA256SUMS.txt'
readme = root / 'README.md'
files = sorted(p for p in root.rglob('*') if p.is_file() and p not in (manifest, readme))
manifest.write_text(''.join(f'{hashlib.sha256(p.read_bytes()).hexdigest()}  {p.as_posix()}\n' for p in files))
PY
```
