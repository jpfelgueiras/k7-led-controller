# Linux controller architecture

## Scope and code reuse

The Linux controller is a separate Go service. It reuses the canonical shared-ui directory, upstream lamp protocol behavior and preset catalogs. ESP32 firmware remains the behavioral reference for automation. PC Bridge remains supported; its TCP address formatting change also supports IPv6 literals.

The service does not manage a physical Wi-Fi device. The host owns interface association, credentials, addresses, routing and reconnection. Docker host networking lets the process use host routes and source binding while keeping HTTP bound to an explicitly configured address.

## Components

- cmd/k7-controller: strict configuration, persistence setup, liveness probe, signals and process lifecycle.
- internal/config: environment parsing and security-mode validation.
- internal/transport: K7 binary frames, response validation, TCP timeouts, source binding, serialization and bounded retries.
- internal/domain: model-checked schedules, channels, configuration and runtime state.
- internal/automation: deterministic, clock-injected schedule and modifier calculations.
- internal/app: lamp reconciliation, command ownership, persistence and API orchestration.
- internal/persistence: schema migration, data-directory validation and atomic durable writes.
- internal/api: shared UI API, application authentication, CSRF/origin policy and diagnostics.
- shared-ui: canonical desktop/mobile interface, served locally when the lamp is offline.

All lamp operations pass through the application command owner. The engine recalculates current desired output after recovery instead of replaying every missed interval. It avoids duplicate values where state is known and reports desired, attempted, acknowledged and unknown state separately.

## Native-first and managed output

Native-first is the initial policy. The controller reads and stores lamp state but does not force Auto, publish schedules, or issue manual output until the user explicitly enables managed output or performs a guarded restoration.

Managed operation owns output through the controller. It requires a complete schedule, trusted time and a fresh matching physical read. Timed modes and previews are serialized with schedule reconciliation. A connection loss can leave the lamp holding its last manual value; controller-side expiry cannot guarantee a change while disconnected.

Returning to lamp Auto is guarded. It compares the saved target with fresh physical state, checks operation generation and active effects, requires explicit UTC clock-write confirmation, sends at most one schedule write, and requires matching readback before clearing pending state. A TCP response or readback is not proof of protocol-level acknowledgement.

## State and recovery

Persistent controller snapshots are schema-versioned and atomically replaced. /data includes configuration, schedules, profiles, timed state and session authentication state. The exported UI backup omits authentication secrets and does not replay live output. Backup import requires native-first idle state and leaves imported schedule changes local until explicitly published.

Liveness is a process check. Readiness is local application readiness and remains independent of lamp connectivity. /api/controller/status reports lamp connection, last communication, output, clock, model, security, automation and recovery state.

## Architectural trade-offs

Go keeps implementation within an established repository language, compiles into a small static executable, and supports Linux signals, filesystem durability and TCP transport without a GUI runtime. The service keeps physical Wi-Fi setup out of the container, avoiding privileged access and host-network bridge behavior. Host networking requires deliberate firewall policy because container port isolation is not provided.
