# Workstream 03 — Shared UI Web API Implementation Report

## 1. Executive Summary

**Assigned workstream:** Task 03, Shared UI Web API. Its objective was to implement Go HTTP handlers for the canonical shared UI, route requests through injected application-facing interfaces, serve the existing UI assets, and remain usable while lamp communication is unavailable.

**Implementation status: Partially Complete; API remediation complete.** The handler package now implements typed runtime health/status endpoints, the canonical UI route layer, selected payload validation, stable errors and injected static assets. It is ready for application integration, but this workstream does not assemble the controller or supply transport, automation, persistence, production asset wiring or lifecycle health snapshots.

**Delivered functionality:** the `api` package registers the controller route inventory plus `GET /health/live`, `GET /health/ready` and `GET /api/controller/status`; dispatches methods; validates selected payloads and runtime snapshots; maps service errors to stable JSON responses; serves injected desktop/mobile/static assets; and exposes version, devices and application-supplied capabilities. Both consumers of liveness snapshots now use the same status-and-nonnegative-uptime validation. Invalid controller snapshots fail closed with 503. Returned valid output remains unknown, with no ACK claims, because protocol evidence does not establish acknowledgement semantics.

**Original versus delivered scope:** all task routes are represented, the three runtime endpoints are implemented, and UI/ESP32 route schemas and capability guards were traced. The API passes application endpoint data through `Services`; it does not implement business logic or persistence. It deliberately returns 503 for `/api/wifi/signal` instead of inventing Linux RSSI semantics. App assembly and hardware behavior remain outside this workstream.

## 2. Implementation Details

### Architecture and design

- `New(Options) http.Handler` composes standard-library `net/http` handlers and keeps the API package independent of concrete app, transport, or persistence packages.
- `Services` is the API-owned application boundary. It separates reads, updates, commands, capability discovery, and preset listing. Results are JSON-compatible values supplied by the integration layer.
- A route table maps each HTTP path and method to an operation and resource/action key. Since multiple methods share paths such as `/api/config`, one mux handler is registered per path and `dispatchRoute` selects the matching method.
- `Options.Assets` accepts an `fs.FS` rooted at the canonical `shared-ui` assets. The executable must provide it: Go's module-scoped embed patterns cannot reach `../../shared-ui` from `docker-controller`.
- The handler has no background workers, hardware calls, transport imports, external module dependencies, or application state store. Runtime health endpoints fail closed: invalid liveness uptime yields `not_live` and zero uptime; unrecognized readiness checks become `failed`; invalid controller-status snapshots return a generic 503 without serializing invalid fields.

### Routes and behaviors

The route table in `server.go` includes:

- Core: `GET /api/version`, `/api/capabilities`, `/api/devices`, `/api/config`, `/api/state`; `POST /api/config`.
- Lamp and schedule: `GET /api/lamp/read`, `GET /api/master`, and `POST /api/preview`, `/api/hand`, `/api/push`, `/api/master`, `/api/time`.
- Catalog and transfer: `GET /api/presets`, `/api/community-presets`, `/api/profiles`, `POST /api/profiles`, `DELETE /api/profiles/{name}`, and `GET`/`POST /api/backup`.
- Continuous features: ramp status/start/stop/tick; feed and maintenance status/start/stop; siesta status/schedule; acclimation status/config; seasonal status/config; lunar status/start/stop/schedule.
- Diagnostics: warning and output status, plus `GET /api/wifi/signal`.
- Runtime: `GET /health/live`, `GET /health/ready`, and `GET /api/controller/status`.

The version and device endpoints return local values. Capabilities are supplied by the application and are not hardcoded as supported. Other endpoint results are passed through from the service layer. Backup downloads receive an attachment filename. Profile names are URL-decoded and empty names or names containing a decoded slash are rejected. Liveness/readiness status codes follow their typed snapshots and local check values; lamp connectivity does not affect either. Controller status is returned only while the application is live and its snapshot passes validation. A valid status has `acknowledgements_verified:false`, no acknowledged output fields, and `unknown:true`; the handler retains a final defensive normalization for those fields.

