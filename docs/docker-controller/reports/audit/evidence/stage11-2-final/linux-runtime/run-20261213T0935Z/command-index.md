# Command and result index

Raw output, per-run timestamps/exit codes, and command text are in the paired `.log`/`.meta` files listed below. `checksums-release.sha256` at the evidence root covers this index, the final report, and every file below the run directory.

| Work | Command record | Result |
|---|---|---|
| Host/daemon preflight | `preflight.log`, `runtime-preflight.log`; command batch in preflight record | Exit 0; Debian guest and Docker/Buildx available; no task validation process running at initial preflight |
| Exact image archive/index/platform manifests | `image-identity.log` | All four requested manifest/config digests and archive SHA matched |
| Browser dependencies | `browser-deps.meta`, `browser-deps.log` | `npm ci --ignore-scripts --no-audit --no-fund`, exit 0 |
| Browser run, exact e801 checkout | `browser-suite.meta`, `browser-suite.log` | Playwright Chromium, supported existing cache, 12/12 passed |
| Browser run with trace, stderr and console/network capture | `browser-instrumented.meta`, `browser-instrumented.log`, `browser-results/*/trace.zip`, `browser-trace-summary-v2.log` | 12/12 passed; 856 responses summarized; zero browser console errors; insecure-development warning captured from controller stderr |
| AMD64 image and hardening | `runtime-amd64.meta`, `runtime-amd64-compose.meta`, `runtime-amd64-inspect.json`, `runtime-amd64-proc.txt` | Compose exec-form probe, UID/GID, read-only root, dropped capabilities, no-new-privileges, tmpfs, TLS and application checks passed after the failed shell-form probe was corrected |
| AMD64 app/API/persistence | `runtime-amd64-http-v2.*`, `runtime-amd64-restart.*`, `runtime-amd64-persistence.*`, `runtime-amd64-controller.log` | HTTPS, auth, cookies, CSRF, disconnected/unknown status and graceful restart persistence passed |
| ARM64 QEMU | `runtime-arm64.meta`, `runtime-arm64-diagnosis.log`, `runtime-arm64-http-30s.*`, `runtime-arm64-proc.txt`, `runtime-arm64-controller.log` | Healthy and authenticated status worked; two 5-second host-client attempts timed out on login, then 30-second diagnostic client succeeded |
| Trusted proxy | `trusted-proxy-test-v3.*`, `trusted-proxy-controller-v3.log`, `compose-trusted-proxy.yaml`, `local-proxy-v2.go` | Local HTTPS proxy with exact 127.0.0.1/32 trust passed; authentication, secure cookies, CSRF and forged-identity rejection passed |
| Read-only clock | `clock-focused.meta`, `clock-focused.log`, AMD64/ARM64 status in runtime HTTP logs | Targeted Linux clock package tests passed; packaged status reported valid clock; no host clock or sync service changed |
| Simulator-only route/loss/recovery/fallback | `veth-setup-commands.log`, `veth-setup-results.log`, `veth-setup-state.log`, `veth-api.*`, `veth-link-loss*`, `veth-recovery*`, `veth-fallback*`, `veth-final*`, `socat-simulator.log`, `simulator-peer.frames`, `veth-cleanup.meta` | Route/source, isolated link loss/recovery, current read, fallback nftables drop, zero eth0 egress capture, and rollback verified |
| Correct 0750 preinitialized volume | `data750.meta`, `data750-before.log`, `data750-after.log`, `data750-health.log`, `data750-retained-volume.log` | Exact-image startup retained owner 10001:10001 and mode 0750 |
| Final host/resources | `final-host-daemon-state-v2.log`, `final-resources.log`, `post-cleanup-state.log` | Host management route intact, `wlp1s0` down, temporary veth/nft state removed; only retained run volumes remain |
| Initialized 0750 volume follow-up | `data750.meta`, `data750-before.log`, `data750-after.log`, `data750-health.log`, `data750-retained-volume.log` | Exact-image startup retained 10001:10001/0750 on the preinitialized nonempty volume; test container removed, volume retained |
