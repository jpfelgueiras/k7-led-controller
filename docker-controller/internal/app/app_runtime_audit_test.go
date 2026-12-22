package app

import (
	"context"
	"log/slog"
	"net"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/contracts"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/domain"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/transport"
	"github.com/bitbarista/k7-led-controller/docker-controller/tests/simulator"
)

type auditClock struct {
	mu     sync.RWMutex
	now    time.Time
	status contracts.ClockStatus
}

type liveAuditClock struct{ base, started time.Time }

func (c liveAuditClock) Now() time.Time { return c.base.Add(time.Since(c.started)) }
func (c liveAuditClock) Status() contracts.ClockStatus {
	return contracts.ClockStatus{Validity: contracts.ClockValid}
}

func (c *auditClock) Now() time.Time { c.mu.RLock(); defer c.mu.RUnlock(); return c.now }
func (c *auditClock) Status() contracts.ClockStatus {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.status
}
func (c *auditClock) setStatus(s contracts.ClockStatus) { c.mu.Lock(); c.status = s; c.mu.Unlock() }

func newAuditApp(t *testing.T, snapshot domain.Snapshot, clock *auditClock, lamp contracts.Lamp, store contracts.Store) *Application {
	t.Helper()
	if store == nil {
		store = &testStore{snap: snapshot, exists: true}
	}
	app, err := New(context.Background(), appConfig(t), Options{Lamp: lamp, Store: store, Clock: clock, ClockStatus: clock, Logger: slog.New(slog.NewTextHandler(testWriter{t}, nil))})
	if err != nil {
		t.Fatal(err)
	}
	return app
}

func TestAuditClockFaultWithholdsThenReevaluatesCurrentOutput(t *testing.T) {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	clock := &auditClock{now: now, status: contracts.ClockStatus{Validity: contracts.ClockUnknown, Fault: "not validated"}}
	app := newAuditApp(t, knownSnapshot(), clock, &testLamp{}, nil)
	if _, _, err := app.evaluateSnapshot(now); err == nil {
		t.Fatal("unknown clock produced time-dependent output")
	}
	clock.setStatus(contracts.ClockStatus{Validity: contracts.ClockValid})
	if _, _, err := app.evaluateSnapshot(now); err != nil {
		t.Fatalf("valid clock did not recover: %v", err)
	}
	app.refreshClockStatus(now)
	if got := app.Status().Validity; got != contracts.ClockValid {
		t.Fatalf("clock status = %q", got)
	}
}

func TestAuditMissingClockProviderIsVisibleUnknown(t *testing.T) {
	app, err := New(context.Background(), appConfig(t), Options{Lamp: &testLamp{}, Store: &testStore{}, Logger: slog.New(slog.NewTextHandler(testWriter{t}, nil))})
	if err != nil {
		t.Fatalf("unknown clock should not prevent local startup: %v", err)
	}
	if app.Status().Validity != contracts.ClockUnknown {
		t.Fatalf("missing clock provider status = %+v", app.Status())
	}
}

func TestHealthyProbesPreserveRampInterval(t *testing.T) {
	start := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	clock := &auditClock{now: start, status: contracts.ClockStatus{Validity: contracts.ClockValid}}
	snapshot := knownSnapshot()
	snapshot.Config.RampIntervalMinutes = 10
	snapshot.Config.BaseSchedule[11].Channels[0] = 70
	snapshot.Runtime.SmoothRampActive = true
	snapshot.Runtime.RampConsent = true
	lamp := &testLamp{state: nativePhysicalState(snapshot), readStarted: make(chan struct{}, 4), setStarted: make(chan struct{}, 4)}
	app := newAuditApp(t, snapshot, clock, lamp, nil)
	app.monotonicNow = clock.Now
	if err := app.Start(); err != nil {
		t.Fatal(err)
	}
	defer stopTestApp(t, app)
	wait := func(event <-chan struct{}) {
		t.Helper()
		select {
		case <-event:
		case <-time.After(3 * time.Second):
			t.Fatal("expected lamp operation")
		}
	}
	wait(lamp.readStarted)
	wait(lamp.setStarted)
	for _, minute := range []int{1, 10} {
		clock.mu.Lock()
		clock.now = start.Add(time.Duration(minute) * time.Minute)
		clock.mu.Unlock()
		wait(lamp.readStarted)
	}
	wait(lamp.setStarted)
	lamp.mu.Lock()
	defer lamp.mu.Unlock()
	if len(lamp.sets) != 2 || lamp.sets[0][0] != 10 || lamp.sets[1][0] != 20 {
		t.Fatalf("expected only initial and ten-minute levels, got %v", lamp.sets)
	}
}

