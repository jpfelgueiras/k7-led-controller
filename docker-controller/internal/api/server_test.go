package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/contracts"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/domain"
)

type fakeServices struct {
	getErr, updateErr, commandErr, capabilityErr, presetsErr error
	gets, updates, commands                                  []string
	capabilities                                             map[string]bool
	getResults, updateResults, commandResults                map[string]any
	getPayloads, updatePayloads, commandPayloads             map[string]map[string]json.RawMessage
	presetResult                                             any
	offline                                                  bool
	blockedAction                                            string
	blockStarted, blockRelease                               chan struct{}
}

func (f *fakeServices) Get(_ context.Context, resource string) (any, error) {
	f.gets = append(f.gets, resource)
	if f.offline && resource != "state" {
		return nil, ErrUnavailable
	}
	if f.getErr != nil {
		return nil, f.getErr
	}
	if value, ok := f.getResults[resource]; ok {
		return value, nil
	}
	return map[string]any{"resource": resource}, nil
}
func (f *fakeServices) Update(_ context.Context, resource string, body map[string]json.RawMessage) (any, error) {
	f.updates = append(f.updates, resource)
	if f.updatePayloads == nil {
		f.updatePayloads = make(map[string]map[string]json.RawMessage)
	}
	f.updatePayloads[resource] = body
	if f.updateErr != nil {
		return nil, f.updateErr
	}
	if value, ok := f.updateResults[resource]; ok {
		return value, nil
	}
	return map[string]any{"ok": true}, nil
}
func (f *fakeServices) Command(_ context.Context, action string, body map[string]json.RawMessage) (any, error) {
	f.commands = append(f.commands, action)
	if f.commandPayloads == nil {
		f.commandPayloads = make(map[string]map[string]json.RawMessage)
	}
	f.commandPayloads[action] = body
	if action == f.blockedAction {
		close(f.blockStarted)
		<-f.blockRelease
	}
	if f.offline {
		return nil, ErrUnavailable
	}
	if f.commandErr != nil {
		return nil, f.commandErr
	}
	if value, ok := f.commandResults[action]; ok {
		return value, nil
	}
	return map[string]any{"ok": true}, nil
}

type fakeHealth struct {
	liveness                           contracts.LivenessResponse
	readiness                          contracts.ReadinessResponse
	status                             contracts.ControllerStatus
	liveCalls, readyCalls, statusCalls atomic.Int64
}

func (f *fakeHealth) Liveness() contracts.LivenessResponse {
	f.liveCalls.Add(1)
	return f.liveness
}
func (f *fakeHealth) Readiness() contracts.ReadinessResponse {
	f.readyCalls.Add(1)
	return f.readiness
}
func (f *fakeHealth) ControllerStatus() contracts.ControllerStatus {
	f.statusCalls.Add(1)
	return f.status
}
func (f *fakeServices) Capabilities(context.Context) (map[string]bool, error) {
	if f.capabilityErr != nil {
		return nil, f.capabilityErr
	}
	return f.capabilities, nil
}
func (f *fakeServices) Presets(context.Context) (any, error) {
	if f.presetsErr != nil {
		return nil, f.presetsErr
	}
	if f.presetResult != nil {
		return f.presetResult, nil
	}
	return map[string]any{}, nil
}

func newTestHandler(f *fakeServices) http.Handler {
	return newAuthenticatedTestHandler(Options{Services: f, Version: "test", Assets: fstest.MapFS{
		"docker-ui.js": {Data: []byte("js")}, "docker-ui.css": {Data: []byte("css")},
		"index.html": {Data: []byte("desktop")}, "mobile.html": {Data: []byte("mobile")}, "vendor/bootstrap.min.css": {Data: []byte("css")}, "vendor/chart.umd.min.js": {Data: []byte("chart")}, "vendor/chartjs-plugin-dragdata.min.js": {Data: []byte("dragdata")}, "favicon.png": {Data: []byte("png")}, "icon32.png": {Data: []byte("icon")},
	}})
}

func newTestHandlerWithHealth(f *fakeServices, health contracts.HealthProvider) http.Handler {
	return newAuthenticatedTestHandler(Options{Services: f, Health: health, Version: "test", Assets: fstest.MapFS{
		"index.html": {Data: []byte("desktop")}, "mobile.html": {Data: []byte("mobile")}, "vendor/bootstrap.min.css": {Data: []byte("css")}, "vendor/chart.umd.min.js": {Data: []byte("chart")}, "vendor/chartjs-plugin-dragdata.min.js": {Data: []byte("dragdata")}, "favicon.png": {Data: []byte("png")}, "icon32.png": {Data: []byte("icon")},
	}})
}

func TestRouteMethodsMatchUIAndFirmwareContract(t *testing.T) {
	f := &fakeServices{capabilities: map[string]bool{"read_lamp": true, "smooth_ramp": false}}
	h := newTestHandler(f)
	for _, spec := range routes {
		t.Run(spec.method+" "+spec.path, func(t *testing.T) {
			wrong := http.MethodPatch
			r := httptest.NewRequest(wrong, spec.path, nil)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != http.StatusMethodNotAllowed {
				t.Fatalf("wrong method status=%d", w.Code)
			}
			if !strings.Contains(w.Header().Get("Allow"), spec.method) {
				t.Fatalf("Allow=%q", w.Header().Get("Allow"))
			}
		})
	}
}

