package app

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/contracts"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/domain"
)

func TestAuditTransportWriteNeverClaimsAcknowledgement(t *testing.T) {
	clock := &auditClock{now: time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC), status: contracts.ClockStatus{Validity: contracts.ClockValid}}
	app := newAuditApp(t, knownSnapshot(), clock, &testLamp{}, nil)
	channels := domain.Channels{10, 20, 30, 0, 0, 0}
	if err := app.sendOutput(context.Background(), channels, "audit"); err != nil {
		t.Fatal(err)
	}
	status := app.ControllerStatus().Output
	if status.LastAttempted == nil || status.LastAcknowledged != nil || !status.Unknown {
		t.Fatalf("write overstated output evidence: %+v", status)
	}
}

func TestAuditModelMismatchBlocksUntilExplicitReconciliation(t *testing.T) {
	clock := &auditClock{now: time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC), status: contracts.ClockStatus{Validity: contracts.ClockValid}}
	app := newAuditApp(t, knownSnapshot(), clock, &testLamp{}, nil)
	app.statusMu.Lock()
	app.modelStatus.Detected = domain.ModelPro
	app.modelStatus.Mismatch = true
	app.modelStatus.ReconciliationRequired = true
	app.statusMu.Unlock()
	if _, _, err := app.evaluateSnapshot(clock.Now()); !errors.Is(err, ErrModelMismatch) {
		t.Fatalf("mismatch evaluation error = %v", err)
	}
	if err := app.ReconcileModel(domain.ModelPro); err != nil {
		t.Fatalf("explicit reconciliation failed: %v", err)
	}
	if _, _, err := app.evaluateSnapshot(clock.Now()); err != nil {
		t.Fatalf("reconciled model remains blocked: %v", err)
	}
}

func TestAuditPersistenceFailurePreservesSnapshotAndReadiness(t *testing.T) {
	snapshot := knownSnapshot()
	store := &testStore{snap: snapshot, exists: true}
	clock := &auditClock{now: time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC), status: contracts.ClockStatus{Validity: contracts.ClockValid}}
	app := newAuditApp(t, snapshot, clock, &testLamp{}, store)
	store.lastErr = errors.New("disk full")
	err := app.saveSnapshot(context.Background(), func(s *domain.Snapshot) error { s.Config.MasterBrightness = 42; return nil })
	if err == nil {
		t.Fatal("persistence failure was ignored")
	}
	app.mu.RLock()
	got := app.snapshot
	app.mu.RUnlock()
	if got.Config.MasterBrightness != snapshot.Config.MasterBrightness {
		t.Fatal("failed save replaced in-memory snapshot")
	}
	app.statusMu.RLock()
	persistence := app.ready.Checks.Persistence
	app.statusMu.RUnlock()
	if persistence != "failed" {
		t.Fatalf("persistence readiness = %q", persistence)
	}
}

func TestAuditHealthReadsDoNotWaitForTransport(t *testing.T) {
	clock := &auditClock{now: time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC), status: contracts.ClockStatus{Validity: contracts.ClockValid}}
	gate := make(chan struct{})
	started := make(chan struct{}, 1)
	lamp := &testLamp{setGate: gate, setStarted: started}
	app := newAuditApp(t, knownSnapshot(), clock, lamp, nil)
	go func() { _ = app.sendOutput(context.Background(), domain.Channels{1, 2, 3, 0, 0, 0}, "blocked") }()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("write did not block")
	}
	done := make(chan struct{})
	go func() { _ = app.Liveness(); _ = app.Readiness(); _ = app.ControllerStatus(); close(done) }()
	select {
	case <-done:
	case <-time.After(100 * time.Millisecond):
		close(gate)
		t.Fatal("health/status waited for blocked transport")
	}
	close(gate)
}

func TestAuditNewApplicationDefaultsToUnknownWithoutClockProvider(t *testing.T) {
	_, err := New(context.Background(), appConfig(t), Options{Lamp: &testLamp{}, Store: &testStore{}, Logger: slog.New(slog.NewTextHandler(testWriter{t}, nil))})
	if err != nil {
		t.Fatalf("app failed to assemble without optional validator: %v", err)
	}
}

