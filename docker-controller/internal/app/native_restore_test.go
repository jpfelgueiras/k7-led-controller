package app

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/contracts"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/domain"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/persistence"
)

type restoreRead struct {
	state    domain.LampSnapshot
	useState bool
	err      error
}

type restoreWrite struct {
	schedule domain.Schedule
	manual   domain.Channels
	mode     contracts.LampMode
	at       time.Time
}

type nativeRestoreLamp struct {
	*testLamp
	reads        []restoreRead
	readCalls    int
	writes       []restoreWrite
	applyWrite   bool
	writeErr     error
	writeGate    <-chan struct{}
	writeStarted chan struct{}
}

func newNativeRestoreLamp(state domain.LampSnapshot) *nativeRestoreLamp {
	return &nativeRestoreLamp{testLamp: &testLamp{state: state}, applyWrite: true}
}

func (l *nativeRestoreLamp) ReadState(ctx context.Context) (domain.LampSnapshot, error) {
	if err := ctx.Err(); err != nil {
		return domain.LampSnapshot{}, err
	}
	l.mu.Lock()
	index := l.readCalls
	l.readCalls++
	state := l.state
	var result restoreRead
	if index < len(l.reads) {
		result = l.reads[index]
		if result.useState {
			state = result.state
		}
	}
	l.mu.Unlock()
	if result.err != nil {
		return domain.LampSnapshot{}, result.err
	}
	return state, nil
}

func (l *nativeRestoreLamp) PushSchedule(ctx context.Context, schedule domain.Schedule, manual domain.Channels, mode contracts.LampMode, at time.Time) error {
	l.mu.Lock()
	l.writes = append(l.writes, restoreWrite{schedule: schedule, manual: manual, mode: mode, at: at})
	gate, started, apply, writeErr := l.writeGate, l.writeStarted, l.applyWrite, l.writeErr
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
	if apply {
		l.mu.Lock()
		l.state.AutoMode = mode == contracts.LampAuto
		l.state.Schedule = schedule
		l.state.Manual = manual
		l.state.ObservedAt = at
		l.mu.Unlock()
	}
	return writeErr
}

func (l *nativeRestoreLamp) snapshot() (domain.LampSnapshot, int, int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.state, l.readCalls, len(l.writes)
}

func (l *nativeRestoreLamp) lastWrite() (restoreWrite, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.writes) == 0 {
		return restoreWrite{}, false
	}
	return l.writes[len(l.writes)-1], true
}

func nativePhysicalState(snapshot domain.Snapshot) domain.LampSnapshot {
	return domain.LampSnapshot{
		Model: snapshot.Config.Model, AutoMode: true,
		Schedule: snapshot.Config.BaseSchedule, Manual: snapshot.ManualChannels,
		ObservedAt: time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC),
	}
}

func nativeRestoreTarget(snapshot domain.Snapshot) domain.NativeRestoreTarget {
	return domain.NativeRestoreTarget{
		Model: snapshot.Config.Model, Schedule: snapshot.Config.BaseSchedule,
		Manual: snapshot.ManualChannels,
	}
}

func pendingRestoreSnapshot() domain.Snapshot {
	snapshot := knownSnapshot()
	target := nativeRestoreTarget(snapshot)
	snapshot.Config.OutputPolicy = domain.OutputNative
	snapshot.Runtime.ManualOutput = nil
	snapshot.Runtime.NativeRestorePending = true
	snapshot.Runtime.NativeRestoreTarget = &target
	return snapshot
}

func independentManualRestoreSnapshot() (domain.Snapshot, domain.NativeRestoreTarget, domain.LampSnapshot) {
	snapshot := knownSnapshot()
	snapshot.Config.Model = domain.ModelPro
	snapshot.Config.OutputPolicy = domain.OutputNative
	snapshot.ManualChannels = domain.Channels{1, 10, 10, 6, 10, 1}
	target := nativeRestoreTarget(snapshot)
	target.Manual = domain.Channels{50, 50, 50, 50, 50, 50}
	snapshot.Runtime.NativeRestorePending = true
	snapshot.Runtime.NativeRestoreTarget = &target
	physical := nativePhysicalState(snapshot)
	physical.AutoMode = false
	physical.Manual = domain.Channels{15, 45, 45, 35, 45, 10}
	return snapshot, target, physical
}

func alteredPhysicalState(snapshot domain.Snapshot) domain.LampSnapshot {
	state := nativePhysicalState(snapshot)
	state.AutoMode = false
	state.Schedule[0].Channels[0]--
	state.Manual[0] = 4
	return state
}

