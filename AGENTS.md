
# AGENTS.md

## 1. Project Context

This repository is a fork of:

https://github.com/bitbarista/k7-led-controller

K7 LED Controller is an unofficial controller for Noo-Psyche
K7 Mini and K7 Pro LED aquarium lamps.

The upstream project currently provides three implementations:

- ESP32 controller (`arduino/`)
- PC Bridge (`pc-bridge/`)
- Android application (`android/`)

These implementations share a common web interface (`shared-ui/`).

The ESP32 implementation provides continuous, always-on lighting
automation. The PC Bridge and Android implementations have
limitations because they do not provide an equivalent always-on
automation engine.

## 2. Primary Objective

Introduce a fourth platform: a standalone, always-on Linux
controller distributed as a Docker container.

The Docker controller must replace the need for a physical ESP32
without sacrificing any applicable ESP32 functionality.

The Docker controller must NOT simply be a containerised version
of the existing PC Bridge.

The ESP32 implementation is the functional reference.
The PC Bridge is a potential reference for native Linux
communication and platform integration.

The resulting implementation must be suitable for unattended,
continuous operation in a production aquarium environment.

## 3. Target Architecture

The controller will run on a Linux host with two network interfaces:

- Ethernet: connectivity to the home network.
- Wi-Fi: dedicated connectivity to the K7 lamp's access point.

Expected deployment environments:

- Native Linux hosts.
- Debian or Ubuntu virtual machines.
- Proxmox virtual machines with USB Wi-Fi passthrough.
- Docker Engine with Docker Compose.

Logical architecture:

    Home Network
         |
      Ethernet
         |
    Linux Host
         |
    Docker Controller
         |
    Wi-Fi Interface
         |
    K7 Lamp Access Point

The controller must:

- Communicate directly with the lamp over Wi-Fi.
- Expose its web interface over the Ethernet network.
- Remain accessible when the lamp is disconnected.
- Operate independently of an open browser session.
- Operate without Internet access.
- Automatically recover from temporary connectivity failures.
- Not require a physical ESP32.

## 4. Architectural Principles

### 4.1 Code Reuse

Maximise reuse of existing upstream code.

Before introducing a new implementation:

1. Analyse the ESP32 implementation.
2. Analyse the PC Bridge implementation.
3. Identify platform-independent business logic.
4. Identify hardware-specific dependencies.
5. Identify reusable protocol implementations.
6. Analyse the shared UI and its backend API contracts.
7. Determine the most maintainable implementation strategy.

Prefer extracting reusable components over duplicating logic.

Do not rewrite working components without a documented reason.

Do not introduce a new programming language or framework merely
for convenience.

Evaluate native C++, the existing PC Bridge technology stack,
and other appropriate alternatives before selecting an approach.

Document significant architectural decisions and their trade-offs.

### 4.2 Upstream Compatibility

Preserve the existing ESP32, Android and PC Bridge implementations.

Changes to existing shared components must remain backwards
compatible unless explicitly approved.

Keep platform-specific functionality isolated.

Minimise unnecessary changes to upstream files.

The Docker implementation should be suitable for eventual
contribution to the upstream repository.

### 4.3 Proposed Repository Structure

Use the following structure as an initial proposal:

    docker-controller/
        src/
        tests/
        Dockerfile
        docker-compose.yml
        README.md
        .env.example

    docs/
        docker-controller/
            architecture.md
            feature-parity.md
            implementation-plan.md
            networking.md
            troubleshooting.md
            decisions/

Adapt this structure after reviewing the existing repository.

Do not introduce unnecessary abstraction or complexity.

## 5. Functional Requirements

### 5.1 ESP32 Feature Parity

The Docker controller must implement all applicable functionality
available in the ESP32 implementation.

This includes, but is not limited to:

- Reading the current lamp configuration.
- Reading and writing lighting schedules.
- Editing the complete 24-hour schedule.
- Manual brightness control and live preview.
- Master brightness control.
- Individual channel brightness limits.
- Channel visibility settings.
- Built-in lighting presets.
- Community presets.
- Named user profiles.
- Schedule shifting.
- Smooth Ramp.
- Lunar cycle.
- Feed mode.
- Maintenance mode.
- Siesta.
- Acclimation.
- Seasonal Shift.
- Effective Today visualisation.
- Right Now output reporting.
- Schedule validation.
- Preset import and export.
- Configuration backup and restore.
- Persistent user settings.