Request bodies are limited to 1 MiB, must be one JSON object, and reject trailing non-JSON data. Handler validation enforces master brightness 0–200; six channel values 0–100; 24 schedule rows with hour/index agreement, minute 0–59, and six channel values 0–100; positive millisecond timestamps; explicit Smooth Ramp consent; nonblank profile names; supported schema-1 firmware or PC Bridge backup kind; and firmware feed/maintenance duration and intensity bounds when supplied. Feed and maintenance bodies remain optional to preserve firmware defaults. Config/modifier schemas and service-level domain validation remain integration responsibilities.

Known service errors map to 400 (generic `invalid request`), 404, or 503. Unexpected errors return a generic 500 response. Internal error text is not included in the response. Wrong methods return 405 and an `Allow` header.

Desktop/mobile selection follows the firmware's `view` query and user-agent behavior. `/static/` serves `index.html`; static assets include HTML, CSS, JS, PNG, and a binary fallback content type. Assets are read from the injected filesystem and are not copied or forked here.

### Upstream behavior reviewed

The implementation was based on request methods and payload use in `shared-ui/index.html` and `mobile.html`, ESP32 route handlers in `arduino/src/ApiServer.cpp`, and Go route patterns in `pc-bridge/internal/bridge/server.go`. No upstream source was changed or copied. The canonical UI remains the static asset source at runtime. PC Bridge backup kind `k7_pc_bridge_backup` is accepted alongside the firmware `k7controller_backup`; actual migration/restore belongs to the application service.

### Dependencies

Only the Go standard library is used (`net/http`, `encoding/json`, `io/fs`, and related packages). Go 1.27.5 was installed locally to run checks; the module continues to declare Go 1.22.

## 3. Files Created and Modified

The implementation commit created only these owned files; it modified and deleted no files:

| File | Purpose |
| --- | --- |
| `docker-controller/internal/api/server.go` | API-owned `Services`, typed `HealthProvider` option, runtime health/status handlers, shared liveness validation, controller-status snapshot validation, UI HTTP route table/dispatch, JSON decoding and validators, error mapping, static asset handling, and device catalog. |
| `docker-controller/internal/api/server_test.go` | Fake application/health providers and regression tests for exact health/status JSON, consistent liveness validation, invalid snapshot rejection, ACK confidence, attempted/unknown output preservation, blocked-operation responsiveness, UI route/payload/field/capability behavior, errors, offline state, and canonical static asset paths. |

This report is the only file added by the documentation commit. No shared contracts, module files, packaging files, upstream implementations, or UI files were changed.

## 4. Requirements Traceability