func newRestoreTestApp(t *testing.T, snapshot domain.Snapshot, clock *auditClock, lamp *nativeRestoreLamp, store contracts.Store) *Application {
	t.Helper()
	if store == nil {
		store = &testStore{snap: snapshot, exists: true}
	}
	return newAuditApp(t, snapshot, clock, lamp, store)
}

func startRestoreTestApp(t *testing.T, app *Application) {
	t.Helper()
	if err := app.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { stopTestApp(t, app) })
}

func restoreRequestBody(t *testing.T, target domain.NativeRestoreTarget, physical domain.LampSnapshot) map[string]json.RawMessage {
	t.Helper()
	targetDigest := lampScheduleData(target.Model, true, target.Schedule, target.Manual).digest()
	physicalDigest := lampScheduleData(physical.Model, physical.AutoMode, physical.Schedule, physical.Manual).digest()
	values := map[string]any{
		"restore_target_digest":   targetDigest,
		"physical_digest":         physicalDigest,
		"confirm_utc_clock_write": true,
	}
	body := make(map[string]json.RawMessage, len(values))
	for key, value := range values {
		data, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		body[key] = data
	}
	return body
}

func callNativeRestore(t *testing.T, app *Application, target domain.NativeRestoreTarget, physical domain.LampSnapshot) (map[string]any, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	result, err := app.Command(ctx, "lamp.restore.native", restoreRequestBody(t, target, physical))
	if err != nil {
		return nil, err
	}
	values, ok := result.(map[string]any)
	if !ok {
		t.Fatalf("restoration result has type %T", result)
	}
	return values, nil
}

func assertRestorationPending(t *testing.T, app *Application, store *testStore) {
	t.Helper()
	snapshot, _ := store.saved()
	if !snapshot.Runtime.NativeRestorePending {
		t.Fatal("persisted restoration state is not pending")
	}
	status := app.ControllerStatus().Operation
	if status == nil || status.Restoration != "restoration_pending" {
		t.Fatalf("restoration is not visibly pending: %+v", status)
	}
}

func TestNativeRestoreTargetCapturedAndPersistsAcrossRestart(t *testing.T) {
	snapshot := knownSnapshot()
	snapshot.Config.OutputPolicy = domain.OutputNative
	physical := nativePhysicalState(snapshot)
	lamp := newNativeRestoreLamp(physical)
	store := persistence.NewFileStore(filepath.Join(t.TempDir(), "state.json"))
	if err := store.Save(context.Background(), snapshot); err != nil {
		t.Fatalf("seed file-backed snapshot: %v", err)
	}
	clock := &auditClock{now: time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC), status: contracts.ClockStatus{Validity: contracts.ClockValid}}
	app := newRestoreTestApp(t, snapshot, clock, lamp, store)
	if err := app.changeOutputPolicy(context.Background(), domain.OutputManaged); err != nil {
		t.Fatalf("enable managed output from verified native baseline: %v", err)
	}
	saved, err := store.Load(context.Background())
	if err != nil {
		t.Fatalf("load captured target from persistent store: %v", err)
	}
	if saved.Runtime.NativeRestoreTarget == nil || *saved.Runtime.NativeRestoreTarget != nativeRestoreTarget(snapshot) {
		t.Fatalf("saved restore target did not preserve physical baseline: %+v", saved.Runtime.NativeRestoreTarget)
	}
	if _, _, writes := lamp.snapshot(); writes != 0 {
		t.Fatalf("capturing native baseline sent %d lamp writes", writes)
	}

	restarted := newRestoreTestApp(t, snapshot, clock, lamp, store)
	restarted.mu.RLock()
	target := restarted.snapshot.Runtime.NativeRestoreTarget
	policy := restarted.snapshot.Config.OutputPolicy
	restarted.mu.RUnlock()
	if target == nil || *target != nativeRestoreTarget(snapshot) || policy != domain.OutputManaged {
		t.Fatalf("restoration target did not survive application restart: target=%+v policy=%q", target, policy)
	}
	if err := restarted.changeOutputPolicy(context.Background(), domain.OutputNative); err != nil {
		t.Fatalf("return local policy to native: %v", err)
	}
	saved, err = store.Load(context.Background())
	if err != nil {
		t.Fatalf("load pending state after restart: %v", err)
	}
	if !saved.Runtime.NativeRestorePending || saved.Runtime.ManualOutput != nil {
		t.Fatalf("native policy transition did not leave physical restoration pending: %+v", saved.Runtime)
	}
}