Support both K7 Mini and K7 Pro channel configurations.

Hardware-specific ESP32 features, such as physical button
interactions, must have equivalent software controls where
applicable.

The upstream implementation is the source of truth for feature
behaviour, calculations, defaults and precedence rules.

Maintain a feature parity matrix in:

    docs/docker-controller/feature-parity.md

Each feature must have one of the following statuses:

- Not analysed
- Planned
- In progress
- Implemented
- Tested
- Hardware verified
- Not applicable

Do not claim full feature parity until all applicable features
have been implemented and verified.

### 5.2 Shared Web Interface

Reuse the existing `shared-ui/` implementation.

Preserve the existing user experience wherever possible.

The Docker controller should expose compatible API endpoints.

Do not create a separate frontend unless there is a compelling,
documented technical reason.

Any platform-specific UI changes must not break other supported
platforms.

The web interface must remain available when the lamp is offline.

Display the lamp connection status and distinguish between:

- Desired lighting output.
- Last acknowledged lighting output.
- Unknown or unavailable lighting output.

### 5.3 Continuous Automation Engine

Implement an always-on automation engine that runs independently
of browser sessions.

The automation engine must:

- Calculate the effective lighting output.
- Apply schedule modifiers consistently with the ESP32.
- Respect the upstream order of operations.
- Maintain accurate time-based scheduling.
- Handle timezone configuration.
- Handle daylight saving time transitions.
- Handle system clock adjustments.
- Restore persistent configuration after restart.
- Handle missed execution intervals.
- Reconcile lighting output after connectivity is restored.
- Prevent overlapping or conflicting lamp commands.
- Avoid unnecessary command transmissions.

Do not blindly replay missed commands after an outage.

Calculate the currently appropriate output and reconcile the
lamp with that state.

Preserve upstream behaviour unless a deviation is explicitly
documented and approved.

## 6. Lamp Communication

The K7 lamp uses a proprietary binary protocol over TCP.

Documented upstream defaults:

- Lamp IP address: 192.168.4.1
- TCP port: 8266
- Frame format: AA A5 [CMD] [data] BB

The upstream protocol implementation is located in:

    arduino/src/K7Lamp.cpp

Inspect the actual implementation before making protocol changes.

Reuse the existing PC Bridge protocol implementation where
appropriate.

The communication layer must provide:

- Configurable lamp IP address and port.
- Configurable connection and response timeouts.
- Response validation.
- Command serialisation.
- Bounded retries.
- Reconnection handling.
- Command coalescing where appropriate.
- Clear error reporting.
- Connection state tracking.
- Structured logging.

Never assume a command succeeded without the appropriate
acknowledgement.

Do not introduce undocumented protocol commands without evidence
and explicit approval.

Distinguish between transient brightness commands and commands
that persist schedules to the lamp.

Do not unnecessarily write schedules to the lamp's storage.

The internal storage behaviour of the proprietary lamp firmware
is not fully understood. Preserve upstream command frequencies
and avoid increasing write activity without justification.

## 7. Networking Requirements

### 7.1 Host Networking

Prefer host-managed networking.

The Linux host should manage:

- Ethernet connectivity.
- Wi-Fi association.
- Wi-Fi authentication, if applicable.
- IP address assignment.
- Routing.
- Wi-Fi reconnection.

The application should consume the available network connection
rather than directly managing physical Wi-Fi hardware.

Prefer Docker host networking on Linux for the initial
implementation, provided that the security and routing
requirements can be satisfied.

Evaluate alternatives if they provide meaningful benefits.

Do not require privileged containers by default.

Do not require access to the Docker socket.

Do not require unnecessary Linux capabilities.

### 7.2 Routing

Ethernet must remain the default route for the home network
and Internet connectivity.

The Wi-Fi interface must be dedicated to the lamp network.

The Wi-Fi connection must not override the Ethernet default
gateway or DNS configuration.

Support configurable:

- Lamp IP address.
- Lamp TCP port.
- Lamp-facing source IP address.
- Web server listening address.
- Web server port.

Use source address binding where necessary to ensure lamp
traffic uses the correct interface.

Document subnet conflicts and supported resolution strategies.

Do not assume the home network uses a particular IP range.

Do not hardcode interface names such as eth0 or wlan0.

### 7.3 Network Recovery