func TestAuditQueuedGenerationIsCapturedAndOutputReassertionIsBounded(t *testing.T) {
	clock := &auditClock{now: time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC), status: contracts.ClockStatus{Validity: contracts.ClockValid}}
	app := newAuditApp(t, knownSnapshot(), clock, &testLamp{}, nil)
	generation := app.currentGeneration()
	channels := domain.Channels{1, 2, 3, 0, 0, 0}
	app.queueAt(generation, channels, "old")
	item := <-app.commands
	if item.generation != generation {
		t.Fatalf("queue rewrote source generation: %d != %d", item.generation, generation)
	}
	for i := 0; i < 3; i++ {
		if !app.shouldReassert(clock.Now().Add(time.Duration(i) * 6 * time.Second)) {
			t.Fatalf("bounded reassertion %d was suppressed", i)
		}
	}
	if app.shouldReassert(clock.Now().Add(20 * time.Second)) {
		t.Fatal("fourth reassertion inside minute was not bounded")
	}
}

func TestAuditExpiredTimedModeUsesMonotonicDeadlineAndInvalidStartupSuspends(t *testing.T) {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	snapshot := knownSnapshot()
	snapshot.Runtime.TimedMode = &domain.TimedMode{Kind: domain.ModeFeed, StartedAt: now.Add(-time.Hour), ExpiresAt: now.Add(-time.Minute), Intensity: 20}
	store := &testStore{snap: snapshot, exists: true}
	clock := &auditClock{now: now, status: contracts.ClockStatus{Validity: contracts.ClockUnknown}}
	app := newAuditApp(t, snapshot, clock, &testLamp{}, store)
	app.mu.RLock()
	suspended, active := app.timedSuspended, app.snapshot.Runtime.TimedMode != nil
	app.mu.RUnlock()
	if !suspended || !active {
		t.Fatal("invalid clock did not preserve and suspend timed mode")
	}
	clock.setStatus(contracts.ClockStatus{Validity: contracts.ClockValid})
	app.refreshClockStatus(now)
	if err := app.expireTimedMode(now); err != nil {
		t.Fatal(err)
	}
	loaded, _ := store.saved()
	if loaded.Runtime.TimedMode != nil {
		t.Fatal("past wall expiry did not clear on clock recovery")
	}

	future := knownSnapshot()
	future.Runtime.TimedMode = &domain.TimedMode{Kind: domain.ModeMaintenance, StartedAt: now, ExpiresAt: now.Add(time.Hour), Intensity: 20}
	store2 := &testStore{snap: future, exists: true}
	clock2 := &auditClock{now: now, status: contracts.ClockStatus{Validity: contracts.ClockValid}}
	app2 := newAuditApp(t, future, clock2, &testLamp{}, store2)
	app2.mu.Lock()
	app2.timedDeadline = time.Now().Add(-time.Second)
	app2.mu.Unlock()
	clock2.mu.Lock()
	clock2.now = now.Add(-24 * time.Hour)
	clock2.mu.Unlock()
	if err := app2.expireTimedMode(clock2.Now()); err != nil {
		t.Fatal(err)
	}
	loaded, _ = store2.saved()
	if loaded.Runtime.TimedMode != nil {
		t.Fatal("wall clock step overrode expired monotonic deadline")
	}
}