func TestNativeRestoreSkipsALLSetWhenFreshReadAlreadyMatches(t *testing.T) {
	snapshot := pendingRestoreSnapshot()
	physical := nativePhysicalState(snapshot)
	target := nativeRestoreTarget(snapshot)
	lamp := newNativeRestoreLamp(physical)
	store := &testStore{snap: snapshot, exists: true}
	clock := &auditClock{now: time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC), status: contracts.ClockStatus{Validity: contracts.ClockValid}}
	app := newRestoreTestApp(t, snapshot, clock, lamp, store)
	startRestoreTestApp(t, app)
	result, err := callNativeRestore(t, app, target, physical)
	if err != nil {
		t.Fatalf("clear pending state after exact physical readback: %v", err)
	}
	_, reads, writes := lamp.snapshot()
	if reads != 1 || writes != 0 || result["all_set_attempted"] != false {
		t.Fatalf("exact readback should skip ALL_SET (reads=%d writes=%d result=%v)", reads, writes, result)
	}
	saved, _ := store.saved()
	if saved.Runtime.NativeRestorePending || saved.Runtime.NativeRestoreTarget != nil {
		t.Fatalf("verified restoration state was not cleared: %+v", saved.Runtime)
	}
}

func TestNativeRestoreUsesFreshUTCAndVerifiesAllValues(t *testing.T) {
	snapshot := pendingRestoreSnapshot()
	physical := alteredPhysicalState(snapshot)
	target := nativeRestoreTarget(snapshot)
	lamp := newNativeRestoreLamp(physical)
	localTime := time.Date(2026, 12, 14, 13, 30, 0, 0, time.FixedZone("test +0100", 3600))
	clock := &auditClock{now: localTime, status: contracts.ClockStatus{Validity: contracts.ClockValid}}
	store := &testStore{snap: snapshot, exists: true}
	app := newRestoreTestApp(t, snapshot, clock, lamp, store)
	startRestoreTestApp(t, app)
	result, err := callNativeRestore(t, app, target, physical)
	if err != nil {
		t.Fatalf("restore native Auto: %v", err)
	}
	state, reads, writes := lamp.snapshot()
	if reads != 2 || writes != 1 || result["all_set_attempted"] != true || result["verified"] != true {
		t.Fatalf("restore did not perform one write and pre/post readback: reads=%d writes=%d result=%v", reads, writes, result)
	}
	write, ok := lamp.lastWrite()
	if !ok {
		t.Fatal("ALL_SET payload was not recorded")
	}
	if write.mode != contracts.LampAuto || write.schedule != target.Schedule || write.manual != target.Manual {
		t.Fatalf("ALL_SET payload differs from original native target: %+v", write)
	}
	if !write.at.Equal(localTime.UTC()) || write.at.Location() != time.UTC {
		t.Fatalf("ALL_SET clock is not fresh UTC: got %s want %s", write.at, localTime.UTC())
	}
	if state.Model != target.Model || !state.AutoMode || state.Schedule != target.Schedule || state.Manual != target.Manual {
		t.Fatalf("physical readback differs from original native target: %+v", state)
	}
	saved, _ := store.saved()
	if saved.Runtime.NativeRestorePending || app.ControllerStatus().Operation.PhysicalMode != contracts.LampAuto {
		t.Fatalf("verified Auto restoration left pending/local status incorrect: %+v %+v", saved.Runtime, app.ControllerStatus().Operation)
	}
}

