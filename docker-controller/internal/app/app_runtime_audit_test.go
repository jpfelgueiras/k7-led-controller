package app

import (
	"context"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/contracts"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/domain"
)

type auditClock struct {
	mu     sync.RWMutex
	now    time.Time
	status contracts.ClockStatus
}

func (c *auditClock) Now() time.Time { c.mu.RLock(); defer c.mu.RUnlock(); return c.now }
func (c *auditClock) Status() contracts.ClockStatus {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.status
}
func (c *auditClock) setStatus(s contracts.ClockStatus) { c.mu.Lock(); c.status = s; c.mu.Unlock() }

func newAuditApp(t *testing.T, snapshot domain.Snapshot, clock *auditClock, lamp *testLamp, store *testStore) *Application {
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
	if err := app.CancelPreview(cancelled, lease); err != nil {
		t.Fatal(err)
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