| Task requirement | Status | Implementation and supporting tests | Limitations |
| --- | --- | --- | --- |
| Core routes: version, capabilities, devices, config, state | Implemented at handler boundary | `routes`, `route`; `TestEveryRouteAcceptsItsContractMethodAndReturnsJSON`, `TestOfflineStateAndCapabilitiesStayAvailable` | Config/state response fields and persistence are supplied by app services. |
| Lamp routes: read, preview, hand, push, master, time | Implemented at handler boundary | `routes`, `validatePayload`; route smoke and safety validation tests | Lamp I/O, execution semantics, and ACK confidence are not implemented here. `/api/hand` follows PC Bridge route support; it is not registered by ESP32 `ApiServer.cpp`. |
| Presets, community presets, profiles, profile deletion | Implemented at handler boundary | `routes`, `profile`; all-route, profile URL, and payload validation tests | Offline preset caching/list schema must be implemented by the application service. |
| Backup GET/POST | Implemented at handler boundary | `routes`; backup header and supported-kind validation tests | Backup creation, migration, import, persistence, and full schema validation are delegated. |
| Ramp, feed, maintenance, siesta, lunar, acclimation, seasonal routes | Implemented at handler boundary | `routes`, `validatePayload`; all-route and selected payload tests | Feature calculations, mode precedence, persistence, and detailed modifier payload validation are outside this handler package. |
| Warnings and output status | Implemented at handler boundary | `routes`; `TestUIRouteResponseSchemasPassThroughServiceFields` | Exact service data depends on the app adapter; runtime controller status separately forces unknown output without verified ACK. |
| Route methods and HTTP behavior | Implemented and tested | `dispatchRoute`; `TestRouteMethodsMatchUIAndFirmwareContract`, `TestEveryRouteAcceptsItsContractMethodAndReturnsJSON` | `/api/hand` has PC Bridge support but no ESP32 handler; community presets are an application/local-data route. |
| Method/payload/response/capability contract coverage | Implemented at API boundary; application integration remains | Route table and validators; `TestPayloadValidationMatchesSafetyLimits`, `TestUIRouteResponseSchemasPassThroughServiceFields`, `TestUIWritePayloadsReachTheMappedApplicationResource`, `TestCapabilitiesPreserveFirmwareKeysAndUnsupportedFlags` | Tests prove field pass-through and key/flag preservation using fakes; they do not prove production adapter values or all capability/feature combinations. |
| Offline operation for UI and cached state | Implemented at handler boundary and fake-tested | `Options.Assets`, state service read; `TestOfflineStateAndCapabilitiesStayAvailable`, `TestCanonicalDesktopMobileAndStaticAssetsResolve` | Requires the actual app to return cached state/capabilities and the executable to inject assets. |
| Error mapping and stable JSON | Implemented and tested | `fail`, `writeError`; `TestStableErrorMappingDoesNotExposeInternalDetails` | Logging internal details is an app concern; handler deliberately does not log. |
| Canonical UI asset serving | Implemented with injection and fake-tested | `root`, `static`, `serveAsset`; `TestCanonicalDesktopMobileAndStaticAssetsResolve` | No production asset bundle/executable wiring in this workstream. |
| Truthful capability and unknown ACK handling | Implemented at handler boundary; capability truth depends on app | Capabilities pass through; `validControllerStatus` rejects ACK claims or known output without evidence; `TestControllerStatusNeverReportsUnverifiedAcknowledgement` | Physical protocol ACK semantics remain unverified and are intentionally not claimed. |
| Route requiring Linux Wi-Fi signal semantics | Safely unavailable; no contract decision blocks integration | `GET /api/wifi/signal` returns JSON 503 `Wi-Fi signal telemetry is unavailable`; `TestWiFiSignalIsExplicitlyUnavailable` | Neither ESP32 nor PC Bridge defines it; mobile UI renders “no signal” on failure. Accurate RSSI remains optional future work. |
| Runtime health/status routes and fail-closed snapshot validation | Implemented and regression-tested | `validLivenessSnapshot`, `validControllerStatus`; `TestControllerStatusUsesSharedLivenessValidation`, `TestControllerStatusRejectsInvalidSnapshots`, `TestControllerStatusNeverReportsUnverifiedAcknowledgement`, `TestHealthEndpointsReturnExactSnapshotContracts`, `TestHealthFailuresAndMissingProviderFailClosed`, `TestHealthEndpointsStayResponsiveWhileLampCommandIsBlocked` | Application assembly must provide fast, in-memory lifecycle snapshots; no app provider is implemented here. |
| Keep handler thin, injected, no global mutable runtime state | Satisfied | `Services`, `Options`, `New`; local device catalog returned per request; no workers | Static route descriptor table is package-level immutable-by-convention metadata. |

### Shared UI and ESP32 route contract trace

`GET`/`POST` below refer to the methods in the route table; the UI and ESP32 route handlers were checked in `shared-ui/index.html`, `shared-ui/mobile.html`, and `arduino/src/ApiServer.cpp`. API-local validation is noted; other values are passed through to the application service. Service errors map consistently to 400 (`ErrInvalid`), 404 (`ErrNotFound`), 503 (`ErrUnavailable`), or redacted 500.