func TestNativeRestorePreservesIndependentManualPreferencesAcrossRestart(t *testing.T) {
	var (
		savedManual    = domain.Channels{1, 10, 10, 6, 10, 1}
		physicalManual = domain.Channels{15, 45, 45, 35, 45, 10}
		targetManual   = domain.Channels{50, 50, 50, 50, 50, 50}
	)
	snapshot := knownSnapshot()
	snapshot.Config.Model = domain.ModelPro
	snapshot.Config.OutputPolicy = domain.OutputNative
	snapshot.ManualChannels = savedManual
	baseline := nativePhysicalState(snapshot)
	baseline.Manual = targetManual
	lamp := newNativeRestoreLamp(baseline)
	lamp.mu.Lock()
	lamp.status.Connection = contracts.ConnectionConnected
	lamp.mu.Unlock()
	store := persistence.NewFileStore(filepath.Join(t.TempDir(), "state.json"))
	if err := store.Save(context.Background(), snapshot); err != nil {
		t.Fatalf("seed file-backed snapshot: %v", err)
	}
	clock := &auditClock{now: time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC), status: contracts.ClockStatus{Validity: contracts.ClockValid}}
	app := newRestoreTestApp(t, snapshot, clock, lamp, store)

	if err := app.changeOutputPolicy(context.Background(), domain.OutputManaged); err != nil {
		t.Fatalf("enable managed output with independent manual preferences: %v", err)
	}
	managed, err := store.Load(context.Background())
	if err != nil {
		t.Fatalf("load managed snapshot: %v", err)
	}
	if managed.ManualChannels != savedManual || managed.Runtime.NativeRestoreTarget == nil || managed.Runtime.NativeRestoreTarget.Manual != targetManual {
		t.Fatalf("native baseline capture changed preferences or target: saved=%v target=%+v", managed.ManualChannels, managed.Runtime.NativeRestoreTarget)
	}
	if _, err := app.Command(context.Background(), "ramp.start", nil); err != nil {
		t.Fatalf("start simulated Smooth Ramp: %v", err)
	}
	active, err := store.Load(context.Background())
	if err != nil {
		t.Fatalf("load active Smooth Ramp snapshot: %v", err)
	}
	if !active.Runtime.SmoothRampActive {
		t.Fatal("Smooth Ramp was not active before the supervised stop step")
	}

	// The fake lamp represents Smooth Ramp's observed Manual output. No command
	// is sent by this state change; it models the exact pre-restoration readback.
	physical := nativePhysicalState(snapshot)
	physical.AutoMode = false
	physical.Manual = physicalManual
	lamp.mu.Lock()
	lamp.state = physical
	lamp.mu.Unlock()
	app.setPhysicalReadback(physical)
	if _, err := app.Command(context.Background(), "ramp.stop", nil); err != nil {
		t.Fatalf("stop Smooth Ramp through the supported workflow: %v", err)
	}
	stopped, err := store.Load(context.Background())
	if err != nil {
		t.Fatalf("load stopped Smooth Ramp snapshot: %v", err)
	}
	if stopped.Runtime.SmoothRampActive {
		t.Fatal("Smooth Ramp remained active after its supported stop command")
	}
	if err := app.changeOutputPolicy(context.Background(), domain.OutputNative); err != nil {
		t.Fatalf("enter pending native restoration with independent manual preferences: %v", err)
	}
	pending, err := store.Load(context.Background())
	if err != nil {
		t.Fatalf("load pending native restoration snapshot: %v", err)
	}
	if !pending.Runtime.NativeRestorePending || pending.Runtime.NativeRestoreTarget == nil ||
		pending.ManualChannels != savedManual || pending.Runtime.NativeRestoreTarget.Manual != targetManual {
		t.Fatalf("pending restoration did not preserve independent state: %+v", pending)
	}

	// A process restart must retain both the pending target and saved settings.
	restarted := newRestoreTestApp(t, snapshot, clock, lamp, store)
	startRestoreTestApp(t, restarted)
	result, err := callNativeRestore(t, restarted, *pending.Runtime.NativeRestoreTarget, physical)
	if err != nil {
		t.Fatalf("restore native Auto after restart: %v", err)
	}
	state, _, writes := lamp.snapshot()
	if writes != 1 || result["all_set_attempted"] != true || result["verified"] != true {
		t.Fatalf("guarded restoration did not perform one verified write: writes=%d result=%v", writes, result)
	}
	write, ok := lamp.lastWrite()
	if !ok || write.mode != contracts.LampAuto || write.schedule != pending.Runtime.NativeRestoreTarget.Schedule ||
		write.manual != targetManual || !write.at.Equal(clock.Now().UTC()) || write.at.Location() != time.UTC {
		t.Fatalf("restoration write did not publish the exact target with fresh UTC fields: %+v", write)
	}
	if state.Model != domain.ModelPro || !state.AutoMode || state.Schedule != pending.Runtime.NativeRestoreTarget.Schedule || state.Manual != targetManual {
		t.Fatalf("physical state does not match preserved native baseline: %+v", state)
	}
	completed, err := store.Load(context.Background())
	if err != nil {
		t.Fatalf("load completed native restoration snapshot: %v", err)
	}
	if completed.Runtime.NativeRestorePending || completed.Runtime.NativeRestoreTarget != nil {
		t.Fatalf("pending restoration was not cleared after complete readback: %+v", completed.Runtime)
	}
	if completed.ManualChannels != savedManual {
		t.Fatalf("native restoration overwrote saved manual preferences: got=%v want=%v", completed.ManualChannels, savedManual)
	}
	operation := restarted.ControllerStatus().Operation
	if operation == nil || operation.PhysicalMode != contracts.LampAuto || operation.Synchronization != "matches" || operation.Restoration != "none" {
		restarted.mu.RLock()
		stale, scheduleKnown := restarted.physicalStale, restarted.snapshot.ScheduleKnown
		restarted.mu.RUnlock()
		t.Fatalf("post-restoration status conflates preferences with physical state: %+v stale=%v schedule_known=%v", operation, stale, scheduleKnown)
	}
}