The controller must tolerate:

- Lamp power cycles.
- Wi-Fi disconnections.
- Temporary TCP failures.
- Host network restarts.
- Container restarts.
- Ethernet disconnections.

Use bounded exponential backoff where appropriate.

Do not terminate the entire application because the lamp
is temporarily unreachable.

The automation engine and web interface must remain operational
during lamp connectivity failures.

### 7.4 Network Security

Do not expose the controller directly to the Internet.

Prefer binding the web interface to the intended LAN address.

Document firewall requirements and the security implications
of Docker host networking.

Do not bridge the lamp network and home network unnecessarily.

Do not enable IP forwarding or NAT unless explicitly required
and approved.

## 8. Docker Requirements

Provide a production-ready Dockerfile and Docker Compose
configuration.

The container must:

- Run continuously in the foreground.
- Handle SIGTERM gracefully.
- Restart automatically after unexpected termination.
- Start automatically following a host reboot when configured.
- Persist user data outside the container filesystem.
- Support configuration through environment variables.
- Provide meaningful health checks.
- Produce logs through stdout and stderr.
- Run as a non-root user wherever practical.
- Use minimal and reproducible dependencies.
- Avoid unnecessary packages and services.
- Avoid embedded credentials.
- Support clean upgrades without configuration loss.

Use multi-stage builds where appropriate.

Target Linux AMD64 initially.

Support Linux ARM64 where dependencies permit.

Document any architecture-specific limitations.

### 8.1 Approved Runtime Configuration

The runtime contract is defined in
`docs/docker-controller/interface-contracts.md`. Supported variables are:

    TZ=Europe/Lisbon                 # IANA timezone
    K7_HOST=192.168.4.1             # specific unicast IP literal
    K7_PORT=8266                    # 1..65535
    K7_BIND_IP=                     # optional source IP
    K7_CONNECT_TIMEOUT=500ms        # >0 and <=1m
    K7_RESPONSE_TIMEOUT=5s          # full lamp state response; >0 and <=1m
    HTTP_HOST=<required LAN IP>     # specific unicast IP
    HTTP_PORT=8080                  # 1..65535
    DATA_DIR=/data                  # absolute writable path
    LOG_LEVEL=info                  # debug|info|warn|error
    SECURITY_MODE=standalone       # standalone|trusted-proxy|insecure-development
    TLS_CERT_FILE=                  # required for standalone HTTPS
    TLS_KEY_FILE=                   # required for standalone HTTPS
    ADMIN_PASSWORD_FILE=            # bootstrap credential source; never plaintext-persisted
    TRUSTED_PROXY_CIDRS=            # required in trusted-proxy mode
    DATA_DIR_ALLOW_FOREIGN_OWNER=false # ownership-only override

`HTTP_HOST` is required and binds exactly the selected LAN IP; unspecified,
multicast and IPv4 limited-broadcast addresses are rejected. There is no
wildcard/default bind. Standalone mode requires HTTPS and application authentication;
trusted-proxy mode retains authentication and trusts forwarding only from configured
proxy peers; insecure development requires explicit loopback-only configuration and
is visibly reported. There is no unauthenticated fallback. D-6 requires validation
of existing data-directory owner, mode and integrity; no silent chmod/chown. The Go
config package validates syntax and limits; the OS bind confirms address availability.

Provide an `.env.example` file.

Validate configuration at startup.

Fail clearly when mandatory configuration is invalid.

Do not fail startup merely because the lamp is offline.

### 8.2 Persistent Storage

Persist:

- Lighting schedules.
- User profiles.
- Controller settings.
- Automation configuration.
- Active timed modes where applicable.
- Relevant state required for safe restart recovery.

Use a dedicated persistent data directory.

Validate existing directory owner, permissions, path type, writability and required durability. Fail closed by default. Never silently change ownership or permissions. `DATA_DIR_ALLOW_FOREIGN_OWNER=true` may bypass expected-owner mismatch only; it cannot bypass mode, path, write, atomicity or durability requirements. New directories request mode 0750; persistent files use mode 0600. Document volume initialization for UID/GID 10001.

Configuration writes must be atomic where practical.

Provide a migration strategy for future configuration changes.

Preserve compatibility with upstream backup formats wherever
practical.

Do not store persistent user data only inside the container.

### 8.3 Health and Readiness

Distinguish between:

