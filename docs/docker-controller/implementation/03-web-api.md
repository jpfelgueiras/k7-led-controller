# Workstream 03 — Shared UI Web API Implementation Report

## 1. Executive Summary

**Assigned workstream:** Task 03, Shared UI Web API. Its objective was to implement Go HTTP handlers for the canonical shared UI, route requests through injected application-facing interfaces, serve the existing UI assets, and remain usable while lamp communication is unavailable.

**Implementation status: Partially Complete.** The handler package and fake-backed tests are implemented. The API branch is ready for integration against a real application adapter, but this workstream does not assemble the controller or provide transport, automation, persistence, runtime assets, or a Linux Wi-Fi signal implementation.

**Delivered functionality:** the `api` package registers the controller route inventory, dispatches methods, validates selected request payloads, maps service errors to JSON status responses, serves injected desktop/mobile/static assets, and exposes version, devices, and application-supplied capabilities. Tests cover each route's accepted method and JSON response, offline cached state, error mapping, selected validation, profile deletion, backup headers, and UI asset paths.

**Original versus delivered scope:** all routes in the task inventory are represented by handlers. Backend behavior and endpoint-specific response schemas are delegated to `Services`; only selected payloads are validated in the handler. `/api/wifi/signal` is forwarded to the service, but its Linux semantics depend on an unresolved interface-selection decision. No app assembly or hardware behavior was part of this workstream.

## 2. Implementation Details

### Architecture and design

- `New(Options) http.Handler` composes standard-library `net/http` handlers and keeps the API package independent of concrete app, transport, or persistence packages.
- `Services` is the API-owned application boundary. It separates reads, updates, commands, capability discovery, and preset listing. Results are JSON-compatible values supplied by the integration layer.
- A route table maps each HTTP path and method to an operation and resource/action key. Since multiple methods share paths such as `/api/config`, one mux handler is registered per path and `dispatchRoute` selects the matching method.
- `Options.Assets` accepts an `fs.FS` rooted at the canonical `shared-ui` assets. The executable must provide it: Go's module-scoped embed patterns cannot reach `../../shared-ui` from `docker-controller`.
- The handler has no background workers, hardware calls, transport imports, external module dependencies, or application state store.

### Routes and behaviors

The route table in `server.go` includes:

- Core: `GET /api/version`, `/api/capabilities`, `/api/devices`, `/api/config`, `/api/state`; `POST /api/config`.
- Lamp and schedule: `GET /api/lamp/read`, `GET /api/master`, and `POST /api/preview`, `/api/hand`, `/api/push`, `/api/master`, `/api/time`.
- Catalog and transfer: `GET /api/presets`, `/api/community-presets`, `/api/profiles`, `POST /api/profiles`, `DELETE /api/profiles/{name}`, and `GET`/`POST /api/backup`.
- Continuous features: ramp status/start/stop/tick; feed and maintenance status/start/stop; siesta status/schedule; acclimation status/config; seasonal status/config; lunar status/start/stop/schedule.
- Diagnostics: warning and output status, plus `GET /api/wifi/signal`.

The version and device endpoints return local values. Capabilities are supplied by the application and are not hardcoded as supported. Other endpoint results are passed through from the service layer. Backup downloads receive an attachment filename. Profile names are URL-decoded and empty names or names containing a decoded slash are rejected.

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
| `docker-controller/internal/api/server.go` | API-owned `Services` and `Options` interfaces, HTTP route table/dispatch, JSON body decoding and selected validators, error mapping, static asset handling, and device catalog. |
| `docker-controller/internal/api/server_test.go` | Fake application service and route, validation, error, offline-state, backup, profile, and static-asset tests. |

This report is the only file added by the documentation commit. No shared contracts, module files, packaging files, upstream implementations, or UI files were changed.

## 4. Requirements Traceability