func TestOfflineStateAndCapabilitiesStayAvailable(t *testing.T) {
	f := &fakeServices{offline: true, capabilities: map[string]bool{"read_lamp": true, "smooth_ramp": false}}
	h := newTestHandler(f)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/state", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("cached state unavailable offline: %d %s", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/lamp/read", nil))
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("lamp read should report offline dependency: %d %s", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/capabilities", nil))
	if w.Code != http.StatusOK || w.Body.String() == "" {
		t.Fatalf("capabilities unavailable: %d", w.Code)
	}
	var got struct {
		Capabilities map[string]bool `json:"capabilities"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Capabilities["smooth_ramp"] || !got.Capabilities["read_lamp"] {
		t.Fatalf("capabilities were not truthful: %#v", got.Capabilities)
	}
}

func TestStableErrorMappingDoesNotExposeInternalDetails(t *testing.T) {
	cases := []struct {
		err    error
		status int
		body   string
	}{{ErrInvalid, statusBadRequest, `{"error":"invalid request"}`}, {ErrNotFound, http.StatusNotFound, `{"error":"Not found"}`}, {ErrUnavailable, http.StatusServiceUnavailable, `{"error":"Service unavailable"}`}, {errors.New("/secret/config.json: stack"), http.StatusInternalServerError, `{"error":"Internal server error"}`}}
	for _, tc := range cases {
		f := &fakeServices{commandErr: tc.err}
		w := httptest.NewRecorder()
		newTestHandler(f).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/lamp/read", nil))
		if w.Code != tc.status || w.Body.String() != tc.body+"\n" {
			t.Errorf("%v => %d %s", tc.err, w.Code, w.Body.String())
		}
	}
}

func TestEveryRouteAcceptsItsContractMethodAndReturnsJSON(t *testing.T) {
	f := &fakeServices{capabilities: map[string]bool{}}
	h := newTestHandler(f)
	for _, spec := range routes {
		t.Run(spec.method+" "+spec.path, func(t *testing.T) {
			var requestBody io.Reader
			if body := validBody(spec.resource); body != "" {
				requestBody = strings.NewReader(body)
			}
			w := httptest.NewRecorder()
			req := httptest.NewRequest(spec.method, spec.path, requestBody)
			if requestBody != nil {
				req.Header.Set("Content-Type", "application/json")
			}
			h.ServeHTTP(w, req)
			wantStatus := http.StatusOK
			if spec.operation == "unavailable" {
				wantStatus = http.StatusServiceUnavailable
			}
			if w.Code != wantStatus {
				t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
			}
			if w.Header().Get("Content-Type") != "application/json" {
				t.Fatalf("content type=%q", w.Header().Get("Content-Type"))
			}
			var result any
			if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
				t.Fatalf("response is not JSON: %v", err)
			}
		})
	}
}

func validBody(resource string) string {
	switch resource {
	case "reef", "reef.preview":
		return `{}`
	case "lamp.schedule.import", "lamp.schedule.write":
		return `{"saved_digest":"0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef","physical_digest":"0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef","confirm_utc_clock_write":true}`
	case "lamp.restore.native":
		return `{"restore_target_digest":"0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef","physical_digest":"0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef","confirm_utc_clock_write":true}`
	case "master":
		return `{"value":100}`
	case "preview", "hand":
		return `{"channels":[0,0,0,0,0,0]}`
	case "preview.cancel":
		return `{"generation":1}`
	case "push":
		rows := make([][]int, 24)
		for hour := range rows {
			rows[hour] = []int{hour, 0, 0, 0, 0, 0, 0, 0}
		}
		data, _ := json.Marshal(map[string]any{"manual": []int{0, 0, 0, 0, 0, 0}, "schedule": rows})
		return string(data)
	case "time":
		return `{"timestamp":1700000000000}`
	case "ramp.start":
		return `{"consent":true}`
	case "profiles.save":
		return `{"name":"Test","device":"k7mini","scheduleBase":[],"manual":[0,0,0,0,0,0]}`
	case "backup.restore":
		return `{"kind":"k7controller_backup","schema":1}`
	case "feed.start", "maintenance.start":
		return `{"duration":10,"intensity":50}`
	case "siesta":
		return `{"enabled":true,"start":"13:00","duration":90,"intensity":25}`
	case "acclimation":
		return `{"enabled":true,"start_percent":70,"duration_days":21}`
	case "seasonal":
		return `{"enabled":true,"max_shift_minutes":30}`
	case "lunar":
		return `{"enabled":true,"start":"22:00","end":"06:00","clamp_start":"20:00","clamp_end":"08:00","max_intensity":15,"day_threshold":0,"track_moonrise":false}`
	case "config":
		return `{"host":"192.168.4.1","device":"k7mini"}`
	default:
		return ""
	}
}

const statusBadRequest = http.StatusBadRequest

func TestPayloadValidationMatchesSafetyLimits(t *testing.T) {
	cases := []struct {
		path, body string
		status     int
	}{
		{"/api/master", `{"value":200}`, http.StatusOK},
		{"/api/master", `{"value":201}`, http.StatusBadRequest},
		{"/api/preview", `{"channels":[0,1,2,3,4,100]}`, http.StatusOK},
		{"/api/preview", `{"channels":[0,1,2,3,4,101]}`, http.StatusBadRequest},
		{"/api/ramp/start", `{"consent":false}`, http.StatusBadRequest},
		{"/api/ramp/start", `{"consent":true}`, http.StatusOK},
		{"/api/profiles", `{"name":"  "}`, http.StatusBadRequest},
		{"/api/backup", `{"kind":"wrong","schema":1}`, http.StatusBadRequest},
		{"/api/backup", `{"kind":"k7_pc_bridge_backup","schema":1}`, http.StatusOK},
	}
	f := &fakeServices{capabilities: map[string]bool{}}
	for _, tc := range cases {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body))
		newTestHandler(f).ServeHTTP(w, r)
		if w.Code != tc.status {
			t.Errorf("%s %s => %d, want %d (%s)", tc.path, tc.body, w.Code, tc.status, w.Body.String())
		}
	}
	if len(f.updates) != 1 || f.updates[0] != "master" || len(f.commands) != 3 || f.commands[0] != "preview" || f.commands[1] != "ramp.start" || f.commands[2] != "backup.restore" {
		t.Fatalf("unexpected updates=%v commands=%v", f.updates, f.commands)
	}
}

func TestMalformedAndOversizedJSONAreRejected(t *testing.T) {
	cases := []struct {
		body string
		want int
	}{{`{"value":10} trailing`, http.StatusBadRequest}, {strings.Repeat(" ", (1<<20)+1), http.StatusRequestEntityTooLarge}}
	for _, tc := range cases {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPost, "/api/master", strings.NewReader(tc.body))
		newTestHandler(&fakeServices{}).ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Errorf("body length %d => %d, want %d", len(tc.body), w.Code, tc.want)
		}
	}
}

func TestDashboardAssetsAreNotCached(t *testing.T) {
	handler := newTestHandler(&fakeServices{})
	for _, path := range []string{"/", "/?view=mobile", "/static/docker-ui.js", "/static/docker-ui.css", "/static/vendor/bootstrap.min.css", "/static/vendor/chart.umd.min.js", "/static/favicon.png"} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%s: status=%d cache=%q", path, response.Code, response.Header().Get("Cache-Control"))
		}
	}
}

func TestCanonicalDesktopMobileAndStaticAssetsResolve(t *testing.T) {
	h := newTestHandler(&fakeServices{})
	cases := []struct{ path, ua, want string }{{"/", "", "desktop"}, {"/?view=mobile", "", "mobile"}, {"/", "Mozilla Android Mobile", "mobile"}, {"/static/", "", "desktop"}, {"/static/mobile.html", "", "mobile"}, {"/static/vendor/bootstrap.min.css", "", "css"}, {"/static/vendor/chart.umd.min.js", "", "chart"}, {"/static/vendor/chartjs-plugin-dragdata.min.js", "", "dragdata"}, {"/static/favicon.png", "", "png"}, {"/static/icon32.png", "", "icon"}}
	for _, tc := range cases {
		r := httptest.NewRequest(http.MethodGet, tc.path, nil)
		r.Header.Set("User-Agent", tc.ua)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusOK || w.Body.String() != tc.want {
			t.Errorf("%s => %d %q", tc.path, w.Code, w.Body.String())
		}
	}
}

func TestHealthEndpointsReturnExactSnapshotContracts(t *testing.T) {
	attempt := domain.Channels{7, 8, 9, 0, 0, 0}
	attemptAt := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	status := contracts.ControllerStatus{
		Version: "1.2.3", Uptime: 42 * time.Second,
		Lamp:       contracts.TransportStatus{Connection: contracts.ConnectionDisconnected, Acknowledgements: false, LastAttemptAt: &attemptAt, LastError: "connection refused"},
		Automation: contracts.AutomationStatus{Running: true, CurrentMode: "auto"},
		Output:     domain.OutputSnapshot{Unknown: true, Desired: domain.Channels{10, 20, 30, 0, 0, 0}, LastAttempted: &attempt, LastAttemptAt: &attemptAt},
	}
	status.Security = &contracts.SecurityStatus{
		Mode: contracts.SecurityInsecureDevelopment, AuthenticationEnabled: true,
		TLSActive: false, Warning: "INSECURE DEVELOPMENT MODE: loopback-only HTTP; application authentication remains enabled.",
	}
	health := &fakeHealth{
		liveness:  contracts.LivenessResponse{Status: "live", Version: "1.2.3", UptimeSeconds: 42},
		readiness: contracts.ReadinessResponse{Status: "ready", Checks: contracts.ReadinessChecks{Configuration: "ready", Persistence: "ready", Automation: "ready"}},
		status:    status,
	}
	f := &fakeServices{offline: true}
	h := newTestHandlerWithHealth(f, health)
	cases := []struct {
		path       string
		wantStatus int
		want       any
	}{
		{"GET /health/live", http.StatusOK, health.liveness},
		{"GET /health/ready", http.StatusOK, health.readiness},
		{"GET /api/controller/status", http.StatusOK, status},
	}
	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, strings.TrimPrefix(tc.path, "GET "), nil))
			encoded, err := json.Marshal(tc.want)
			if err != nil {
				t.Fatal(err)
			}
			if w.Code != tc.wantStatus || strings.TrimSpace(w.Body.String()) != string(encoded) {
				t.Fatalf("got %d %s, want %d %s", w.Code, w.Body.String(), tc.wantStatus, encoded)
			}
			if w.Header().Get("Content-Type") != "application/json" {
				t.Fatalf("content type=%q", w.Header().Get("Content-Type"))
			}
		})
	}
	if status.Lamp.Acknowledgements || !status.Output.Unknown || status.Lamp.Connection != contracts.ConnectionDisconnected {
		t.Fatal("fixture must preserve disconnected/unknown state without ACK claims")
	}
	if len(f.gets)+len(f.updates)+len(f.commands) != 0 {
		t.Fatalf("health/status touched application services: gets=%v updates=%v commands=%v", f.gets, f.updates, f.commands)
	}
	if health.liveCalls.Load() != 2 || health.readyCalls.Load() != 1 || health.statusCalls.Load() != 1 {
		t.Fatalf("unexpected provider calls: live=%d ready=%d status=%d", health.liveCalls.Load(), health.readyCalls.Load(), health.statusCalls.Load())
	}
	unknown := status
	unknown.Lamp.Connection = contracts.ConnectionUnknown
	unknown.Lamp.LastAttemptAt = nil
	unknown.Lamp.LastError = ""
	unknown.Output.LastAttempted = nil
	unknown.Output.LastAttemptAt = nil
	unknownHealth := &fakeHealth{liveness: health.liveness, status: unknown}
	w := httptest.NewRecorder()
	newTestHandlerWithHealth(&fakeServices{offline: true}, unknownHealth).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/controller/status", nil))
	wantUnknown, _ := json.Marshal(unknown)
	if w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != string(wantUnknown) {
		t.Fatalf("unknown lamp status was not returned exactly: %d %s", w.Code, w.Body.String())
	}
}

func TestHealthFailuresAndMissingProviderFailClosed(t *testing.T) {
	failed := &fakeHealth{
		liveness:  contracts.LivenessResponse{Status: "not_live", Version: "test", UptimeSeconds: 4},
		readiness: contracts.ReadinessResponse{Status: "ready", Checks: contracts.ReadinessChecks{Configuration: "ready", Persistence: "failed", Automation: "ready"}},
	}
	h := newTestHandlerWithHealth(&fakeServices{}, failed)
	for _, tc := range []struct {
		path string
		want any
	}{
		{"/health/live", contracts.LivenessResponse{Status: "not_live", Version: "test", UptimeSeconds: 4}},
		{"/health/ready", contracts.ReadinessResponse{Status: "not_ready", Checks: failed.readiness.Checks}},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tc.path, nil))
		encoded, _ := json.Marshal(tc.want)
		if w.Code != http.StatusServiceUnavailable || strings.TrimSpace(w.Body.String()) != string(encoded) {
			t.Errorf("%s => %d %s, want 503 %s", tc.path, w.Code, w.Body.String(), encoded)
		}
	}
	for _, path := range []string{"/health/live", "/health/ready", "/api/controller/status"} {
		w := httptest.NewRecorder()
		newTestHandler(&fakeServices{}).ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusServiceUnavailable {
			t.Errorf("missing provider %s => %d", path, w.Code)
		}
		var body any
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Errorf("missing provider %s returned invalid JSON: %v", path, err)
		}
	}
	for _, path := range []string{"/health/live", "/health/ready", "/api/controller/status"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodPost, path, nil))
		if w.Code != http.StatusMethodNotAllowed || w.Header().Get("Allow") != http.MethodGet {
			t.Errorf("wrong method %s => %d Allow=%q", path, w.Code, w.Header().Get("Allow"))
		}
	}
	starting := &fakeHealth{readiness: contracts.ReadinessResponse{Status: "ready", Checks: contracts.ReadinessChecks{Configuration: "ready", Persistence: "starting", Automation: "starting"}}}
	w := httptest.NewRecorder()
	newTestHandlerWithHealth(&fakeServices{}, starting).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/health/ready", nil))
	wantStarting, _ := json.Marshal(contracts.ReadinessResponse{Status: "not_ready", Checks: starting.readiness.Checks})
	if w.Code != http.StatusServiceUnavailable || strings.TrimSpace(w.Body.String()) != string(wantStarting) {
		t.Fatalf("starting checks were treated as ready: %d %s", w.Code, w.Body.String())
	}
	invalid := &fakeHealth{
		liveness:  contracts.LivenessResponse{Status: "live", Version: "test", UptimeSeconds: -1},
		readiness: contracts.ReadinessResponse{Status: "ready", Checks: contracts.ReadinessChecks{Configuration: "ready", Persistence: "corrupt", Automation: "ready"}},
	}
	invalidHandler := newTestHandlerWithHealth(&fakeServices{}, invalid)
	for _, tc := range []struct {
		path string
		want any
	}{
		{"/health/live", contracts.LivenessResponse{Status: "not_live", Version: "test", UptimeSeconds: 0}},
		{"/health/ready", contracts.ReadinessResponse{Status: "not_ready", Checks: contracts.ReadinessChecks{Configuration: "ready", Persistence: "failed", Automation: "ready"}}},
	} {
		w = httptest.NewRecorder()
		invalidHandler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tc.path, nil))
		want, _ := json.Marshal(tc.want)
		if w.Code != http.StatusServiceUnavailable || strings.TrimSpace(w.Body.String()) != string(want) {
			t.Errorf("invalid snapshot %s => %d %s, want 503 %s", tc.path, w.Code, w.Body.String(), want)
		}
	}
}

func TestControllerStatusUsesSharedLivenessValidation(t *testing.T) {
	health := &fakeHealth{
		liveness: contracts.LivenessResponse{Status: "live", Version: "test", UptimeSeconds: -1},
		status: contracts.ControllerStatus{
			Lamp:   contracts.TransportStatus{Connection: contracts.ConnectionUnknown},
			Output: domain.OutputSnapshot{Unknown: true},
		},
	}
	h := newTestHandlerWithHealth(&fakeServices{}, health)

	liveResponse := httptest.NewRecorder()
	h.ServeHTTP(liveResponse, httptest.NewRequest(http.MethodGet, "/health/live", nil))
	statusResponse := httptest.NewRecorder()
	h.ServeHTTP(statusResponse, httptest.NewRequest(http.MethodGet, "/api/controller/status", nil))
	if liveResponse.Code != http.StatusServiceUnavailable || statusResponse.Code != http.StatusServiceUnavailable {
		t.Fatalf("inconsistent liveness validation: /health/live=%d /api/controller/status=%d", liveResponse.Code, statusResponse.Code)
	}
	var live contracts.LivenessResponse
	if err := json.Unmarshal(liveResponse.Body.Bytes(), &live); err != nil {
		t.Fatal(err)
	}
	if live.Status != "not_live" || live.UptimeSeconds != 0 {
		t.Fatalf("invalid liveness snapshot was not normalized: %#v", live)
	}
	if statusResponse.Body.String() != "{\"error\":\"Controller is not live\"}\n" {
		t.Fatalf("invalid liveness snapshot exposed controller status: %s", statusResponse.Body.String())
	}
}

func TestControllerStatusRejectsInvalidSnapshots(t *testing.T) {
	stamp := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	attempt := domain.Channels{1, 2, 3, 4, 5, 6}
	ack := domain.Channels{6, 5, 4, 3, 2, 1}
	base := contracts.ControllerStatus{
		Version: "test", Uptime: 5 * time.Second,
		Lamp:   contracts.TransportStatus{Connection: contracts.ConnectionUnknown},
		Output: domain.OutputSnapshot{Desired: domain.Channels{10, 20, 30, 0, 0, 0}, Unknown: true},
	}
	cases := []struct {
		name   string
		mutate func(*contracts.ControllerStatus)
	}{
		{name: "unsupported connection", mutate: func(s *contracts.ControllerStatus) { s.Lamp.Connection = "connecting" }},
		{name: "negative uptime", mutate: func(s *contracts.ControllerStatus) { s.Uptime = -time.Second }},
		{name: "unknown connection after attempt", mutate: func(s *contracts.ControllerStatus) { s.Lamp.LastAttemptAt = &stamp }},
		{name: "unknown connection after output attempt", mutate: func(s *contracts.ControllerStatus) {
			s.Output.LastAttempted = &attempt
			s.Output.LastAttemptAt = &stamp
		}},
		{name: "out of range desired channel", mutate: func(s *contracts.ControllerStatus) { s.Output.Desired[5] = 101 }},
		{name: "out of range attempted channel", mutate: func(s *contracts.ControllerStatus) {
			s.Output.LastAttempted = &domain.Channels{1, 2, 3, 4, 5, 101}
			s.Output.LastAttemptAt = &stamp
		}},
		{name: "attempt time without attempted output", mutate: func(s *contracts.ControllerStatus) { s.Output.LastAttemptAt = &stamp }},
		{name: "attempted output without attempt time", mutate: func(s *contracts.ControllerStatus) { s.Output.LastAttempted = &attempt }},
		{name: "acknowledgements claimed verified", mutate: func(s *contracts.ControllerStatus) {
			s.Lamp.Connection = contracts.ConnectionConnected
			s.Lamp.Acknowledgements = true
		}},
		{name: "acknowledged channels without verified ACK", mutate: func(s *contracts.ControllerStatus) { s.Output.LastAcknowledged = &ack }},
		{name: "acknowledged timestamp without value", mutate: func(s *contracts.ControllerStatus) { s.Output.LastAcknowledgedAt = &stamp }},
		{name: "known output without verified ACK", mutate: func(s *contracts.ControllerStatus) { s.Output.Unknown = false }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status := base
			tc.mutate(&status)
			health := &fakeHealth{liveness: contracts.LivenessResponse{Status: "live", Version: "test", UptimeSeconds: 1}, status: status}
			w := httptest.NewRecorder()
			newTestHandlerWithHealth(&fakeServices{}, health).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/controller/status", nil))
			if w.Code != http.StatusServiceUnavailable || w.Body.String() != "{\"error\":\"Runtime status unavailable\"}\n" {
				t.Fatalf("invalid status was not rejected fail-closed: %d %s", w.Code, w.Body.String())
			}
		})
	}
}

func TestHealthEndpointsStayResponsiveWhileLampCommandIsBlocked(t *testing.T) {
	f := &fakeServices{blockedAction: "lamp.read", blockStarted: make(chan struct{}), blockRelease: make(chan struct{})}
	health := &fakeHealth{
		liveness:  contracts.LivenessResponse{Status: "live", Version: "test", UptimeSeconds: 1},
		readiness: contracts.ReadinessResponse{Status: "ready", Checks: contracts.ReadinessChecks{Configuration: "ready", Persistence: "ready", Automation: "ready"}},
		status:    contracts.ControllerStatus{Lamp: contracts.TransportStatus{Connection: contracts.ConnectionUnknown}, Output: domain.OutputSnapshot{Unknown: true}},
	}
	h := newTestHandlerWithHealth(f, health)
	commandDone := make(chan struct{})
	go func() {
		defer close(commandDone)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/lamp/read", nil))
	}()
	select {
	case <-f.blockStarted:
	case <-time.After(time.Second):
		close(f.blockRelease)
		t.Fatal("lamp command did not reach blocked fake")
	}
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(f.blockRelease) }) }
	defer release()
	for _, path := range []string{"/health/live", "/health/ready", "/api/controller/status"} {
		done := make(chan *httptest.ResponseRecorder, 1)
		go func(path string) {
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
			done <- w
		}(path)
		select {
		case w := <-done:
			if w.Code != http.StatusOK {
				t.Errorf("%s returned %d: %s", path, w.Code, w.Body.String())
			}
		case <-time.After(250 * time.Millisecond):
			t.Fatalf("%s waited on the blocked lamp command", path)
		}
	}
	select {
	case <-commandDone:
		t.Fatal("blocked lamp command unexpectedly completed before release")
	default:
	}
	if len(f.commands) != 1 || f.commands[0] != "lamp.read" {
		t.Fatalf("health/status made application commands: %v", f.commands)
	}
	release()
	<-commandDone
}

func TestWiFiSignalIsExplicitlyUnavailable(t *testing.T) {
	f := &fakeServices{}
	w := httptest.NewRecorder()
	newTestHandler(f).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/wifi/signal", nil))
	if w.Code != http.StatusServiceUnavailable || w.Body.String() != "{\"error\":\"Wi-Fi signal telemetry is unavailable\"}\n" {
		t.Fatalf("unexpected Wi-Fi response: %d %s", w.Code, w.Body.String())
	}
	if len(f.gets) != 0 {
		t.Fatalf("Wi-Fi telemetry unexpectedly queried service: %v", f.gets)
	}
}

func TestControllerStatusNeverReportsUnverifiedAcknowledgement(t *testing.T) {
	ack := domain.Channels{1, 2, 3, 4, 5, 6}
	ackAt := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	status := contracts.ControllerStatus{
		Lamp:   contracts.TransportStatus{Connection: contracts.ConnectionConnected, Acknowledgements: true},
		Output: domain.OutputSnapshot{Desired: domain.Channels{6, 5, 4, 3, 2, 1}, LastAcknowledged: &ack, LastAcknowledgedAt: &ackAt, LastAttempted: &ack, Unknown: false},
	}
	health := &fakeHealth{liveness: contracts.LivenessResponse{Status: "live"}, status: status}
	w := httptest.NewRecorder()
	newTestHandlerWithHealth(&fakeServices{}, health).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/controller/status", nil))
	if w.Code != http.StatusServiceUnavailable || w.Body.String() != "{\"error\":\"Runtime status unavailable\"}\n" {
		t.Fatalf("status exposed unverified acknowledgement information: %d %s", w.Code, w.Body.String())
	}
}

func TestCapabilitiesPreserveFirmwareKeysAndUnsupportedFlags(t *testing.T) {
	want := map[string]bool{
		"read_lamp": true, "push_schedule": true, "manual_preview": true, "profiles": true,
		"community_presets": true, "community_presets_browse": true, "backup_restore": true,
		"fixed_lunar": true, "siesta_baked_schedule": false, "smooth_ramp": true,
		"tracked_lunar": true, "acclimation": true, "seasonal_daylength": true,
		"feed_mode": true, "maintenance_mode": true, "setup_portal": true, "logs": true,
		"persistent_controller_clock": true,
	}
	f := &fakeServices{capabilities: want}
	w := httptest.NewRecorder()
	newTestHandler(f).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/capabilities", nil))
	var response struct {
		Platform     string          `json:"platform"`
		Transport    string          `json:"transport"`
		Capabilities map[string]bool `json:"capabilities"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if w.Code != http.StatusOK || response.Platform != "docker_controller" || response.Transport != "direct_lamp" {
		t.Fatalf("unexpected capability envelope: %d %#v", w.Code, response)
	}
	if !reflect.DeepEqual(response.Capabilities, want) {
		t.Fatalf("capabilities changed: got %#v want %#v", response.Capabilities, want)
	}
}

func TestVersionEndpointReturnsSharedUIFields(t *testing.T) {
	for _, options := range []struct{ version, firmware string }{{"v2.4.0", "v2.4.0"}, {"", "dev"}} {
		h := newAuthenticatedTestHandler(Options{Services: &fakeServices{}, Version: options.version})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/version", nil))
		var got map[string]string
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if w.Code != http.StatusOK || got["firmware"] != options.firmware || got["target"] != "Docker" || got["git"] != "unknown" {
			t.Fatalf("unexpected version fields: %d %#v", w.Code, got)
		}
	}
}

func TestUIRouteResponseSchemasPassThroughServiceFields(t *testing.T) {
	fixtures := []struct {
		path, resource string
		fields         []string
	}{
		{"/api/master", "master", []string{"value"}},
		{"/api/state", "state", []string{"name", "mode", "active_preset", "first_run", "schedule_shift_minutes", "schedule", "manual", "clock_set"}},
		{"/api/ramp/status", "ramp", []string{"active", "last_tick", "consent"}},
		{"/api/feed/status", "feed", []string{"active", "remaining", "duration", "intensity"}},
		{"/api/maintenance/status", "maintenance", []string{"active", "remaining", "duration", "intensity"}},
		{"/api/siesta/status", "siesta", []string{"enabled", "start", "end", "duration", "intensity", "active", "ramp_active", "requires_ramp", "effective_start", "effective_end", "schedule_shift_minutes"}},
		{"/api/acclimation/status", "acclimation", []string{"enabled", "start_percent", "duration_days", "start_epoch", "current_percent", "days_remaining"}},
		{"/api/seasonal/status", "seasonal", []string{"enabled", "max_shift_minutes", "current_shift_minutes"}},
		{"/api/reef/forecast", "reef.forecast", []string{"status_available", "clock_valid", "year", "timezone", "today", "months"}},
		{"/api/lunar/status", "lunar", []string{"active", "phase", "illumination", "phase_name", "enabled", "start", "end", "clamp_start", "clamp_end", "max_intensity", "day_threshold", "track_moonrise", "effective_start", "effective_end", "shift_minutes"}},
		{"/api/warnings/status", "warnings", []string{"items", "count"}},
		{"/api/output/status", "output", []string{"source", "last_write_ok", "last_attempt_at", "target_age_ms", "sent_age_ms", "has_target", "has_sent", "target", "sent"}},
	}
	f := &fakeServices{getResults: make(map[string]any)}
	for _, fixture := range fixtures {
		object := make(map[string]any, len(fixture.fields))
		for _, field := range fixture.fields {
			object[field] = true
		}
		f.getResults[fixture.resource] = object
	}
	h := newTestHandler(f)
	for _, fixture := range fixtures {
		t.Run(fixture.path, func(t *testing.T) {
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, fixture.path, nil))
			var got map[string]json.RawMessage
			if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
				t.Fatalf("invalid JSON: %v", err)
			}
			for _, field := range fixture.fields {
				if _, ok := got[field]; !ok {
					t.Errorf("response missing UI/firmware field %q", field)
				}
			}
		})
	}
}