- Application liveness.
- Application readiness.
- Lamp connectivity.
- Automation engine status.

Runtime endpoints are `GET /health/live`, `GET /health/ready`, and
`GET /api/controller/status`. Docker health checks call
`k7-controller healthcheck`, which probes liveness only. Lamp connectivity
must never change liveness or local readiness. The executable is
`docker-controller/cmd/k7-controller/main.go` and is installed as
`/usr/local/bin/k7-controller` in the image. See the shared interface
contract for exact JSON responses and shutdown semantics.

A disconnected lamp must not automatically mean that the
container is unhealthy.

Expose sufficient diagnostics to identify:

- Last successful lamp communication.
- Last acknowledged command.
- Last communication error.
- Current automation mode.
- Next scheduled update.
- Application uptime.
- Application version.

## 9. Aquarium Safety and Reliability

This software controls lighting for living aquarium organisms.

Reliability and predictable behaviour take precedence over
development convenience.

The controller must:

- Validate all brightness values.
- Respect supported channel ranges.
- Prevent malformed schedules.
- Prevent conflicting timed modes.
- Avoid unexpected full-intensity lighting.
- Avoid uncontrolled command retry loops.
- Avoid unnecessary writes to the lamp.
- Restore an appropriate lighting state after recovery.
- Preserve user configuration across upgrades.

Investigate and document the lamp's behaviour when:

- The controller stops.
- Wi-Fi connectivity is lost.
- The host loses power.
- The lamp loses power.
- The automation engine crashes.
- A manual lighting command was active before failure.
- A timed mode expires while the controller is offline.

Do not assume the lamp automatically resumes its internal
schedule when the controller disconnects.

Where hardware behaviour cannot be verified, explicitly
document the uncertainty.

Do not perform destructive tests or send experimental commands
to a real aquarium lamp without explicit approval.

## 10. Testing Requirements

### 10.1 Unit Tests

Cover at least:

- Binary protocol encoding.
- Binary protocol decoding.
- Response validation.
- Schedule calculations.
- Channel limits.
- Smooth Ramp calculations.
- Lunar calculations.
- Siesta calculations.
- Acclimation calculations.
- Seasonal Shift calculations.
- Timed mode expiration.
- Modifier precedence.
- Timezone handling.
- Daylight saving time transitions.
- Configuration validation.
- Persistence and migration.
- Retry and backoff behaviour.

Use deterministic clocks for time-dependent tests.

Avoid tests that depend on the current system time.

### 10.2 Integration Tests

Implement a simulated K7 lamp or mock TCP server.

The simulator should support:

- Successful responses.
- Delayed responses.
- Invalid responses.
- Connection timeouts.
- Connection refusal.
- Unexpected disconnections.
- Partial TCP responses.
- Reconnection scenarios.

Integration tests must not require physical aquarium hardware.

Verify the compatibility of the existing shared UI with the
Docker backend.

### 10.3 Feature Parity Tests

Use the ESP32 implementation as the behavioural reference.

Where practical, create shared test fixtures that compare
equivalent inputs and expected outputs across platforms.

Test combinations of schedule modifiers, not only individual
features in isolation.

Document any intentional behavioural differences.

### 10.4 Hardware Validation

Hardware testing must be performed separately from automated
tests and requires explicit approval.

Validate against supported physical lamp models where available.

Do not claim hardware compatibility for models or firmware
versions that have not been tested.

## 11. Observability

Provide structured, actionable logging.

Log significant events, including:

- Application startup and shutdown.
- Configuration loading.
- Lamp connection changes.
- Failed commands.
- Automation mode changes.
- Schedule changes.
- Recovery events.

Avoid excessive logging during normal operation.

Never log credentials or sensitive configuration values.

Provide configurable log levels.

Do not introduce a mandatory external monitoring service.

## 12. Future Integrations

The architecture should permit future integrations without
requiring major redesign.

Potential future features:

- MQTT.
- Home Assistant MQTT discovery.
- Documented REST API for external automation.
- Prometheus metrics.
- Multiple lamp support.
- Multi-architecture container images.
- GitHub Container Registry distribution.

These are secondary objectives.

Do not prioritise them over ESP32 feature parity, reliability
or upstream compatibility.

Do not implement them without approval or an agreed roadmap.

Multiple lamp support must account for lamps using identical
IP addresses on separate Wi-Fi access points.

## 13. Development Standards