func TestPreviewDisconnectInvalidatesLeaseAcrossReconnect(t *testing.T) {
	snapshot := knownSnapshot()
	snapshot.Config.OutputPolicy = domain.OutputManaged
	clock := &auditClock{now: time.Now(), status: contracts.ClockStatus{Validity: contracts.ClockValid}}
	app := newAuditApp(t, snapshot, clock, &testLamp{}, nil)
	state := nativePhysicalState(snapshot)
	if err := app.onLampRead(state); err != nil {
		t.Fatal(err)
	}
	lease, err := app.Preview(context.Background(), contracts.PreviewRequest{Channels: domain.Channels{5}})
	if err != nil {
		t.Fatal(err)
	}
	var queued queuedOutput
	select {
	case queued = <-app.commands:
		if queued.kind != commandPreview {
			t.Fatal("expected queued Preview")
		}
	default:
		t.Fatal("Preview was not queued")
	}
	app.recordLampError(context.DeadlineExceeded)
	status := app.ControllerStatus()
	if status.Operation.Override == "preview" || status.Operation.Fallback != "unknown" || status.Operation.Synchronization != "unknown" {
		t.Fatalf("disconnect retained Preview or claimed physical state: %+v", status.Operation)
	}
	if err := app.onLampRead(state); err != nil {
		t.Fatal(err)
	}
	if sent, err := app.dispatchLighting(queued); sent || err != nil {
		t.Fatalf("stale Preview after reconnect: sent=%v err=%v", sent, err)
	}
	if cancelled, err := app.CancelPreview(context.Background(), lease); cancelled || err != nil {
		t.Fatalf("disconnected lease was still active: cancelled=%v err=%v", cancelled, err)
	}
}

