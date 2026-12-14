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

func TestNativeRestoreRejectsStaleReadAndUntrustedClock(t *testing.T) {
	snapshot := pendingRestoreSnapshot()
	target := nativeRestoreTarget(snapshot)
	localPhysical := alteredPhysicalState(snapshot)
	clock := &auditClock{now: time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC), status: contracts.ClockStatus{Validity: contracts.ClockUnknown, Fault: "time not validated"}}

	t.Run("changed physical revision", func(t *testing.T) {
		lamp := newNativeRestoreLamp(localPhysical)
		lamp.reads = []restoreRead{{state: nativePhysicalState(snapshot), useState: true}}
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
	snapshot := pendingRestoreSnapshot()
	target := nativeRestoreTarget(snapshot)
	preWrite := alteredPhysicalState(snapshot)
	base := nativePhysicalState(snapshot)
	cases := []struct {
		name   string
		mutate func(*domain.LampSnapshot)
	}{
		{name: "model", mutate: func(s *domain.LampSnapshot) { s.Model = domain.ModelPro }},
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
	snapshot := pendingRestoreSnapshot()
	target := nativeRestoreTarget(snapshot)
	preWrite := alteredPhysicalState(snapshot)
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
	if saved.Runtime.NativeRestorePending {
		t.Fatal("verified retry did not clear persisted restoration pending state")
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