| Route(s) | UI request / response contract traced | Capability guard in UI | Coverage and source exception |
| --- | --- | --- | --- |
| `GET /api/version` | No body; `firmware`, optional `target` and `git` (API returns all three). | None | Route smoke; firmware source version handler. |
| `GET /api/capabilities` | No body; `{platform, transport, capabilities}` with the firmware capability keys. | None; response drives the UI guards below. | `TestCapabilitiesPreserveFirmwareKeysAndUnsupportedFlags`; Docker platform/transport labels are intentional. |
| `GET /api/devices` | No body; `k7mini`/`k7pro` entries with `label` and `channels`. | None | Route smoke; API device catalog. |
| `GET,POST /api/config` | POST passes configuration JSON, including `host`/`device`; response includes `host`, `port`, `device`. | None | Route smoke and payload/response pass-through. |
| `GET /api/state` | No body; cached `name`, `mode`, `active_preset`, `first_run`, `schedule_shift_minutes`, 24-row `schedule`, six-channel `manual`, and `clock_set`. | None | Offline fake returns cached state; exact fields checked in `TestUIRouteResponseSchemasPassThroughServiceFields`. |
| `GET /api/lamp/read` | No body; UI does not rely on a response payload for refresh; unavailable transport is 503. | `read_lamp` applies to lamp diagnostics/calls. | Offline 503 and shared error mapping tests. |
| `GET,POST /api/master` | POST `{value}`; brightness range 0–200; response `{value}`. | None | `TestPayloadValidationMatchesSafetyLimits`, UI write-response tests; ESP32 clamps to this range. |
| `POST /api/preview` | `{channels:[six values]}` in 0–100; success `{ok:true}`. | `manual_preview` | Payload range test and service payload mapping. |
| `POST /api/hand` | `{channels:[six values]}`; diagnostic command. | None | Payload mapping test. PC Bridge supports it; canonical shared UI and ESP32 have no matching route. |
| `POST /api/push` | `{manual, schedule, mode?, active_preset?, schedule_shift_minutes?}`; schedule is 24 `[hour,minute,six channels]` rows; success includes `ok` and optional reboot indicator. | `push_schedule` guards UI controls. | `TestPayloadValidationMatchesSafetyLimits` and payload mapping; validator checks row time and channel ranges. |
| `POST /api/time` | `{timestamp}` as positive Unix milliseconds; success `{ok:true}`. | `persistent_controller_clock` | Payload mapping; firmware consumes milliseconds. |
| `GET /api/presets`, `GET /api/community-presets` | Presets are keyed maps; built-ins carry name/description/manual/schedule; community list is app-provided JSON. | `community_presets` / `community_presets_browse` guard browse UI. | Route smoke; no firmware community-presets route. Offline catalog/cache remains app responsibility. |
| `GET,POST /api/profiles`, `DELETE /api/profiles/{name}` | GET returns profile map; POST includes name plus platform profile fields (desktop `scheduleBase`, mobile `schedule`, and manual/device); DELETE URL-encodes name; writes return `{ok:true}`. | `profiles` | Existing profile URL test, payload and write-response tests. |
| `GET,POST /api/backup` | GET downloads a schema/kind JSON backup; POST submits backup JSON and returns `{ok:true}`. | `backup_restore` | Existing attachment test and supported-kind validation. Service owns full restore/migration. |
| Ramp, feed, maintenance status/start/stop/tick | Ramp status `{active,last_tick,consent}`; start requires `{consent:true}`. Feed start accepts optional duration 1–60/intensity 1–100. Maintenance uses duration 1–180/intensity 1–100. | `smooth_ramp`, `feed_mode`, `maintenance_mode` | Route/payload smoke; status field tests. Firmware defines bounds and defaults. |
| Siesta, acclimation, seasonal status/config | Siesta status includes enabled/start/end/duration/intensity/active/ramp flags/effective window/shift; acclimation includes enable/start percent/duration/epoch/current percent/days; seasonal includes enable/max/current shift. Config POSTs forward raw UI fields. | `smooth_ramp` OR `siesta_baked_schedule`; `acclimation`; `seasonal_daylength` | GET field fixtures and config payload/response tests. Semantic calculation/validation is app/domain work. |
| Lunar status/start/stop/schedule | Status fields: active/phase/illumination/phase name, config, effective window and shift. Start/stop are bodyless; schedule writes raw config. | `tracked_lunar` OR `fixed_lunar` | GET field fixtures and schedule payload/response tests; manual commands are still handled as declared by UI. |
| `GET /api/warnings/status`, `/api/output/status` | Warnings `{items,count}`; output `{source,last_write_ok,target_age_ms,sent_age_ms,has_target,has_sent,target,sent}`. | `logs` | Exact field presence in route schema test; output API remains service-provided and not treated as an ACK. |
| `GET /api/wifi/signal` | No request body; unavailable response is tolerated by mobile UI, which renders “no signal.” | Mobile-only optional widget | Explicit JSON 503 tested; absent from ESP32 and PC Bridge, so no RSSI is invented. |
| `GET /health/live`, `/health/ready`, `/api/controller/status` | Exact typed schemas from `contracts`; 200 for live/ready, 503 otherwise; controller status requires live app and is returned offline. | Not a shared UI route; used by runtime/diagnostics. | Exact response/code, absent-provider, disconnected/unknown, invalid snapshot, ACK rejection, and blocked-operation tests. |