func TestAuditPreviewBoundsEligibilityAndCancellation(t *testing.T) {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	clock := &auditClock{now: now, status: contracts.ClockStatus{Validity: contracts.ClockValid}}
	lamp := &testLamp{}
	app := newAuditApp(t, knownSnapshot(), clock, lamp, nil)
	app.statusMu.Lock()
	app.lampStatus.Connection = contracts.ConnectionConnected
	app.statusMu.Unlock()
	if _, err := app.Preview(context.Background(), contracts.PreviewRequest{Channels: domain.Channels{10, 20, 30, 0, 0, 0}, DurationMS: 31000}); err == nil {
		t.Fatal("overlong Preview accepted")
	}
	lease, err := app.Preview(context.Background(), contracts.PreviewRequest{Channels: domain.Channels{10, 20, 30, 0, 0, 0}})
	if err != nil {
		t.Fatalf("eligible Preview rejected: %v", err)
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	wasCanceled, err := app.CancelPreview(cancelled, lease)
	if err != nil {
		t.Fatal(err)
	}
	if !wasCanceled {
		t.Fatal("active preview lease was not canceled")
	}
	app.mu.RLock()
	active := app.preview
	app.mu.RUnlock()
	if active != nil {
		t.Fatal("cancelled Preview remained active")
	}
	select {
	case queued := <-app.commands:
		if queued.kind == commandPreview {
			t.Fatal("cancellation queued the Preview instead of restored desired output")
		}
	case <-time.After(time.Second):
		t.Fatal("cancelled HTTP context prevented output restoration")
	}
}

type gatedAuditStore struct {
	mu      sync.Mutex
	snap    domain.Snapshot
	entered chan struct{}
	release chan struct{}
}

func (s *gatedAuditStore) Load(context.Context) (domain.Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snap, nil
}
func (s *gatedAuditStore) Save(_ context.Context, snap domain.Snapshot) error {
	s.entered <- struct{}{}
	<-s.release
	s.mu.Lock()
	s.snap = snap
	s.mu.Unlock()
	return nil
}

func TestAuditPreviewCannotRacePersistedTimedModeTransition(t *testing.T) {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	snapshot := knownSnapshot()
	store := &gatedAuditStore{snap: snapshot, entered: make(chan struct{}, 1), release: make(chan struct{})}
	clock := &auditClock{now: now, status: contracts.ClockStatus{Validity: contracts.ClockValid}}
	app, err := New(context.Background(), appConfig(t), Options{Lamp: &testLamp{}, Store: store, Clock: clock, ClockStatus: clock, Logger: slog.New(slog.NewTextHandler(testWriter{t}, nil))})
	if err != nil {
		t.Fatal(err)
	}
	app.statusMu.Lock()
	app.lampStatus.Connection = contracts.ConnectionConnected
	app.statusMu.Unlock()
	saved := make(chan error, 1)
	go func() {
		saved <- app.saveSnapshot(context.Background(), func(s *domain.Snapshot) error {
			s.Runtime.TimedMode = &domain.TimedMode{Kind: domain.ModeMaintenance, StartedAt: now, ExpiresAt: now.Add(time.Hour), Intensity: 20}
			return nil
		})
	}()
	select {
	case <-store.entered:
	case <-time.After(time.Second):
		t.Fatal("state mutation did not reach persistence")
	}
	preview := make(chan error, 1)
	go func() {
		_, e := app.Preview(context.Background(), contracts.PreviewRequest{Channels: domain.Channels{10, 20, 30, 0, 0, 0}})
		preview <- e
	}()
	close(store.release)
	if err := <-saved; err != nil {
		t.Fatal(err)
	}
	if err := <-preview; err == nil {
		t.Fatal("Preview raced a committed Maintenance transition")
	}
}

func TestAuditStaleLunarActiveIsClearedOutsideEligibility(t *testing.T) {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	snapshot := knownSnapshot()
	snapshot.Runtime.LunarActive = true
	store := &testStore{snap: snapshot, exists: true}
	clock := &auditClock{now: now, status: contracts.ClockStatus{Validity: contracts.ClockValid}}
	app := newAuditApp(t, snapshot, clock, &testLamp{}, store)
	if _, _, err := app.evaluateSnapshot(now); err != nil {
		t.Fatal(err)
	}
	loaded, _ := store.saved()
	if loaded.Runtime.LunarActive {
		t.Fatal("stale Lunar active state survived an ineligible boundary")
	}
}

func TestAuditIncompleteLampReadReconcilesSavedSchedule(t *testing.T) {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	clock := &auditClock{now: now, status: contracts.ClockStatus{Validity: contracts.ClockValid}}
	lamp := &testLamp{readErr: contracts.ErrIncompleteSchedule}
	app := newAuditApp(t, knownSnapshot(), clock, lamp, nil)
	if err := app.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if err := app.Stop(ctx); err != nil {
			t.Error(err)
		}
	}()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		lamp.mu.Lock()
		n := len(lamp.sets)
		lamp.mu.Unlock()
		if n > 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("connected incomplete response did not trigger reconciliation from the saved schedule")
}

func TestAuditProductionTransportReconcilesAfterReconnect(t *testing.T) {
	sim, err := simulator.Start(simulator.Options{Script: []simulator.Mode{simulator.DisconnectMidBody}, Mode: simulator.Success, AutoMode: true, Name: "K7Pro", Schedule: simulatorSchedule()})
	if err != nil {
		t.Fatal(err)
	}
	defer sim.Close()
	host, portText, err := net.SplitHostPort(sim.Addr())
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(portText)
	if err != nil {
		t.Fatal(err)
	}
	lamp, err := transport.New(transport.Config{Host: host, Port: port, ConnectTimeout: 250 * time.Millisecond, ReadTimeout: 500 * time.Millisecond, WriteTimeout: 250 * time.Millisecond, RetryAttempts: 1})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().Truncate(time.Second)
	clock := liveAuditClock{base: now, started: time.Now()}
	snapshot := knownSnapshot()
	snapshot.Config.Model = domain.ModelPro
	app, err := New(context.Background(), appConfig(t), Options{Lamp: lamp, Store: &testStore{snap: snapshot, exists: true}, Clock: clock, ClockStatus: clock, Logger: slog.New(slog.NewTextHandler(testWriter{t}, nil))})
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := app.Stop(ctx); err != nil {
			t.Error(err)
		}
	}()
	deadline := time.Now().Add(8 * time.Second)
	observedDisconnect := false
	for time.Now().Before(deadline) {
		status := app.ControllerStatus()
		if status.Lamp.Connection == contracts.ConnectionDisconnected {
			observedDisconnect = true
		}
		if observedDisconnect && status.Lamp.Connection == contracts.ConnectionConnected && status.Output.LastAttempted != nil {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("current output was not reconciled after successful reconnect: %+v", app.ControllerStatus())
}
