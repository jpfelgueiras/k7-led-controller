package app

import (
	"context"
	"testing"
	"time"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/contracts"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/domain"
)

func TestNativeStartupReadsAutoWithoutTakingOwnership(t *testing.T) {
	saved := knownSnapshot()
	lamp := &testLamp{state: domain.LampSnapshot{
		Model: domain.ModelMini, AutoMode: true, Schedule: saved.Config.BaseSchedule,
	}}
	store := &testStore{}
	app := newTestApplication(t, store, lamp)
	if err := app.Start(); err != nil {
		t.Fatal(err)
	}
	defer stopTestApp(t, app)

	deadline := time.Now().Add(4 * time.Second)
	for app.ControllerStatus().Operation.PhysicalMode != contracts.LampAuto && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	status := app.ControllerStatus().Operation
	if status.Policy != domain.OutputNative || status.PhysicalMode != contracts.LampAuto ||
		status.Fallback != "available" || status.Synchronization != "matches" {
		t.Fatalf("native startup status: %+v", status)
	}
	if _, err := app.Command(context.Background(), "feed.start", serviceBody(t, `{"duration":1,"intensity":10}`)); err == nil {
		t.Fatal("Feed started without managed opt-in")
	}
	app.schedulePush()
	sent, err := app.dispatchLighting(queuedOutput{generation: app.currentGeneration(), channels: domain.Channels{10}, command: "auto"})
	if sent || err != nil {
		t.Fatalf("native controller dispatched queued output: %v, %v", sent, err)
	}
	lamp.mu.Lock()
	defer lamp.mu.Unlock()
	if len(lamp.sets) != 0 || len(lamp.syncTimes) != 0 {
		t.Fatal("native startup or monitoring sent a brightness or clock command")
	}
}

func TestLegacyManagedManualCannotRestoreWithoutCapturedNativeBaseline(t *testing.T) {
	snap := knownSnapshot()
	manual := domain.Channels{2}
	snap.Runtime.ManualOutput = &manual
	store := &testStore{snap: snap, exists: true}
	app := newTestApplication(t, store, &testLamp{})
	if op := app.ControllerStatus().Operation; op.Policy != domain.OutputManaged || op.IntendedMode != contracts.LampManual {
		t.Fatalf("legacy policy or explicit Manual was not preserved: %+v", op)
	}
	if err := app.changeOutputPolicy(context.Background(), domain.OutputNative); err == nil {
		t.Fatal("legacy managed output without a captured native target was allowed to restore")
	}
	if op := app.ControllerStatus().Operation; op.Policy != domain.OutputManaged || op.IntendedMode != contracts.LampManual {
		t.Fatalf("unsafe restoration attempt changed legacy state: %+v", op)
	}
	app.mu.RLock()
	gotManual := app.snapshot.Runtime.ManualOutput
	app.mu.RUnlock()
	if gotManual == nil || *gotManual != manual {
		t.Fatalf("legacy Manual values were not preserved: %v", gotManual)
	}
}