UI capability gating is client-side: `capGet` and `cap()` in both canonical pages select feature polling and controls. The HTTP handler intentionally does not rewrite capabilities or silently reject a route based on them; its capability endpoint returns exactly the application-supplied map. Tests assert key/false-value preservation, while the app must advertise truthful support.

## 5. Interface Contracts

### API-owned service interface

`Services` is implemented by the app integration layer and consumed by `Server`:

- `Get(ctx, resource) (any, error)` — config, state, master, community presets, feature status/config reads, warnings, and output. Wi-Fi signal is answered locally as unavailable.
- `Update(ctx, resource, map[string]json.RawMessage) (any, error)` — config, master, siesta, acclimation, seasonal, and lunar updates.
- `Command(ctx, action, map[string]json.RawMessage) (any, error)` — lamp read, preview, hand, push, time, profile save/delete, backup restore, and timed-feature actions.
- `Capabilities(ctx) (map[string]bool, error)` — truthful supported capability flags.
- `Presets(ctx) (any, error)` — built-in preset response.

Resource/action strings are visible in the route table and form the integration adapter contract. Request bodies are raw JSON fields to preserve the UI's existing payloads without binding the handler to app DTOs. `Options` requires the service implementation, version string, and canonical static asset filesystem.

### Errors and response expectations

Service implementations should return `ErrInvalid`, `ErrNotFound`, and `ErrUnavailable` (wrappable with `%w`) for the corresponding 400, 404, and 503 conditions. Other errors map to a generic 500. Success values must already match the JSON shape expected by the shared UI; the handler encodes and returns them without schema transformation. API-local endpoints emit JSON with `Content-Type: application/json`.

### Deviations and integration dependencies

The approved shared `contracts.Application` was intentionally not expanded; the API defines its consumer-owned interface per the contract document. No concrete cross-package adapter or `HealthProvider` exists yet. The integration branch must map the resource/action keys above to app, automation, transport, and persistence calls and must preserve cached state and output status semantics. Static UI inclusion is also an executable-level dependency. Linux Wi-Fi signal is explicitly unavailable until its source interface and meaning are decided.

## 6. Testing and Validation

### Tests implemented

- Every route table entry rejects PATCH with 405 and advertises the accepted method.
- Every route table entry accepts its declared method with fake services and returns parseable JSON.
- Exact liveness/readiness/status snapshots, 200/503 codes, missing-provider fail-closed behavior, disconnected/unknown output states, and malformed provider snapshot normalization are asserted. `/health/live` and `/api/controller/status` share the same liveness validator; negative uptime cannot yield conflicting endpoint outcomes.
- Controller status rejects unsupported connection states, unknown connection state combined with prior attempt metadata, negative controller uptime, out-of-range desired/attempted channels, unmatched attempted value/time fields, verified or populated ACK data under the current no-ACK contract, and known output without verified ACK evidence. A valid disconnected status preserves desired and attempted values while keeping output unknown.
- Liveness/readiness/status remain responsive while a fake lamp-read service operation is blocked for up to the test's 250 ms response bound; the health endpoints make no generic service calls.
- Offline cached state and capabilities remain available while lamp reads return 503.
- Validation/error mapping covers channel/master ranges, schedule shape, ramp consent, profile names, backup kinds, internal error redaction, missing-resource and unavailable sentinels, malformed/trailing JSON, and body-size limit.
- UI route field and write-payload mapping, capability flag preservation, desktop/mobile selection, every file path in the canonical `shared-ui` asset inventory, profile URL decoding, and backup download header are covered with fakes/`fstest.MapFS`.

