package app

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/api"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/config"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/contracts"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/domain"
)

type testStore struct {
	mu      sync.Mutex
	snap    domain.Snapshot
	exists  bool
	saves   int
	lastErr error
}

type trustedTestClock struct{}

func (trustedTestClock) Now() time.Time { return time.Now() }
func (trustedTestClock) Status() contracts.ClockStatus {
	return contracts.ClockStatus{Validity: contracts.ClockValid}
}

type testAuthStore struct {
	mu     sync.Mutex
	state  contracts.SecuritySnapshot
	exists bool
}

func (s *testAuthStore) LoadAuthState(context.Context) (contracts.SecuritySnapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.exists {
		return contracts.SecuritySnapshot{}, api.AuthStateMissing
	}
	return s.state, nil
}

func (s *testAuthStore) SaveAuthState(_ context.Context, state contracts.SecuritySnapshot) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state, s.exists = state, true
	return nil
}

type authenticatedTestClient struct {
	handler http.Handler
	cookie  *http.Cookie
	csrf    string
}

func newAuthenticatedTestClient(t *testing.T, application *Application) *authenticatedTestClient {
	t.Helper()
	options := api.SecurityOptions{
		Mode: apiSecurityDevelopmentMode(), ListenHost: net.ParseIP("127.0.0.1"),
		BootstrapPassword: "test-only-password", AuthStateStore: &testAuthStore{},
	}
	handler, err := application.HandlerWithSecurity(options)
	if err != nil {
		t.Fatalf("construct authenticated test handler: %v", err)
	}
	request := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8080/auth/login", strings.NewReader(`{"password":"test-only-password"}`))
	request.RemoteAddr = "127.0.0.1:1234"
	request.Header.Set("Origin", "http://127.0.0.1:8080")
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("test login status=%d body=%s", response.Code, response.Body.String())
	}
	var login struct {
		CSRF string `json:"csrf_token"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &login); err != nil || login.CSRF == "" {
		t.Fatalf("decode test login: csrf=%q err=%v", login.CSRF, err)
	}
	cookies := response.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("test login did not issue a session cookie")
	}
	return &authenticatedTestClient{handler: handler, cookie: cookies[0], csrf: login.CSRF}
}

func (c *authenticatedTestClient) get(t *testing.T, path string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080"+path, nil)
	request.RemoteAddr = "127.0.0.1:1234"
	request.AddCookie(c.cookie)
	request.Header.Set("Origin", "http://127.0.0.1:8080")
	response := httptest.NewRecorder()
	c.handler.ServeHTTP(response, request)
	return response
}

func apiSecurityDevelopmentMode() contracts.SecurityMode {
	return contracts.SecurityInsecureDevelopment
}

func (s *testStore) Load(context.Context) (domain.Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.exists {
		return domain.Snapshot{}, fs.ErrNotExist
	}
	return s.snap, nil
}

func (s *testStore) Save(_ context.Context, snapshot domain.Snapshot) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.saves++
	if s.lastErr != nil {
		return s.lastErr
	}
	s.snap, s.exists = snapshot, true
	return nil
}

func (s *testStore) saved() (domain.Snapshot, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snap, s.saves
}

type testLamp struct {
	mu          sync.Mutex
	state       domain.LampSnapshot
	readErr     error
	readStarted chan struct{}
	gate        <-chan struct{}
	setStarted  chan struct{}
	setGate     <-chan struct{}
	status      contracts.TransportStatus
	sets        []domain.Channels
	syncTimes   []time.Time
}

func (l *testLamp) ReadState(ctx context.Context) (domain.LampSnapshot, error) {
	if l.readStarted != nil {
		select {
		case l.readStarted <- struct{}{}:
		default:
		}
	}
	if l.gate != nil {
		select {
		case <-l.gate:
		case <-ctx.Done():
			return domain.LampSnapshot{}, ctx.Err()
		}
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.state, l.readErr
}

func (l *testLamp) SetManual(ctx context.Context, channels domain.Channels) error {
	l.mu.Lock()
	l.sets = append(l.sets, channels)
	l.status.Connection = contracts.ConnectionConnected
	started, gate := l.setStarted, l.setGate
	l.mu.Unlock()
	if started != nil {
		select {
		case started <- struct{}{}:
		default:
		}
	}
	if gate != nil {
		select {
		case <-gate:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

func (*testLamp) Preview(context.Context, domain.Channels) error    { return nil }
func (*testLamp) SetMode(context.Context, contracts.LampMode) error { return nil }
func (l *testLamp) SyncClock(_ context.Context, at time.Time) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.syncTimes = append(l.syncTimes, at)
	return nil
}
func (*testLamp) PushSchedule(context.Context, domain.Schedule, domain.Channels, contracts.LampMode, time.Time) error {
	return nil
}
func (l *testLamp) Status() contracts.TransportStatus {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.status
}

func appConfig(t *testing.T) config.Config {
	t.Helper()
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
	return cfg
}

func newTestApplication(t *testing.T, store *testStore, lamp contracts.Lamp) *Application {
	t.Helper()
	model := domain.ModelMini
	if store != nil && store.exists && store.snap.Config.Model != "" {
		model = store.snap.Config.Model
	}
	if fake, ok := lamp.(*testLamp); ok {
		fake.mu.Lock()
		if fake.state.Model == "" {
			fake.state.Model = model
		}
		fake.mu.Unlock()
	}
	app, err := New(context.Background(), appConfig(t), Options{Lamp: lamp, Store: store, ClockStatus: trustedTestClock{}, Logger: slog.New(slog.NewTextHandler(testWriter{t}, nil))})
	if err != nil {
		t.Fatal(err)
	}
	app.refreshClockStatus(app.clock.Now())
	return app
}

type testWriter struct{ t *testing.T }

func (w testWriter) Write(p []byte) (int, error) {
	w.t.Helper()
	return len(p), nil
}

func TestOfflineStartupIsLiveAndPreservesIncompleteLampSchedule(t *testing.T) {
	persisted := defaultSnapshot("Europe/Lisbon")
	persisted.Config.OutputPolicy = ""
	persisted.ScheduleKnown = true
	for i := range persisted.Config.BaseSchedule {
		persisted.Config.BaseSchedule[i].Channels = domain.Channels{10, 20, 30, 0, 0, 0}
	}
	store := &testStore{snap: persisted, exists: true}
	lamp := &testLamp{readErr: contracts.ErrIncompleteSchedule, status: contracts.TransportStatus{Connection: contracts.ConnectionUnknown}}
	app := newTestApplication(t, store, lamp)
	if err := app.Start(); err != nil {
		t.Fatal(err)
	}
	defer stopTestApp(t, app)

	if got := app.Liveness().Status; got != "live" {
		t.Fatalf("liveness while lamp is unavailable = %q", got)
	}
	if got := app.Readiness().Status; got != "ready" {
		t.Fatalf("readiness while lamp is unavailable = %q", got)
	}
	time.Sleep(1200 * time.Millisecond)
	after, saves := store.saved()
	if saves != 0 {
		t.Fatalf("incomplete lamp read caused %d persistence writes", saves)
	}
	if after.Config.BaseSchedule != persisted.Config.BaseSchedule || !after.ScheduleKnown {
		t.Fatal("incomplete lamp read replaced the persisted schedule")
	}
	status := app.ControllerStatus()
	if status.Lamp.Connection != contracts.ConnectionConnected || status.Output.LastAcknowledged != nil || !status.Output.Unknown {
		t.Fatalf("offline status overstated lamp/output state: %+v", status)
	}
	lamp.mu.Lock()
	setCount := len(lamp.sets)
	lamp.mu.Unlock()
	if setCount == 0 {
		t.Fatal("saved valid schedule was not reconciled after the lamp returned an incomplete read")
	}
	lamp.mu.Lock()
	last := lamp.sets[len(lamp.sets)-1]
	lamp.mu.Unlock()
	if last != (domain.Channels{10, 20, 30, 0, 0, 0}) {
		t.Fatalf("reconciler did not use the saved schedule: %v", last)
	}
}

func TestFreshInstallDoesNotSendInventedScheduleOutput(t *testing.T) {
	lamp := &testLamp{readErr: errors.New("connection refused")}
	app := newTestApplication(t, &testStore{}, lamp)
	if err := app.Start(); err != nil {
		t.Fatal(err)
	}
	defer stopTestApp(t, app)
	time.Sleep(1200 * time.Millisecond)
	status := app.ControllerStatus()
	if status.Lamp.Connection != contracts.ConnectionDisconnected || status.Output.LastAttempted != nil || !status.Output.Unknown {
		t.Fatalf("fresh offline install has unsafe status: %+v", status)
	}
	lamp.mu.Lock()
	setCount := len(lamp.sets)
	lamp.mu.Unlock()
	if setCount != 0 {
		t.Fatalf("fresh install sent %d output commands without a known schedule", setCount)
	}
}

func TestHealthProviderSnapshotsDoNotWaitForBlockedLampOperation(t *testing.T) {
	gate := make(chan struct{})
	started := make(chan struct{}, 1)
	lamp := &testLamp{readStarted: started, gate: gate, status: contracts.TransportStatus{Connection: contracts.ConnectionUnknown}}
	app := newTestApplication(t, &testStore{snap: knownSnapshot(), exists: true}, lamp)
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
		t.Fatal("lamp read did not start")
	}
	deadline := time.Now().Add(100 * time.Millisecond)
	if app.Liveness().Status != "live" || app.Readiness().Status != "ready" {
		t.Fatal("health snapshots changed during blocked lamp I/O")
	}
	_ = app.ControllerStatus()
	if time.Now().After(deadline) {
		t.Fatal("health/status snapshots blocked on lamp I/O")
	}
}

func TestExpiredTimedModeIsClearedAndPersistedOnStartup(t *testing.T) {
	snapshot := knownSnapshot()
	expired := time.Now().Add(-time.Minute)
	snapshot.Runtime.TimedMode = &domain.TimedMode{Kind: domain.ModeFeed, ExpiresAt: expired}
	store := &testStore{snap: snapshot, exists: true}
	app := newTestApplication(t, store, &testLamp{readErr: errors.New("offline")})
	if _, saves := store.saved(); saves != 1 {
		t.Fatalf("expired mode recovery save count = %d, want 1", saves)
	}
	loaded, _ := store.saved()
	if loaded.Runtime.TimedMode != nil {
		t.Fatalf("expired timed mode survived startup: %+v", loaded.Runtime.TimedMode)
	}
	if got := app.Liveness().Status; got != "not_live" {
		t.Fatalf("unstarted app liveness = %q", got)
	}
}

func TestReconcilerDiscardsSupersededQueuedOutput(t *testing.T) {
	gate := make(chan struct{})
	var release sync.Once
	started := make(chan struct{}, 1)
	lamp := &testLamp{setStarted: started, setGate: gate}
	app := newTestApplication(t, &testStore{snap: knownSnapshot(), exists: true}, lamp)
	if err := app.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		release.Do(func() { close(gate) })
		stopTestApp(t, app)
	}()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("initial output command did not start")
	}
	for _, value := range []int{50, 60} {
		body := map[string]json.RawMessage{"value": json.RawMessage(strconv.Itoa(value))}
		if _, err := app.Update(context.Background(), "master", body); err != nil {
			t.Fatal(err)
		}
	}
	release.Do(func() { close(gate) })
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		lamp.mu.Lock()
		count := len(lamp.sets)
		lamp.mu.Unlock()
		if count >= 2 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	lamp.mu.Lock()
	defer lamp.mu.Unlock()
	if len(lamp.sets) != 2 {
		t.Fatalf("sent %d outputs, expected only initial and newest output: %v", len(lamp.sets), lamp.sets)
	}
	if lamp.sets[1] != (domain.Channels{6, 12, 18, 0, 0, 0}) {
		t.Fatalf("reconciler replayed stale output instead of latest current output: %v", lamp.sets)
	}
}

func knownSnapshot() domain.Snapshot {
	snapshot := defaultSnapshot("Europe/Lisbon")
	snapshot.Config.OutputPolicy = ""
	snapshot.ScheduleKnown = true
	for i := range snapshot.Config.BaseSchedule {
		snapshot.Config.BaseSchedule[i].Channels = domain.Channels{10, 20, 30, 0, 0, 0}
	}
	return snapshot
}

func stopTestApp(t *testing.T, app *Application) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := app.Stop(ctx); err != nil {
		t.Fatal(err)
	}
}
