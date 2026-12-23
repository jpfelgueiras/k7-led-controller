package app

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/contracts"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/domain"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/persistence"
)

func nativeRampFixture(t *testing.T) (domain.Snapshot, *nativeRestoreLamp, *auditClock, map[string]json.RawMessage) {
	t.Helper()
	snapshot := knownSnapshot()
	snapshot.Config.OutputPolicy = domain.OutputNative
	snapshot.Config.Model = domain.ModelPro
	snapshot.Config.BaseSchedule[10].Channels[0] = 22
	snapshot.Config.BaseSchedule[11].Channels[0] = 50
	state := nativePhysicalState(snapshot)
	state.ObservedAt = time.Date(2026, 12, 22, 10, 30, 0, 0, time.UTC)
	state.Manual = domain.Channels{6, 5, 4, 3, 2, 1}
	clock := &auditClock{now: state.ObservedAt, status: contracts.ClockStatus{Validity: contracts.ClockValid}}
	body := map[string]json.RawMessage{
		"mode": json.RawMessage(`"native_auto"`), "consent": json.RawMessage("true"),
		"confirm_utc_clock_write": json.RawMessage("true"),
	}
	body["saved_digest"], _ = json.Marshal(lampScheduleData(state.Model, true, state.Schedule, snapshot.ManualChannels).digest())
	body["physical_digest"], _ = json.Marshal(lampScheduleData(state.Model, true, state.Schedule, state.Manual).digest())
	return snapshot, newNativeRestoreLamp(state), clock, body
}

func TestNativeRampOwnerAndShutdown(t *testing.T) {
	snapshot, lamp, clock, body := nativeRampFixture(t)
	store := &testStore{snap: snapshot, exists: true}
	app := newRestoreTestApp(t, snapshot, clock, lamp, store)
	lamp.writeStarted = make(chan struct{}, 1)
	startRestoreTestApp(t, app)
	ctx := context.Background()
	body["confirm_utc_clock_write"] = json.RawMessage("false")
	if _, err := app.Command(ctx, "ramp.start", body); err == nil {
		t.Fatal("enabled without clock consent")
	}
	body["confirm_utc_clock_write"] = json.RawMessage("true")
	if _, err := app.Command(ctx, "ramp.start", body); err != nil {
		t.Fatal(err)
	}
	select {
	case <-lamp.writeStarted:
	case <-time.After(4 * time.Second):
		t.Fatal("scheduled ramp did not run")
	}
	if err := app.changeOutputPolicy(ctx, domain.OutputManaged); err == nil {
		t.Fatal("allowed managed output")
	}
	if _, err := app.Command(ctx, "lamp.schedule.import", body); err == nil {
		t.Fatal("imported temporary row")
	}
	if _, err := app.Command(ctx, "lamp.schedule.write", body); err == nil {
		t.Fatal("allowed competing schedule write")
	}
	status, err := app.Get(ctx, "ramp")
	if err != nil || serviceMap(t, status)["temporary_hour"] != 10 || serviceMap(t, status)["recovery_pending"] != false {
		t.Fatalf("ramp status: %v %v", status, err)
	}
	stopTestApp(t, app)
	want := snapshot.Config.BaseSchedule
	want[10].Channels[0] = 36
	if len(lamp.writes) != 2 || lamp.writes[0].schedule != want || lamp.writes[1].schedule != snapshot.Config.BaseSchedule ||
		len(lamp.sets) != 0 || len(lamp.syncTimes) != 0 {
		t.Fatal("expected only a temporary schedule and shutdown restoration")
	}
	for _, write := range lamp.writes {
		if write.mode != contracts.LampAuto || write.manual != lamp.state.Manual || !write.at.Equal(clock.Now()) {
			t.Fatal("write changed mode, registers or clock")
		}
	}
	saved, _ := store.saved()
	if saved.NativeRamp != nil || saved.Config.BaseSchedule != snapshot.Config.BaseSchedule || saved.ManualChannels != snapshot.ManualChannels {
		t.Fatal("shutdown lost original preferences or left restoration pending")
	}
}