### Exact final commands and results

Repository-wide Make targets and diff checks ran from repository root. Go module commands were run from `docker-controller/` (the repository root has no `go.mod`):

```sh
gofmt -w docker-controller/internal/api/server.go docker-controller/internal/api/server_test.go
cd docker-controller && go test -count=1 ./internal/api
cd docker-controller && go vet ./...
cd docker-controller && go test -count=1 ./...
cd docker-controller && go test -race -count=1 ./...
cd docker-controller && go build ./...
git diff --check
```

Results: all commands exited 0. API-only tests reported **151 passed in 1 package**. Repository-wide tests and race tests each reported **175 passed in 4 packages**. Vet, build, and `git diff --check` succeeded. The module declares Go 1.22; checks used locally installed Go 1.27.5.

During development, the first module test invocation was run from repository root and could not start because no `go.mod` exists there; subsequent module commands were run from `docker-controller/`. An assertion initially expected one provider liveness call, while `/api/controller/status` correctly performs its own liveness check; the test was corrected to expect the endpoint reads. An output-status test fixture was corrected after source inspection showed the firmware fields use age values and presence booleans. These issues did not lead to weakened validation. No final tests were skipped.

### Untested and physical validation

Tests use fake services/providers and in-memory `fstest.MapFS`; they do not launch the integrated application, browser, TCP simulator, or real shared UI bundle. They verify the route fields/mappings against reviewed UI and ESP32 source, but production app response values, exhaustive capability combinations and offline community-preset behavior remain unverified. No physical aquarium lamp was contacted or tested. Hardware validation remains separate and requires explicit approval.

## 7. Architectural Decisions

| Decision | Rationale and alternatives | Trade-off / assumption |
| --- | --- | --- |
| Define a consumer-owned `Services` interface in `api` | Matches approved direction that API owns its application-facing boundary; avoids importing concrete app/transport/store packages. | Dynamic resource/action strings and JSON-compatible `any` results need integration discipline and contract tests. |
| Inject `fs.FS` instead of embedding assets here | `shared-ui` sits outside the Go module; an embed directive here cannot traverse to it. Executable can supply the canonical tree. | Runtime composition must package and supply those assets correctly. |
| Route by path, then method | Standard `ServeMux` cannot register duplicate identical path patterns for GET and POST without method-aware patterns; explicit dispatch keeps route metadata centralized and compatibility with Go 1.22. | Method matching logic is custom and covered by route tests. |
| Pass through endpoint success values | Keeps handlers thin and allows app layer to own persistence and domain semantics. | Handler tests can assert JSON but cannot prove every endpoint's complete schema until integrated. |
| Add typed health/status dependency and fail closed | Matches approved `HealthProvider`; avoids generic service calls and any dependency on lamp connectivity for liveness/readiness. | App assembly must supply fast snapshots, and controller status requires a live provider. |
| Validate snapshots before returning controller status | Prevents malformed enums, channel values, attempt metadata, and ACK claims from being presented as valid runtime state. Unknown output remains explicit; unverified acknowledged output is rejected with a generic 503. | Provider implementations must meet the approved snapshot invariants; invalid snapshots are unavailable until corrected. |
| Validate ACK state, then normalize defensively | Current protocol code does not establish ACK semantics; reject snapshots that claim ACK verification, provide acknowledged fields, or mark output known. Valid responses keep ACK fields empty and output unknown. | Future ACK exposure requires protocol evidence and a reviewed contract change. |
| Accept both schema-1 backup kind strings | Firmware exports `k7controller_backup`; PC Bridge exports `k7_pc_bridge_backup`; task/architecture favor preserving both upstream formats. | App service must actually migrate and restore each shape; accepting the identifier alone is not proof of compatibility. |
| Return unavailable for `/api/wifi/signal` | No ESP32/PC Bridge contract exists and mobile UI catches failures. | Avoids false RSSI; optional signal display remains unavailable until Linux interface semantics are agreed. |

