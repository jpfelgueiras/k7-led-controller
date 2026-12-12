package app

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/config"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/contracts"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/domain"
)

func TestAssembledHTTPHealthStateAndAssetsDuringBlockedLampRead(t *testing.T) {
	gate := make(chan struct{})
	started := make(chan struct{}, 1)
	lamp := &testLamp{readStarted: started, gate: gate, status: contracts.TransportStatus{Connection: contracts.ConnectionUnknown}}
	lamp.state.Model = knownSnapshot().Config.Model
	assets := Assets{
		UI: fstest.MapFS{
			"index.html":      &fstest.MapFile{Data: []byte("desktop html")},
			"mobile.html":     &fstest.MapFile{Data: []byte("mobile html")},
			"vendor/site.css": &fstest.MapFile{Data: []byte("body{}")},
			"favicon.png":     &fstest.MapFile{Data: []byte("png")},
		},
		Presets:   []byte(`{"k7mini":{"reef":{"name":"Reef"}},"k7pro":{"reef":{"name":"Reef"}}}`),
		Community: []byte(`{"presets":[]}`),
	}
	cfg, err := config.Parse(func(key string) (string, bool) {
		switch key {
		case "HTTP_HOST":
			return "127.0.0.1", true
		case "SECURITY_MODE":
			return "insecure-development", true
		case "DATA_DIR":
			return t.TempDir(), true
		default:
			return "", false
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	app, err := New(context.Background(), cfg, Options{Lamp: lamp, Store: &testStore{snap: knownSnapshot(), exists: true}, Assets: assets, ClockStatus: trustedTestClock{}})
	if err != nil {
		t.Fatal(err)
	}
	app.assets = assets
	// Test auth setup performs two PBKDF2 derivations, so complete it before starting the bounded lamp probe.
	handler := newAuthenticatedTestClient(t, app)
	if err := app.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		close(gate)
		stopTestApp(t, app)
	}()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("runtime did not start its lamp read")
	}
	for _, test := range []struct {
		path   string
		status int
		body   string
	}{
		{path: "/health/live", status: http.StatusOK, body: `"status":"live"`},
		{path: "/health/ready", status: http.StatusOK, body: `"status":"ready"`},
		{path: "/api/controller/status", status: http.StatusOK, body: `"connection":"unknown"`},
		{path: "/api/state", status: http.StatusOK, body: `"schedule_known":true`},
		{path: "/api/capabilities", status: http.StatusOK, body: `"read_lamp":true`},
		{path: "/api/presets", status: http.StatusOK, body: `"reef"`},
		{path: "/api/community-presets", status: http.StatusOK, body: `"presets"`},
		{path: "/", status: http.StatusOK, body: "desktop html"},
		{path: "/?view=mobile", status: http.StatusOK, body: "mobile html"},
		{path: "/static/vendor/site.css", status: http.StatusOK, body: "body{}"},
	} {
		t.Run(test.path, func(t *testing.T) {
			response := handler.get(t, test.path)
			if response.Code != test.status || !contains(response.Body.String(), test.body) {
				t.Fatalf("GET %s = %d %s", test.path, response.Code, response.Body.String())
			}
		})
	}
	var status contracts.ControllerStatus
	response := handler.get(t, "/api/controller/status")
	if err := json.Unmarshal(response.Body.Bytes(), &status); err != nil {
		t.Fatal(err)
	}
	if status.Output.LastAcknowledged != nil || !status.Output.Unknown {
		t.Fatalf("status claimed lamp acknowledgement during blocked read: %+v", status.Output)
	}
	lamp.mu.Lock()
	sets := len(lamp.sets)
	lamp.mu.Unlock()
	if sets != 0 {
		t.Fatal("API health/status handlers sent lamp commands")
	}
}

func TestGracefulShutdownMarksReadinessAndLivenessDown(t *testing.T) {
	app := newTestApplication(t, &testStore{snap: knownSnapshot(), exists: true}, &testLamp{readErr: context.DeadlineExceeded})
	if err := app.Start(); err != nil {
		t.Fatal(err)
	}
	app.BeginShutdown()
	if got := app.Readiness().Status; got == "ready" {
		t.Fatal("readiness remained true after shutdown began")
	}
	stopTestApp(t, app)
	if got := app.Liveness().Status; got != "not_live" {
		t.Fatalf("liveness after joined shutdown = %q", got)
	}
}

func TestExpiredTimedModeStartupDoesNotReplayStaleOutput(t *testing.T) {
	snapshot := knownSnapshot()
	snapshot.Runtime.TimedMode = &domain.TimedMode{
		Kind: domain.ModeMaintenance, StartedAt: time.Now().Add(-2 * time.Hour),
		ExpiresAt: time.Now().Add(-time.Hour), Intensity: 70,
	}
	store := &testStore{snap: snapshot, exists: true}
	lamp := &testLamp{readErr: context.DeadlineExceeded}
	app := newTestApplication(t, store, lamp)
	if err := app.Start(); err != nil {
		t.Fatal(err)
	}
	defer stopTestApp(t, app)
	time.Sleep(1200 * time.Millisecond)
	after, saves := store.saved()
	if after.Runtime.TimedMode != nil {
		t.Fatalf("expired timed mode remained active: %+v", after.Runtime.TimedMode)
	}
	if saves == 0 {
		t.Fatal("expired timed mode was cleared without persisting the recovery")
	}
	lamp.mu.Lock()
	setCount := len(lamp.sets)
	lamp.mu.Unlock()
	if setCount != 0 {
		t.Fatalf("replayed %d stale timed-mode commands after restart", setCount)
	}
}

func TestActiveTimedModeExpiryIsPersistedAndReconciled(t *testing.T) {
	now := time.Now()
	snapshot := knownSnapshot()
	snapshot.Runtime.TimedMode = &domain.TimedMode{
		Kind: domain.ModeFeed, StartedAt: now,
		ExpiresAt: now.Add(1300 * time.Millisecond), Intensity: 80,
	}
	store := &testStore{snap: snapshot, exists: true}
	lamp := &testLamp{}
	app := newTestApplication(t, store, lamp)
	if err := app.Start(); err != nil {
		t.Fatal(err)
	}
	defer stopTestApp(t, app)
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		persisted, _ := store.saved()
		if persisted.Runtime.TimedMode == nil && app.ControllerStatus().Automation.CurrentMode != string(domain.ModeFeed) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	persisted, saves := store.saved()
	if persisted.Runtime.TimedMode != nil || saves == 0 {
		t.Fatalf("timed-mode expiry was not persisted: mode=%+v saves=%d", persisted.Runtime.TimedMode, saves)
	}
	if got := app.ControllerStatus().Automation.CurrentMode; got == string(domain.ModeFeed) {
		t.Fatalf("expired timed mode remained effective: %q", got)
	}
	lamp.mu.Lock()
	defer lamp.mu.Unlock()
	if len(lamp.sets) == 0 || lamp.sets[len(lamp.sets)-1] != (domain.Channels{10, 20, 30, 0, 0, 0}) {
		t.Fatalf("expiry did not reconcile current scheduled output: %v", lamp.sets)
	}
}

func contains(value, substring string) bool {
	return len(substring) == 0 || strings.Contains(value, substring)
}