func TestUIWritePayloadsReachTheMappedApplicationResource(t *testing.T) {
	rows := make([][]int, 24)
	for hour := range rows {
		rows[hour] = []int{hour, 0, 0, 0, 0, 0, 0, 0}
	}
	schedule, _ := json.Marshal(rows)
	cases := []struct {
		path, body, operation, resource string
		fields                          []string
	}{
		{"/api/config", `{"host":"192.168.4.1","device":"k7mini"}`, "update", "config", []string{"host", "device"}},
		{"/api/master", `{"value":100}`, "update", "master", []string{"value"}},
		{"/api/preview", `{"channels":[1,2,3,4,5,6]}`, "command", "preview", []string{"channels"}},
		{"/api/hand", `{"channels":[1,2,3,4,5,6]}`, "command", "hand", []string{"channels"}},
		{"/api/push", ``, "command", "push", []string{"manual", "schedule", "mode", "schedule_shift_minutes"}},
		{"/api/time", `{"timestamp":1700000000000}`, "command", "time", []string{"timestamp"}},
		{"/api/profiles", `{"name":"Test","device":"k7mini","scheduleBase":[],"manual":[0,0,0,0,0,0]}`, "command", "profiles.save", []string{"name", "device", "scheduleBase", "manual"}},
		{"/api/siesta/schedule", `{"enabled":true,"start":"13:00","duration":90,"intensity":25}`, "update", "siesta", []string{"enabled", "start", "duration", "intensity"}},
		{"/api/acclimation/config", `{"enabled":true,"start_percent":70,"duration_days":21}`, "update", "acclimation", []string{"enabled", "start_percent", "duration_days"}},
		{"/api/seasonal/config", `{"enabled":true,"max_shift_minutes":30}`, "update", "seasonal", []string{"enabled", "max_shift_minutes"}},
		{"/api/lunar/schedule", `{"enabled":true,"start":"22:00","end":"06:00","max_intensity":15}`, "update", "lunar", []string{"enabled", "start", "end", "max_intensity"}},
		{"/api/lunar/start", ``, "command", "lunar.start", nil},
		{"/api/lunar/stop", ``, "command", "lunar.stop", nil},
	}
	for i := range cases {
		if cases[i].path == "/api/push" {
			cases[i].body = `{"manual":[0,0,0,0,0,0],"schedule":` + string(schedule) + `,"mode":"auto","schedule_shift_minutes":0}`
		}
	}
	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			f := &fakeServices{}
			w := httptest.NewRecorder()
			h := newTestHandler(f)
			h.ServeHTTP(w, httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body)))
			if w.Code != http.StatusOK {
				t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
			}
			var payload map[string]json.RawMessage
			switch tc.operation {
			case "update":
				payload = f.updatePayloads[tc.resource]
			case "command":
				payload = f.commandPayloads[tc.resource]
			}
			for _, key := range tc.fields {
				if _, ok := payload[key]; !ok {
					t.Errorf("mapped payload missing %q", key)
				}
			}
		})
	}
}