No approved shared model, module, upstream source, or architecture was changed. No claim is made that API boundaries prove application behavior or physical ACK semantics.

## 8. Known Limitations and Technical Debt

- Endpoint response shapes are supplied by Services; handler tests assert UI field presence and pass-through using fixtures, while real app adapter values remain unverified.
- Config, siesta, acclimation, seasonal, and lunar update bodies are only checked as JSON objects at the HTTP boundary. Domain ranges and semantic validation belong to app/domain services.
- Capability flags are not independently derived or checked against each route. The app must advertise only features it actually implements.
- API availability during outages depends on the application serving cached state, capabilities, and presets without invoking transport.
- `/api/wifi/signal` intentionally returns HTTP 503 with a stable explanation. Adding a signal value still needs a decision on Linux interface selection, RSSI source and response schema; upstream firmware/PC Bridge have no corresponding endpoint.
- Firmware/PC backup kinds are recognized, but complete schema compatibility/migration is not implemented here.
- Actual `shared-ui` files are not included by these handlers; asset packaging/wiring is pending executable integration.
- No HTTP authentication/TLS policy is implemented in this workstream; LAN binding and firewall behavior are packaging/runtime concerns under the approved architecture.

## 9. Integration Handover

1. Integrate the API after reviewing transport, automation, and simulator work. The approved integration plan places workstream 03 after workstreams 01, 02, and 05, then workstream 06 app assembly. Packaging follows app assembly.
2. Implement an adapter satisfying `api.Services`; map the route resource/action names documented above to the appropriate use cases. Keep transport and persistence details out of the handler.
3. Supply `Options.Assets` from the canonical `shared-ui` directory at build/runtime, including `index.html`, `mobile.html`, vendor files, and favicon. Supply the actual application version.
4. Return cached state and capabilities with the lamp absent. Return `ErrUnavailable` for operations requiring unavailable transport; do not make a write attempt appear acknowledged. Preserve desired, attempted, ACK-if-proven, unknown, and connection status fields in output responses.
5. Add integration tests for production adapter response values, backup migrations, offline community presets, and real adapter error behavior. Confirm each resource/action maps to the correct app operation and advertised capability.
6. Supply the `contracts.HealthProvider` lifecycle snapshots. Keep its reads independent of transport locks and verify liveness/readiness remain healthy when only the lamp is offline.
7. Leave `/api/wifi/signal` unavailable unless a separate Linux interface/RSSI contract is approved; the current UI fallback already handles it.

The API files have exclusive task ownership, so no known source-file overlap is expected with transport, automation, packaging, or simulator workstreams. App assembly is the main dependency. No merge order beyond the approved plan is prescribed here. The expected adjacent package dependency is one-way from application composition to `api`; do not move handlers into `app` or import concrete transport from `api`.

## 10. Git Information

- **Assigned branch:** `docker/web-api`
- **Approved baseline:** the coordinator-approved `feature/docker-controller` tip was `8ddce9968ec732cfeaff92065b4a719b525a7bc3`. The branch also contains scaffold `3ea41f0d7b98657ce9ebcae2c6ec4499a31629a8`, runtime contract sync `c5cf000e9ad869763deadf04befabb6094a00946`, and the approved remediation baseline `474dc4831be9ce6086d75732ef5a399a7e77882c`. The runtime sync and approved feature baseline were cherry-picked before remediation; existing implementation and report commits were preserved.
- **Prior implementation commit:** `050fb0cb3d387ae73e55eb22552a232ad3c0907b` (`feat(docker): implement shared UI web API`).
- **Prior implementation report:** `dfe1f2916e644ce28caafd8fef43856c04c73c73` (`docs(docker): report web API implementation`).
- **Remediation implementation commit:** `6facec7ebcd745e1ef3bd1317df86583e787fcd9` (`fix(docker): add runtime API health endpoints`).
- **Stage 3 remediation commit:** `07e0d8d727f2f2af6d21a6dd3a90775ca5074a4c` (`fix(docker): validate API runtime status snapshots`), parent `9bfd8a0348da8465ac76855e365b95a6c09d5c7d`.
- **Report commit:** this Stage 3 report update is committed separately after the implementation commit to preserve a reviewable source change; its hash is recorded in branch history and final completion report.
- **Working tree:** clean after the report-only commit. The Stage 3 source change touched only `docker-controller/internal/api/**`; this report commit changes only this file. No merge or push has been performed.

