# Stage 3 Pre-Integration Workstream Assessment

> Historical assessment of isolated branches before remediation. The readiness findings below were superseded by Stage 4 integration and Stage A/B verification. Current integrated status, exact commits and independently rerun evidence are in `final-integration-report.md`.

## Scope and evidence

This assessment originally compared each workstream branch with the approved scaffold baseline `3ea41f0d7b98657ce9ebcae2c6ec4499a31629a8`, read its original task and implementation report, and reviewed its implementation diff and source. The statements below describe that pre-remediation snapshot only.

The coordinator branch is `feature/docker-controller` at Phase 0.6 contract commit `0f39ab107ac37b45c1dcce724c2302b6f32b46d2`. The user approved the additional 5s response timeout, fast in-memory `HealthProvider`, count-driven incomplete-schedule policy, and `LunarActive` state/precedence. These are being committed as the common remediation baseline; its exact hash is recorded after commit.

## Branch and commit inventory

| Workstream | Branch / observed tip | Implementation commit | Report commit | Baseline |
| --- | --- | --- | --- | --- |
| 01 Transport | `docker/transport` / `9e18a57ca590ee3cc850318f7d9ea3462e8e0493` | `9ef0b52e9537c59191f363edea8f819b04543cc0` | `9e18a57` | `3ea41f0` |
| 02 Automation | `docker/automation` / `0150e73dc860bdc9e862ae6113e29d9b05595974` | `3b70d0e43546c925bae5b294a8d7d2a03ab5ce0c` | `0150e73` | `3ea41f0` |
| 03 Web API | `docker/web-api` / `dfe1f2916e644ce28caafd8fef43856c04c73c73` | `050fb0cb3d387ae73e55eb22552a232ad3c0907b` | `dfe1f29` | `3ea41f0` |
| 04 Packaging | `docker/packaging` / `fc036c07602c29c1fe3c59c55158e24e76d18eb1` | `54ee6b26120c327e5a075e09e6182385ee29a400` | `fc036c0` | Includes `0f39ab1` |
| 05 Testing | `docker/tests` / `2df7babb378b45217260aea4b1d9774532de96de` | `85310e48103d821f065f0880183431b156e8aec9` | `2df7bab` | `3ea41f0` |

The reports are handover records, not proof by themselves. The five worktrees were clean at the latest status check. Preserve any newly appearing agent files before synchronization.

## Workstream assessments

### 01 — Linux lamp transport

**Reported status:** Partially Complete. **Verified integration readiness:** Blocked pending remediation.

`internal/transport/protocol.go` and `transport.go` implement the approved `contracts.Lamp` operations with standard-library TCP, source-IP binding, serialized command exchanges, deadlines, bounded retries for operations considered idempotent, and no retry for persistent `ALL_SET`. `PushSchedule` remains a single attempt. ACK confidence is false and control response bytes are discarded rather than treated as acknowledgement. Unit and local TCP tests cover frame encoding, malformed data, fragmentation, cancellation, deadlines, serialization, and source-bind errors.

The transport decoder requires exactly 24 rows and an 11-byte model-name field; upstream `K7Lamp::readAll()` and PC Bridge `decodeState()` accept 0–24 rows and variable received name length. The reader currently consumes a fixed 24-row response. Model-echo framing is undocumented; only the historical `tools/mock_k7pro_lamp.py` and the task 05 simulator provide provisional evidence. `encodeTime()` and `encodeSchedule()` use caller-local hour fields, while ESP32 sync and `ALL_SET` use UTC. `Status()` and network operations share one mutex, so a status query can wait behind network I/O; acquiring that mutex ignores context cancellation. The cancellation callback can race with later socket-deadline setup. Race testing reproduced `TestReadStateCancellationReleasesCommandOwner` failure, including when repeated five times. A successful write currently marks the connection `connected`; that must mean transport operation success only, not lamp acknowledgement.

**Test evidence:** `make check` passed in the isolated worktree. `make test-race` failed reproducibly on the cancellation-owner test. No test used the shared simulator. No physical lamp was contacted.

**Remediation:** task [01-transport.md](../tasks/remediation/01-transport.md). Required before integration.

### 02 — Deterministic automation

**Reported status:** Complete for the pure calculation package only. **Verified integration readiness:** Conditionally ready after small remediation and state-mapping decisions.