| Task requirement | Status | Implementation and supporting tests | Limitations |
| --- | --- | --- | --- |
| Core routes: version, capabilities, devices, config, state | Implemented at handler boundary | `routes`, `route`; `TestEveryRouteAcceptsItsContractMethodAndReturnsJSON`, `TestOfflineStateAndCapabilitiesStayAvailable` | Config/state response fields and persistence are supplied by app services. |
| Lamp routes: read, preview, hand, push, master, time | Implemented at handler boundary | `routes`, `validatePayload`; route smoke and safety validation tests | Lamp I/O, execution semantics, and ACK confidence are not implemented here. `/api/hand` follows PC Bridge route support; it is not registered by ESP32 `ApiServer.cpp`. |
| Presets, community presets, profiles, profile deletion | Implemented at handler boundary | `routes`, `profile`; all-route, profile URL, and payload validation tests | Offline preset caching/list schema must be implemented by the application service. |
| Backup GET/POST | Implemented at handler boundary | `routes`; backup header and supported-kind validation tests | Backup creation, migration, import, persistence, and full schema validation are delegated. |
| Ramp, feed, maintenance, siesta, lunar, acclimation, seasonal routes | Implemented at handler boundary | `routes`, `validatePayload`; all-route and selected payload tests | Feature calculations, mode precedence, persistence, and detailed modifier payload validation are outside this handler package. |
| Warnings and output status | Implemented at handler boundary | `routes`; all-route JSON smoke test | Exact diagnostic schemas and ACK truth depend on the app service. Handler does not manufacture ACK state. |
| Route methods and HTTP behavior | Implemented and tested | `dispatchRoute`; `TestRouteMethodsMatchUIAndFirmwareContract`, `TestEveryRouteAcceptsItsContractMethodAndReturnsJSON` | Tests confirm generic JSON response validity, not every endpoint's full UI-consumed field schema. |
| Method/payload/response/capability contract coverage | Partially implemented | Route table, selected validators, capability passthrough; `TestPayloadValidationMatchesSafetyLimits`, `TestOfflineStateAndCapabilitiesStayAvailable` | Per-endpoint response-field assertions and route-specific capability guard tests remain for integration; capability availability is only checked against fake app data. |
| Offline operation for UI and cached state | Implemented at handler boundary and fake-tested | `Options.Assets`, state service read; `TestOfflineStateAndCapabilitiesStayAvailable`, `TestCanonicalDesktopMobileAndStaticAssetsResolve` | Requires the actual app to return cached state/capabilities and the executable to inject assets. |
| Error mapping and stable JSON | Implemented and tested | `fail`, `writeError`; `TestStableErrorMappingDoesNotExposeInternalDetails` | Logging internal details is an app concern; handler deliberately does not log. |
| Canonical UI asset serving | Implemented with injection and fake-tested | `root`, `static`, `serveAsset`; `TestCanonicalDesktopMobileAndStaticAssetsResolve` | No production asset bundle/executable wiring in this workstream. |
| Truthful capability and unknown ACK handling | Partially implemented | Capability response is application-supplied; output/status responses pass through | Adapter must report accurate flags and preserve unknown/attempted ACK distinctions. No physical ACK semantics verified. |
| Route requiring a Linux networking decision | Partially implemented; integration decision outstanding | `GET /api/wifi/signal` calls `Get("wifi.signal")`; shared mobile UI catches failures and renders “no signal” | Neither ESP32 nor PC Bridge source defines it. Linux interface selection/source-IP policy is unresolved; service should return unavailable until agreed. |
| Keep handler thin, injected, no global mutable runtime state | Satisfied | `Services`, `Options`, `New`; local device catalog returned per request; no workers | Static route descriptor table is package-level immutable-by-convention metadata. |

## 5. Interface Contracts

### API-owned service interface

`Services` is implemented by the app integration layer and consumed by `Server`:

- `Get(ctx, resource) (any, error)` — config, state, master, community presets, feature status/config reads, warnings, output, Wi-Fi signal.
- `Update(ctx, resource, map[string]json.RawMessage) (any, error)` — config, master, siesta, acclimation, seasonal, and lunar updates.
- `Command(ctx, action, map[string]json.RawMessage) (any, error)` — lamp read, preview, hand, push, time, profile save/delete, backup restore, and timed-feature actions.
- `Capabilities(ctx) (map[string]bool, error)` — truthful supported capability flags.
- `Presets(ctx) (any, error)` — built-in preset response.

Resource/action strings are visible in the route table and form the integration adapter contract. Request bodies are raw JSON fields to preserve the UI's existing payloads without binding the handler to app DTOs. `Options` requires the service implementation, version string, and canonical static asset filesystem.

### Errors and response expectations

Service implementations should return `ErrInvalid`, `ErrNotFound`, and `ErrUnavailable` (wrappable with `%w`) for the corresponding 400, 404, and 503 conditions. Other errors map to a generic 500. Success values must already match the JSON shape expected by the shared UI; the handler encodes and returns them without schema transformation. API-local endpoints emit JSON with `Content-Type: application/json`.

### Deviations and integration dependencies