## 11. Acceptance Criteria

| Original task acceptance criterion | Assessment | Evidence |
| --- | --- | --- |
| Endpoint matrix and handler behavior align with canonical UI and firmware schemas. | **Satisfied at API boundary; application values remain integration work.** | Route/method/payload/field/capability trace table; fake field and payload pass-through assertions; source review of both UI pages and `ApiServer.cpp`. |
| API remains available and serves cached state while fake lamp reports offline. | **Satisfied at handler boundary.** | Fake offline test returns 200 for `/api/state`, 200 for capabilities, and 503 for lamp read. Static serving is separately tested. |
| Capabilities accurately represent implemented service support. | **Partially satisfied.** | Response uses supplied capability map and test confirms true/false values pass through. Correct derivation from actual feature implementation is the app adapter's responsibility. |
| `/health/live` and `/health/ready` follow exact schema/status rules and exclude lamp connectivity. | **Satisfied at handler boundary.** | Typed snapshot/status tests, offline fake service, readiness failure and missing-provider tests. |
| `/api/controller/status` uses the same liveness validation as `/health/live` and rejects invalid runtime snapshots. | **Satisfied at handler boundary.** | `TestControllerStatusUsesSharedLivenessValidation` and table-driven `TestControllerStatusRejectsInvalidSnapshots`; invalid liveness and controller snapshots return 503. |
| `/api/controller/status` returns typed state while live, including unknown/disconnected lamp, and makes no unverified ACK claim. | **Satisfied at handler boundary.** | Exact status tests preserve desired/attempted/unknown values; ACK claims and inconsistent ACK fields are rejected; handlers make no service calls. |
| Health/status remains responsive while lamp communication is blocked. | **Satisfied with a blocking fake service operation.** | `TestHealthEndpointsStayResponsiveWhileLampCommandIsBlocked` bounds each request at 250 ms and confirms command remains blocked. |
| UI routes, payloads, response fields, capabilities and static paths are traced/tested. | **Satisfied at API boundary.** | Trace table, route/payload/response/capability tests and injected `fstest.MapFS` covering the canonical asset path inventory. |
| Formatting, package/race tests, vet and builds pass without weakening tests. | **Satisfied.** | `go test -count=1 ./...` and `go test -race -count=1 ./...` each reported 175 passed; vet/build and `git diff --check` exited 0. |
| Task-required interface isolation and ownership boundaries. | **Satisfied.** | Shared contracts were consumed unchanged; remediation changes are limited to `docker-controller/internal/api/**` and this report. |
| Physical lamp behavior or ACK semantics verified. | **Not applicable to this workstream; not performed.** | All tests use fakes. No hardware/network communication was performed. |

## 12. Final Assessment

**Overall status: Partially Complete; Stage 3 findings are resolved and the workstream is ready for integration review.** The API route layer, runtime health/status handlers, shared liveness validation, fail-closed controller snapshot validation, static-file mechanism, selected request safety validation, status/error mapping, UI route trace, and regression tests are implemented and pass clean checks. End-to-end behavior depends on the application adapter supplying UI-compatible values, offline cached data, and valid lifecycle snapshots.

**Outstanding integration dependencies:** sequential app assembly must supply `api.Services`, a fast `contracts.HealthProvider`, the canonical asset filesystem, local preset data, and backup migration behavior. `/api/wifi/signal` is deliberately optional and safely unavailable; it does not block integration. No physical ACK semantics or hardware behavior have been verified.

**Recommended next steps:** integrate according to the approved merge plan, add adapter-level response/error and capability tests, validate canonical UI assets against the composed API, and keep ACK/hardware claims limited to later approved evidence.