func TestNativeRestoreRejectsStaleReadAndUntrustedClock(t *testing.T) {
	snapshot, target, localPhysical := independentManualRestoreSnapshot()
	clock := &auditClock{now: time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC), status: contracts.ClockStatus{Validity: contracts.ClockUnknown, Fault: "time not validated"}}

	t.Run("changed physical revision", func(t *testing.T) {
		lamp := newNativeRestoreLamp(localPhysical)
		changed := localPhysical
		changed.Manual[0]++
		lamp.reads = []restoreRead{{state: changed, useState: true}}
		store := &testStore{snap: snapshot, exists: true}
		app := newRestoreTestApp(t, snapshot, clock, lamp, store)
		startRestoreTestApp(t, app)
		_, err := callNativeRestore(t, app, target, localPhysical)
		if err == nil {
			t.Fatal("changed physical revision was accepted")
		}
		_, reads, writes := lamp.snapshot()
		if reads != 1 || writes != 0 {
			t.Fatalf("stale revision must stop before ALL_SET (reads=%d writes=%d)", reads, writes)
		}
		assertRestorationPending(t, app, store)
	})
	t.Run("failed fresh read", func(t *testing.T) {
		lamp := newNativeRestoreLamp(localPhysical)
		lamp.reads = []restoreRead{{err: errors.New("lamp offline")}}
		store := &testStore{snap: snapshot, exists: true}
		validClock := &auditClock{now: clock.now, status: contracts.ClockStatus{Validity: contracts.ClockValid}}
		app := newRestoreTestApp(t, snapshot, validClock, lamp, store)
		startRestoreTestApp(t, app)
		_, err := callNativeRestore(t, app, target, localPhysical)
		if err == nil {
			t.Fatal("restore proceeded without a fresh physical configuration read")
		}
		_, reads, writes := lamp.snapshot()
		if reads != 1 || writes != 0 {
			t.Fatalf("failed fresh read must prevent ALL_SET (reads=%d writes=%d)", reads, writes)
		}
		assertRestorationPending(t, app, store)
	})

	t.Run("untrusted host clock", func(t *testing.T) {
		lamp := newNativeRestoreLamp(localPhysical)
		store := &testStore{snap: snapshot, exists: true}
		app := newRestoreTestApp(t, snapshot, clock, lamp, store)
		startRestoreTestApp(t, app)
		_, err := callNativeRestore(t, app, target, localPhysical)
		if err == nil || !containsRestoreError(err, "clock is untrusted") {
			t.Fatalf("untrusted clock did not block restoration: %v", err)
		}
		_, reads, writes := lamp.snapshot()
		if reads != 1 || writes != 0 {
			t.Fatalf("untrusted clock must block ALL_SET (reads=%d writes=%d)", reads, writes)
		}
		assertRestorationPending(t, app, store)
	})
}

func TestNativeRestorePreservesTargetAndScheduleConflictGuardsWithIndependentPreferences(t *testing.T) {
	snapshot, target, physical := independentManualRestoreSnapshot()
	t.Run("corrupted target digest", func(t *testing.T) {
		corrupt := snapshot
		changedTarget := target
		changedTarget.Manual[0]--
		corrupt.Runtime.NativeRestoreTarget = &changedTarget
		lamp := newNativeRestoreLamp(physical)
		store := &testStore{snap: corrupt, exists: true}
		clock := &auditClock{now: time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC), status: contracts.ClockStatus{Validity: contracts.ClockValid}}
		app := newRestoreTestApp(t, corrupt, clock, lamp, store)
		startRestoreTestApp(t, app)
		_, err := callNativeRestore(t, app, target, physical)
		if err == nil || !containsRestoreError(err, "target changed") {
			t.Fatalf("corrupted restoration target was not rejected: %v", err)
		}
		_, _, writes := lamp.snapshot()
		if writes != 0 {
			t.Fatalf("corrupted target sent %d ALL_SET writes", writes)
		}
		assertRestorationPending(t, app, store)
	})

	t.Run("saved schedule conflict", func(t *testing.T) {
		conflict := snapshot
		conflict.Config.BaseSchedule[0].Channels[0]++
		if err := conflict.Validate(); err == nil {
			t.Fatal("pending target accepted a changed saved schedule")
		}
	})

	t.Run("managed to native policy transition", func(t *testing.T) {
		managed := knownSnapshot()
		managed.Config.Model = domain.ModelPro
		managed.Config.OutputPolicy = domain.OutputManaged
		managed.ManualChannels = snapshot.ManualChannels
		managedTarget := nativeRestoreTarget(managed)
		managedTarget.Manual = target.Manual
		managed.Runtime.NativeRestoreTarget = &managedTarget
		lamp := newNativeRestoreLamp(nativePhysicalState(managed))
		app := newRestoreTestApp(t, managed, &auditClock{now: time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC), status: contracts.ClockStatus{Validity: contracts.ClockValid}}, lamp, nil)
		app.mu.Lock()
		app.snapshot.Config.BaseSchedule[0].Channels[0]++
		app.mu.Unlock()
		if err := app.changeOutputPolicy(context.Background(), domain.OutputNative); err == nil || !strings.Contains(err.Error(), "schedule changed") {
			t.Fatalf("schedule conflict was not preserved: %v", err)
		}
	})
}