The approved shared `contracts.Application` was intentionally not expanded; the API defines its consumer-owned interface per the contract document. No concrete cross-package adapter exists yet. The integration branch must map the resource/action keys above to app, automation, transport, and persistence calls and must preserve output status semantics. Static UI inclusion is also an executable-level dependency. The Linux Wi-Fi signal operation is unresolved and should fail as unavailable until its source interface and meaning are decided.

## 6. Testing and Validation

### Tests implemented

- Every route table entry rejects PATCH with 405 and advertises the accepted method.
- Every route table entry accepts its declared method with fake services and returns parseable JSON.
- Offline cached state and capabilities remain available while lamp reads return 503.
- Validation/error mapping covers channel/master ranges, schedule shape, ramp consent, profile names, backup kinds, internal error redaction, missing-resource and unavailable sentinels, malformed/trailing JSON, and body-size limit.
- Desktop/mobile selection, `/static/`, CSS path, profile URL decoding, and backup download header are covered.

### Exact final commands and results

Executed from `docker-controller/`:

```sh
gofmt -w internal/api && go test ./... && go vet ./... && go build ./... && git diff --check
```

Result: command exited 0. `go test ./...` reported **97 passed in 3 packages**. `go vet ./...`, `go build ./...`, and `git diff --check` completed without reported errors. The module declares Go 1.22; checks used locally installed Go 1.27.5.

During development, earlier test runs exposed a duplicate `ServeMux` registration for paths with multiple methods and test assumptions that incorrectly treated GET as an unsupported method and expected cached state to fail offline. Those were corrected. The final command above passed; no final tests were skipped.

### Untested and physical validation

Tests use fakes and in-memory `fstest.MapFS`; they do not launch the integrated application, browser, TCP simulator, or real shared UI bundle. Full endpoint-specific response-field compatibility, real app service wiring, capability combinations, and community preset offline behavior remain unverified. No physical aquarium lamp was contacted or tested. Hardware validation is not part of this API task and remains subject to separate explicit approval.

## 7. Architectural Decisions

| Decision | Rationale and alternatives | Trade-off / assumption |
| --- | --- | --- |
| Define a consumer-owned `Services` interface in `api` | Matches approved direction that API owns its application-facing boundary; avoids importing concrete app/transport/store packages. | Dynamic resource/action strings and JSON-compatible `any` results need integration discipline and contract tests. |
| Inject `fs.FS` instead of embedding assets here | `shared-ui` sits outside the Go module; an embed directive here cannot traverse to it. Executable can supply the canonical tree. | Runtime composition must package and supply those assets correctly. |
| Route by path, then method | Standard `ServeMux` cannot register duplicate identical path patterns for GET and POST without method-aware patterns; explicit dispatch keeps route metadata centralized and compatibility with Go 1.22. | Method matching logic is custom and covered by route tests. |
| Pass through endpoint success values | Keeps handlers thin and allows app layer to own persistence and domain semantics. | Handler tests can assert JSON but cannot prove every endpoint's complete schema until integrated. |
| Accept both schema-1 backup kind strings | Firmware exports `k7controller_backup`; PC Bridge exports `k7_pc_bridge_backup`; task/architecture favor preserving both upstream formats. | App service must actually migrate and restore each shape; accepting the identifier alone is not proof of compatibility. |
| Forward `/api/wifi/signal` without guessing | Shared mobile UI requests it, but upstream APIs do not define its semantics and Linux interface selection is undecided. | The UI fallback handles unavailable responses; accurate signal display remains unresolved. |

No approved shared model, module, upstream source, or architecture was changed. No claim is made that API boundaries prove application behavior or physical ACK semantics.

## 8. Known Limitations and Technical Debt

- Full endpoint-specific response schemas are passthrough values; deeper field-level contract tests and real app adapter tests remain necessary.
- Config, siesta, acclimation, seasonal, and lunar update bodies are only checked as JSON objects at the HTTP boundary. Domain ranges and semantic validation belong to app/domain services.
- Capability flags are not independently derived or checked against each route. The app must advertise only features it actually implements.
- API availability during outages depends on the application serving cached state, capabilities, and presets without invoking transport.
- The current `GET /api/wifi/signal` service contract does not establish Linux interface selection, RSSI source, or response schema. Upstream firmware/PC Bridge have no corresponding endpoint.
- Firmware/PC backup kinds are recognized, but complete schema compatibility/migration is not implemented here.
- Actual `shared-ui` files are not included by these handlers; asset packaging/wiring is pending executable integration.
- No HTTP authentication/TLS policy is implemented in this workstream; LAN binding and firewall behavior are packaging/runtime concerns under the approved architecture.

