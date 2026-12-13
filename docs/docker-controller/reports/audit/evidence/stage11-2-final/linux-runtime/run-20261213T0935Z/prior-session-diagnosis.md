# Prior-session and daemon diagnosis

## Evidence reviewed

- The aborted 2026-12-12 23:49 Codex session JSONL contains repository discovery and image-scan evidence commands. It contains no browser-suite run, no `docker exec`, no container healthcheck invocation, and no Docker API/transport failure record. The session ran from `/home/k7dev/k7-led-controller/docker-controller`; a `sed Makefile` command failed because that directory had no Makefile, and a later `rg` invocation failed because `rg` was not on that session's PATH. No source modification appears in the session.
- The 23:47 Docker preflight session ran `docker info && docker ps` successfully. The archived Stage 11.1 browser log at `/home/k7dev/k7-stage11-evidence-20261212/browser-test.log` records 12 passes. Its SHA-256 is recorded in the root checksum manifest.
- The earlier browser timeout described in the task was not present in the retained browser log or aborted-session output, so its original cause cannot be proved from retained evidence.

## Current run

- Debian 13.8 guest, kernel `6.12.121+deb13-amd64`, hostname `k7-controller`; Docker Engine 29.10.2 and Buildx `k7-validation0` responded at preflight and final checks. `docker info`, image inspection, Compose create/start/stop/remove, logs, inspect, and the executable healthcheck all completed against the running daemon.
- The first manual `docker run --health-cmd=/usr/local/bin/k7-controller healthcheck` attempt used Docker CLI shell-form healthcheck semantics. Docker tried `/bin/sh`, which is absent from Distroless. The container application was running; the healthcheck failed because the invocation was wrong. The corrected Compose test used the contract's exec-form array and became healthy. This is not a daemon/API failure.
- The first host TLS request could not read a container-owned certificate; the next Python harness could not read the protected password; a later Python harness used a nonexistent `Cookie.httponly` attribute. These were host harness issues and were corrected with a public CA copy, root-only local harness access, and cookie `_rest` inspection. The successful follow-up logs are retained beside each failure.
- The first reverse-proxy helper set both `Director` and `Rewrite`, which Go's `ReverseProxy` rejects (502). The corrected helper passed. A first proxy assertion expected 200 for an unauthenticated, forged-identity request; the actual and correct response was 401, and the corrected assertion passed.
- ARM64's QEMU login request exceeded the host harness's five-second read deadline twice while liveness/readiness remained healthy. The same read-only authenticated status check succeeded with a 30-second diagnostic deadline. This establishes a QEMU/emulation latency limitation for that client deadline, not a confirmed application defect.
- The initial empty named volumes were chmodded to 0750 before first mount, then appeared as 0755 after Docker's first-mount copy-up from the image. A separate exact-image check with a preinitialized nonempty named volume retained 0750 through startup. Both observations are preserved; see the report.

## Conclusion

No retained historical log establishes whether the earlier API failures were stopped-container exec/logging errors or a daemon problem. The current run found no daemon fault. The only reproduced healthcheck failure was the Distroless shell-form invocation, and corrected exec-form healthchecks passed. The earlier browser timeout did not reproduce with the documented browser-cache path on the exact e801 checkout; no product defect was reproduced.
