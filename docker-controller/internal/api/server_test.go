package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

type fakeServices struct {
	getErr, updateErr, commandErr, capabilityErr, presetsErr error
	gets, updates, commands                                  []string
	capabilities                                             map[string]bool
	offline                                                  bool
}

func (f *fakeServices) Get(_ context.Context, resource string) (any, error) {
	f.gets = append(f.gets, resource)
	if f.offline && resource != "state" {
		return nil, ErrUnavailable
	}
	if f.getErr != nil {
		return nil, f.getErr
	}
	return map[string]any{"resource": resource}, nil
}
func (f *fakeServices) Update(_ context.Context, resource string, _ map[string]json.RawMessage) (any, error) {
	f.updates = append(f.updates, resource)
	if f.updateErr != nil {
		return nil, f.updateErr
	}
	return map[string]any{"ok": true}, nil
}
func (f *fakeServices) Command(_ context.Context, action string, _ map[string]json.RawMessage) (any, error) {
	f.commands = append(f.commands, action)
	if f.offline {
		return nil, ErrUnavailable
	}
	if f.commandErr != nil {
		return nil, f.commandErr
	}
	return map[string]any{"ok": true}, nil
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
	return map[string]any{}, nil
}

func newTestHandler(f *fakeServices) http.Handler {
	return New(Options{Services: f, Version: "test", Assets: fstest.MapFS{
		"index.html": {Data: []byte("desktop")}, "mobile.html": {Data: []byte("mobile")}, "vendor/bootstrap.min.css": {Data: []byte("css")}, "favicon.png": {Data: []byte("png")},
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
			h.ServeHTTP(w, httptest.NewRequest(spec.method, spec.path, requestBody))
			if w.Code != http.StatusOK {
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
	case "master":
		return `{"value":100}`
	case "preview", "hand":
		return `{"channels":[0,0,0,0,0,0]}`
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
		return `{"name":"Test"}`
	case "backup.restore":
		return `{"kind":"k7controller_backup","schema":1}`
	case "feed.start", "maintenance.start":
		return `{"duration":10,"intensity":50}`
	case "config":
		return `{"device":"k7mini"}`
	case "siesta", "acclimation", "seasonal", "lunar":
		return `{}`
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
	for _, body := range []string{`{"value":10} trailing`, strings.Repeat(" ", (1<<20)+1)} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPost, "/api/master", strings.NewReader(body))
		newTestHandler(&fakeServices{}).ServeHTTP(w, r)
		if w.Code != http.StatusBadRequest {
			t.Errorf("body length %d => %d", len(body), w.Code)
		}
	}
}

func TestCanonicalDesktopMobileAndStaticAssetsResolve(t *testing.T) {
	h := newTestHandler(&fakeServices{})
	cases := []struct{ path, ua, want string }{{"/", "", "desktop"}, {"/?view=mobile", "", "mobile"}, {"/", "Mozilla Android Mobile", "mobile"}, {"/static/", "", "desktop"}, {"/static/mobile.html", "", "mobile"}, {"/static/vendor/bootstrap.min.css", "", "css"}}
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