func TestNativeRestoreRefusesWhileManagedEffectIsActive(t *testing.T) {
	snapshot := pendingRestoreSnapshot()
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	snapshot.Runtime.TimedMode = &domain.TimedMode{Kind: domain.ModeFeed, StartedAt: now.Add(-time.Second), ExpiresAt: now.Add(time.Minute), Intensity: 2}
	target := nativeRestoreTarget(snapshot)
	physical := alteredPhysicalState(snapshot)
	lamp := newNativeRestoreLamp(physical)
	store := &testStore{snap: snapshot, exists: true}
	clock := &auditClock{now: now, status: contracts.ClockStatus{Validity: contracts.ClockValid}}
	app := newRestoreTestApp(t, snapshot, clock, lamp, store)
	startRestoreTestApp(t, app)
	_, err := callNativeRestore(t, app, target, physical)
	if err == nil || !containsRestoreError(err, "active effect") {
		t.Fatalf("restoration was not blocked by active Feed: %v", err)
	}
	_, _, writes := lamp.snapshot()
	if writes != 0 {
		t.Fatalf("active effect restoration attempt sent %d ALL_SET writes", writes)
	}
	assertRestorationPending(t, app, store)
}

func TestNativeRestoreRequiresExactReadback(t *testing.T) {
	snapshot, target, preWrite := independentManualRestoreSnapshot()
	base := nativePhysicalState(snapshot)
	base.Manual = target.Manual
	cases := []struct {
		name   string
		mutate func(*domain.LampSnapshot)
	}{
		{name: "model", mutate: func(s *domain.LampSnapshot) { s.Model = domain.ModelMini }},
		{name: "mode", mutate: func(s *domain.LampSnapshot) { s.AutoMode = false }},
		{name: "schedule", mutate: func(s *domain.LampSnapshot) { s.Schedule[3].Channels[0]++ }},
		{name: "manual registers", mutate: func(s *domain.LampSnapshot) { s.Manual[0]++ }},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			postWrite := base
			test.mutate(&postWrite)
			lamp := newNativeRestoreLamp(preWrite)
			lamp.reads = []restoreRead{{state: preWrite, useState: true}, {state: postWrite, useState: true}}
			store := &testStore{snap: snapshot, exists: true}
			clock := &auditClock{now: time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC), status: contracts.ClockStatus{Validity: contracts.ClockValid}}
			app := newRestoreTestApp(t, snapshot, clock, lamp, store)
			startRestoreTestApp(t, app)
			_, err := callNativeRestore(t, app, target, preWrite)
			if err == nil {
				t.Fatal("inexact physical readback was reported as restored")
			}
			_, reads, writes := lamp.snapshot()
			if reads != 2 || writes != 1 {
				t.Fatalf("expected one ALL_SET bracketed by reads (reads=%d writes=%d)", reads, writes)
			}
			assertRestorationPending(t, app, store)
		})
	}
}

func TestNativeRestoreUncertainWriteStaysPendingAndExplicitRetrySkipsWrite(t *testing.T) {
	snapshot, target, preWrite := independentManualRestoreSnapshot()
	lamp := newNativeRestoreLamp(preWrite)
	lamp.reads = []restoreRead{{state: preWrite, useState: true}, {err: contracts.ErrIncompleteSchedule}}
	store := &testStore{snap: snapshot, exists: true}
	clock := &auditClock{now: time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC), status: contracts.ClockStatus{Validity: contracts.ClockValid}}
	app := newRestoreTestApp(t, snapshot, clock, lamp, store)
	startRestoreTestApp(t, app)
	if _, err := callNativeRestore(t, app, target, preWrite); err == nil {
		t.Fatal("incomplete post-write readback was reported as restored")
	}
	assertRestorationPending(t, app, store)
	physicalNow, _, writes := lamp.snapshot()
	if writes != 1 || lampScheduleData(physicalNow.Model, physicalNow.AutoMode, physicalNow.Schedule, physicalNow.Manual) != lampScheduleData(target.Model, true, target.Schedule, target.Manual) {
		t.Fatal("test did not leave a physically restored but uncertain first attempt")
	}
	result, err := callNativeRestore(t, app, target, physicalNow)
	if err != nil {
		t.Fatalf("explicit retry should read and confirm the already-restored lamp: %v", err)
	}
	_, reads, writes := lamp.snapshot()
	if reads != 3 || writes != 1 || result["all_set_attempted"] != false {
		t.Fatalf("explicit retry should pre-read and skip another ALL_SET (reads=%d writes=%d result=%v)", reads, writes, result)
	}
	saved, _ := store.saved()
	if saved.Runtime.NativeRestorePending || saved.ManualChannels != snapshot.ManualChannels {
		t.Fatalf("verified retry did not clear pending state while preserving preferences: pending=%v manual=%v", saved.Runtime.NativeRestorePending, saved.ManualChannels)
	}
}