func TestAuditTimedModeSwitchResetsMonotonicDeadline(t *testing.T) {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	clock := &auditClock{now: now, status: contracts.ClockStatus{Validity: contracts.ClockValid}}
	snapshot := knownSnapshot()
	snapshot.Runtime.TimedMode = &domain.TimedMode{Kind: domain.ModeFeed, StartedAt: now, ExpiresAt: now.Add(time.Hour), Intensity: 20}
	app := newAuditApp(t, snapshot, clock, &testLamp{}, nil)
	mono := time.Unix(100, 0)
	app.monotonicNow = func() time.Time { return mono }
	if err := app.saveSnapshot(context.Background(), func(s *domain.Snapshot) error {
		s.Runtime.TimedMode = &domain.TimedMode{Kind: domain.ModeMaintenance, StartedAt: now.Add(time.Minute), ExpiresAt: now.Add(2 * time.Hour), Intensity: 30}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	app.mu.RLock()
	got := app.timedDeadline
	suspended := app.timedSuspended
	app.mu.RUnlock()
	want := mono.Add(2 * time.Hour)
	if !got.Equal(want) || suspended {
		t.Fatalf("new mode deadline=%s suspended=%v want=%s", got, suspended, want)
	}
}

func TestAuditSuccessfulReconnectResetsReassertLimiterOnce(t *testing.T) {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	clock := &auditClock{now: now, status: contracts.ClockStatus{Validity: contracts.ClockValid}}
	snapshot := knownSnapshot()
	lamp := &testLamp{}
	app := newAuditApp(t, snapshot, clock, lamp, nil)
	for i := 0; i < 3; i++ {
		if !app.shouldReassert(now.Add(time.Duration(i) * 6 * time.Second)) {
			t.Fatal("initial bounded attempt was unexpectedly suppressed")
		}
	}
	app.recordLampError(errors.New("simulated disconnect"))
	state := domain.LampSnapshot{Name: "K7", Model: snapshot.Config.Model, Schedule: snapshot.Config.BaseSchedule, AutoMode: true, ObservedAt: now}
	if err := app.onLampRead(state); err != nil {
		t.Fatal(err)
	}
	if !app.shouldReassert(now.Add(20 * time.Second)) {
		t.Fatal("successful reconnect did not get immediate reconciliation opportunity")
	}
	for i := 1; i < 3; i++ {
		if !app.shouldReassert(now.Add(time.Duration(20+i*6) * time.Second)) {
			t.Fatalf("post-reconnect attempt %d was suppressed", i+1)
		}
	}
	if err := app.onLampRead(state); err != nil {
		t.Fatal(err)
	}
	if app.shouldReassert(now.Add(40 * time.Second)) {
		t.Fatal("ordinary successful read reset the limiter and allowed a storm")
	}
}

func TestFirstCompleteReadAdoptsModelOnlyOnFreshInstall(t *testing.T) {
	for _, tc := range []struct {
		name      string
		persisted bool
		edited    bool
	}{
		{name: "fresh"},
		{name: "persisted", persisted: true},
		{name: "edited before reading", edited: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			snapshot := defaultSnapshot("Europe/Lisbon")
			store := &testStore{snap: snapshot, exists: tc.persisted}
			app := newTestApplication(t, store, &testLamp{})
			if tc.edited {
				if err := app.saveSnapshot(context.Background(), func(s *domain.Snapshot) error {
					s.Config.MasterBrightness = 85
					return nil
				}); err != nil {
					t.Fatal(err)
				}
			}
			pro := snapshot.Config.BaseSchedule
			pro[0].Channels = domain.Channels{1, 2, 3, 4, 5, 6}
			read := domain.LampSnapshot{Model: domain.ModelPro, Schedule: pro, AutoMode: true}
			if err := app.onLampRead(read); err != nil {
				t.Fatal(err)
			}
			model := app.ControllerStatus().Model
			got, _ := store.saved()
			if tc.persisted || tc.edited {
				if !model.Mismatch || !model.ReconciliationRequired || got.Config.Model != domain.ModelMini || got.ScheduleKnown || got.Config.BaseSchedule != snapshot.Config.BaseSchedule {
					t.Fatalf("existing configuration changed: model=%+v", model)
				}
			} else if model.Mismatch || model.ReconciliationRequired || model.Configured != domain.ModelPro || !got.ScheduleKnown || got.Config.BaseSchedule != pro {
				t.Fatalf("complete Pro read did not initialize fresh install: model=%+v", model)
			}
		})
	}
}