`internal/automation/engine.go::Engine.Evaluate` is deterministic, uses explicit `At` and IANA timezone input, performs no I/O, and follows source order for schedule shift/acclimation, output selection, timed mode, Siesta, master brightness and Lunar overlay. Unit tests cover interpolation, modifier order, timed expiry, DST and Lunar calculations. Channel limits and visibility are not reapplied by the engine; source inspection confirms the shared UI transforms/zeros channels when building the schedule push.

Active timed-mode intensity `0` is accepted, although ESP32 API input validation requires 1–100. The task 05 golden fixtures were created after this branch, and the engine is not compared against them. `RuntimeState.ManualOutput` uses nil for scheduled mode; app/API wiring must preserve this mapping. The coordinator baseline now models `gLunarActive` separately from `gLunarStopped`; this workstream must implement that approved state using `decisions/lunar-precedence.md`. The evaluator remains unverified against fixtures. Feed/Maintenance transitions must be serialized by the app so an expired mode cannot restore stale output.

**Test evidence:** the reported unit, vet, and native plus Linux AMD64/ARM64 compile checks passed. Independent `make check` and `make test-race` passed in the worktree. Cross-platform builds were compile-only. No task 05 fixture consumer test or hardware test exists.

**Remediation:** task [02-automation.md](../tasks/remediation/02-automation.md). The Lunar state contract is approved; steady-state precedence is source-derived, while transient races remain a documented limitation.

### 03 — Shared UI web API

**Reported status:** Partially Complete. **Verified integration readiness:** Blocked pending health/status and route-schema remediation.

`internal/api/server.go` registers the shared UI route inventory, validates selected request bodies, dispatches generic operations to injected services, serves injected `fs.FS` assets, and exposes the model-specific device catalog. Tests use fake services. This preserves platform isolation and avoids changing the canonical UI.

The implementation has no `/health/live`, `/health/ready`, or `/api/controller/status` handler. Its current `Options` has `Services`, `Version`, and assets but no typed health provider. Route tests mainly verify methods and generic JSON presence rather than exact response schemas, request fields, capability behavior, and error mapping for every UI-consumed route. The app must return cached local state while the lamp is offline. `/api/wifi/signal` is not present in ESP32/PC Bridge; the mobile UI catches errors and displays “no signal”, so it is optional platform information rather than a parity blocker. No actual shared UI asset bundle was exercised against the handler.

**Test evidence:** `make check` and `make test-race` passed in the isolated worktree. No health/status endpoint or assembled application test exists.

**Remediation:** task [03-api.md](../tasks/remediation/03-api.md). The additive `contracts.HealthProvider` is approved and included in the coordinator baseline; task 06 must later supply lifecycle snapshots.

### 04 — Docker packaging

**Reported status:** Partially Complete. **Verified integration readiness:** Configuration artifacts are reviewable; image work is blocked pending asset-context correction and task 06.

`Dockerfile`, Compose, `.env.example`, `.dockerignore`, and README follow the resolved runtime model: UID/GID 10001, `/data` bind mount, required LAN `HTTP_HOST`, Linux host networking, restart behavior, 20-second stop grace, and liveness-only health timings. Compose configuration validates with a supplied `HTTP_HOST` and fails when it is absent. Image bases use fixed version tags, not digest pins.

The Docker build context is `docker-controller/`, but `shared-ui/` is a sibling and is not included. `api.Options.Assets` requires the canonical UI filesystem to be injected; therefore the built image cannot serve the shared UI unless the build context/copy strategy is changed. The UI also requests `/api/community-presets`; the repository has a local `community-presets/index.json`, while the UI falls back to the public Internet on API failure. To support offline operation, the local index must be included and served from the app. Image build failed because `cmd/k7-controller` does not exist. The Docker daemon was unavailable, so no image/runtime validation ran.

**Test evidence:** Compose config checks passed with and without `HTTP_HOST` (missing value failed as expected); Go package checks passed. `docker build`, container identity, storage, signals, health, offline lamp, and Linux host networking were not tested.

**Remediation:** task [04-packaging-assets.md](../tasks/remediation/04-packaging-assets.md). Packaging must remain final-validation dependent on task 06.

### 05 — Simulator and test harness

**Reported status:** Partially Complete. **Verified integration readiness:** Harness is ready to be consumed; acceptance coverage remains incomplete.

`tests/simulator/server.go` provides loopback success, delay, fragmentation, malformed magic/terminator/length, silence, mid-body disconnect, refusal and scripted recovery. `tests/testsupport/fakes.go` implements the shared clock, store, and lamp contracts. Three source-derived golden cases include provenance and shape checks. The simulator is read-state focused, and the historical model echo remains explicitly provisional; no control-command ACK is invented.