func TestNativeRampRecoveryFromInterruptedWrite(t *testing.T) {
	snapshot, lamp, clock, body := nativeRampFixture(t)
	ctx := context.Background()
	store := persistence.NewFileStore(filepath.Join(t.TempDir(), "controller.json"))
	if err := store.Save(ctx, snapshot); err != nil {
		t.Fatal(err)
	}
	app := newRestoreTestApp(t, snapshot, clock, lamp, store)
	original := lamp.state
	if err := app.startNativeRamp(ctx, app.currentGeneration(), serviceDigest(body["saved_digest"]), serviceDigest(body["physical_digest"])); err != nil {
		t.Fatal(err)
	}
	lamp.reads = []restoreRead{{}, {}, {err: context.DeadlineExceeded}}
	if err := app.nativeRampStep(ctx, false, false); err == nil {
		t.Fatal("accepted missing readback")
	}
	saved, err := store.Load(ctx)
	if err != nil || saved.NativeRamp == nil || saved.NativeRamp.Pending == nil || saved.NativeRamp.Original.Schedule != original.Schedule {
		t.Fatal("write was not journaled")
	}
	restarted := newRestoreTestApp(t, snapshot, clock, lamp, store)
	clock.now = clock.now.Add(time.Hour)
	lamp.state.ObservedAt = clock.now
	if err := restarted.nativeRampStep(ctx, false, false); err != nil {
		t.Fatal(err)
	}
	want := original.Schedule
	want[11].Channels[0] = 30
	if lamp.state.Schedule != want || len(lamp.writes) != 2 {
		t.Fatal("expected a single catch-up write from original rows")
	}
	if err := restarted.nativeRampStep(ctx, false, false); err != nil || len(lamp.writes) != 2 {
		t.Fatal("repeated identical schedule")
	}
	lamp.state.Schedule[20].Channels[0]++
	if err := restarted.nativeRampStep(ctx, false, false); err == nil {
		t.Fatal("missed external edit")
	}
	if err := restarted.nativeRampStep(ctx, true, true); err == nil || len(lamp.writes) != 2 {
		t.Fatal("stop overwrote an external edit")
	}
	lamp.state.Schedule = want
	startRestoreTestApp(t, restarted)
	if _, err := restarted.Command(ctx, "ramp.stop", nil); err != nil {
		t.Fatal(err)
	}
	saved, err = store.Load(ctx)
	if err != nil || saved.NativeRamp != nil || lamp.state.Schedule != original.Schedule || len(lamp.writes) != 3 {
		t.Fatal("explicit restore did not recover the baseline")
	}
}

func TestNativeRampBlocksUnsafeWrites(t *testing.T) {
	for _, failure := range []string{"persistence", "clock", "stale", "different lamp", "partial readback"} {
		t.Run(failure, func(t *testing.T) {
			snapshot, lamp, clock, body := nativeRampFixture(t)
			ctx := context.Background()
			store := &testStore{snap: snapshot, exists: true}
			app := newRestoreTestApp(t, snapshot, clock, lamp, store)
			if err := app.startNativeRamp(ctx, app.currentGeneration(), serviceDigest(body["saved_digest"]), serviceDigest(body["physical_digest"])); err != nil {
				t.Fatal(err)
			}
			wantWrites := 0
			switch failure {
			case "persistence":
				store.lastErr = context.DeadlineExceeded
			case "clock":
				clock.setStatus(contracts.ClockStatus{Validity: contracts.ClockInvalid})
			case "stale":
				lamp.state.ObservedAt = clock.Now().Add(-time.Second)
			case "different lamp":
				lamp.state.Name = "K7ProOther"
			case "partial readback":
				lamp.applyWrite = false
				wantWrites = 1
			}
			if err := app.nativeRampStep(ctx, false, false); err == nil {
				t.Fatal("unsafe step succeeded")
			}
			if err := app.nativeRampStep(ctx, false, false); err == nil || len(lamp.writes) != wantWrites {
				t.Fatalf("unexpected follow-up: err=%v writes=%d", err, len(lamp.writes))
			}
		})
	}
}

func serviceDigest(raw json.RawMessage) string {
	var digest string
	_ = json.Unmarshal(raw, &digest)
	return digest
}