Follow the existing repository's coding conventions.

Prefer simple, maintainable solutions.

Requirements:

- Clear separation of responsibilities.
- Explicit error handling.
- Minimal external dependencies.
- No unnecessary frameworks.
- No duplicated business logic without justification.
- No hardcoded secrets.
- No unrelated refactoring.
- No breaking changes to existing platforms.
- No silent failures.
- No placeholder implementations presented as complete.

Comments should explain why a decision was made rather than
repeat what the code does.

Document public interfaces and non-obvious behaviour.

Preserve the upstream MIT licence and copyright notices.

## 14. Git Workflow

Keep the original repository configured as `upstream` and the user's fork as
`origin`. Before a push, verify that `origin` points to the user's fork and
never push to `upstream`.

Use the repository's existing default branch for upstream
synchronisation.

Perform development in:

    feature/docker-controller

Use isolated Git worktrees and topic branches for approved parallel
workstreams. Start each from the approved `feature/docker-controller`
baseline. Do not use the default branch for feature work.

Keep commits small, focused and reviewable. Commit completed coherent units
incrementally, then push meaningful checkpoints to `origin`.

For validation work, keep active worktrees on persistent storage rather than
temporary directories. Store raw validation evidence outside the repository in
a persistent directory with restrictive permissions (directory `0700`, files
`0600` where supported). Collect and hash evidence immediately after each
successful test, before the next test or extensive documentation work. Keep
raw evidence private and commit sanitized, technically useful acceptance
evidence with its checksum manifest. Record any capture loss or incomplete
evidence explicitly. Do not commit credentials, private keys, tokens or
passwords.

Use descriptive commit messages, preferably following
Conventional Commits.

Examples:

    docs(docker): document proposed architecture
    feat(docker): implement native lamp transport
    feat(docker): add continuous automation engine
    test(docker): validate schedule calculations
    fix(docker): recover from lamp disconnection

Before pushing:

- Inventory all local branches and corresponding remote heads.
- Review outgoing histories for credentials, secrets, sensitive
  personal information, infrastructure details and large binary artifacts.
  Review unique outgoing commits rather than rescanning shared history for
  every branch.
- Sanitize new infrastructure evidence where practical, replacing personal IP
  addresses, hostnames, usernames and absolute workstation paths with generic
  identifiers while preserving the technical usefulness and integrity of the
  evidence. The owner acknowledges existing infrastructure metadata and
  personal email exposure risks in the public fork.
- Run a dry-run push of all local branches.
- Push all reviewed branches with `git push origin --all` and verify that
  remote heads match the corresponding local heads.
- Stop if a remote branch has diverged; do not force or rewrite history.

The owner has authorized pushes of all local branches and their histories to
the fork. Preserve this authorization in later sessions and use incremental
commits and pushes. Report the commit SHA, pushed branches, blocked branches
and any sensitive information identified.

Do not:

- Force push.
- Rewrite published history.
- Delete branches.
- Automatically merge pull requests.
- Publish container images.
- Create releases.
- Open upstream pull requests.
- Commit credentials, private keys, temporary secrets or OCI archives.

Do not merge branches or publish releases, images or pull requests without
separate authorization. Preserve existing uncommitted user changes.

## 15. Development Roadmap

### Phase 0: Repository Analysis

Analyse the complete repository before implementation.

Deliver:

- Current architecture assessment.
- Dependency inventory.
- ESP32 and PC Bridge comparison.
- Feature parity matrix.
- Shared UI API inventory.
- Protocol implementation comparison.
- Proposed target architecture.
- Technology selection and justification.
- Networking strategy.
- Risk assessment.
- Implementation plan.

Do not write production implementation code during this phase.

Request user approval before proceeding.

### Phase 0.5: Parallel Development Preparation

Phase 0 architecture and Phase 0.5 parallel execution plan are approved.

Deliver and review:

- Shared Go data models and component interface contracts.
- Common module, build and test configuration.
- Independent implementation prompts with exclusive file ownership.
- Git worktree, dependency and integration plan.

Do not implement individual workstream functionality during this phase.
Commit the approved shared scaffold and preparation documents to
`feature/docker-controller` when specifically requested. This request has
been made for the current preparation commit. Do not push.

### Phase 1: Linux Lamp Communication

Implement or reuse a native Linux communication layer.

Deliver:

- TCP transport.
- Protocol compatibility.
- Configurable network parameters.
- Mock lamp server.
- Automated protocol tests.
- Connection recovery.

### Phase 2: Continuous Automation

Implement the ESP32-equivalent automation engine.

Deliver:

- Schedule execution.
- Schedule modifiers.
- Timed modes.
- Time management.
- State persistence.
- Feature parity tests.

### Phase 3: Shared UI Integration

Integrate the existing web interface.

Deliver:

- Compatible API endpoints.
- Configuration management.
- Profile management.
- Connection status.
- Automation status.
- Backup and restore.

### Phase 4: Docker Packaging

Deliver:

- Dockerfile.
- Docker Compose configuration.
- Persistent volumes.
- Environment configuration.
- Health checks.
- Graceful shutdown.
- Deployment documentation.

### Phase 5: Reliability and Validation

Deliver:

- Automated regression tests.
- Failure recovery tests.
- Feature parity verification.
- Security review.
- Hardware validation plan.
- Known limitations.

### Phase 6: Optional Enhancements

Only after the core implementation is stable:

- MQTT.
- Home Assistant integration.
- Additional observability.
- Multi-lamp support.
- Automated container publishing.

## 16. Agent Working Instructions

Before starting any task:

1. Read this file.
2. Inspect relevant existing source code.
3. Check the current Git status.
4. Identify relevant documentation and tests.
5. Understand existing behaviour before changing it.
6. Identify potential impact on other platforms.

For substantial changes:

1. Explain the proposed approach.
2. Identify affected components.
3. Document architectural trade-offs.
4. Identify risks and assumptions.
5. Define acceptance criteria.
6. Request approval for significant architectural decisions.

During implementation:

- Make incremental, testable changes.
- Reuse existing code where practical.
- Update relevant documentation.
- Add or update tests.
- Maintain the feature parity matrix.
- Avoid scope creep.

After implementation:

- Run relevant tests.
- Run relevant builds.
- Review the Git diff.
- Identify regressions and unresolved issues.
- Report actual test results.
- Clearly distinguish verified behaviour from assumptions.

Never claim that tests passed unless they were actually executed.

Never claim that hardware behaviour was verified unless it was
tested against physical hardware.

If a task cannot be completed, explain the blocker rather than
inventing an implementation or result.

## 17. Definition of Done

The Docker controller is considered complete when:

- No physical ESP32 is required.
- The controller runs continuously on Linux.
- Ethernet provides home network connectivity.
- Wi-Fi provides direct lamp connectivity.
- The existing shared UI is functional.
- All applicable ESP32 features are implemented.
- Automation works without an open browser.
- Configuration survives container replacement.
- Temporary lamp disconnections are handled safely.
- Container and host restarts are handled predictably.
- Existing upstream platforms remain functional.
- Automated tests pass.
- Hardware validation results are documented.
- Deployment and troubleshooting documentation is complete.
- Known limitations are explicitly documented.

Full feature parity and production readiness must be supported
by evidence, not assumptions.

## 18. Current Project Status

Current phase: **Stage 13 focused software validations complete; Gate A remains NO-GO.** Stage 13 D1 and D3 software validation is complete on the exact retained RC3 image. D1 passed the eight-second kernel STA_UNSYNC suppression/restoration and current nonzero reconciliation case; its original authenticated API JSON and later kernel sample were lost during a power outage, which remains disclosed. D3 passed a full 60-second isolated simulator-veth outage spanning a nonzero Siesta transition from 20 to 10, followed by bounded reconnect and a current-value 10 attempt. The simulator sent no ACK; output remains unverified. The outage began about nine seconds before the boundary rather than the nominal 30 seconds; the full outage and transition criterion were met. D1/D3 logs and status evidence are checksummed in report 32/33. VM 114 was restored to baseline-isolated and read-only checks confirmed no default route, forwarding, image/container, or simulator namespace; the retained archive hash remained exact. Gates A–E remain NO-GO: C-35 is partial because kernel STA_CLOCKERR/query-error remain unverified, the physical protocol is not finalized, and D15/D16 remain pending. No physical lamp was contacted.