func TestUnverifiedRestoreSurvivesRestartWithoutAutomaticRetry(t *testing.T) {
	snapshot := pendingRestoreSnapshot()
	target := nativeRestoreTarget(snapshot)
	physical := alteredPhysicalState(snapshot)
	lamp := newNativeRestoreLamp(physical)
	lamp.applyWrite = false
	lamp.reads = []restoreRead{{}, {err: context.DeadlineExceeded}}
	store := persistence.NewFileStore(filepath.Join(t.TempDir(), "state.json"))
	if err := store.Save(context.Background(), snapshot); err != nil {
		t.Fatal(err)
	}
	clock := &auditClock{now: time.Now(), status: contracts.ClockStatus{Validity: contracts.ClockValid}}
	app := newRestoreTestApp(t, snapshot, clock, lamp, store)
	if err := app.Start(); err != nil {
		t.Fatal(err)
	}
	_, err := callNativeRestore(t, app, target, physical)
	stopTestApp(t, app)
	if err == nil {
		t.Fatal("restore succeeded without post-write readback")
	}
	if _, _, writes := lamp.snapshot(); writes != 1 {
		t.Fatalf("expected one attempt through shutdown, got %d", writes)
	}

	lamp.applyWrite = true
	restarted := newRestoreTestApp(t, snapshot, clock, lamp, store)
	startRestoreTestApp(t, restarted)
	if err := restarted.onLampRead(physical); err != nil {
		t.Fatal(err)
	}
	if status := restarted.ControllerStatus(); status.Operation.Restoration != "restoration_pending" {
		t.Fatalf("restart lost uncertain restoration: %+v", status.Operation)
	}
	if err := restarted.changeOutputPolicy(context.Background(), domain.OutputManaged); err == nil {
		t.Fatal("restart allowed managed output before restoration")
	}
	if _, err := callNativeRestore(t, restarted, target, physical); err != nil {
		t.Fatalf("freshly confirmed restore failed: %v", err)
	}
	if _, _, writes := lamp.snapshot(); writes != 2 {
		t.Fatalf("expected only the two explicitly confirmed attempts, got %d", writes)
	}
}

func TestNativeRestoreCanVerifySuccessAfterWriteError(t *testing.T) {
	snapshot := pendingRestoreSnapshot()
	physical := alteredPhysicalState(snapshot)
	target := nativeRestoreTarget(snapshot)
	lamp := newNativeRestoreLamp(physical)
	lamp.writeErr = errors.New("transport outcome uncertain")
	store := &testStore{snap: snapshot, exists: true}
	clock := &auditClock{now: time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC), status: contracts.ClockStatus{Validity: contracts.ClockValid}}
	app := newRestoreTestApp(t, snapshot, clock, lamp, store)
	startRestoreTestApp(t, app)
	result, err := callNativeRestore(t, app, target, physical)
	if err != nil || result["verified"] != true {
		t.Fatalf("READ_ALL exact match should establish success independently of write acknowledgement: result=%v err=%v", result, err)
	}
	if _, _, writes := lamp.snapshot(); writes != 1 {
		t.Fatalf("uncertain write should not be retried automatically: writes=%d", writes)
	}
	saved, _ := store.saved()
	if saved.Runtime.NativeRestorePending {
		t.Fatal("verified physical state should clear pending despite transport error")
	}
}

func TestNativeRestorePersistenceFailureRemainsPending(t *testing.T) {
	snapshot := pendingRestoreSnapshot()
	physical := alteredPhysicalState(snapshot)
	target := nativeRestoreTarget(snapshot)
	lamp := newNativeRestoreLamp(physical)
	store := &testStore{snap: snapshot, exists: true, lastErr: errors.New("disk write failed")}
	clock := &auditClock{now: time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC), status: contracts.ClockStatus{Validity: contracts.ClockValid}}
	app := newRestoreTestApp(t, snapshot, clock, lamp, store)
	startRestoreTestApp(t, app)
	if _, err := callNativeRestore(t, app, target, physical); err == nil {
		t.Fatal("failed pending-state persistence was reported as successful restoration")
	}
	assertRestorationPending(t, app, store)
	_, _, writes := lamp.snapshot()
	if writes != 1 {
		t.Fatalf("persistence failure triggered extra ALL_SET writes: %d", writes)
	}
}