func TestUIWriteResponseSchemasPassThroughApplicationResults(t *testing.T) {
	cases := []struct {
		path, body, operation, resource string
		result                          any
		fields                          []string
	}{
		{"/api/config", `{"device":"k7mini"}`, "update", "config", map[string]any{"host": "192.168.4.1", "port": 8266, "device": "k7mini"}, []string{"host", "port", "device"}},
		{"/api/master", `{"value":100}`, "update", "master", map[string]any{"value": 100}, []string{"value"}},
		{"/api/siesta/schedule", `{"enabled":true,"start":"13:00","duration":90,"intensity":25}`, "update", "siesta", map[string]any{"enabled": true, "start": "13:00", "end": "14:30", "duration": 90, "intensity": 25, "active": false}, []string{"enabled", "start", "end", "duration", "intensity", "active"}},
		{"/api/acclimation/config", `{"enabled":true,"start_percent":70,"duration_days":21}`, "update", "acclimation", map[string]any{"enabled": true, "start_percent": 70, "duration_days": 21, "start_epoch": 1700000000, "current_percent": 70, "days_remaining": 21}, []string{"enabled", "start_percent", "duration_days", "start_epoch", "current_percent", "days_remaining"}},
		{"/api/seasonal/config", `{"enabled":true,"max_shift_minutes":30}`, "update", "seasonal", map[string]any{"enabled": true, "max_shift_minutes": 30, "current_shift_minutes": 0}, []string{"enabled", "max_shift_minutes", "current_shift_minutes"}},
		{"/api/lunar/schedule", `{"enabled":true,"start":"22:00","end":"06:00","max_intensity":15}`, "update", "lunar", map[string]any{"active": false, "enabled": true, "start": "22:00", "end": "06:00", "phase": 0.5, "illumination": 50, "phase_name": "Full Moon", "clamp_start": "20:00", "clamp_end": "08:00", "max_intensity": 15, "day_threshold": 0, "track_moonrise": false, "effective_start": "22:00", "effective_end": "06:00", "shift_minutes": 0}, []string{"active", "phase", "illumination", "phase_name", "enabled", "start", "end", "clamp_start", "clamp_end", "max_intensity", "day_threshold", "track_moonrise", "effective_start", "effective_end", "shift_minutes"}},
		{"/api/profiles", `{"name":"Test","schedule":[],"manual":[0,0,0,0,0,0],"device":"k7mini"}`, "command", "profiles.save", map[string]any{"ok": true}, []string{"ok"}},
		{"/api/backup", `{"kind":"k7controller_backup","schema":1}`, "command", "backup.restore", map[string]any{"ok": true}, []string{"ok"}},
	}
	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			f := &fakeServices{}
			if tc.operation == "update" {
				f.updateResults = map[string]any{tc.resource: tc.result}
			} else {
				f.commandResults = map[string]any{tc.resource: tc.result}
			}
			w := httptest.NewRecorder()
			newTestHandler(f).ServeHTTP(w, httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body)))
			if w.Code != http.StatusOK {
				t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
			}
			var got map[string]json.RawMessage
			if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
				t.Fatalf("invalid JSON: %v", err)
			}
			for _, key := range tc.fields {
				if _, ok := got[key]; !ok {
					t.Errorf("response missing UI field %q", key)
				}
			}
		})
	}
}

func TestProfileDeleteEscapesNameAndBackupHeader(t *testing.T) {
	f := &fakeServices{}
	w := httptest.NewRecorder()
	newTestHandler(f).ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/api/profiles/Blue%20Reef", nil))
	if w.Code != http.StatusOK || len(f.commands) != 1 || f.commands[0] != "profiles.delete" {
		t.Fatalf("profile delete: %d %v", w.Code, f.commands)
	}
	w = httptest.NewRecorder()
	newTestHandler(f).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/backup", nil))
	if w.Code != http.StatusOK || w.Header().Get("Content-Disposition") == "" {
		t.Fatalf("backup download headers missing: %d %v", w.Code, w.Header())
	}
}