Current tests validate the simulator and fixture schema/provenance only. They do not execute the production transport against the simulator, compare `Engine.Evaluate` against the golden fixtures, or provide endpoint payload/response fixtures. No API parity/health tests exist. Thus the harness itself is useful, but it does not yet verify cross-component behavior.

**Test evidence:** `make check` and `make test-race` passed in the isolated worktree. Docker image and end-to-end app tests were not run.

**Remediation:** task [05-consumer-tests.md](../tasks/remediation/05-consumer-tests.md). It depends on tasks 01–03 being available in the test branch/integration baseline.

## Cross-component contract assessment

1. **Runtime config:** the user approved a 5-second `K7_RESPONSE_TIMEOUT`, because full state responses may take up to 5 seconds in firmware/PC Bridge. `K7_CONNECT_TIMEOUT` remains 500ms. Transport runtime wiring maps those to connect and full state read bounds; retain the transport's short 150ms best-effort control-response drain and its 2s write bound. This is a config default change, not a transport protocol change. Update `.env.example` when packaging synchronizes.
2. **Health boundary:** the approved additive `contracts.HealthProvider` supplies in-memory liveness, readiness, and `ControllerStatus` snapshots. Methods and HTTP handlers must not wait on transport locks or perform lamp I/O. API and task 06 are affected; existing `Services` routes remain unchanged.
3. **Transport status:** `connected` means a recent successful TCP operation, not a lamp-confirmed output. `LastExchangeAt` is not an ACK timestamp. `Acknowledgements` remains false. Desired, attempted, acknowledged, and unknown output must remain distinct.
4. **Schedule response row count:** upstream parsers accept 0–24 rows while shared `domain.Schedule` requires 24 ordered rows. Approved: parse bounded count-driven frames and return `contracts.ErrIncompleteSchedule` for fewer than 24 rows; do not invent, pad or silently discard data, and preserve the previous persisted configuration. Actual lamp row-count behavior remains hardware-unknown.
5. **Time encoding:** use UTC for ESP32 time sync and persistent `ALL_SET` fields, with deterministic timezone tests. Normal schedule evaluation uses configured local time. PC Bridge's local-time serialization is a known historical difference; the ESP32 remains the authority.
6. **Channel limits and visibility:** these are shared UI preferences applied when producing the submitted schedule. The engine consumes that result and must not apply caps/visibility a second time.
7. **Lunar control:** firmware has separate active-task and stop-override state, and `/api/lunar/start` can activate Lunar without enabling the persisted Lunar schedule. Approved: `RuntimeState.LunarActive` is separate from `LunarStopped`; use the source-derived decision table in `decisions/lunar-precedence.md`. Stable output precedence is specified, but independent ESP32 tasks/API calls can race during start/stop and restore. Report those outcomes as unresolved and require physical validation before hardware parity claims.
8. **Packaging assets:** use a build context that contains both `docker-controller/` and repository-root `shared-ui/` plus `community-presets/index.json`; copy the local assets into the image and inject the filesystem into API services. This changes only packaging context/ignore configuration and app asset wiring; it does not alter UI or API route schemas.
9. **Offline behavior:** startup, liveness, local readiness, UI/API and controller status remain available during lamp loss. The app serves cached state and local community presets. The reconciler discards stale outputs and recomputes current output after reconnection; no missed-tick replay or unbounded command queue.

## Dependency and readiness summary

```text
01 transport ─┐
              ├── 05 consumer tests ──┐
02 automation ┘                       ├── 06 application/persistence/reconciler/lifecycle
03 API + HealthProvider ──────────────┘                    │
                                                           └── 04 image/runtime validation
```

Tasks 01 and 02 can remediate independently. Task 03 can implement exact health routes independently after the HealthProvider interface is synchronized; application behavior tests depend on task 06 snapshots. Task 05 simulator/unit work is independent, but consumer parity tests require 01/02/03 code. Task 04 configuration can be corrected independently, while image/runtime validation requires task 06. Task 06 remains sequential and should not start until the contract and required component revisions are accepted.

No workstream is ready to merge before remediation: 01 has a reproducible race failure; 02 has input validation and fixture parity gaps; 03 omits required runtime endpoints; 04 omits canonical UI/local preset assets; 05 lacks consumer tests. All reported changes remain isolated in their worktrees. Independent remediation can proceed after each branch synchronizes the coordinator baseline.