func TestNativeRestoreSerializesAndDropsManagedLightingCommand(t *testing.T) {
	snapshot := pendingRestoreSnapshot()
	physical := alteredPhysicalState(snapshot)
	target := nativeRestoreTarget(snapshot)
	gate := make(chan struct{})
	started := make(chan struct{}, 1)
	lamp := newNativeRestoreLamp(physical)
	lamp.writeGate, lamp.writeStarted = gate, started
	store := &testStore{snap: snapshot, exists: true}
	clock := &auditClock{now: time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC), status: contracts.ClockStatus{Validity: contracts.ClockValid}}
	app := newRestoreTestApp(t, snapshot, clock, lamp, store)
	startRestoreTestApp(t, app)
	restored := make(chan error, 1)
	go func() {
		_, err := callNativeRestore(t, app, target, physical)
		restored <- err
	}()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("guarded ALL_SET did not start")
	}
	app.commands <- queuedOutput{generation: app.currentGeneration(), kind: commandReconcile, channels: domain.Channels{1, 0, 0, 0, 0, 0}}
	close(gate)
	if err := <-restored; err != nil {
		t.Fatalf("guarded restoration failed: %v", err)
	}
	barrier := make(chan struct{})
	app.commands <- queuedOutput{kind: commandScheduleWrite, done: make(chan error, 1), scheduleWrite: func(context.Context, uint64) error {
		close(barrier)
		return nil
	}}
	select {
	case <-barrier:
	case <-time.After(time.Second):
		t.Fatal("lamp command queue did not pass the barrier")
	}
	lamp.mu.Lock()
	manualWrites := len(lamp.sets)
	lamp.mu.Unlock()
	if manualWrites != 0 {
		t.Fatalf("queued managed lighting command interfered with native restoration: SetManual calls=%d", manualWrites)
	}
}

func TestNativeRestoreMalformedConfirmationDoesNotQueueCommand(t *testing.T) {
	snapshot := pendingRestoreSnapshot()
	physical := nativePhysicalState(snapshot)
	target := nativeRestoreTarget(snapshot)
	lamp := newNativeRestoreLamp(physical)
	clock := &auditClock{now: time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC), status: contracts.ClockStatus{Validity: contracts.ClockValid}}
	app := newRestoreTestApp(t, snapshot, clock, lamp, &testStore{snap: snapshot, exists: true})
	startRestoreTestApp(t, app)
	body := restoreRequestBody(t, target, physical)
	body["confirm_utc_clock_write"] = json.RawMessage(`false`)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if _, err := app.Command(ctx, "lamp.restore.native", body); err == nil {
		t.Fatal("restore without explicit ALL_SET/UTC confirmation was accepted")
	}
	_, reads, writes := lamp.snapshot()
	if reads != 0 || writes != 0 {
		t.Fatalf("malformed confirmation reached lamp: reads=%d writes=%d", reads, writes)
	}
}

func TestNativeRestorePendingBlocksManagedOutputAndNativeOutputDispatch(t *testing.T) {
	snapshot := pendingRestoreSnapshot()
	physical := nativePhysicalState(snapshot)
	lamp := newNativeRestoreLamp(physical)
	store := &testStore{snap: snapshot, exists: true}
	clock := &auditClock{now: time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC), status: contracts.ClockStatus{Validity: contracts.ClockValid}}
	app := newRestoreTestApp(t, snapshot, clock, lamp, store)
	if err := app.changeOutputPolicy(context.Background(), domain.OutputManaged); err == nil {
		t.Fatal("controller-managed output was enabled while physical restoration remained pending")
	}
	if err := app.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { stopTestApp(t, app) })
	app.schedulePush()
	app.commands <- queuedOutput{generation: app.currentGeneration(), kind: commandReconcile, channels: domain.Channels{1, 0, 0, 0, 0, 0}}
	barrier := make(chan struct{})
	app.commands <- queuedOutput{kind: commandScheduleWrite, done: make(chan error, 1), scheduleWrite: func(context.Context, uint64) error {
		close(barrier)
		return nil
	}}
	select {
	case <-barrier:
	case <-time.After(time.Second):
		t.Fatal("native-first queue did not pass the barrier")
	}
	lamp.mu.Lock()
	manualWrites, scheduleWrites := len(lamp.sets), len(lamp.writes)
	lamp.mu.Unlock()
	if manualWrites != 0 || scheduleWrites != 0 {
		t.Fatalf("native-first pending state allowed output writes: manual=%d schedule=%d", manualWrites, scheduleWrites)
	}
	assertRestorationPending(t, app, store)
}

func containsRestoreError(err error, fragment string) bool {
	return err != nil && strings.Contains(err.Error(), fragment)
}