## 9. Integration Handover

1. Integrate the API after reviewing transport, automation, and simulator work. The approved integration plan places workstream 03 after workstreams 01, 02, and 05, then workstream 06 app assembly. Packaging follows app assembly.
2. Implement an adapter satisfying `api.Services`; map the route resource/action names documented above to the appropriate use cases. Keep transport and persistence details out of the handler.
3. Supply `Options.Assets` from the canonical `shared-ui` directory at build/runtime, including `index.html`, `mobile.html`, vendor files, and favicon. Supply the actual application version.
4. Return cached state and capabilities with the lamp absent. Return `ErrUnavailable` for operations requiring unavailable transport; do not make a write attempt appear acknowledged. Preserve desired, attempted, ACK-if-proven, unknown, and connection status fields in output responses.
5. Add integration tests for UI-consumed response fields, all capability combinations, backup migrations, offline community presets, and real adapter error behavior. Confirm each resource/action maps to the correct app operation.
6. Decide whether `/api/wifi/signal` reports the host Wi-Fi interface or remains unavailable. Record interface selection and response semantics before promising a signal reading. The current mobile UI already falls back when the request fails.

The API files have exclusive task ownership, so no known source-file overlap is expected with transport, automation, packaging, or simulator workstreams. App assembly is the main dependency. No merge order beyond the approved plan is prescribed here. The expected adjacent package dependency is one-way from application composition to `api`; do not move handlers into `app` or import concrete transport from `api`.

## 10. Git Information

- **Assigned branch:** `docker/web-api`
- **Baseline commit:** `3ea41f0d7b98657ce9ebcae2c6ec4499a31629a8` (`feat(docker): add shared controller scaffold`)
- **Implementation commit:** `050fb0cb3d387ae73e55eb22552a232ad3c0907b` (`feat(docker): implement shared UI web API`)
- **Implementation commit parent:** baseline commit above.
- **Working tree before this report:** clean; implementation commit changed only `docker-controller/internal/api/server.go` and `server_test.go`.
- The current documentation change is intended to be the only content in the follow-up documentation commit. No merge or push has been performed.

## 11. Acceptance Criteria

| Original task acceptance criterion | Assessment | Evidence |
| --- | --- | --- |
| Endpoint matrix and handler behavior align with canonical UI and firmware schemas. | **Partially satisfied.** Route/method inventory follows shared UI, ESP32, and PC Bridge sources, and validation covers important payloads. | `routes`, route contract tests; full endpoint response-field assertions and service schemas remain integration work. |
| API remains available and serves cached state while fake lamp reports offline. | **Satisfied at handler boundary.** | Fake offline test returns 200 for `/api/state`, 200 for capabilities, and 503 for lamp read. Static serving is separately tested. |
| Capabilities accurately represent implemented service support. | **Partially satisfied.** | Response uses supplied capability map and test confirms true/false values pass through. Correct derivation from actual feature implementation is the app adapter's responsibility. |
| `gofmt` and API tests pass; exact results and deferred routes are reported. | **Satisfied.** | Final commands include gofmt and `go test ./...`; 97 tests passed in 3 packages. `/api/wifi/signal` semantic dependency is documented above. |
| Task-required interface isolation and ownership boundaries. | **Satisfied.** | API-owned interface; only `docker-controller/internal/api/**` changed in implementation commit. |
| Physical lamp behavior or ACK semantics verified. | **Not applicable to this workstream; not performed.** | All tests use fakes. No hardware/network communication was performed. |

## 12. Final Assessment

**Overall status: Partially Complete; ready for application integration.** The API route layer, static-file mechanism, selected safety validation, status/error mapping, and isolated tests are implemented and build cleanly. The endpoint contract is not end-to-end complete until the application adapter supplies exact UI schemas and offline behavior.

**Outstanding integration blockers:** application `Services` adapter and canonical asset injection do not yet exist in this workstream; `/api/wifi/signal` lacks an agreed Linux interface/source; backup migrations and offline preset caching need service implementations. None required changes to this branch's ownership or an upstream UI modification.

**Recommended next steps:** integrate according to the approved plan, add adapter-level response-field and capability tests, decide the Wi-Fi signal policy, then validate the canonical UI against the composed API. Keep ACK and hardware claims limited to evidence from later approved validation.