The selected runtime source candidate remains exactly `e801e7317f529deeb7a394838575a44f3ba3fa4f` on `stage11-2-distroless-prototype`, using official `gcr.io/distroless/static-debian13:nonroot` pinned to index digest `sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5`. Stage 12 verified the retained RC3 archive and AMD64/ARM64 manifest/config identities without rebuilding them. Trivy 0.77.0 refreshed DB v2 to `2026-12-13 13:00:50 UTC`; exact-platform scans reported Debian 13.8, six OS package records and two Go records, with zero findings at every severity. The SLSA dependency list remains incomplete. Stage 11.2 and Stage 12 evidence indexes are in `docs/docker-controller/reports/audit/evidence/stage11-2-final/` and `docs/docker-controller/reports/audit/evidence/stage12-independent/`.

The existing Debian VM is `k7dev@192.168.1.82` (`k7-controller`); `192.168.1.240` is historical. Its persistent Git repository and verified detached worktrees were checked with `git fsck --full --strict`. The exact RC3 Linux validation completed on Debian 13.8 / kernel `6.12.121+deb13-amd64` / Docker 29.10.2. Linux Chromium passed 12/12 desktop and mobile cases twice. Hardened AMD64 and QEMU ARM64 runtime checks, standalone HTTPS, authentication/session/CSRF, offline health/readiness, persistence/restart, trusted-proxy checks, focused deterministic clock tests, and simulator-only veth routing/loss/recovery were recorded in `docs/docker-controller/reports/audit/evidence/stage11-2-final/linux-runtime/README.md`.

Residual limits remain explicit: the earlier browser logout timeout did not recur and its cause is unknown; QEMU ARM64 login exceeded a 5-second harness bound but succeeded within 30 seconds; an empty Docker named volume appeared mode 0755 after first-mount copy-up (files remained 0600) while a preinitialized volume retained 0750; Stage 11.2 veth recovery used a zero-valued schedule; Stage 13 D3 added an exact-RC3 nonzero 20-to-10 Siesta recovery case; physical Wi-Fi/lamp behavior remains unverified; no packaged DST-boundary transition was induced; and `STA_CLOCKERR`/kernel query-error behavior remain unverified at kernel level. D1 exact-RC3 `STA_UNSYNC` suppression and recovery passed on recovered retained records, with the API JSON and later kernel sample missing after the outage. Feature-parity rows remain Planned/In progress/Not analysed, provenance dependency coverage is incomplete, and D3 covered nonzero simulator network recovery. Physical AP association, lamp commands, lamp acknowledgement semantics, and physical Wi-Fi behavior remain unverified. Historical unexpected `origin` tracking-ref update attribution remains unresolved.

Stage 11.1 and Stage 11.2 reports and evidence remain historical and unchanged. RC1 data-only scanner results and RC2 Debian closure findings remain preserved; RC2's 38 HIGH findings are not findings for the selected RC3 image. Stage 12 findings and recommendations are in `docs/docker-controller/reports/audit/14-stage12-independent-re-audit-report.md`. Stage 13 reports 16–34, support tools and evidence are in `reports/audit/stage13-support/` and `evidence/stage13-focused/`. D1/D14 exact-RC3 C-35 passed on retained journal and simulator records; its raw API status capture and post-test kernel sample were lost after the outage. D3/D14 passed the approved nonzero simulator case and VM 114 was restored and reverified. D17's bounded synthetic baseline is approved for the guest only. D4–D9 remain deferred. The owner approved the A0-only installed-lamp scope and C-35 disposition. Execution approval remains separate. D15-A0 and D16 are deferred.

Stage 12 made no physical lamp contact, image publication, runtime change, or gate decision. Stage 13 used the exact retained RC3 archive without rebuilding it. D1 and D3 used only disposable VM 114 and the authorized synthetic baseline. After the evidence was pushed, VM 114 was rolled back to `baseline-isolated`; isolation, empty image/container inventories, internal simulator network, and archive hash were reverified. Preserve RC3 exactly. Do not contact physical hardware before D15, publish images, accept risk unilaterally, or advance gates.

The [Gate A A0 report](docs/docker-controller/reports/audit/31-stage13-layered-physical-validation-proposal.md) records the verified read-only [sidecar runner](tools/gate-a/README.md), synthetic namespace results and one-shot procedure. No physical association or TCP activity was performed. D15-A0 remains deferred pending the completed private run sheet and separate execution authorization. The current [owner decisions](docs/docker-controller/reports/audit/21-stage13-owner-decisions.md#gate-a-immediate-owner-checkpoint) do not advance Gate A or authorize later phases. No new software validation stage is open.
