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
	if err := app.CancelPreview(context.Background(), lease); err != nil {
		t.Fatal(err)
	}
	app.mu.RLock()
	active := app.preview
	app.mu.RUnlock()
	if active != nil {
		t.Fatal("cancelled Preview remained active")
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
